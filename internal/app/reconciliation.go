package app

import (
	"database/sql"
	"net/http"
	"sort"
	"time"
)

type reconcileSide struct {
	ID       string  `json:"id"`
	Date     string  `json:"date"`
	Name     string  `json:"name"`
	Amount   float64 `json:"amount"`
	Bank     string  `json:"bank"`
	Account  string  `json:"account"`
	Mask     string  `json:"mask"`
	Currency string  `json:"currency"`
}
type reconcilePair struct {
	First  reconcileSide `json:"first"`
	Second reconcileSide `json:"second"`
}

// Equal amounts on different accounts near the same date are only suggestions,
// not proof of a transfer. A confirmed match requires explicit user review.
const pairJoin = ` FROM transactions x JOIN transactions y ON x.id<y.id AND x.account_id<>y.account_id AND x.amount*y.amount<0 AND round(abs(x.amount)*100)=round(abs(y.amount)*100) AND abs(julianday(x.date)-julianday(y.date))<=3
 JOIN accounts ax ON ax.id=x.account_id JOIN accounts ay ON ay.id=y.account_id
 JOIN items ix ON ix.id=x.item_id JOIN items iy ON iy.id=y.item_id AND ix.environment=iy.environment
 WHERE (ix.environment='production' OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production')) AND x.pending=0 AND y.pending=0 AND json_valid(x.raw_json) AND json_valid(y.raw_json)
 AND NOT EXISTS(SELECT 1 FROM reimbursement_pairs p WHERE p.status='confirmed' AND (p.expense_id IN(x.id,y.id) OR p.credit_id IN(x.id,y.id)))
 AND COALESCE(json_extract(x.raw_json,'$.iso_currency_code'),'')<>'' AND json_extract(x.raw_json,'$.iso_currency_code')=json_extract(y.raw_json,'$.iso_currency_code') `
const pairFields = `SELECT x.id,x.date,x.name,x.amount,ix.institution,COALESCE(ax.name,''),COALESCE(ax.mask,''),json_extract(x.raw_json,'$.iso_currency_code'),y.id,y.date,y.name,y.amount,iy.institution,COALESCE(ay.name,''),COALESCE(ay.mask,''),json_extract(y.raw_json,'$.iso_currency_code') `

func scanPair(rows *sql.Rows) (reconcilePair, error) {
	var p reconcilePair
	err := rows.Scan(&p.First.ID, &p.First.Date, &p.First.Name, &p.First.Amount, &p.First.Bank, &p.First.Account, &p.First.Mask, &p.First.Currency, &p.Second.ID, &p.Second.Date, &p.Second.Name, &p.Second.Amount, &p.Second.Bank, &p.Second.Account, &p.Second.Mask, &p.Second.Currency)
	return p, err
}
func (a *App) reconciliation(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		a.getReconciliation(w, r)
		return
	}
	if !method(w, r, "POST") {
		return
	}
	var in struct {
		FirstID  string `json:"firstId"`
		SecondID string `json:"secondId"`
		Action   string `json:"action"`
	}
	if decode(r, &in) != nil || in.FirstID == "" || in.SecondID == "" || in.FirstID == in.SecondID {
		http.Error(w, "Invalid pair", 400)
		return
	}
	ids := []string{in.FirstID, in.SecondID}
	sort.Strings(ids)
	if in.Action == "undo" {
		res, err := a.db.Exec("DELETE FROM reconciliation_pairs WHERE first_id=? AND second_id=? AND status='confirmed'", ids[0], ids[1])
		if err != nil {
			http.Error(w, "Could not undo match", 500)
			return
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			http.Error(w, "Match not found", 404)
			return
		}
		w.WriteHeader(204)
		return
	}
	if in.Action != "confirm" && in.Action != "dismiss" {
		http.Error(w, "Invalid action", 400)
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "Could not review pair", 500)
		return
	}
	defer tx.Rollback()
	var valid int
	err = tx.QueryRow(`SELECT 1 `+pairJoin+` AND x.id=? AND y.id=? AND x.date>=? AND y.date>=? AND NOT EXISTS(SELECT 1 FROM reconciliation_pairs p WHERE p.status='confirmed' AND (p.first_id IN (x.id,y.id) OR p.second_id IN (x.id,y.id)))`, ids[0], ids[1], time.Now().AddDate(-2, 0, 0).Format("2006-01-02"), time.Now().AddDate(-2, 0, 0).Format("2006-01-02")).Scan(&valid)
	if err != nil {
		http.Error(w, "This suggestion is no longer available", 409)
		return
	}
	status := "dismissed"
	if in.Action == "confirm" {
		status = "confirmed"
	}
	_, err = tx.Exec("INSERT INTO reconciliation_pairs(first_id,second_id,status) VALUES(?,?,?) ON CONFLICT(first_id,second_id) DO UPDATE SET status=excluded.status", ids[0], ids[1], status)
	if err != nil || tx.Commit() != nil {
		http.Error(w, "Could not save review", 500)
		return
	}
	w.WriteHeader(204)
}
func (a *App) getReconciliation(w http.ResponseWriter, r *http.Request) {
	cutoff := time.Now().AddDate(-2, 0, 0).Format("2006-01-02")
	candidates := []reconcilePair{}
	matched := []reconcilePair{}
	query := pairFields + pairJoin + ` AND x.date>=? AND y.date>=? AND NOT EXISTS(SELECT 1 FROM reconciliation_pairs p WHERE (p.first_id=x.id AND p.second_id=y.id) OR (p.status='confirmed' AND (p.first_id IN(x.id,y.id) OR p.second_id IN(x.id,y.id)))) ORDER BY max(x.date,y.date) DESC LIMIT 100`
	rows, err := a.db.QueryContext(r.Context(), query, cutoff, cutoff)
	if err != nil {
		http.Error(w, "Could not load suggestions", 500)
		return
	}
	for rows.Next() {
		p, e := scanPair(rows)
		if e != nil {
			rows.Close()
			http.Error(w, "Could not load suggestions", 500)
			return
		}
		candidates = append(candidates, p)
	}
	if rows.Err() != nil {
		rows.Close()
		http.Error(w, "Could not load suggestions", 500)
		return
	}
	rows.Close()
	rows, err = a.db.QueryContext(r.Context(), `SELECT x.id,x.date,x.name,x.amount,ix.institution,COALESCE(ax.name,''),COALESCE(ax.mask,''),COALESCE(json_extract(x.raw_json,'$.iso_currency_code'),''),y.id,y.date,y.name,y.amount,iy.institution,COALESCE(ay.name,''),COALESCE(ay.mask,''),COALESCE(json_extract(y.raw_json,'$.iso_currency_code'),'') FROM reconciliation_pairs p JOIN transactions x ON x.id=p.first_id JOIN transactions y ON y.id=p.second_id JOIN accounts ax ON ax.id=x.account_id JOIN accounts ay ON ay.id=y.account_id JOIN items ix ON ix.id=x.item_id JOIN items iy ON iy.id=y.item_id WHERE p.status='confirmed' AND (ix.environment='production' OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production')) ORDER BY max(x.date,y.date) DESC`)
	if err != nil {
		http.Error(w, "Could not load matches", 500)
		return
	}
	defer rows.Close()
	for rows.Next() {
		p, e := scanPair(rows)
		if e != nil {
			http.Error(w, "Could not load matches", 500)
			return
		}
		matched = append(matched, p)
	}
	if rows.Err() != nil {
		http.Error(w, "Could not load matches", 500)
		return
	}
	writeJSON(w, map[string]any{"candidates": candidates, "confirmed": matched})
}
