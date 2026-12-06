package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type syncPage struct {
	Added    []json.RawMessage `json:"added"`
	Modified []json.RawMessage `json:"modified"`
	Removed  []struct {
		TransactionID string `json:"transaction_id"`
	} `json:"removed"`
	NextCursor string            `json:"next_cursor"`
	HasMore    bool              `json:"has_more"`
	Accounts   []json.RawMessage `json:"accounts"`
}

// Fetch the complete update before writing any page or advancing the cursor.
func (a *App) fetchSyncPages(ctx context.Context, c credentials, token, original string) ([]syncPage, error) {
	for attempt := 0; attempt < 3; attempt++ {
		cursor := original
		pages := []syncPage{}
		for {
			var p syncPage
			err := a.plaid(ctx, c, "/transactions/sync", map[string]any{"access_token": token, "cursor": cursor, "count": 500}, &p)
			if err != nil {
				var pe *plaidError
				if len(pages) > 0 && errors.As(err, &pe) && pe.Code == "TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION" {
					break
				}
				return nil, err
			}
			pages = append(pages, p)
			if !p.HasMore {
				return pages, nil
			}
			if p.NextCursor == cursor {
				return nil, errors.New("Plaid returned a non-advancing sync cursor")
			}
			cursor = p.NextCursor
			if len(pages) >= 1000 {
				return nil, errors.New("Sync stopped: too many pages")
			}
		}
	}
	return nil, errors.New("Plaid data changed repeatedly during synchronization; retry later")
}

type connectionStatus struct {
	ID          int64  `json:"id"`
	Institution string `json:"institution"`
	Environment string `json:"environment"`
	LastSync    string `json:"lastSync"`
	LastAttempt string `json:"lastAttempt"`
	Error       string `json:"error"`
}

func (a *App) connections(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "GET") {
		return
	}
	rows, err := a.db.Query("SELECT i.id,i.institution,i.environment,COALESCE(i.last_sync,''),COALESCE(s.last_attempt,''),COALESCE(s.error,'') FROM items i LEFT JOIN sync_status s ON s.item_id=i.id ORDER BY i.institution,i.id")
	if err != nil {
		http.Error(w, "Could not load connections", 500)
		return
	}
	defer rows.Close()
	result := []connectionStatus{}
	for rows.Next() {
		var c connectionStatus
		if err = rows.Scan(&c.ID, &c.Institution, &c.Environment, &c.LastSync, &c.LastAttempt, &c.Error); err != nil {
			http.Error(w, "Could not load connections", 500)
			return
		}
		result = append(result, c)
	}
	if rows.Err() != nil {
		http.Error(w, "Could not load connections", 500)
		return
	}
	writeJSON(w, result)
}

// Poll only while Ledger is running; Plaid itself updates institutions on its own schedule.
func (a *App) StartSync(ctx context.Context) {
	go func() {
		a.syncAll(ctx)
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.syncAll(ctx)
			}
		}
	}()
}
func (a *App) syncAll(ctx context.Context) {
	rows, err := a.db.QueryContext(ctx, "SELECT id FROM items ORDER BY id")
	if err != nil {
		return
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		_ = a.syncItem(ctx, id)
	}
}
func (a *App) syncAllHandler(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, "POST") {
		return
	}
	rows, err := a.db.Query("SELECT id FROM items ORDER BY id")
	if err != nil {
		http.Error(w, "Could not load connections", 500)
		return
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	failures := 0
	for _, id := range ids {
		if err := a.syncItem(r.Context(), id); err != nil {
			failures++
		}
	}
	if failures > 0 {
		http.Error(w, fmt.Sprintf("%d connection(s) could not sync; see connection status", failures), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]int{"synced": len(ids)})
}
