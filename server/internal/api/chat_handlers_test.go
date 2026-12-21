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
