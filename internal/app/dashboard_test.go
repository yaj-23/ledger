package app

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestDashboardSubtractsDebtAndDoesNotMixCurrencies(t *testing.T) {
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
	if _, err = db.Exec("INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(1,'Sandbox','sandbox','k','2025-01-01')"); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		id, typ, currency string
		balance           float64
	}{{"cash", "depository", "CAD", 1000}, {"credit", "credit", "CAD", 200}, {"usd", "depository", "USD", 900}} {
		if _, err = db.Exec("INSERT INTO accounts(id,item_id,type,currency,current_balance) VALUES(?,1,?,?,?)", v.id, v.typ, v.currency, v.balance); err != nil {
			t.Fatal(err)
		}
	}
	w := httptest.NewRecorder()
	a.dashboard(w, httptest.NewRequest("GET", "/api/dashboard", nil))
	var result struct {
		Net       float64 `json:"netWorth"`
		Debt      float64 `json:"debt"`
		Omitted   int     `json:"omittedAccounts"`
		Available bool    `json:"balancesAvailable"`
	}
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Net != 800 || result.Debt != 200 || result.Omitted != 1 || !result.Available {
		t.Fatalf("bad totals: %s", w.Body.String())
	}
}

func TestAccountCurrencyMigrationIsRepeatable(t *testing.T) {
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
	if err = a.migrate(); err != nil {
		t.Fatalf("repeat migration failed: %v", err)
	}
}

func TestSaveAccountKeepsCurrencyAndActivity(t *testing.T) {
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
	if _, err = db.Exec("INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(1,'Sandbox','sandbox','k','2025-01-01')"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(`{"account_id":"a","name":"Card","type":"credit","balances":{"current":200,"iso_currency_code":"CAD"}}`)
	if err = saveAccount(tx, 1, raw, true); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var currency, typ string
	var active int
	var balance float64
	if err = db.QueryRow("SELECT currency,type,active,current_balance FROM accounts WHERE id='a'").Scan(&currency, &typ, &active, &balance); err != nil || currency != "CAD" || typ != "credit" || active != 1 || balance != 200 {
		t.Fatalf("account did not retain metadata: %v", err)
	}
}
