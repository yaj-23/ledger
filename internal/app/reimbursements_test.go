package app

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReimbursementRequiresReviewAndUndoRestoresSpending(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a := &App{db: db}
	if err = a.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(1,'TD','production','key','today'); INSERT INTO accounts(id,item_id,name) VALUES('account',1,'Checking')`); err != nil {
		t.Fatal(err)
	}
	date := time.Now().Format("2006-01-02")
	raw := `{"iso_currency_code":"CAD","personal_finance_category":{"primary":"BANK_FEES"}}`
	for _, v := range []struct {
		id     string
		amount float64
	}{{"fee", 16.95}, {"reversal", -16.95}, {"other", 16.95}} {
		if _, err = db.Exec("INSERT INTO transactions(id,item_id,account_id,date,name,amount,raw_json) VALUES(?,1,'account',?,?,?,?)", v.id, date, v.id, v.amount, raw); err != nil {
			t.Fatal(err)
		}
	}
	get := func() (Matches struct{ Candidates, Confirmed []reconcilePair }, total float64) {
		w := httptest.NewRecorder()
		a.reimbursements(w, httptest.NewRequest("GET", "/api/reimbursements", nil))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		if err = json.Unmarshal(w.Body.Bytes(), &Matches); err != nil {
			t.Fatal(err)
		}
		w = httptest.NewRecorder()
		a.spending(w, httptest.NewRequest("GET", "/api/spending?currency=CAD", nil))
		var s spendingResult
		if err = json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return Matches, s.Total
	}
	post := func(expense, credit, action string) int {
		w := httptest.NewRecorder()
		a.reimbursements(w, httptest.NewRequest("POST", "/api/reimbursements", strings.NewReader(`{"firstId":"`+expense+`","secondId":"`+credit+`","action":"`+action+`"}`)))
		return w.Code
	}
	if m, total := get(); len(m.Candidates) != 2 || total != 33.90 {
		t.Fatalf("unexpected initial candidates %d total %v", len(m.Candidates), total)
	}
	if code := post("fee", "reversal", "confirm"); code != 204 {
		t.Fatalf("confirm: %d", code)
	}
	if m, total := get(); len(m.Confirmed) != 1 || len(m.Candidates) != 0 || total != 16.95 {
		t.Fatalf("unexpected confirmed state %+v total %v", m, total)
	}
	if code := post("other", "reversal", "confirm"); code != 409 {
		t.Fatalf("credit reuse: %d", code)
	}
	if code := post("fee", "reversal", "undo"); code != 204 {
		t.Fatalf("undo: %d", code)
	}
	if m, total := get(); len(m.Confirmed) != 0 || total != 33.90 {
		t.Fatalf("unexpected undone state %+v total %v", m, total)
	}
}
