package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTransactionsIncludesMoreThan300AndMarksNonSpending(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a := &App{db: db}
	if err := a.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(1,'Test Bank','production','k','today'); INSERT INTO accounts(id,item_id,name,mask) VALUES('a',1,'Checking','1234')`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 320; i++ {
		raw := `{"iso_currency_code":"CAD","personal_finance_category":{"primary":"GENERAL_SERVICES"}}`
		if i == 0 {
			raw = `{"iso_currency_code":"CAD","personal_finance_category":{"primary":"TRANSFER_OUT"}}`
		}
		if _, err := db.Exec("INSERT INTO transactions(id,item_id,account_id,date,name,amount,raw_json) VALUES(?,1,'a',?,'Test',1,?)", fmt.Sprint(i), time.Now().Format("2006-01-02"), raw); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	a.transactions(w, httptest.NewRequest("GET", "/api/transactions", nil))
	var result []struct {
		ID         string `json:"id"`
		Bank       string `json:"bank"`
		Account    string `json:"account"`
		AccountID  string `json:"accountId"`
		Mask       string `json:"accountMask"`
		IsSpending bool   `json:"isSpending"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 320 {
		t.Fatalf("got %d transactions", len(result))
	}
	for _, v := range result {
		if v.Bank != "Test Bank" || v.Account != "Checking" || v.AccountID != "a" || v.Mask != "1234" || v.IsSpending != (v.ID != "0") {
			t.Fatalf("incorrect transaction metadata: %+v", v)
		}
	}
}

func TestFinancialViewsExcludeSandboxWhenProductionExists(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	a := &App{db: db}
	if err := a.migrate(); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		id, env, bank string
		amount        int
	}{{"1", "sandbox", "Test Bank", 1000}, {"2", "production", "Real Bank", 50}} {
		if _, err := db.Exec("INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(?,?,?,?,?)", v.id, v.bank, v.env, v.id, "2026-01-01"); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO accounts(id,item_id,name,type,currency,current_balance) VALUES(?,?,?,'depository','CAD',?)", v.id, v.id, v.bank, v.amount); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO transactions(id,item_id,account_id,date,name,amount,raw_json) VALUES(?,?,?,?,?,?,?)`, v.id, v.id, v.id, time.Now().Format("2006-01-02"), v.bank, v.amount, `{"iso_currency_code":"CAD","personal_finance_category":{"primary":"GENERAL_SERVICES"}}`); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	a.spending(w, httptest.NewRequest("GET", "/api/spending?currency=CAD", nil))
	var spending spendingResult
	if err := json.Unmarshal(w.Body.Bytes(), &spending); err != nil || spending.Total != 50 || len(spending.Banks) != 1 || spending.Banks[0] != "Real Bank" {
		t.Fatalf("unexpected production spending: %+v, %v", spending, err)
	}
	w = httptest.NewRecorder()
	a.dashboard(w, httptest.NewRequest("GET", "/api/dashboard", nil))
	var dashboard struct {
		Assets float64 `json:"assets"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &dashboard); err != nil || dashboard.Assets != 50 {
		t.Fatalf("unexpected production assets: %+v, %v", dashboard, err)
	}
	w = httptest.NewRecorder()
	a.transactions(w, httptest.NewRequest("GET", "/api/transactions", nil))
	var transactions []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &transactions); err != nil || len(transactions) != 1 || transactions[0].Name != "Real Bank" {
		t.Fatalf("unexpected transactions: %+v, %v", transactions, err)
	}
}
