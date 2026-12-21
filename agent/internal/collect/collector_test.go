package collect

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDockerLogsSanitizesSecretsAndJWTs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ERROR db=postgresql://admin:secret123@db:5432/app\nBearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3OCJ9.signature12345\n"))
	}))
	defer srv.Close()

	c := NewCollector(srv.URL)
	got := c.DockerLogs(context.Background(), "supabase-auth-1")
	if strings.Contains(got, "secret123") || strings.Contains(got, "eyJhbGci") {
		t.Fatalf("expected secrets and JWTs to be redacted, got: %s", got)
	}
	if !strings.Contains(got, "[REDACTED_PASSWORD]") || !strings.Contains(got, "[REDACTED_TOKEN]") {
		t.Fatalf("expected redaction markers, got: %s", got)
	}
}

func TestJournalLogsSanitizesOutput(t *testing.T) {
	c := NewCollector("")
	c.runner = func(_ context.Context, name string, args ...string) ([]byte, error) {
		return []byte("unit failed user=alice@example.com api_key=sk_live_99999\n"), nil
	}
	got := c.JournalLogs(context.Background(), "docker")
	if strings.Contains(got, "alice@example.com") || strings.Contains(got, "sk_live_99999") {
		t.Fatalf("expected email and api_key redacted, got: %s", got)
	}
}
