package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This opt-in test creates only simulated Plaid Sandbox data, never a real Item.
func TestSandboxIntegration(t *testing.T) {
	if os.Getenv("LEDGER_TEST_SANDBOX") != "1" {
		t.Skip("set LEDGER_TEST_SANDBOX=1 to run with saved Sandbox credentials")
	}
	c, err := (&App{}).creds("sandbox")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db, http: &http.Client{Timeout: 30 * time.Second}}
	if err = a.migrate(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var link struct {
		LinkToken string `json:"link_token"`
	}
	if err = a.plaid(ctx, c, "/link/token/create", map[string]any{"user": map[string]string{"client_user_id": "ledger-sandbox-test"}, "client_name": "Ledger Sandbox test", "products": []string{"transactions"}, "country_codes": []string{"CA"}, "language": "en", "transactions": map[string]int{"days_requested": 730}}, &link); err != nil {
		t.Fatal(err)
	}
	if link.LinkToken == "" {
		t.Fatal("Plaid returned an empty Link token")
	}
	var pub struct {
		PublicToken string `json:"public_token"`
	}
	if err = a.plaid(ctx, c, "/sandbox/public_token/create", map[string]any{"institution_id": "ins_109508", "initial_products": []string{"transactions"}}, &pub); err != nil {
		t.Fatal(err)
	}
	var item struct {
		AccessToken string `json:"access_token"`
		ItemID      string `json:"item_id"`
	}
	if err = a.plaid(ctx, c, "/item/public_token/exchange", map[string]string{"public_token": pub.PublicToken}, &item); err != nil {
		t.Fatal(err)
	}
	key := "ledger-test-" + item.ItemID
	if err = keySet(key, item.AccessToken); err != nil {
		t.Fatal(err)
	}
	defer keyDelete(key)
	stored, err := keyGet(key)
	if err != nil || stored != item.AccessToken {
		t.Fatal("Keychain token round trip failed")
	}
	_, err = db.Exec("INSERT INTO items(id,institution,environment,token_key,created_at) VALUES(1,'Sandbox','sandbox',?,?)", key, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	var cursor string
	for attempt := 0; attempt < 6 && cursor == ""; attempt++ {
		if err = a.syncItem(ctx, 1); err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRow("SELECT cursor FROM items WHERE id=1").Scan(&cursor); err != nil {
			t.Fatal(err)
		}
		if cursor == "" {
			time.Sleep(3 * time.Second)
		}
	}
	if cursor == "" {
		t.Fatal("sync did not save its cursor")
	}
	// Force only this isolated test Item into the repair state. Existing Ledger
	// connections and the user's database are not involved.
	var reset struct {
		RequestID string `json:"request_id"`
	}
	if err = a.plaid(ctx, c, "/sandbox/item/reset_login", map[string]string{"access_token": item.AccessToken}, &reset); err != nil {
		t.Fatalf("reset isolated Sandbox login: %v", err)
	}
	var update struct {
		LinkToken string `json:"link_token"`
	}
	if err = a.createUpdateToken(ctx, c, item.AccessToken, &update); err != nil {
		t.Fatalf("create Sandbox repair link: %v", err)
	}
	if update.LinkToken == "" {
		t.Fatal("Plaid returned an empty repair Link token")
	}
	if os.Getenv("LEDGER_TEST_SANDBOX_UI") == "1" {
		testSandboxRepairUI(t, a, c, item.AccessToken, update.LinkToken)
	}
	if os.Getenv("LEDGER_TEST_LEDGER_UI") == "1" {
		testLedgerRepairUI(t, a)
	}
	var count int
	if err = db.QueryRow("SELECT count(*) FROM transactions").Scan(&count); err != nil {
		t.Fatal(err)
	}
	t.Logf("Sandbox link, Keychain round trip, sync cursor and repair Link token verified; %d transactions currently returned", count)
}

// Serve the real embedded Ledger UI and handlers against the temporary test
// database. The adapter validates this isolated listener's origin before
// translating it to the fixed production localhost origin expected by Handler.
func testLedgerRepairUI(t *testing.T, a *App) {
	t.Helper()
	if err := a.syncItem(context.Background(), 1); err == nil {
		t.Fatal("expected Sandbox ITEM_LOGIN_REQUIRED before repair")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	handler := a.Handler()
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != listener.Addr().String() || (r.Method != http.MethodGet && r.Header.Get("Origin") != origin) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Host = "127.0.0.1:8787"
		if r.Method != http.MethodGet {
			r.Header.Set("Origin", "http://127.0.0.1:8787")
		}
		handler.ServeHTTP(w, r)
	})}
	defer server.Close()
	go server.Serve(listener)
	t.Logf("Isolated Ledger UI: %s/", origin)
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		var status string
		if err := a.db.QueryRow("SELECT error FROM sync_status WHERE item_id=1").Scan(&status); err == nil && status == "" {
			t.Log("Ledger repair button completed and the same Sandbox Item synced successfully")
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("Ledger repair and sync were not completed")
}

// Opt-in interactive test: the server and Item exist only for this test and
// the access token never leaves this process. It is not part of Ledger's API.
func testSandboxRepairUI(t *testing.T, a *App, c credentials, accessToken, linkToken string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{}, 1)
	tokenJSON, _ := json.Marshal(linkToken)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><head><title>Ledger Sandbox repair test</title><script src="https://cdn.plaid.com/link/v2/stable/link-initialize.js"></script></head><body><h1>Ledger Sandbox repair test</h1><p>This uses a separate simulated bank. No real bank credentials are needed.</p><button id="repair">Start Sandbox repair</button><p id="status"></p><script>const link=Plaid.create({token:%s,onSuccess:()=>{document.getElementById('status').textContent='Repair completed. You can return to Ledger.';fetch('/done',{method:'POST'});},onExit:()=>{document.getElementById('status').textContent='Repair exited without completing.'}});document.getElementById('repair').onclick=()=>link.open();</script></body></html>`, tokenJSON)
	})
	mux.HandleFunc("/done", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Origin") != "http://"+listener.Addr().String() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		select {
		case done <- struct{}{}:
		default:
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	defer server.Close()
	go server.Serve(listener)
	t.Logf("Sandbox repair test page: http://%s/", listener.Addr())
	select {
	case <-done:
	case <-time.After(3 * time.Minute):
		t.Fatal("Sandbox repair was not completed")
	}
	var response struct {
		Accounts []struct{} `json:"accounts"`
	}
	if err := a.plaid(context.Background(), c, "/accounts/get", map[string]string{"access_token": accessToken}, &response); err != nil {
		t.Fatalf("repair did not restore access: %v", err)
	}
	if len(response.Accounts) == 0 {
		t.Fatal("repaired Item returned no accounts")
	}
	t.Log("Sandbox repair completed through Link and access was restored")
}
