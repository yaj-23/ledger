package app

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMonthlyRecurringNeedsRecentConsistentPayments(t *testing.T) {
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	points := []cadencePoint{{now.AddDate(0, 0, -60), 10}, {now.AddDate(0, 0, -30), 11}, {now, 10}}
	if !monthlyRecurring(points, now) {
		t.Fatal("expected monthly pattern")
	}
	if monthlyRecurring(points[:2], now) {
		t.Fatal("two payments cannot establish monthly pattern")
	}
	points[2].amount = 50
	if monthlyRecurring(points, now) {
		t.Fatal("large amount change should not be suggested")
	}
	if monthlyRecurring([]cadencePoint{{now.AddDate(0, 0, -180), 10}, {now.AddDate(0, 0, -150), 10}, {now.AddDate(0, 0, -120), 10}}, now) {
		t.Fatal("stale payments should not be suggested")
	}
}
func TestIncomeExcludesRefundsAndTransfers(t *testing.T) {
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
	date := time.Now().Format("2006-01-02")
	for _, v := range []struct {
		id, primary, currency string
		amount                float64
	}{{"salary", "INCOME", "CAD", -1000}, {"refund", "FOOD_AND_DRINK", "CAD", -50}, {"transfer", "TRANSFER_IN", "CAD", -300}, {"usd", "INCOME", "USD", -70}} {
		raw, _ := json.Marshal(map[string]any{"iso_currency_code": v.currency, "personal_finance_category": map[string]string{"primary": v.primary}})
		if _, err = db.Exec("INSERT INTO transactions(id,date,name,amount,raw_json) VALUES(?,?,?,?,?)", v.id, date, v.id, v.amount, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	a.insights(w, httptest.NewRequest("GET", "/api/insights?currency=CAD", nil))
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var got struct {
		IncomeMonths  []incomeMonth  `json:"incomeMonths"`
		IncomeSources []incomeSource `json:"incomeSources"`
		Currencies    []string       `json:"currencies"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.IncomeMonths) != 1 || got.IncomeMonths[0].Total != 1000 || len(got.IncomeSources) != 1 || len(got.Currencies) != 2 {
		t.Fatalf("unexpected income %s", w.Body.String())
	}
}
