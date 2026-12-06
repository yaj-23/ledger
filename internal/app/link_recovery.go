package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const pendingKeychainValue = "ledger-connection-not-yet-exchanged"

func (a *App) unresolvedConnection(ctx context.Context, env string) (bool, error) {
	var n int
	err := a.db.QueryRowContext(ctx, "SELECT count(*) FROM link_attempts WHERE environment = ?", env).Scan(&n)
	return n > 0, err
}

func (a *App) getSecret(k string) (string, error) {
	if a.secretGet != nil {
		return a.secretGet(k)
	}
	return keyGet(k)
}
func (a *App) setSecret(k, v string) error {
	if a.secretSet != nil {
		return a.secretSet(k, v)
	}
	return keySet(k, v)
}
func (a *App) rememberToken(k, v string) {
	a.recoveryMu.Lock()
	defer a.recoveryMu.Unlock()
	if a.recoveryTokens == nil {
		a.recoveryTokens = map[string]string{}
	}
	a.recoveryTokens[k] = v
}
func (a *App) memoryToken(k string) string {
	a.recoveryMu.Lock()
	defer a.recoveryMu.Unlock()
	return a.recoveryTokens[k]
}
func (a *App) forgetToken(k string) {
	a.recoveryMu.Lock()
	defer a.recoveryMu.Unlock()
	delete(a.recoveryTokens, k)
}

func (a *App) createConnection(ctx context.Context, c credentials, in exchangeRequest) (int64, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return 0, errors.New("Could not prepare secure connection storage")
	}
	key := "connection-" + hex.EncodeToString(random)
	// Reserve and test Keychain access before consuming a Plaid public token.
	if err := a.setSecret(key, pendingKeychainValue); err != nil {
		return 0, errors.New("Keychain access failed before connecting; no exchange was attempted")
	}
	institution := in.Institution
	if institution == "" {
		institution = "Connected institution"
	}
	created := time.Now().UTC().Format(time.RFC3339)
	if _, err := a.db.ExecContext(ctx, "INSERT INTO link_attempts(token_key,institution,environment,created_at,state) VALUES(?,?,?,?,?)", key, institution, in.Environment, created, "exchange_started"); err != nil {
		return 0, errors.New("Could not prepare local recovery record; no exchange was attempted")
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ItemID      string `json:"item_id"`
	}
	if err := a.plaid(ctx, c, "/item/public_token/exchange", map[string]string{"public_token": in.PublicToken}, &out); err != nil {
		return 0, errors.New("Connection outcome is uncertain. Do not reconnect; check Settings > Connection recovery and your Plaid Dashboard")
	}
	if out.AccessToken == "" || out.ItemID == "" {
		return 0, errors.New("Plaid returned an incomplete connection. Do not reconnect; check Connection recovery")
	}
	a.rememberToken(key, out.AccessToken)
	_, _ = a.db.Exec("UPDATE link_attempts SET state='token_received',plaid_item_id=? WHERE token_key=?", out.ItemID, key)
	if err := a.setSecret(key, out.AccessToken); err != nil {
		_, _ = a.db.Exec("UPDATE link_attempts SET state='keychain_pending' WHERE token_key=?", key)
		return 0, errors.New("Connection created but Keychain could not save its token. Keep Ledger running and use Connection recovery; do not reconnect")
	}
	a.forgetToken(key)
	_, _ = a.db.Exec("UPDATE link_attempts SET state='token_saved' WHERE token_key=?", key)
	id, err := a.finishConnection(ctx, key)
	if err != nil {
		return 0, errors.New("Connection token is in Keychain but local setup is incomplete. Use Connection recovery; do not reconnect")
	}
	return id, nil
}
func (a *App) finishConnection(ctx context.Context, key string) (int64, error) {
	var exists int
	if err := a.db.QueryRowContext(ctx, "SELECT 1 FROM link_attempts WHERE token_key=?", key).Scan(&exists); err != nil {
		return 0, errors.New("Recovery record not found")
	}
	token := a.memoryToken(key)
	if token != "" {
		if err := a.setSecret(key, token); err != nil {
			return 0, err
		}
		a.forgetToken(key)
	} else {
		var err error
		token, err = a.getSecret(key)
		if err != nil {
			return 0, err
		}
	}
	if token == "" || token == pendingKeychainValue {
		return 0, errors.New("No saved access token is available; check Plaid Dashboard before reconnecting")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var institution, env, created string
	if err = tx.QueryRowContext(ctx, "SELECT institution,environment,created_at FROM link_attempts WHERE token_key=?", key).Scan(&institution, &env, &created); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO items(institution,environment,token_key,created_at) VALUES(?,?,?,?)", institution, env, key, created); err != nil {
		return 0, err
	}
	var id int64
	if err = tx.QueryRowContext(ctx, "SELECT id FROM items WHERE token_key=?", key).Scan(&id); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM link_attempts WHERE token_key=?", key); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}
func (a *App) linkRecovery(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		rows, err := a.db.Query("SELECT token_key,institution,environment,created_at,state,plaid_item_id FROM link_attempts ORDER BY created_at DESC")
		if err != nil {
			http.Error(w, "Could not load recovery records", 500)
			return
		}
		defer rows.Close()
		out := []map[string]string{}
		for rows.Next() {
			var key, inst, env, created, state, itemID string
			if rows.Scan(&key, &inst, &env, &created, &state, &itemID) != nil {
				http.Error(w, "Could not load recovery records", 500)
				return
			}
			out = append(out, map[string]string{"key": key, "institution": inst, "environment": env, "createdAt": created, "state": state, "plaidItemId": itemID})
		}
		writeJSON(w, out)
		return
	}
	if !method(w, r, "POST") {
		return
	}
	var in struct {
		Key string `json:"key"`
	}
	if decode(r, &in) != nil || in.Key == "" {
		http.Error(w, "Invalid recovery request", 400)
		return
	}
	id, err := a.finishConnection(r.Context(), in.Key)
	if err != nil {
		http.Error(w, fmt.Sprintf("Recovery could not finish: %s", err), 409)
		return
	}
	writeJSON(w, map[string]int64{"itemId": id})
}
