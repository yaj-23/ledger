package app

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReconciliationRequiresReviewAndCanBeUndone(t *testing.T) {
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
	for _, v := range []struct{ id, bank, env string }{{"1", "TD", "sandbox"}, {"2", "CIBC", "sandbox"}, {"3", "Other", "another-test-environment"}} {
		if _, err = db.Exec("INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(?,?,?,?,?)", v.id, v.bank, v.env, v.id, "2025-01-01"); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("INSERT INTO accounts(id,item_id,name) VALUES(?,?,?)", v.id, v.id, v.bank); err != nil {
			t.Fatal(err)
		}
	}
	date := time.Now().Format("2006-01-02")
	raw := `{"iso_currency_code":"CAD","personal_finance_category":{"primary":"GENERAL_SERVICES"}}`
	for _, v := range []struct {
		id, account string
		amount      float64
	}{{"a", "1", 100}, {"b", "2", -100}, {"c", "3", -100}} {
		if _, err = db.Exec("INSERT INTO transactions(id,account_id,item_id,date,name,amount,raw_json) VALUES(?,?,?,?,?,?,?)", v.id, v.account, v.account, date, "Payment", v.amount, raw); err != nil {
			t.Fatal(err)
		}
	}
	get := func() (int, int, float64) {
		w := httptest.NewRecorder()
		a.reconciliation(w, httptest.NewRequest("GET", "/api/reconciliation", nil))
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
		var x struct{ Candidates, Confirmed []reconcilePair }
		if err = json.Unmarshal(w.Body.Bytes(), &x); err != nil {
			t.Fatal(err)
		}
		s := httptest.NewRecorder()
		a.spending(s, httptest.NewRequest("GET", "/api/spending?currency=CAD", nil))
		var result spendingResult
		if err = json.Unmarshal(s.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return len(x.Candidates), len(x.Confirmed), result.Total
	}
	if c, m, total := get(); c != 1 || m != 0 || total != 100 {
		t.Fatalf("unexpected initial state %d %d %v", c, m, total)
	}
	change := func(first, second, action string) int {
		w := httptest.NewRecorder()
		a.reconciliation(w, httptest.NewRequest("POST", "/api/reconciliation", strings.NewReader(`{"firstId":"`+first+`","secondId":"`+second+`","action":"`+action+`"}`)))
		return w.Code
	}
	if code := change("a", "c", "confirm"); code != 409 {
		t.Fatalf("cross-environment match: %d", code)
	}
	if code := change("a", "b", "confirm"); code != 204 {
		t.Fatalf("confirm: %d", code)
	}
	if c, m, total := get(); c != 0 || m != 1 || total != 0 {
		t.Fatalf("unexpected confirmed state %d %d %v", c, m, total)
	}
	if code := change("b", "a", "undo"); code != 204 {
		t.Fatalf("undo: %d", code)
	}
	if c, m, total := get(); c != 1 || m != 0 || total != 100 {
		t.Fatalf("unexpected undone state %d %d %v", c, m, total)
	}
	if code := change("a", "b", "dismiss"); code != 204 {
		t.Fatalf("dismiss: %d", code)
	}
	if c, m, total := get(); c != 0 || m != 0 || total != 100 {
		t.Fatalf("unexpected dismissed state %d %d %v", c, m, total)
	}
}
