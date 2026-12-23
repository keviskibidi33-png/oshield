package actions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestVerifierChecksDockerStopState(t *testing.T) {
	running := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/containers/supabase-auth-1/json" {
			http.NotFound(w, r)
			return
		}
		if running {
			_, _ = w.Write([]byte(`{"State":{"Running":true}}`))
			return
		}
		_, _ = w.Write([]byte(`{"State":{"Running":false}}`))
	}))
	defer srv.Close()

	v := NewVerifier(srv.URL)
	v.pollInterval = 10 * time.Millisecond
	v.maxWindow = 30 * time.Millisecond
	if v.VerifyHealth(context.Background(), "docker.stop", map[string]string{"container": "supabase-auth-1"}) {
		t.Fatal("docker.stop must not verify while container is still running")
	}
	running = false
	if !v.VerifyHealth(context.Background(), "docker.stop", map[string]string{"container": "supabase-auth-1"}) {
		t.Fatal("docker.stop must verify once container is stopped")
	}
}

func TestVerifierChecksDiskRecoveryAfterCleanup(t *testing.T) {
	freeBytes := uint64(100) // 90% used
	v := NewVerifier("")
	v.diskUsageFn = func(string) (uint64, uint64, error) {
		return 1000, freeBytes, nil
	}
	v.pollInterval = 10 * time.Millisecond
	v.maxWindow = 25 * time.Millisecond

	pre := v.CaptureDiskState("docker.image_prune")
	if len(pre) == 0 {
		t.Fatal("expected pre-action disk samples")
	}
	if v.VerifyDiskRecovery(context.Background(), "docker.image_prune", pre) {
		t.Fatal("cleanup must not verify when disk usage did not improve or drop below 90%")
	}
	freeBytes = 300 // 70% used after prune
	if !v.VerifyDiskRecovery(context.Background(), "docker.image_prune", pre) {
		t.Fatal("cleanup must verify once disk usage drops below critical threshold")
	}
}
