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

func TestListActionsAndCancelQueuedAction(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	now := time.Now().UTC()
	_ = store.RegisterNode(db.Node{NodeID: "vm100", Name: "ubuntu-geofal", OS: "linux", Mode: "dry_run", LastSeen: now})
	_, _ = store.AddIncident(db.Incident{
		ID: "inc_action", NodeID: "vm100", Kind: "disk_critical", Resource: "/var/lib/docker",
		Service: "docker", LogLine: "disk 96%", Diagnosis: "Disco lleno", Status: "approved", Timestamp: now,
	})
	if err := store.CreateAction(context.Background(), db.ActionRecord{
		ID: "act_queued", IncidentID: "inc_action", NodeID: "vm100", ActionID: "docker.image_prune",
		Params: map[string]string{}, Risk: "medium", Status: "approved",
		CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateAction(context.Background(), db.ActionRecord{
		ID: "act_running", IncidentID: "inc_action", NodeID: "vm100", ActionID: "docker.restart",
		Params: map[string]string{"container": "supabase-auth"}, Risk: "medium", Status: "executing",
		CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(15 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	req := httptest.NewRequest(http.MethodGet, "/v1/actions", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/actions status = %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Actions []actionView `json:"actions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Actions) != 2 {
		t.Fatalf("expected 2 actions, got %+v", payload.Actions)
	}
	if payload.Actions[0].ID != "act_queued" || !payload.Actions[0].Cancellable || payload.Actions[0].NodeMode != "dry_run" {
		t.Fatalf("unexpected newest action view: %+v", payload.Actions[0])
	}
	if payload.Actions[0].IncidentStatus != "approved" || payload.Actions[0].IncidentService != "docker" {
		t.Fatalf("expected incident context on action view: %+v", payload.Actions[0])
	}

	// Queued action can be cancelled.
	req = httptest.NewRequest(http.MethodPost, "/v1/actions/act_queued/cancel", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cancel queued action status = %d: %s", rec.Code, rec.Body.String())
	}
	var cancelled actionView
	if err := json.Unmarshal(rec.Body.Bytes(), &cancelled); err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != "cancelled" || cancelled.Cancellable || cancelled.CompletedAt == nil {
		t.Fatalf("unexpected cancelled action: %+v", cancelled)
	}
	inc, found, _ := store.GetIncident(context.Background(), "inc_action")
	if !found || inc.Status != "cancelled" {
		t.Fatalf("expected incident status cancelled, got %+v (found=%v)", inc, found)
	}

	// Executing action cannot be cancelled while the agent is running it.
	req = httptest.NewRequest(http.MethodPost, "/v1/actions/act_running/cancel", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 cancelling executing action, got %d: %s", rec.Code, rec.Body.String())
	}
}
