package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

func TestListActivityRequiresAuthAndFiltersEvents(t *testing.T) {
	mux, _, store := newTestServer(t, false)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/activity", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", rec.Code)
	}

	now := time.Now().UTC()
	events := []db.ActivityEvent{
		{OccurredAt: now.Add(-2 * time.Minute), User: "alice", TargetUser: "root", Command: "/usr/bin/apt update", Kind: "command", Result: "ok", Source: "sudo"},
		{OccurredAt: now.Add(-time.Minute), User: "bob", TargetUser: "root", Command: "/bin/systemctl restart nginx", Kind: "command", Result: "ok", Source: "sudo"},
		{OccurredAt: now, User: "eve", Command: "SSH failed login (password) from 10.0.0.9", Kind: "auth", Result: "failed", Source: "sshd"},
	}
	if err := store.UpsertActivityEvents(context.Background(), "vm100", events); err != nil {
		t.Fatal(err)
	}

	token, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")
	req := httptest.NewRequest(http.MethodGet, "/v1/activity?node_id=vm100&user=alice&q=apt&limit=10", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 listing activity, got %d: %s", rec.Code, rec.Body.String())
	}
	var got []db.ActivityEvent
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].User != "alice" || got[0].NodeID != "vm100" || got[0].Command != "/usr/bin/apt update" {
		t.Fatalf("unexpected filtered activity: %+v", got)
	}
}
