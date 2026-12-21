package actions

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/executor"
	"github.com/ozyshield/ozyshield-agent/internal/trust"
	"github.com/ozyshield/ozyshield-shared/envelope"
)

func TestPullerVerifiesSignatureExecutesAndReports(t *testing.T) {
	keysDir := t.TempDir()
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	if _, err := trust.TrustDeviceFile(keysDir, "dev_pixel", pemBytes); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	env := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_1", IncidentID: "inc_1", NodeID: "vm100",
		ActionID: "docker.restart", Params: map[string]string{"container": "supabase-auth-1"},
		Nonce: "nonce-pull-1", IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute), DeviceID: "dev_pixel",
	}
	signed, _ := envelope.Sign(env, priv)

	var reported struct {
		ExitCode int  `json:"exit_code"`
		Verified bool `json:"verified"`
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/agent/actions", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"actions": []PulledAction{{
				ID: "act_1", IncidentID: "inc_1", NodeID: "vm100",
				ActionID: "docker.restart", Params: env.Params,
				PayloadB64: signed.PayloadB64, SigB64: signed.SigB64,
			}},
		})
	})
	mux.HandleFunc("POST /v1/agent/actions/act_1/result", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&reported)
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /containers/supabase-auth-1/json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"State":{"Running":true,"Health":{"Status":"healthy"}}}`))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := NewPuller(srv.URL, "node-tok", "vm100", keysDir, srv.URL)
	p.verifier.pollInterval = 10 * time.Millisecond
	p.verifier.maxWindow = 100 * time.Millisecond
	p.execFn = func(_ context.Context, s envelope.SignedEnvelope) (executor.Result, error) {
		return executor.Result{ExitCode: 0, Output: "restarted"}, nil
	}

	if err := p.PollOnce(context.Background(), 0); err != nil {
		t.Fatalf("PollOnce failed: %v", err)
	}
	if reported.ExitCode != 0 || !reported.Verified {
		t.Fatalf("expected exit_code=0 verified=true, got %+v", reported)
	}
}
