package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestPasswordHashing(t *testing.T) {
	hash, err := HashPassword("super-secret-123")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if hash == "super-secret-123" {
		t.Fatal("password hash must not equal plaintext")
	}
	if !VerifyPassword(hash, "super-secret-123") {
		t.Fatal("expected valid password to verify")
	}
	if VerifyPassword(hash, "wrong-password") {
		t.Fatal("expected wrong password to fail")
	}
}

func TestJWTIssueAndVerify(t *testing.T) {
	tm := NewTokenManager("test-hmac-secret-32-bytes-minimum")
	tok, err := tm.IssueAccessToken("owner-1", "owner@ozy.local", RoleOwner)
	if err != nil {
		t.Fatalf("IssueAccessToken failed: %v", err)
	}
	claims, err := tm.VerifyAccessToken(tok)
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.UserID != "owner-1" || claims.Role != RoleOwner {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Expired token must fail
	tmExpired := NewTokenManager("test-hmac-secret-32-bytes-minimum")
	tmExpired.nowFn = func() time.Time { return time.Now().Add(AccessTokenTTL + time.Minute) }
	if _, err := tmExpired.VerifyAccessToken(tok); err == nil {
		t.Fatal("expected expired token to fail")
	}
}

func TestTOTPGenerateAndVerify(t *testing.T) {
	setup, err := GenerateTOTPSecret("owner@ozy.local")
	if err != nil {
		t.Fatalf("GenerateTOTPSecret failed: %v", err)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("GenerateCode failed: %v", err)
	}
	if !VerifyTOTP(setup.Secret, code) {
		t.Fatal("expected generated TOTP code to verify")
	}
	if VerifyTOTP(setup.Secret, "000000") && code != "000000" {
		t.Fatal("expected invalid TOTP code to fail")
	}
}

type mockAgentValidator struct{}

func (mockAgentValidator) ValidateAgentToken(_ context.Context, tokenHash string) (string, bool) {
	if tokenHash == HashToken("node-secret-token") {
		return "vm100", true
	}
	return "", false
}

func TestMiddlewareAuth(t *testing.T) {
	tm := NewTokenManager("secret-key")
	ownerTok, _ := tm.IssueAccessToken("u1", "o@x.com", RoleOwner)
	memberTok, _ := tm.IssueAccessToken("u2", "m@x.com", RoleMember)

	protected := RequireUser(tm, RoleOwner)(func(w http.ResponseWriter, r *http.Request) {
		claims, ok := UserFromContext(r.Context())
		if !ok || claims.UserID != "u1" {
			t.Fatal("expected claims in context")
		}
		w.WriteHeader(http.StatusOK)
	})

	// No token -> 401
	rec := httptest.NewRecorder()
	protected(rec, httptest.NewRequest("GET", "/v1/users", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Member token on owner-only route -> 403
	rec = httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/v1/users", nil)
	req.Header.Set("Authorization", "Bearer "+memberTok)
	protected(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}

	// Owner token -> 200
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/v1/users", nil)
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	protected(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	// Agent middleware
	agentHandler := RequireAgent(mockAgentValidator{})(func(w http.ResponseWriter, r *http.Request) {
		nodeID, ok := AgentNodeFromContext(r.Context())
		if !ok || nodeID != "vm100" {
			t.Fatal("expected nodeID in context")
		}
		w.WriteHeader(http.StatusAccepted)
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/v1/telemetry", nil)
	req.Header.Set("Authorization", "Bearer node-secret-token")
	agentHandler(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", rec.Code)
	}
}

func TestRateLimiter(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)
	h := rl.Limit(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/auth/login", nil)
		req.RemoteAddr = "100.64.0.1:12345"
		h(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("hit %d expected 200, got %d", i, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/auth/login", nil)
	req.RemoteAddr = "100.64.0.1:12345"
	h(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", rec.Code)
	}
}
