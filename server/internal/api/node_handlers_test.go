package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIssueNodeTokenAuthorizesAgentHeartbeat(t *testing.T) {
	mux, _, _ := newTestServer(t, false)
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	req := httptest.NewRequest(http.MethodPost, "/v1/nodes/vm100/token", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue token status = %d: %s", rec.Code, rec.Body.String())
	}
	var issued struct {
		NodeID string `json:"node_id"`
		Token  string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}
	if issued.NodeID != "vm100" || issued.Token == "" {
		t.Fatalf("unexpected token response: %+v", issued)
	}

	// The one-time plaintext token must authenticate agent endpoints.
	heartbeat := httptest.NewRequest(http.MethodPost, "/v1/agent/heartbeat", bytes.NewBufferString(`{"node_id":"vm100","agent_version":"0.2.0","mode":"dry_run"}`))
	heartbeat.Header.Set("Authorization", "Bearer "+issued.Token)
	heartbeat.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, heartbeat)
	if rec.Code != http.StatusOK {
		t.Fatalf("agent heartbeat with issued token status = %d: %s", rec.Code, rec.Body.String())
	}

	// Agent-only endpoints must reject regular user JWTs.
	req = httptest.NewRequest(http.MethodGet, "/v1/agent/artifacts/SHA256SUMS", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for owner token on agent artifact endpoint, got %d", rec.Code)
	}
}
