package envelope

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"testing"
	"time"
)

func generateTestKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	return priv
}

func TestSignAndVerify(t *testing.T) {
	priv := generateTestKey(t)
	now := time.Now().UTC()

	env := ApprovalEnvelope{
		V:          CurrentVersion,
		ApprovalID: "apr_01",
		IncidentID: "inc_01",
		NodeID:     "vm100",
		ActionID:   "docker.restart",
		Params:     map[string]string{"container": "supabase-auth-1"},
		Nonce:      "random-nonce-123",
		IssuedAt:   now,
		ExpiresAt:  now.Add(15 * time.Minute),
		DeviceID:   "dev_pixel",
	}

	signed, err := Sign(env, priv)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	keys := map[string]*ecdsa.PublicKey{"dev_pixel": &priv.PublicKey}
	got, err := Verify(signed, "vm100", keys, now.Add(1*time.Minute))
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if got.ApprovalID != "apr_01" || got.ActionID != "docker.restart" {
		t.Fatalf("unexpected decoded envelope: %+v", got)
	}

	// Tampered payload must fail
	tampered := signed
	raw, _ := base64.StdEncoding.DecodeString(signed.PayloadB64)
	raw[len(raw)-2] = 'X'
	tampered.PayloadB64 = base64.StdEncoding.EncodeToString(raw)
	if _, err := Verify(tampered, "vm100", keys, now); err == nil {
		t.Fatal("expected tampered payload to fail verification")
	}

	// Wrong node must fail
	if _, err := Verify(signed, "pve", keys, now); !errors.Is(err, ErrWrongNode) {
		t.Fatalf("expected ErrWrongNode, got %v", err)
	}

	// Expired must fail
	if _, err := Verify(signed, "vm100", keys, now.Add(16*time.Minute)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expected ErrExpired, got %v", err)
	}

	// Untrusted device must fail
	if _, err := Verify(signed, "vm100", map[string]*ecdsa.PublicKey{}, now); !errors.Is(err, ErrUntrustedDevice) {
		t.Fatalf("expected ErrUntrustedDevice, got %v", err)
	}
}

func TestParsePublicKeyPEMAndFingerprint(t *testing.T) {
	priv := generateTestKey(t)
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})

	pub, err := ParsePublicKeyPEM(pemBytes)
	if err != nil {
		t.Fatalf("ParsePublicKeyPEM failed: %v", err)
	}
	fp, err := KeyFingerprint(pub)
	if err != nil || len(fp) != 16 {
		t.Fatalf("unexpected fingerprint %q, err=%v", fp, err)
	}
}
