package app

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed all:dist
var builtUI embed.FS

const keychainService = "Ledger Local"

type App struct {
	db             *sql.DB
	http           *http.Client
	syncMu         sync.Mutex
	linkMu         sync.Mutex
	secretGet      func(string) (string, error)
	secretSet      func(string, string) error
	recoveryMu     sync.Mutex
	recoveryTokens map[string]string
}
type credentials struct {
	ClientID    string `json:"clientId"`
	Secret      string `json:"secret"`
	Environment string `json:"environment"`
}
type linkRequest struct {
	Environment string `json:"environment"`
}
type exchangeRequest struct {
	PublicToken string `json:"publicToken"`
	Institution string `json:"institution"`
	Environment string `json:"environment"`
}
type rule struct {
	ID        int64  `json:"id"`
	MatchText string `json:"matchText"`
	Category  string `json:"category"`
}

func New() (*App, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "Ledger")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "ledger.db")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	a := &App{db: db, http: &http.Client{Timeout: 30 * time.Second}}
	if err := a.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return a, nil
}
func (a *App) Close() error { return a.db.Close() }
func (a *App) migrate() error {
	_, err := a.db.Exec(`PRAGMA foreign_keys=ON;
CREATE TABLE IF NOT EXISTS items (id INTEGER PRIMARY KEY, institution TEXT NOT NULL, environment TEXT NOT NULL, token_key TEXT NOT NULL UNIQUE, cursor TEXT, created_at TEXT NOT NULL, last_sync TEXT);
CREATE TABLE IF NOT EXISTS accounts (id TEXT PRIMARY KEY, item_id INTEGER NOT NULL REFERENCES items(id) ON DELETE CASCADE, name TEXT, official_name TEXT, type TEXT, subtype TEXT, mask TEXT, current_balance REAL, available_balance REAL);
CREATE TABLE IF NOT EXISTS transactions (id TEXT PRIMARY KEY, account_id TEXT REFERENCES accounts(id), item_id INTEGER REFERENCES items(id) ON DELETE CASCADE, date TEXT NOT NULL, name TEXT NOT NULL, merchant TEXT, amount REAL NOT NULL, category TEXT, pending INTEGER NOT NULL DEFAULT 0, payment_channel TEXT, authorized_date TEXT, recurring INTEGER NOT NULL DEFAULT 0, raw_json TEXT);
CREATE INDEX IF NOT EXISTS tx_date ON transactions(date); CREATE INDEX IF NOT EXISTS tx_item ON transactions(item_id);
CREATE TABLE IF NOT EXISTS budgets (id INTEGER PRIMARY KEY, category TEXT NOT NULL UNIQUE, monthly_limit REAL NOT NULL);
CREATE TABLE IF NOT EXISTS rules (id INTEGER PRIMARY KEY, match_text TEXT NOT NULL, category TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sync_status (item_id INTEGER PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE, last_attempt TEXT, error TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS spending_exclusions (transaction_id TEXT PRIMARY KEY REFERENCES transactions(id) ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS reconciliation_pairs (first_id TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE, second_id TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE, status TEXT NOT NULL CHECK(status IN ('confirmed','dismissed')), PRIMARY KEY(first_id, second_id), CHECK(first_id < second_id));
CREATE TABLE IF NOT EXISTS reimbursement_pairs (expense_id TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE, credit_id TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE, status TEXT NOT NULL CHECK(status IN ('confirmed','dismissed')), PRIMARY KEY(expense_id,credit_id), CHECK(expense_id <> credit_id));
CREATE TABLE IF NOT EXISTS link_attempts (token_key TEXT PRIMARY KEY, institution TEXT NOT NULL, environment TEXT NOT NULL, created_at TEXT NOT NULL, state TEXT NOT NULL, plaid_item_id TEXT NOT NULL DEFAULT '');
`)
	if err != nil {
		return err
	}
	rows, err := a.db.Query("PRAGMA table_info(accounts)")
	if err != nil {
		return err
	}
	hasCurrency, hasActive := false, false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var defaultValue any
		if err = rows.Scan(&cid, &name, &typ, &notnull, &defaultValue, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == "currency" {
			hasCurrency = true
		}
		if name == "active" {
			hasActive = true
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if !hasCurrency {
		if _, err = a.db.Exec("ALTER TABLE accounts ADD COLUMN currency TEXT"); err != nil {
			return err
		}
	}
	if !hasActive {
		_, err = a.db.Exec("ALTER TABLE accounts ADD COLUMN active INTEGER NOT NULL DEFAULT 1")
	}
	return err
}
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", a.status)
	mux.HandleFunc("/api/settings", a.settings)
	mux.HandleFunc("/api/plaid/link-token", a.linkToken)
	mux.HandleFunc("/api/plaid/update-token", a.updateToken)
	mux.HandleFunc("/api/plaid/exchange", a.exchange)
	mux.HandleFunc("/api/plaid/recovery", a.linkRecovery)
	mux.HandleFunc("/api/sync", a.sync)
	mux.HandleFunc("/api/sync-all", a.syncAllHandler)
	mux.HandleFunc("/api/connections", a.connections)
	mux.HandleFunc("/api/dashboard", a.dashboard)
	mux.HandleFunc("/api/spending", a.spending)
	mux.HandleFunc("/api/transactions", a.transactions)
	mux.HandleFunc("/api/transactions/exclusion", a.transactionExclusion)
	mux.HandleFunc("/api/reconciliation", a.reconciliation)
	mux.HandleFunc("/api/reimbursements", a.reimbursements)
	mux.HandleFunc("/api/rules", a.rules)
	mux.HandleFunc("/api/budgets", a.budgets)
	mux.HandleFunc("/api/budgets/delete", a.deleteBudget)
	mux.HandleFunc("/api/insights", a.insights)
	ui, err := fs.Sub(builtUI, "dist")
	if err == nil {
		mux.Handle("/", spa(ui))
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "Frontend missing: run npm run build.", 503)
		})
	}
	return securityHeaders(mux)
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "127.0.0.1:8787" {
			http.Error(w, "Invalid host", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' https://*.plaid.com; script-src 'self' https://cdn.plaid.com/link/v2/stable/link-initialize.js; style-src 'self' 'unsafe-inline'; frame-src https://cdn.plaid.com https://*.plaid.com")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodGet {
			if r.Header.Get("Origin") != "http://127.0.0.1:8787" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				http.Error(w, "Request must originate from Ledger", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
func spa(ui fs.FS) http.Handler {
	files := http.FileServer(http.FS(ui))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(filepath.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(ui, p); errors.Is(err, fs.ErrNotExist) {
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func decode(r *http.Request, v any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}
func method(w http.ResponseWriter, r *http.Request, want string) bool {
	if r.Method != want {
		http.Error(w, "method not allowed", 405)
		return false
	}
	return true
}

func (a *App) creds(env string) (credentials, error) {
	if env != "sandbox" && env != "production" {
		return credentials{}, errors.New("invalid Plaid environment")
	}
	id, e1 := a.getSecret("plaid-client-id")
	secret, e2 := a.getSecret("plaid-secret-" + env)
	if e1 != nil || e2 != nil || id == "" || secret == "" {
		return credentials{}, errors.New("save Plaid client ID and " + env + " secret in Settings")
	}
	return credentials{id, secret, env}, nil
}
func plaidURL(env, path string) string {
	if env == "sandbox" {
		return "https://sandbox.plaid.com" + path
	}
	return "https://production.plaid.com" + path
}
func (a *App) plaid(ctx context.Context, c credentials, path string, body any, out any) error {
	payload := map[string]any{"client_id": c.ClientID, "secret": c.Secret}
	b, _ := json.Marshal(body)
	json.Unmarshal(b, &payload)
	req, err := http.NewRequestWithContext(ctx, "POST", plaidURL(c.Environment, path), strings.NewReader(string(mustJSON(payload))))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var p struct {
			ErrorMessage string `json:"error_message"`
			ErrorCode    string `json:"error_code"`
		}
		json.NewDecoder(res.Body).Decode(&p)
		return &plaidError{Code: p.ErrorCode}
	}
	return json.NewDecoder(res.Body).Decode(out)
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

type plaidError struct{ Code string }

func (e *plaidError) Error() string {
	if e.Code == "" {
		return "Plaid request failed"
	}
	return "Plaid request failed: " + e.Code
}
