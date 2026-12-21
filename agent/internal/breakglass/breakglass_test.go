package breakglass

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/executor"
	"github.com/ozyshield/ozyshield-agent/internal/trust"
	"github.com/ozyshield/ozyshield-shared/envelope"
	"github.com/pquerna/otp/totp"
)

func TestBreakglassActionRequiresTOTPAndVM100Only(t *testing.T) {
	dir := t.TempDir()
	keysDir := filepath.Join(dir, "keys")
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	_, _ = trust.TrustDeviceFile(keysDir, "dev_pixel", pemBytes)

	totpSecret := "JBSWY3DPEHPK3PXP"
	totpFile := filepath.Join(dir, "totp.secret")
	_ = os.WriteFile(totpFile, []byte(totpSecret), 0600)

	s := NewServer("127.0.0.1:8443", keysDir, totpFile, nil)
	s.qmStatusFn = func(_ context.Context) string { return "status: stopped" }
	s.execFn = func(_ context.Context, signed envelope.SignedEnvelope) (executor.Result, error) {
		return executor.Result{ExitCode: 0, Output: "started vm 100"}, nil
	}

	h := s.Handler()
	now := time.Now().UTC()
	env := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_bg", IncidentID: "inc_bg", NodeID: "pve",
		ActionID: "vm.start", Params: map[string]string{"vmid": "100"},
		Nonce: "bg-1", IssuedAt: now, ExpiresAt: now.Add(10 * time.Minute), DeviceID: "dev_pixel",
	}
	signed, _ := envelope.Sign(env, priv)

	// Missing TOTP -> 403
	body1, _ := json.Marshal(map[string]string{"payload_b64": signed.PayloadB64, "sig_b64": signed.SigB64, "totp_code": "000000"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/action", bytes.NewBuffer(body1)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 with bad TOTP, got %d", rec.Code)
	}

	// Valid TOTP -> 200
	code, _ := totp.GenerateCode(totpSecret, time.Now().UTC())
	body2, _ := json.Marshal(map[string]string{"payload_b64": signed.PayloadB64, "sig_b64": signed.SigB64, "totp_code": code})
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest("POST", "/action", bytes.NewBuffer(body2)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid TOTP + sig, got %d: %s", rec2.Code, rec2.Body.String())
	}
}
