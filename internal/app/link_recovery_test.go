package app

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPendingRecoveryBlocksNewLinkAndExchange(t *testing.T) {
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
	_, err = db.Exec("INSERT INTO link_attempts(token_key,institution,environment,created_at,state) VALUES('pending','Test','sandbox','now','exchange_started')")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		body    string
		handler http.HandlerFunc
	}{
		{`{"environment":"sandbox"}`, a.linkToken},
		{`{"environment":"sandbox","publicToken":"test"}`, a.exchange},
	} {
		w := httptest.NewRecorder()
		tc.handler(w, httptest.NewRequest("POST", "/", strings.NewReader(tc.body)))
		if w.Code != http.StatusConflict {
			t.Fatalf("got %d, expected recovery block", w.Code)
		}
	}
}

func TestLinkRecoveryKeepsTokenOutOfDatabaseAndAvoidsSecondExchange(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	store := map[string]string{}
	calls := 0
	failTokenSave := true
	a := &App{db: db, secretGet: func(k string) (string, error) {
		v, ok := store[k]
		if !ok {
			return "", errors.New("missing")
		}
		return v, nil
	}, secretSet: func(k, v string) error {
		if v != "ledger-connection-not-yet-exchanged" && failTokenSave {
			return errors.New("locked")
		}
		store[k] = v
		return nil
	}, http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"access_token":"test-secret-token","item_id":"test-item"}`))}, nil
	})}}
	if err = a.migrate(); err != nil {
		t.Fatal(err)
	}
	_, err = a.createConnection(context.Background(), credentials{Environment: "sandbox"}, exchangeRequest{Environment: "sandbox", Institution: "Test Bank", PublicToken: "test-public"})
	if err == nil {
		t.Fatal("expected simulated Keychain failure")
	}
	if calls != 1 {
		t.Fatal("unexpected number of exchanges")
	}
	var key, state, itemID string
	if err = db.QueryRow("SELECT token_key,state,plaid_item_id FROM link_attempts").Scan(&key, &state, &itemID); err != nil || state != "keychain_pending" || itemID != "test-item" {
		t.Fatal("recovery record not saved")
	}
	var leak int
	if err = db.QueryRow("SELECT count(*) FROM link_attempts WHERE token_key LIKE '%test-secret-token%' OR state LIKE '%test-secret-token%' OR plaid_item_id LIKE '%test-secret-token%'").Scan(&leak); err != nil || leak != 0 {
		t.Fatal("token leaked into recovery metadata")
	}
	failTokenSave = false
	id, err := a.finishConnection(context.Background(), key)
	if err != nil || id == 0 || calls != 1 {
		t.Fatalf("recovery failed without a second exchange: %v", err)
	}
	var n int
	if db.QueryRow("SELECT count(*) FROM link_attempts").Scan(&n) != nil || n != 0 {
		t.Fatal("completed recovery record remains")
	}
	if store[key] != "test-secret-token" {
		t.Fatal("token not saved to secret store")
	}
}
func TestLinkPreflightFailureDoesNotExchange(t *testing.T) {
	calls := 0
	a := &App{secretSet: func(string, string) error { return errors.New("locked") }, http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) { calls++; return nil, errors.New("unexpected") })}}
	_, err := a.createConnection(context.Background(), credentials{Environment: "sandbox"}, exchangeRequest{})
	if err == nil || calls != 0 {
		t.Fatal("exchange attempted despite Keychain preflight failure")
	}
}
func TestSavedTokenRecoversAfterMetadataFailureAndRestart(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	store := map[string]string{}
	calls := 0
	a := &App{db: db, secretGet: func(k string) (string, error) { return store[k], nil }, secretSet: func(k, v string) error { store[k] = v; return nil }, http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"access_token":"sandbox-token","item_id":"item"}`))}, nil
	})}}
	if err = a.migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TRIGGER fail_item BEFORE INSERT ON items BEGIN SELECT RAISE(FAIL,'simulated'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err = a.createConnection(context.Background(), credentials{Environment: "sandbox"}, exchangeRequest{Environment: "sandbox", Institution: "Test Bank", PublicToken: "public"}); err == nil {
		t.Fatal("expected database failure")
	}
	var key string
	if err = db.QueryRow("SELECT token_key FROM link_attempts").Scan(&key); err != nil {
		t.Fatal(err)
	}
	if store[key] != "sandbox-token" {
		t.Fatal("token was not preserved")
	}
	if _, err = db.Exec("DROP TRIGGER fail_item"); err != nil {
		t.Fatal(err)
	}
	a.recoveryTokens = nil
	if _, err = a.finishConnection(context.Background(), key); err != nil || calls != 1 {
		t.Fatalf("restart recovery failed: %v", err)
	}
}
