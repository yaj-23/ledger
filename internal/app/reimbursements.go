package app

import (
	"net/http"
	"time"
)

// Pairs are suggestions only. Confirmation requires equal posted amounts in
// the same currency and environment, and each transaction can be used once.
const reimbursementJoin = ` FROM transactions x JOIN transactions y ON x.amount>0 AND y.amount<0 AND round(x.amount*100)=round(-y.amount*100) AND julianday(y.date)-julianday(x.date) BETWEEN -3 AND 60
 JOIN accounts ax ON ax.id=x.account_id JOIN accounts ay ON ay.id=y.account_id
 JOIN items ix ON ix.id=x.item_id JOIN items iy ON iy.id=y.item_id AND ix.environment=iy.environment
 WHERE (ix.environment='production' OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production')) AND x.pending=0 AND y.pending=0 AND json_valid(x.raw_json) AND json_valid(y.raw_json)
 AND COALESCE(json_extract(x.raw_json,'$.iso_currency_code'),'')<>'' AND json_extract(x.raw_json,'$.iso_currency_code')=json_extract(y.raw_json,'$.iso_currency_code')
 AND COALESCE(json_extract(x.raw_json,'$.personal_finance_category.primary'),'') NOT LIKE 'TRANSFER_%'
 AND COALESCE(json_extract(x.raw_json,'$.personal_finance_category.primary'),'')<>'LOAN_PAYMENTS'
 AND lower(COALESCE(x.category,''))<>'transfer'
 AND NOT EXISTS(SELECT 1 FROM spending_exclusions s WHERE s.transaction_id=x.id)
 AND NOT EXISTS(SELECT 1 FROM reconciliation_pairs p WHERE p.status='confirmed' AND (p.first_id IN(x.id,y.id) OR p.second_id IN(x.id,y.id))) `

func (a *App) reimbursements(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.getReimbursements(w, r)
		return
	}
	if !method(w, r, http.MethodPost) {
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
	if in.Action == "undo" {
		result, err := a.db.Exec("DELETE FROM reimbursement_pairs WHERE expense_id=? AND credit_id=? AND status='confirmed'", in.FirstID, in.SecondID)
		if err != nil {
			http.Error(w, "Could not undo match", 500)
			return
		}
		n, _ := result.RowsAffected()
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
	err = tx.QueryRow(`SELECT 1 `+reimbursementJoin+` AND x.id=? AND y.id=? AND x.date>=? AND y.date>=? AND NOT EXISTS(SELECT 1 FROM reimbursement_pairs p WHERE p.status='confirmed' AND (p.expense_id IN(x.id,y.id) OR p.credit_id IN(x.id,y.id)))`, in.FirstID, in.SecondID, time.Now().AddDate(-2, 0, 0).Format("2006-01-02"), time.Now().AddDate(-2, 0, 0).Format("2006-01-02")).Scan(&valid)
	if err != nil {
		http.Error(w, "This suggestion is no longer available", 409)
		return
	}
	status := "dismissed"
	if in.Action == "confirm" {
		status = "confirmed"
	}
	if _, err = tx.Exec("INSERT INTO reimbursement_pairs(expense_id,credit_id,status) VALUES(?,?,?) ON CONFLICT(expense_id,credit_id) DO UPDATE SET status=excluded.status", in.FirstID, in.SecondID, status); err != nil {
		http.Error(w, "Could not save review", 500)
		return
	}
	if err = tx.Commit(); err != nil {
		http.Error(w, "Could not save review", 500)
		return
	}
	w.WriteHeader(204)
}

func (a *App) getReimbursements(w http.ResponseWriter, r *http.Request) {
	cutoff := time.Now().AddDate(-2, 0, 0).Format("2006-01-02")
	query := pairFields + reimbursementJoin + ` AND x.date>=? AND y.date>=? AND NOT EXISTS(SELECT 1 FROM reimbursement_pairs p WHERE (p.expense_id=x.id AND p.credit_id=y.id) OR (p.status='confirmed' AND (p.expense_id IN(x.id,y.id) OR p.credit_id IN(x.id,y.id)))) ORDER BY max(x.date,y.date) DESC LIMIT 100`
	rows, err := a.db.QueryContext(r.Context(), query, cutoff, cutoff)
	if err != nil {
		http.Error(w, "Could not load reimbursement suggestions", 500)
		return
	}
	candidates := []reconcilePair{}
	confirmed := []reconcilePair{}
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
	rows, err = a.db.QueryContext(r.Context(), pairFields+` FROM reimbursement_pairs p JOIN transactions x ON x.id=p.expense_id JOIN transactions y ON y.id=p.credit_id JOIN accounts ax ON ax.id=x.account_id JOIN accounts ay ON ay.id=y.account_id JOIN items ix ON ix.id=x.item_id JOIN items iy ON iy.id=y.item_id WHERE p.status='confirmed' AND (ix.environment='production' OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production')) ORDER BY max(x.date,y.date) DESC`)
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
		confirmed = append(confirmed, p)
	}
	if rows.Err() != nil {
		http.Error(w, "Could not load matches", 500)
		return
	}
	writeJSON(w, map[string]any{"candidates": candidates, "confirmed": confirmed})
}
