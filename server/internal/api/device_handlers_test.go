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

func TestListAndRevokeDevice(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	now := time.Now().UTC()
	_ = store.SaveDevice(context.Background(), db.DeviceRecord{
		ID: "dev_1", UserID: "owner-001", Name: "Pixel", PublicKeyPEM: "-----BEGIN PUBLIC KEY-----\nTEST\n-----END PUBLIC KEY-----\n",
		Fingerprint: "abc123", CreatedAt: now.Add(-time.Hour),
	})
	if err := store.SaveApproval(context.Background(), db.ApprovalRecord{
		ID: "apr_1", ActionID: "act_1", IncidentID: "inc_1", DeviceID: "dev_1", UserID: "owner-001",
		Decision: "approved", CreatedAt: now.Add(-10 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	ownerTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	req := httptest.NewRequest(http.MethodGet, "/v1/devices", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/devices status = %d: %s", rec.Code, rec.Body.String())
	}
	var devices []db.DeviceRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &devices); err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 {
		t.Fatalf("expected 1 device, got %+v", devices)
	}
	if devices[0].PublicKeyAlgorithm != "ECDSA P-256" || len(devices[0].Capabilities) != 4 {
		t.Fatalf("expected device crypto metadata and capabilities, got %+v", devices[0])
	}
	if devices[0].ApprovalCount != 1 || devices[0].LastUsedAt == nil {
		t.Fatalf("expected usage enrichment, got %+v", devices[0])
	}

	req = httptest.NewRequest(http.MethodPost, "/v1/devices/dev_1/revoke", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST revoke status = %d: %s", rec.Code, rec.Body.String())
	}
	var revoked db.DeviceRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &revoked); err != nil {
		t.Fatal(err)
	}
	if revoked.RevokedAt == nil {
		t.Fatalf("expected revoked_at to be set, got %+v", revoked)
	}

	// Revoking again is idempotent and remains owner-only.
	req = httptest.NewRequest(http.MethodPost, "/v1/devices/dev_1/revoke", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("second revoke status = %d: %s", rec.Code, rec.Body.String())
	}

	logs, err := store.ListAuditLogs(context.Background(), 20)
	if err != nil {
		t.Fatal(err)
	}
	foundAudit := false
	for _, entry := range logs {
		if entry.Event == "device.revoked" && entry.TargetID == "dev_1" {
			foundAudit = true
			break
		}
	}
	if !foundAudit {
		t.Fatalf("expected device.revoked audit entry, got %+v", logs)
	}

	missingReq := httptest.NewRequest(http.MethodPost, "/v1/devices/dev_missing/revoke", nil)
	missingReq.Header.Set("Authorization", "Bearer "+ownerTok)
	missingRec := httptest.NewRecorder()
	mux.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing device, got %d", missingRec.Code)
	}
}
