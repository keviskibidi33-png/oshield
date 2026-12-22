package executor

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/trust"
	"github.com/ozyshield/ozyshield-shared/envelope"
)

func setupExecEnv(t *testing.T, mode string) (*Executor, *ecdsa.PrivateKey) {
	t.Helper()
	dir := t.TempDir()
	alPath := filepath.Join(dir, "allowlist.yaml")
	alYAML := "version: 1\nmode: " + mode + "\nnode_id: vm100\ncontainers:\n  - '^supabase-auth-.*$'\nsystemd_units: [docker, tailscaled]\njournal_vacuum_sizes: [200M, 500M, 1G]\nallowed_vm_ids: ['100']\n"
	if err := os.WriteFile(alPath, []byte(alYAML), 0644); err != nil {
		t.Fatal(err)
	}

	keysDir := filepath.Join(dir, "trusted")
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	if _, err := trust.TrustDeviceFile(keysDir, "dev_pixel", pemBytes); err != nil {
		t.Fatal(err)
	}

	ex := NewExecutor(alPath, keysDir, filepath.Join(dir, "nonces.json"))
	return ex, priv
}

func TestExecutorDryRunAndEnforce(t *testing.T) {
	ex, priv := setupExecEnv(t, "dry_run")
	now := time.Now().UTC()

	env := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_1", IncidentID: "inc_1", NodeID: "vm100",
		ActionID: "docker.restart", Params: map[string]string{"container": "supabase-auth-1"},
		Nonce: "n-1", IssuedAt: now, ExpiresAt: now.Add(10 * time.Minute), DeviceID: "dev_pixel",
	}
	signed, _ := envelope.Sign(env, priv)

	res, err := ex.Execute(context.Background(), signed)
	if err != nil || !res.DryRun || !strings.Contains(res.Output, "docker restart --time 30 supabase-auth-1") {
		t.Fatalf("unexpected dry_run result: %+v err=%v", res, err)
	}

	envStop := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_stop", IncidentID: "inc_1", NodeID: "vm100",
		ActionID: "docker.stop", Params: map[string]string{"container": "supabase-auth-1"},
		Nonce: "n-stop", IssuedAt: now, ExpiresAt: now.Add(10 * time.Minute), DeviceID: "dev_pixel",
	}
	signedStop, _ := envelope.Sign(envStop, priv)
	resStop, err := ex.Execute(context.Background(), signedStop)
	if err != nil || !resStop.DryRun || !strings.Contains(resStop.Output, "docker stop --time 30 supabase-auth-1") {
		t.Fatalf("unexpected docker.stop dry_run result: %+v err=%v", resStop, err)
	}

	// Enforce self-impacting systemd.restart docker -> wrapped in systemd-run
	exEnforce, priv2 := setupExecEnv(t, "enforce")
	var ran [][]string
	exEnforce.runner = func(_ context.Context, name string, args ...string) (int, string, error) {
		ran = append(ran, append([]string{name}, args...))
		return 0, "ok", nil
	}
	env2 := envelope.ApprovalEnvelope{
		V: 1, ApprovalID: "apr_2", IncidentID: "inc_1", NodeID: "vm100",
		ActionID: "systemd.restart", Params: map[string]string{"unit": "docker"},
		Nonce: "n-2", IssuedAt: now, ExpiresAt: now.Add(10 * time.Minute), DeviceID: "dev_pixel",
	}
	signed2, _ := envelope.Sign(env2, priv2)
	res2, err := exEnforce.Execute(context.Background(), signed2)
	if err != nil || res2.DryRun || len(ran) != 1 || ran[0][0] != "systemd-run" {
		t.Fatalf("expected systemd-run wrapper, got ran=%+v res=%+v err=%v", ran, res2, err)
	}
}
