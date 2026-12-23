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
	"github.com/ozyshield/ozyshield-server/internal/config"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/pquerna/otp/totp"
)

func newTestServer(t *testing.T, enableReg bool) (*http.ServeMux, *ServerAPI, db.Store) {
	t.Helper()
	store := db.NewMemoryStore()
	cache := engine.NewDiagnosticsCache()
	cfg := &config.Config{
		AdminEmail:     "owner@ozy.local",
		AdminPassword:  "correct-horse-battery-staple",
		EnableRegister: enableReg,
		DefaultRole:    auth.RoleMember,
		JWTSecret:      "unit-test-jwt-secret-32-bytes-min",
		CORSOrigins:    []string{"https://localhost", "capacitor://localhost"},
	}
	serverAPI := NewServerAPI(store, cache, cfg)
	mux := http.NewServeMux()
	RegisterRoutes(mux, serverAPI)
	return mux, serverAPI, store
}

func loginUser(t *testing.T, mux *http.ServeMux, email, password string) (string, string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req := httptest.NewRequest("POST", "/v1/auth/login", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed (%d): %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.AccessToken, resp.RefreshToken
}

func TestPublicHealthAndProtectedRoutes(t *testing.T) {
	mux, _, _ := newTestServer(t, false)

	// Health is public
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /v1/health, got %d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing security headers: %+v", rec.Header())
	}

	// Protected routes require auth
	for _, tc := range []struct{ method, path string }{
		{"GET", "/v1/nodes"},
		{"GET", "/v1/incidents"},
		{"GET", "/v1/users"},
		{"POST", "/v1/users"},
		{"POST", "/v1/telemetry"},
		{"PUT", "/v1/incidents/inc_1"},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth: expected 401, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestLoginRefreshAndRegistrationLock(t *testing.T) {
	mux, _, store := newTestServer(t, false)

	// Invalid login
	badBody, _ := json.Marshal(map[string]string{"email": "owner@ozy.local", "password": "wrong"})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/auth/login", bytes.NewBuffer(badBody)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", rec.Code)
	}

	// Valid owner login
	accessTok, refreshTok := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	// CreateUser blocked when OZY_ENABLE_REGISTRATION=false
	userBody, _ := json.Marshal(map[string]string{"name": "Bob", "email": "bob@ozy.local", "password": "longpassword123"})
	req := httptest.NewRequest("POST", "/v1/users", bytes.NewBuffer(userBody))
	req.Header.Set("Authorization", "Bearer "+accessTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when registration disabled, got %d", rec.Code)
	}

	// Refresh token rotation
	refBody, _ := json.Marshal(map[string]string{"refresh_token": refreshTok})
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/auth/refresh", bytes.NewBuffer(refBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on refresh, got %d", rec.Code)
	}

	// Reusing old refresh token must fail
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/auth/refresh", bytes.NewBuffer(refBody)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 reusing rotated refresh token, got %d", rec.Code)
	}

	// Member cannot access owner-only routes
	memberHash, _ := auth.HashPassword("memberpass123")
	_ = store.UpsertUser(context.Background(), db.UserRecord{
		ID: "mem-1", Name: "Member", Email: "mem@ozy.local", PasswordHash: memberHash, Role: auth.RoleMember,
	})
	memTok, _ := loginUser(t, mux, "mem@ozy.local", "memberpass123")
	req = httptest.NewRequest("GET", "/v1/users", nil)
	req.Header.Set("Authorization", "Bearer "+memTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member on /v1/users, got %d", rec.Code)
	}
}

func TestTOTPEnrollmentFlow(t *testing.T) {
	mux, _, _ := newTestServer(t, false)
	accessTok, _ := loginUser(t, mux, "owner@ozy.local", "correct-horse-battery-staple")

	req := httptest.NewRequest("POST", "/v1/auth/totp/enroll", nil)
	req.Header.Set("Authorization", "Bearer "+accessTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("enroll failed (%d): %s", rec.Code, rec.Body.String())
	}
	var setup auth.TOTPSetup
	_ = json.Unmarshal(rec.Body.Bytes(), &setup)

	code, err := totp.GenerateCode(setup.Secret, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	vBody, _ := json.Marshal(map[string]string{"code": code})
	req = httptest.NewRequest("POST", "/v1/auth/totp/verify", bytes.NewBuffer(vBody))
	req.Header.Set("Authorization", "Bearer "+accessTok)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify TOTP failed (%d): %s", rec.Code, rec.Body.String())
	}
}

func TestIngestTelemetryAndCORS(t *testing.T) {
	mux, _, store := newTestServer(t, false)
	_ = store.UpsertNodeToken(context.Background(), db.NodeTokenRecord{
		TokenHash: auth.HashToken("vm100-agent-secret"),
		NodeID:    "vm100",
		Label:     "vm100",
	})

	payload := map[string]interface{}{
		"node_id":   "vm100",
		"log_line":  "[CRITICAL] postgresql database query failed: lock timeout after 10000ms. transaction blocked.",
		"service":   "postgresql",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	body, _ := json.Marshal(payload)

	req := httptest.NewRequest("POST", "/v1/telemetry", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer vm100-agent-secret")
	req.Header.Set("Origin", "https://ubuntu-geofal.tailcbb84a.ts.net")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 Accepted, got %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://ubuntu-geofal.tailcbb84a.ts.net" {
		t.Fatalf("expected tailnet CORS origin, got %q", got)
	}

	var incident db.Incident
	if err := json.Unmarshal(rec.Body.Bytes(), &incident); err != nil {
		t.Fatalf("failed to parse incident: %v", err)
	}
	if incident.NodeID != "vm100" || incident.Diagnosis == "" {
		t.Fatalf("unexpected incident: %+v", incident)
	}

	// Disallowed CORS origin must not receive Allow-Origin
	req2 := httptest.NewRequest("GET", "/v1/health", nil)
	req2.Header.Set("Origin", "https://evil.example.com")
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if got := rec2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected empty CORS header for untrusted origin, got %q", got)
	}
}
