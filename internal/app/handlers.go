package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (a *App) status(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "GET") {
		return
	}
	var n int
	a.db.QueryRow("SELECT count(*) FROM items").Scan(&n)
	_, e := a.creds("sandbox")
	writeJSON(w, map[string]any{"sandboxConfigured": e == nil, "connections": n, "localOnly": true})
}
func (a *App) settings(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		_, s := keyGet("plaid-client-id")
		_, sb := keyGet("plaid-secret-sandbox")
		_, pr := keyGet("plaid-secret-production")
		writeJSON(w, map[string]bool{"clientIdSaved": s == nil, "sandboxSecretSaved": sb == nil, "productionSecretSaved": pr == nil})
		return
	}
	if !method(w, r, "POST") {
		return
	}
	var c credentials
	if err := decode(r, &c); err != nil || c.ClientID == "" || c.Secret == "" || (c.Environment != "sandbox" && c.Environment != "production") {
		http.Error(w, "client ID, secret, and environment are required", 400)
		return
	}
	err := keySet("plaid-client-id", c.ClientID)
	if err == nil {
		err = keySet("plaid-secret-"+c.Environment, c.Secret)
	}
	if err != nil {
		http.Error(w, "Could not save to macOS Keychain: "+err.Error(), 500)
		return
	}
	w.WriteHeader(204)
}
func (a *App) linkToken(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "POST") {
		return
	}
	var in linkRequest
	if decode(r, &in) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if in.Environment != "sandbox" && in.Environment != "production" {
		http.Error(w, "Invalid Plaid environment.", http.StatusBadRequest)
		return
	}
	if pending, err := a.unresolvedConnection(r.Context(), in.Environment); err != nil || pending {
		http.Error(w, "A connection needs recovery. Check Settings before connecting another bank.", http.StatusConflict)
		return
	}
	c, err := a.creds(in.Environment)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	var out struct {
		LinkToken  string `json:"link_token"`
		Expiration string `json:"expiration"`
	}
	err = a.plaid(r.Context(), c, "/link/token/create", map[string]any{"user": map[string]string{"client_user_id": "ledger-local"}, "client_name": "Ledger (local)", "products": []string{"transactions"}, "country_codes": []string{"CA"}, "language": "en", "transactions": map[string]int{"days_requested": 730}}, &out)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	writeJSON(w, out)
}
func (a *App) exchange(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "POST") {
		return
	}
	var in exchangeRequest
	if decode(r, &in) != nil || in.PublicToken == "" {
		http.Error(w, "invalid request", 400)
		return
	}
	if in.Environment != "sandbox" && in.Environment != "production" {
		http.Error(w, "Invalid Plaid environment.", http.StatusBadRequest)
		return
	}
	a.linkMu.Lock()
	defer a.linkMu.Unlock()
	if pending, err := a.unresolvedConnection(r.Context(), in.Environment); err != nil || pending {
		http.Error(w, "A connection needs recovery. Check Settings before connecting another bank.", http.StatusConflict)
		return
	}
	c, err := a.creds(in.Environment)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	id, err := a.createConnection(r.Context(), c, in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"itemId": id})
}
func (a *App) updateToken(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "POST") {
		return
	}
	var in struct {
		ItemID int64 `json:"itemId"`
	}
	if decode(r, &in) != nil || in.ItemID <= 0 {
		http.Error(w, "invalid request", 400)
		return
	}
	var env, key string
	if err := a.db.QueryRow("SELECT environment, token_key FROM items WHERE id = ?", in.ItemID).Scan(&env, &key); err != nil {
		http.Error(w, "connection not found", 404)
		return
	}
	if env != "sandbox" && env != "production" {
		http.Error(w, "Invalid connection environment.", 400)
		return
	}
	c, err := a.creds(env)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	token, err := a.getSecret(key)
	if err != nil {
		http.Error(w, "Could not read connection from Keychain", 500)
		return
	}
	var out struct {
		LinkToken string `json:"link_token"`
	}
	err = a.createUpdateToken(r.Context(), c, token, &out)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	writeJSON(w, out)
}
func (a *App) createUpdateToken(ctx context.Context, c credentials, token string, out any) error {
	return a.plaid(ctx, c, "/link/token/create", map[string]any{"user": map[string]string{"client_user_id": "ledger-local"}, "client_name": "Ledger (local)", "access_token": token, "country_codes": []string{"CA"}, "language": "en"}, out)
}
func (a *App) sync(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "POST") {
		return
	}
	var in struct {
		ItemID int64 `json:"itemId"`
	}
	if decode(r, &in) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if err := a.syncItem(r.Context(), in.ItemID); err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	w.WriteHeader(204)
}
func (a *App) syncItem(ctx context.Context, id int64) error {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	err := a.syncItemLocked(ctx, id)
	message := ""
	if err != nil {
		message = err.Error()
	}
	_, _ = a.db.Exec("INSERT INTO sync_status(item_id,last_attempt,error) VALUES(?,?,?) ON CONFLICT(item_id) DO UPDATE SET last_attempt=excluded.last_attempt,error=excluded.error", id, time.Now().UTC().Format(time.RFC3339), message)
	return err
}
func (a *App) syncItemLocked(ctx context.Context, id int64) error {
	var env, key, cursor string
	if err := a.db.QueryRow("SELECT environment,token_key,COALESCE(cursor,'') FROM items WHERE id=?", id).Scan(&env, &key, &cursor); err != nil {
		return err
	}
	c, err := a.creds(env)
	if err != nil {
		return err
	}
	token, err := keyGet(key)
	if err != nil {
		return fmt.Errorf("access token unavailable in Keychain")
	}
	pages, err := a.fetchSyncPages(ctx, c, token, cursor)
	if err != nil {
		return err
	}
	var snapshot struct {
		Accounts []json.RawMessage `json:"accounts"`
	}
	if err = a.plaid(ctx, c, "/accounts/get", map[string]any{"access_token": token}, &snapshot); err != nil {
		return err
	}
	if snapshot.Accounts == nil {
		return fmt.Errorf("Plaid did not return an accounts list")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, out := range pages {
		for _, raw := range out.Accounts {
			if err = saveAccount(tx, id, raw, false); err != nil {
				return err
			}
		}
		for _, raw := range append(out.Added, out.Modified...) {
			if err = saveTx(tx, id, raw); err != nil {
				tx.Rollback()
				return err
			}
		}
		for _, x := range out.Removed {
			if _, err = tx.Exec("DELETE FROM transactions WHERE id=?", x.TransactionID); err != nil {
				tx.Rollback()
				return err
			}
		}
		cursor = out.NextCursor
	}
	if _, err = tx.Exec("UPDATE accounts SET active=0 WHERE item_id=?", id); err != nil {
		return err
	}
	for _, raw := range snapshot.Accounts {
		if err = saveAccount(tx, id, raw, true); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("UPDATE items SET cursor=?,last_sync=? WHERE id=?", cursor, time.Now().UTC().Format(time.RFC3339), id); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return a.applyRules(id)
}
func saveAccount(tx *sql.Tx, item int64, raw json.RawMessage, active bool) error {
	var x struct {
		AccountID    string `json:"account_id"`
		Name         string `json:"name"`
		OfficialName string `json:"official_name"`
		Type         string `json:"type"`
		Subtype      string `json:"subtype"`
		Mask         string `json:"mask"`
		Balances     struct {
			Current   *float64 `json:"current"`
			Available *float64 `json:"available"`
			Currency  string   `json:"iso_currency_code"`
		} `json:"balances"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return err
	}
	if x.AccountID == "" {
		return fmt.Errorf("Plaid returned an account without an ID")
	}
	_, err := tx.Exec(`INSERT INTO accounts(id,item_id,name,official_name,type,subtype,mask,current_balance,available_balance,currency,active) VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,official_name=excluded.official_name,type=excluded.type,subtype=excluded.subtype,mask=excluded.mask,current_balance=excluded.current_balance,available_balance=excluded.available_balance,currency=excluded.currency,active=excluded.active`, x.AccountID, item, x.Name, x.OfficialName, x.Type, x.Subtype, x.Mask, x.Balances.Current, x.Balances.Available, x.Balances.Currency, boolInt(active))
	return err
}
func saveTx(db *sql.Tx, item int64, raw json.RawMessage) error {
	var x struct {
		TransactionID           string  `json:"transaction_id"`
		AccountID               string  `json:"account_id"`
		Date                    string  `json:"date"`
		Name                    string  `json:"name"`
		MerchantName            string  `json:"merchant_name"`
		PaymentChannel          string  `json:"payment_channel"`
		AuthorizedDate          string  `json:"authorized_date"`
		Amount                  float64 `json:"amount"`
		Pending                 bool    `json:"pending"`
		PersonalFinanceCategory struct {
			Primary string `json:"primary"`
		} `json:"personal_finance_category"`
		RecurringTransactionID string `json:"recurring_transaction_id"`
	}
	if err := json.Unmarshal(raw, &x); err != nil {
		return err
	}
	rec := 0
	if x.RecurringTransactionID != "" {
		rec = 1
	}
	_, err := db.Exec(`INSERT INTO transactions(id,account_id,item_id,date,name,merchant,amount,category,pending,payment_channel,authorized_date,recurring,raw_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET date=excluded.date,name=excluded.name,merchant=excluded.merchant,amount=excluded.amount,category=excluded.category,pending=excluded.pending,raw_json=excluded.raw_json`, x.TransactionID, x.AccountID, item, x.Date, x.Name, x.MerchantName, x.Amount, x.PersonalFinanceCategory.Primary, boolInt(x.Pending), x.PaymentChannel, x.AuthorizedDate, rec, string(raw))
	return err
}
func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func (a *App) applyRules(item int64) error {
	rows, e := a.db.Query("SELECT match_text,category FROM rules")
	if e != nil {
		return e
	}
	rules := []rule{}
	for rows.Next() {
		var v rule
		if e = rows.Scan(&v.MatchText, &v.Category); e != nil {
			rows.Close()
			return e
		}
		rules = append(rules, v)
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return e
	}
	rows.Close()
	for _, v := range rules {
		if _, e = a.db.Exec("UPDATE transactions SET category=? WHERE item_id=? AND instr(lower(name), ?) > 0", v.Category, item, strings.ToLower(v.MatchText)); e != nil {
			return e
		}
	}
	return nil
}
func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "GET") {
		return
	}
	var assets, debt float64
	var eligible, omitted int
	err := a.db.QueryRow(`SELECT COALESCE(sum(CASE WHEN currency='CAD' AND type IN ('depository','investment') THEN current_balance ELSE 0 END),0),COALESCE(sum(CASE WHEN currency='CAD' AND type IN ('credit','loan') THEN current_balance ELSE 0 END),0),COALESCE(sum(CASE WHEN currency='CAD' AND type IN ('depository','investment','credit','loan') AND current_balance IS NOT NULL THEN 1 ELSE 0 END),0),COALESCE(sum(CASE WHEN COALESCE(currency,'')<>'CAD' OR current_balance IS NULL OR COALESCE(type,'') NOT IN ('depository','investment','credit','loan') THEN 1 ELSE 0 END),0) FROM accounts WHERE active=1 AND (item_id IN (SELECT id FROM items WHERE environment='production') OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production'))`).Scan(&assets, &debt, &eligible, &omitted)
	if err != nil {
		http.Error(w, "Could not load account balances", 500)
		return
	}
	writeJSON(w, map[string]any{"netWorth": assets - debt, "assets": assets, "debt": debt, "balancesAvailable": eligible > 0, "omittedAccounts": omitted, "categories": []any{}})
}
func (a *App) transactions(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "GET") {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	cat := strings.TrimSpace(r.URL.Query().Get("category"))
	sqlq := "SELECT id,date,name,COALESCE(merchant,''),amount,COALESCE(category,''),pending,recurring,EXISTS(SELECT 1 FROM spending_exclusions e WHERE e.transaction_id=transactions.id),COALESCE(raw_json,'{}'),COALESCE((SELECT institution FROM items WHERE id=transactions.item_id),''),COALESCE((SELECT name FROM accounts WHERE id=transactions.account_id),''),EXISTS(SELECT 1 FROM reconciliation_pairs p WHERE p.status='confirmed' AND (p.first_id=transactions.id OR p.second_id=transactions.id)) OR EXISTS(SELECT 1 FROM reimbursement_pairs p WHERE p.status='confirmed' AND (p.expense_id=transactions.id OR p.credit_id=transactions.id)),COALESCE(account_id,''),COALESCE((SELECT mask FROM accounts WHERE id=transactions.account_id),'') FROM transactions WHERE (item_id IN (SELECT id FROM items WHERE environment='production') OR NOT EXISTS (SELECT 1 FROM items WHERE environment='production'))"
	args := []any{}
	if q != "" {
		sqlq += " AND (lower(name) LIKE ? OR lower(merchant) LIKE ?)"
		args = append(args, "%"+strings.ToLower(q)+"%", "%"+strings.ToLower(q)+"%")
	}
	if cat != "" {
		sqlq += " AND category=?"
		args = append(args, cat)
	}
	sqlq += " ORDER BY date DESC, id DESC"
	rows, e := a.db.Query(sqlq, args...)
	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, d, n, m, c, raw, bank, account, accountID, mask string
		var amt float64
		var p, rec, excluded, matched int
		if err := rows.Scan(&id, &d, &n, &m, &amt, &c, &p, &rec, &excluded, &raw, &bank, &account, &matched, &accountID, &mask); err != nil {
			http.Error(w, "Could not load transactions", 500)
			return
		}
		var details struct {
			Currency   string `json:"iso_currency_code"`
			Unofficial string `json:"unofficial_currency_code"`
			PFC        struct {
				Primary  string `json:"primary"`
				Detailed string `json:"detailed"`
			} `json:"personal_finance_category"`
		}
		_ = json.Unmarshal([]byte(raw), &details)
		currency := details.Currency
		if currency == "" {
			currency = details.Unofficial
		}
		if currency == "" {
			currency = "Unknown"
		}
		isSpending := amt > 0 && p == 0 && excluded == 0 && matched == 0 && !strings.HasPrefix(details.PFC.Primary, "TRANSFER_") && details.PFC.Primary != "LOAN_PAYMENTS" && !strings.EqualFold(c, "transfer") && d <= time.Now().Format("2006-01-02")
		out = append(out, map[string]any{"id": id, "date": d, "name": n, "merchant": m, "amount": amt, "category": spendingCategory(details.PFC.Primary, details.PFC.Detailed, c), "pending": p == 1, "recurring": rec == 1, "excluded": excluded == 1, "matched": matched == 1, "isSpending": isSpending, "currency": currency, "bank": bank, "account": account, "accountId": accountID, "accountMask": mask})
	}
	if rows.Err() != nil {
		http.Error(w, "Could not load transactions", 500)
		return
	}
	writeJSON(w, out)
}
func (a *App) transactionExclusion(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "POST") {
		return
	}
	var in struct {
		ID       string `json:"id"`
		Excluded bool   `json:"excluded"`
	}
	if decode(r, &in) != nil || in.ID == "" {
		http.Error(w, "Invalid transaction", 400)
		return
	}
	var found int
	if err := a.db.QueryRow("SELECT 1 FROM transactions WHERE id=?", in.ID).Scan(&found); err != nil {
		http.Error(w, "Transaction not found", 404)
		return
	}
	var err error
	if in.Excluded {
		_, err = a.db.Exec("INSERT OR IGNORE INTO spending_exclusions(transaction_id) VALUES(?)", in.ID)
	} else {
		_, err = a.db.Exec("DELETE FROM spending_exclusions WHERE transaction_id=?", in.ID)
	}
	if err != nil {
		http.Error(w, "Could not update transaction", 500)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (a *App) rules(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		rows, _ := a.db.Query("SELECT id,match_text,category FROM rules ORDER BY id DESC")
		defer rows.Close()
		out := []rule{}
		for rows.Next() {
			var v rule
			rows.Scan(&v.ID, &v.MatchText, &v.Category)
			out = append(out, v)
		}
		writeJSON(w, out)
		return
	}
	if !method(w, r, "POST") {
		return
	}
	var v rule
	if decode(r, &v) != nil || v.MatchText == "" || v.Category == "" {
		http.Error(w, "match text and category required", 400)
		return
	}
	res, e := a.db.Exec("INSERT INTO rules(match_text,category) VALUES(?,?)", v.MatchText, v.Category)
	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}
	v.ID, _ = res.LastInsertId()
	writeJSON(w, v)
}
func (a *App) budgets(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		rows, _ := a.db.Query("SELECT category,monthly_limit FROM budgets ORDER BY category")
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var c string
			var l float64
			rows.Scan(&c, &l)
			out = append(out, map[string]any{"category": c, "limit": l})
		}
		writeJSON(w, out)
		return
	}
	if !method(w, r, "POST") {
		return
	}
	var v struct {
		Category string  `json:"category"`
		Limit    float64 `json:"limit"`
	}
	if decode(r, &v) != nil || strings.TrimSpace(v.Category) == "" || v.Limit <= 0 {
		http.Error(w, "valid category and limit required", 400)
		return
	}
	v.Category = strings.TrimSpace(v.Category)
	_, e := a.db.Exec("INSERT INTO budgets(category,monthly_limit) VALUES(?,?) ON CONFLICT(category) DO UPDATE SET monthly_limit=excluded.monthly_limit", v.Category, v.Limit)
	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}
	w.WriteHeader(204)
}
func (a *App) deleteBudget(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "POST") {
		return
	}
	var v struct {
		Category string `json:"category"`
	}
	if decode(r, &v) != nil || v.Category == "" {
		http.Error(w, "category required", 400)
		return
	}
	if _, err := a.db.Exec("DELETE FROM budgets WHERE category=?", v.Category); err != nil {
		http.Error(w, "Could not delete budget", 500)
		return
	}
	w.WriteHeader(204)
}

var _ = strconv.Itoa
