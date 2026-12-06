package app

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBudgetCreateUpdateDelete(t *testing.T) {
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
	post := func(body string) int {
		w := httptest.NewRecorder()
		a.budgets(w, httptest.NewRequest("POST", "/api/budgets", strings.NewReader(body)))
		return w.Code
	}
	if post(`{"category":"Fast food","limit":100}`) != 204 || post(`{"category":"Fast food","limit":150}`) != 204 {
		t.Fatal("could not save budget")
	}
	if post(`{"category":"Bad","limit":0}`) != 400 {
		t.Fatal("zero budget should be rejected")
	}
	w := httptest.NewRecorder()
	a.budgets(w, httptest.NewRequest("GET", "/api/budgets", nil))
	var got []struct {
		Category string  `json:"category"`
		Limit    float64 `json:"limit"`
	}
	if json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got) != 1 || got[0].Limit != 150 {
		t.Fatalf("unexpected budgets: %s", w.Body.String())
	}
	w = httptest.NewRecorder()
	a.deleteBudget(w, httptest.NewRequest("POST", "/api/budgets/delete", strings.NewReader(`{"category":"Fast food"}`)))
	if w.Code != 204 {
		t.Fatal(w.Body.String())
	}
	var count int
	if db.QueryRow("SELECT count(*) FROM budgets").Scan(&count) != nil || count != 0 {
		t.Fatal("budget was not removed")
	}
}
