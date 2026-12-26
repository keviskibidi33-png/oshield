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

func postAgentTelemetry(t *testing.T, mux *http.ServeMux, token string, payload map[string]interface{}) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/v1/telemetry", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestIngestTelemetryFiltersNoiseAndGroupsRepeatedErrors(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	_ = store.UpsertNodeToken(context.Background(), db.NodeTokenRecord{
		TokenHash: auth.HashToken("vm100-agent-secret"),
		NodeID:    "vm100",
		Label:     "vm100",
	})

	noise := postAgentTelemetry(t, mux, "vm100-agent-secret", map[string]interface{}{
		"node_id":   "vm100",
		"log_line":  `qemu-ga: info: guest-exec called: "bash -lc grep -Ei error /var/log/syslog"`,
		"service":   "system",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
	if noise.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for ignored noise, got %d: %s", noise.Code, noise.Body.String())
	}
	if incidents, _ := store.ListIncidents(); len(incidents) != 0 {
		t.Fatalf("expected noise not to create incidents, got %+v", incidents)
	}

	payload := map[string]interface{}{
		"node_id":   "vm100",
		"log_line":  `[CRITICAL] postgresql database query failed: lock timeout after 10000ms`,
		"service":   "postgresql",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	first := postAgentTelemetry(t, mux, "vm100-agent-secret", payload)
	if first.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for actionable log, got %d: %s", first.Code, first.Body.String())
	}
	second := postAgentTelemetry(t, mux, "vm100-agent-secret", payload)
	if second.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for duplicate log, got %d: %s", second.Code, second.Body.String())
	}

	var inc1, inc2 db.Incident
	if err := json.Unmarshal(first.Body.Bytes(), &inc1); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second.Body.Bytes(), &inc2); err != nil {
		t.Fatal(err)
	}
	if inc1.ID != inc2.ID || inc1.Fingerprint == "" || inc2.Occurrences != 2 {
		t.Fatalf("expected repeated error grouped into one incident: first=%+v second=%+v", inc1, inc2)
	}
	incidents, _ := store.ListIncidents()
	if len(incidents) != 1 {
		t.Fatalf("expected 1 grouped incident, got %d: %+v", len(incidents), incidents)
	}
}

func TestHeartbeatReconcilesResolvedAndAnnulledIncidents(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	_ = store.RegisterNode(db.Node{NodeID: "pve", Name: "pve", OS: "linux", Mode: "dry_run", LastSeen: time.Now().UTC()})
	_ = store.UpsertNodeToken(context.Background(), db.NodeTokenRecord{
		TokenHash: auth.HashToken("pve-agent-secret"),
		NodeID:    "pve",
		Label:     "pve",
	})
	now := time.Now().UTC()
	for _, inc := range []db.Incident{
		{ID: "inc_vm", NodeID: "pve", Kind: "vm_down", Resource: "100", LogLine: "qm stopped", Status: "critical", Fingerprint: "pve:vm_down:100", Timestamp: now},
		{ID: "inc_offline", NodeID: "pve", Kind: "node_offline", Resource: "pve", LogLine: "offline", Status: "critical", Fingerprint: "pve:node_offline:pve", Timestamp: now},
		{ID: "inc_noise", NodeID: "pve", Kind: "log", Resource: "system", LogLine: `qemu-ga: info: guest-exec called: "uptime"`, Status: "critical", Fingerprint: "pve:log:noise", Timestamp: now},
	} {
		if _, err := store.AddIncident(inc); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.AddIncident(db.Incident{ID: "inc_real", NodeID: "vm100", Kind: "log", Resource: "postgres", LogLine: `[CRITICAL] postgresql lock timeout`, Status: "critical", Fingerprint: "vm100:log:real", Timestamp: now}); err != nil {
		t.Fatal(err)
	}

	body := `{
		"node_id":"pve","agent_version":"0.9.0","mode":"dry_run",
		"telemetry":{"collected_at":"2026-12-26T17:00:00Z","pve":{"guests":[{"id":100,"name":"Ubuntu-Server","type":"qemu","status":"running"}]}}
	}`
	req := httptest.NewRequest(http.MethodPost, "/v1/agent/heartbeat", bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer pve-agent-secret")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 heartbeat, got %d: %s", rec.Code, rec.Body.String())
	}

	expect := map[string]string{
		"inc_vm":      "resolved",
		"inc_offline": "resolved",
		"inc_noise":   "annulled",
		"inc_real":    "critical",
	}
	for id, want := range expect {
		inc, found, err := store.GetIncident(context.Background(), id)
		if err != nil || !found || inc.Status != want {
			t.Fatalf("incident %s: want status %q, got %+v (found=%v err=%v)", id, want, inc, found, err)
		}
	}
}
