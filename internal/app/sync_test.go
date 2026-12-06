package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestUpdateModeUsesExistingTokenWithoutRequestingProducts(t *testing.T) {
	calls := 0
	a := &App{http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/link/token/create" {
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["access_token"] != "existing-token" {
			t.Error("existing token missing")
		}
		if _, ok := body["products"]; ok {
			t.Error("update mode must not request products")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"link_token":"test"}`)), Header: make(http.Header)}, nil
	})}}
	var out struct {
		LinkToken string `json:"link_token"`
	}
	if err := a.createUpdateToken(context.Background(), credentials{Environment: "sandbox"}, "existing-token", &out); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || out.LinkToken != "test" {
		t.Fatal("update token not created")
	}
}
func TestSyncRestartsWholePaginationOnMutation(t *testing.T) {
	calls := 0
	cursors := []string{}
	a := &App{http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Cursor string `json:"cursor"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		cursors = append(cursors, body.Cursor)
		calls++
		status := 200
		result := `{"next_cursor":"end","has_more":false}`
		switch calls {
		case 1:
			result = `{"next_cursor":"mid","has_more":true}`
		case 2:
			status = 400
			result = `{"error_code":"TRANSACTIONS_SYNC_MUTATION_DURING_PAGINATION"}`
		case 3:
			result = `{"next_cursor":"newmid","has_more":true}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(result)), Header: make(http.Header)}, nil
	})}}
	pages, err := a.fetchSyncPages(context.Background(), credentials{Environment: "sandbox"}, "test", "start")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(cursors, ",") != "start,mid,start,newmid" || len(pages) != 2 || pages[1].NextCursor != "end" {
		t.Fatalf("pagination restart failed: %v", cursors)
	}
}
func TestSyncRejectsNonAdvancingCursor(t *testing.T) {
	a := &App{http: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"next_cursor":"same","has_more":true}`)), Header: make(http.Header)}, nil
	})}}
	if _, err := a.fetchSyncPages(context.Background(), credentials{Environment: "sandbox"}, "test", "same"); err == nil {
		t.Fatal("expected non-advancing cursor error")
	}
}
