package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ozyshield/ozyshield-server/internal/db"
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

func TestHeartbeatStoresNormalizedReadOnlyTelemetry(t *testing.T) {
	mux, _, _ := newTestServer(t, false)
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	tokenReq := httptest.NewRequest(http.MethodPost, "/v1/nodes/vm100/token", nil)
	tokenReq.Header.Set("Authorization", "Bearer "+ownerTok)
	tokenRec := httptest.NewRecorder()
	mux.ServeHTTP(tokenRec, tokenReq)
	if tokenRec.Code != http.StatusCreated {
		t.Fatalf("issue token status = %d: %s", tokenRec.Code, tokenRec.Body.String())
	}
	var issued struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(tokenRec.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}

	body := `{
		"node_id":"vm100","agent_version":"0.3.0","mode":"dry_run",
		"telemetry":{
			"collected_at":"2026-12-23T12:00:00Z",
			"hostname":"ubuntu-geofal","kernel":"6.8.0",
			"uptime_seconds":7200,"load1":0.42,
			"cpu_usage_percent":155,
			"memory_total_bytes":4096,"memory_used_bytes":1024,
			"disks":[{"path":"/","total_bytes":1000,"used_bytes":600,"used_percent":60}],
			"temperatures":[{"zone":"thermal_zone0","label":"x86_pkg_temp","celsius":43.2}],
			"failed_units":["docker.service"],"system_state":"degraded"
		}
	}`
	hb := httptest.NewRequest(http.MethodPost, "/v1/agent/heartbeat", bytes.NewBufferString(body))
	hb.Header.Set("Authorization", "Bearer "+issued.Token)
	hb.Header.Set("Content-Type", "application/json")
	hbRec := httptest.NewRecorder()
	mux.ServeHTTP(hbRec, hb)
	if hbRec.Code != http.StatusOK {
		t.Fatalf("heartbeat status = %d: %s", hbRec.Code, hbRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/v1/nodes", nil)
	listReq.Header.Set("Authorization", "Bearer "+ownerTok)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list nodes status = %d: %s", listRec.Code, listRec.Body.String())
	}
	var nodes []db.Node
	if err := json.Unmarshal(listRec.Body.Bytes(), &nodes); err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Telemetry == nil {
		t.Fatalf("expected node telemetry in response, got %+v", nodes)
	}
	tel := nodes[0].Telemetry
	if tel.CPUUsagePercent != 100 || tel.Hostname != "ubuntu-geofal" || tel.SystemState != "degraded" {
		t.Fatalf("expected normalized telemetry, got %+v", tel)
	}
	if len(tel.Temperatures) != 1 || tel.Temperatures[0].Celsius != 43.2 || len(tel.Disks) != 1 || tel.Disks[0].UsedPercent != 60 {
		t.Fatalf("unexpected telemetry sensor data: %+v", tel)
	}
}
