package app

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSpendingSeparatesCategoriesCurrenciesAndTransfers(t *testing.T) {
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
	fixtures := []struct {
		id, name, primary, detailed, currency string
		amount                                float64
		pending                               int
	}{
		{"1", "Burger place", "FOOD_AND_DRINK", "FOOD_AND_DRINK_FAST_FOOD", "CAD", 12, 0},
		{"2", "Bistro", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", "CAD", 30, 0},
		{"3", "Payment", "LOAN_PAYMENTS", "LOAN_PAYMENTS_CREDIT_CARD_PAYMENT", "CAD", 500, 0},
		{"4", "Transfer", "TRANSFER_OUT", "TRANSFER_OUT_ACCOUNT_TRANSFER", "CAD", 200, 0},
		{"5", "Pending", "FOOD_AND_DRINK", "FOOD_AND_DRINK_FAST_FOOD", "CAD", 10, 1},
		{"6", "Foreign cafe", "FOOD_AND_DRINK", "FOOD_AND_DRINK_RESTAURANT", "USD", 20, 0},
	}
	for _, f := range fixtures {
		raw, _ := json.Marshal(map[string]any{"iso_currency_code": f.currency, "personal_finance_category": map[string]string{"primary": f.primary, "detailed": f.detailed}})
		_, err = db.Exec("INSERT INTO transactions(id,date,name,amount,category,pending,raw_json) VALUES(?,'2025-01-01',?,?,?,?,?)", f.id, f.name, f.amount, f.primary, f.pending, string(raw))
		if err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest("GET", "/api/spending?period=all&currency=CAD&category=Fast+food", nil)
	w := httptest.NewRecorder()
	a.spending(w, req)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var got spendingResult
	if err = json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 42 || got.Count != 2 || len(got.Categories) != 2 || len(got.Merchants) != 1 || got.Merchants[0].Name != "Burger place" {
		t.Fatalf("unexpected spending result: %s", strings.TrimSpace(w.Body.String()))
	}
}

func TestSpendingBankFilterIncludesAllConnectionsForInstitution(t *testing.T) {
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
	for _, item := range []struct {
		id   int
		bank string
	}{{1, "TD"}, {2, "CIBC"}, {3, "TD"}} {
		if _, err := db.Exec("INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(?,?,'sandbox',?,'2025-01-01')", item.id, item.bank, item.id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO transactions(id,item_id,date,name,amount,category,raw_json) VALUES(?,?,'2025-01-01','Food',10,'FOOD_AND_DRINK','{"iso_currency_code":"CAD","personal_finance_category":{"primary":"FOOD_AND_DRINK","detailed":"FOOD_AND_DRINK_FAST_FOOD"}}')`, item.id, item.id); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		query string
		total float64
	}{{"", 30}, {"&bank=TD", 20}, {"&bank=CIBC", 10}, {"&bank=Missing", 0}} {
		w := httptest.NewRecorder()
		a.spending(w, httptest.NewRequest("GET", "/api/spending?period=all&currency=CAD"+tc.query, nil))
		var got spendingResult
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Total != tc.total || len(got.Banks) != 2 {
			t.Fatalf("%s: got %s", tc.query, w.Body.String())
		}
	}
}

func TestSpendingExclusionIsReversible(t *testing.T) {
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
	_, err = db.Exec(`INSERT INTO transactions(id,date,name,amount,category,raw_json) VALUES('t1','2025-01-01','Payment',25,'GENERAL_SERVICES','{"iso_currency_code":"CAD","personal_finance_category":{"primary":"GENERAL_SERVICES"}}')`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		excluded bool
		want     float64
	}{{true, 0}, {false, 25}} {
		body := `{"id":"t1","excluded":false}`
		if tc.excluded {
			body = `{"id":"t1","excluded":true}`
		}
		w := httptest.NewRecorder()
		a.transactionExclusion(w, httptest.NewRequest("POST", "/api/transactions/exclusion", strings.NewReader(body)))
		if w.Code != 204 {
			t.Fatal(w.Body.String())
		}
		w = httptest.NewRecorder()
		a.spending(w, httptest.NewRequest("GET", "/api/spending?period=all&currency=CAD", nil))
		var got spendingResult
		if json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Total != tc.want {
			t.Fatalf("unexpected total: %s", w.Body.String())
		}
	}
}
