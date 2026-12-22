package remediation

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-shared/envelope"
	"github.com/pquerna/otp/totp"
)

func setupTestEnv(t *testing.T) (*Service, db.Store, string, *ecdsa.PrivateKey, string) {
	t.Helper()
	store := db.NewMemoryStore()
	setup, err := auth.GenerateTOTPSecret("owner@ozy.local")
	if err != nil {
		t.Fatal(err)
	}
	_ = store.UpsertUser(context.Background(), db.UserRecord{
		ID:          "owner-001",
		Name:        "Owner",
		Email:       "owner@ozy.local",
		Role:        auth.RoleOwner,
		TOTPSecret:  setup.Secret,
		TOTPEnabled: true,
	})
	_ = store.RegisterNode(db.Node{NodeID: "vm100", Name: "ubuntu-geofal"})
	_, _ = store.AddIncident(db.Incident{
		ID: "inc_1", NodeID: "vm100", Kind: "docker_unhealthy", Resource: "supabase-auth-1", Status: "diagnosed",
	})

	svc := NewService(store, engine.HeuristicDiagnoser{}, nil)

	// Enroll device
	tok, _, err := svc.StartDeviceEnroll(context.Background(), "owner-001")
	if err != nil {
		t.Fatal(err)
	}
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))

	code, _ := totp.GenerateCode(setup.Secret, time.Now().UTC())
	dev, err := svc.CompleteDeviceEnroll(context.Background(), "owner-001", tok, code, "Pixel", pubPEM)
	if err != nil {
		t.Fatalf("CompleteDeviceEnroll failed: %v", err)
	}
	return svc, store, dev.ID, priv, setup.Secret
}

func TestApprovalFlowReplayAndTOTP(t *testing.T) {
	svc, _, devID, priv, totpSecret := setupTestEnv(t)
	now := time.Now().UTC()

	// 1. Medium-risk action without TOTP succeeds
	env := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_1", IncidentID: "inc_1", NodeID: "vm100",
		ActionID: "docker.restart", Params: map[string]string{"container": "supabase-auth-1"},
		Nonce: "nonce-1", IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute), DeviceID: devID,
	}
	signed, _ := envelope.Sign(env, priv)
	act, err := svc.SubmitApproval(context.Background(), "owner-001", signed, "")
	if err != nil {
		t.Fatalf("SubmitApproval failed: %v", err)
	}
	if act.Status != "approved" {
		t.Fatalf("expected approved status, got %s", act.Status)
	}

	// 2. Replay same nonce must fail
	if _, err := svc.SubmitApproval(context.Background(), "owner-001", signed, ""); !errors.Is(err, ErrReplayNonce) {
		t.Fatalf("expected ErrReplayNonce, got %v", err)
	}

	// 3. High-risk action without TOTP must fail
	envHigh := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_2", IncidentID: "inc_1", NodeID: "vm100",
		ActionID: "systemd.restart", Params: map[string]string{"unit": "docker"},
		Nonce: "nonce-2", IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute), DeviceID: devID,
	}
	signedHigh, _ := envelope.Sign(envHigh, priv)
	if _, err := svc.SubmitApproval(context.Background(), "owner-001", signedHigh, ""); !errors.Is(err, ErrTOTPRequired) {
		t.Fatalf("expected ErrTOTPRequired, got %v", err)
	}

	// 4. High-risk with valid TOTP succeeds
	code, _ := totp.GenerateCode(totpSecret, time.Now().UTC())
	actHigh, err := svc.SubmitApproval(context.Background(), "owner-001", signedHigh, code)
	if err != nil {
		t.Fatalf("SubmitApproval with TOTP failed: %v", err)
	}

	// 5. Long-poll returns both claimed actions
	acts, err := svc.WaitForNodeActions(context.Background(), "vm100", 0)
	if err != nil || len(acts) != 2 {
		t.Fatalf("expected 2 actions claimed, got %d (err=%v)", len(acts), err)
	}

	// 6. Complete action with verified=true -> incident resolved
	if err := svc.RecordActionResult(context.Background(), "vm100", actHigh.ID, 0, "ok", true, ""); err != nil {
		t.Fatalf("RecordActionResult failed: %v", err)
	}
}

func TestSubmitApprovalRejectsRevokedDevice(t *testing.T) {
	svc, store, devID, priv, _ := setupTestEnv(t)
	if err := store.RevokeDevice(context.Background(), devID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	env := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_revoked", IncidentID: "inc_1", NodeID: "vm100",
		ActionID: "docker.restart", Params: map[string]string{"container": "supabase-auth-1"},
		Nonce: "nonce-revoked", IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute), DeviceID: devID,
	}
	signed, _ := envelope.Sign(env, priv)
	if _, err := svc.SubmitApproval(context.Background(), "owner-001", signed, ""); !errors.Is(err, ErrDeviceRevoked) {
		t.Fatalf("expected ErrDeviceRevoked, got %v", err)
	}
}
