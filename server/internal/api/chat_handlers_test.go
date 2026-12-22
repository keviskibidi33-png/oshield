package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

func TestProactiveChatAndMaterializeRBAC(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	_ = store.RegisterNode(db.Node{NodeID: "vm100", Name: "ubuntu-geofal", OS: "linux", Mode: "dry_run", LastSeen: time.Now()})

	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")
	memHash, _ := auth.HashPassword("memberpass123")
	_ = store.UpsertUser(context.Background(), db.UserRecord{
		ID: "mem-1", Name: "Member", Email: "mem@ozy.local", PasswordHash: memHash, Role: auth.RoleMember,
	})
	memTok, _ := loginUser(t, mux, "mem@ozy.local", "memberpass123")

	// 1. Health brief works for authenticated user
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/chat/health-brief", bytes.NewBufferString(`{"lang":"es"}`))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health-brief failed (%d): %s", rec.Code, rec.Body.String())
	}

	// 2. Chat message creates session
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest("POST", "/v1/chat/messages", bytes.NewBufferString(`{"message":"¿Todo en orden?","lang":"es"}`))
	req2.Header.Set("Authorization", "Bearer "+ownerTok)
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("chat message failed (%d): %s", rec2.Code, rec2.Body.String())
	}
	var chatResp struct {
		SessionID string `json:"session_id"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &chatResp)

	// 3. Another user cannot read owner's session
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest("GET", "/v1/chat/sessions/"+chatResp.SessionID+"/messages", nil)
	req3.Header.Set("Authorization", "Bearer "+memTok)
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNotFound {
		t.Fatalf("expected 404 isolating chat session across users, got %d", rec3.Code)
	}

	// 4. Member cannot materialize a proposal (owner only)
	_ = store.SaveChatProposals(context.Background(), []db.ChatProposal{{
		ID: "prop_1", MessageID: "msg_1", NodeID: "vm100", ActionID: "docker.image_prune",
		Params: map[string]string{}, Risk: "medium", Rationale: "Free disk", Status: "proposed",
	}})
	rec4 := httptest.NewRecorder()
	req4 := httptest.NewRequest("POST", "/v1/chat/proposals/prop_1/materialize", nil)
	req4.Header.Set("Authorization", "Bearer "+memTok)
	mux.ServeHTTP(rec4, req4)
	if rec4.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member materializing proposal, got %d", rec4.Code)
	}

	// 5. Owner can materialize proposal into awaiting_approval Incident
	rec5 := httptest.NewRecorder()
	req5 := httptest.NewRequest("POST", "/v1/chat/proposals/prop_1/materialize", nil)
	req5.Header.Set("Authorization", "Bearer "+ownerTok)
	mux.ServeHTTP(rec5, req5)
	if rec5.Code != http.StatusCreated {
		t.Fatalf("expected 201 for owner materializing proposal, got %d: %s", rec5.Code, rec5.Body.String())
	}
}

func TestHealthBriefPersistsMaterializableProposals(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	_ = store.RegisterNode(db.Node{NodeID: "vm100", Name: "ubuntu-geofal", OS: "linux", Mode: "dry_run", LastSeen: time.Now()})
	action := "docker.image_prune"
	_, _ = store.AddIncident(db.Incident{
		ID: "inc_disk", NodeID: "vm100", Kind: "disk_critical", Resource: "/var/lib/docker",
		Service: "docker", LogLine: "disk usage reached 96%", Status: "critical", Timestamp: time.Now().UTC(),
		ProposedAction: &action, ProposedParams: map[string]string{},
	})
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	req := httptest.NewRequest("POST", "/v1/chat/health-brief", bytes.NewBufferString(`{"lang":"es"}`))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health-brief failed (%d): %s", rec.Code, rec.Body.String())
	}
	var brief struct {
		SessionID string `json:"session_id"`
		Message   struct {
			Proposals        []db.ChatProposal         `json:"proposals"`
			IncidentFeedback []db.ChatIncidentFeedback `json:"incident_feedback"`
			Provider         string                    `json:"provider"`
			Model            string                    `json:"model"`
		} `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &brief); err != nil {
		t.Fatal(err)
	}
	if brief.SessionID == "" || len(brief.Message.Proposals) == 0 {
		t.Fatalf("expected persisted session and proposals, got %+v", brief)
	}
	if len(brief.Message.IncidentFeedback) == 0 || len(brief.Message.IncidentFeedback[0].Plan) == 0 {
		t.Fatalf("expected persisted incident diagnosis and plan, got %+v", brief.Message.IncidentFeedback)
	}
	if brief.Message.Provider != "heuristic" {
		t.Fatalf("expected heuristic provider metadata, got %q", brief.Message.Provider)
	}
	prop := brief.Message.Proposals[0]
	if prop.ID == "" || prop.ActionID != "docker.image_prune" || prop.IncidentID != "inc_disk" {
		t.Fatalf("unexpected persisted proposal: %+v", prop)
	}

	matReq := httptest.NewRequest("POST", "/v1/chat/proposals/"+prop.ID+"/materialize", nil)
	matReq.Header.Set("Authorization", "Bearer "+ownerTok)
	matRec := httptest.NewRecorder()
	mux.ServeHTTP(matRec, matReq)
	if matRec.Code != http.StatusOK {
		t.Fatalf("expected 200 materializing linked proposal, got %d: %s", matRec.Code, matRec.Body.String())
	}
	var inc db.Incident
	if err := json.Unmarshal(matRec.Body.Bytes(), &inc); err != nil {
		t.Fatal(err)
	}
	if inc.ID != "inc_disk" || inc.ProposedAction == nil || *inc.ProposedAction != "docker.image_prune" {
		t.Fatalf("unexpected materialized incident: %+v", inc)
	}
}

func TestMaterializeClosedIncidentProposalReturnsConflict(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	_ = store.RegisterNode(db.Node{NodeID: "vm100", Name: "ubuntu-geofal", LastSeen: time.Now()})
	action := "docker.start"
	_, _ = store.AddIncident(db.Incident{
		ID: "inc_rejected", NodeID: "vm100", Kind: "docker_down", Resource: "supabase-auth",
		Service: "supabase-auth", LogLine: "container stopped", Status: "rejected",
		ProposedAction: &action, Timestamp: time.Now().UTC(),
	})
	_ = store.SaveChatProposals(context.Background(), []db.ChatProposal{{
		ID: "prop_closed", MessageID: "msg_1", NodeID: "vm100", IncidentID: "inc_rejected",
		ActionID: "docker.start", Params: map[string]string{"container": "supabase-auth"},
		Risk: "medium", Rationale: "Start container", Status: "proposed",
	}})
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/proposals/prop_closed/materialize", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for closed incident proposal, got %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil || payload.Code != "incident_closed" {
		t.Fatalf("expected incident_closed code, got %+v (err=%v)", payload, err)
	}
}
