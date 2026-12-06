package app

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProductionRepairUsesExistingItemWithoutExchange(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	calls := 0
	a := &App{db: db, secretGet: func(k string) (string, error) {
		return map[string]string{"plaid-client-id": "id", "plaid-secret-production": "secret", "saved-item": "existing-token"}[k], nil
	}, http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "production.plaid.com" || r.URL.Path != "/link/token/create" {
			t.Errorf("unexpected Plaid endpoint: %s", r.URL)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["access_token"] != "existing-token" {
			t.Error("existing access token was not used")
		}
		if _, ok := body["products"]; ok {
			t.Error("repair must not request additional products")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"link_token":"test-link"}`))}, nil
	})}}
	if err := a.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(1,'Bank','production','saved-item','now')"); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.updateToken(w, httptest.NewRequest("POST", "/api/plaid/update-token", strings.NewReader(`{"itemId":1}`)))
	if w.Code != http.StatusOK || calls != 1 {
		t.Fatalf("repair returned %d after %d Plaid calls", w.Code, calls)
	}
}

func TestProductionLinkRequestsOnlyTransactions(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	calls := 0
	a := &App{db: db, secretGet: func(k string) (string, error) { return "test-credential", nil }, http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "production.plaid.com" || r.URL.Path != "/link/token/create" {
			t.Errorf("unexpected endpoint: %s", r.URL)
		}
		var body struct {
			Products     []string `json:"products"`
			Transactions struct {
				Days int `json:"days_requested"`
			} `json:"transactions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Products) != 1 || body.Products[0] != "transactions" || body.Transactions.Days != 730 {
			t.Errorf("incorrect products or history: %+v", body)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"link_token":"test"}`))}, nil
	})}}
	if err := a.migrate(); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.linkToken(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"environment":"production"}`)))
	if w.Code != 200 || calls != 1 {
		t.Fatalf("production link got status %d, calls %d", w.Code, calls)
	}
}

func TestLocalRequestBoundary(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, v := range []struct {
		name, host, origin, contentType, method string
		want                                    int
	}{
		{"local read", "127.0.0.1:8787", "", "", "GET", 204},
		{"untrusted host", "attacker.example:8787", "", "", "GET", 403},
		{"cross origin mutation", "127.0.0.1:8787", "https://attacker.example", "application/json", "POST", 403},
		{"missing origin", "127.0.0.1:8787", "", "application/json", "POST", 403},
		{"form mutation", "127.0.0.1:8787", "http://127.0.0.1:8787", "text/plain", "POST", 403},
		{"local mutation", "127.0.0.1:8787", "http://127.0.0.1:8787", "application/json", "POST", 204},
	} {
		t.Run(v.name, func(t *testing.T) {
			r := httptest.NewRequest(v.method, "http://127.0.0.1:8787/api/test", strings.NewReader("{}"))
			r.Host = v.host
			r.Header.Set("Origin", v.origin)
			r.Header.Set("Content-Type", v.contentType)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != v.want {
				t.Fatalf("got %d want %d", w.Code, v.want)
			}
		})
	}
}

func TestInvalidEnvironmentsRemainDisabled(t *testing.T) {
	a := &App{}
	for _, tc := range []struct {
		name, body string
		fn         http.HandlerFunc
	}{{"link", `{"environment":"invalid"}`, a.linkToken}, {"exchange", `{"environment":"invalid","publicToken":"test"}`, a.exchange}} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.fn(w, httptest.NewRequest("POST", "/", strings.NewReader(tc.body)))
			if w.Code != http.StatusBadRequest {
				t.Fatalf("invalid environment request got %d", w.Code)
			}
		})
	}
}
