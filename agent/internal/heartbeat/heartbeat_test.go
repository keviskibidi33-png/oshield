package heartbeat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSendOnceIncludesAuthAndAllowlistHash(t *testing.T) {
	tmpDir := t.TempDir()
	alPath := filepath.Join(tmpDir, "allowlist.yaml")
	if err := os.WriteFile(alPath, []byte("version: 1\nmode: dry_run\nnode_id: vm100\nsystemd_units:\n  - docker\n"), 0600); err != nil {
		t.Fatal(err)
	}

	var gotAuth string
	var gotPayload Payload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotPayload); err != nil {
			t.Fatal(err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s := NewSender(srv.URL, "node-tok-123", "vm100", "0.2.0", "dry_run", alPath)
	if err := s.SendOnce(context.Background()); err != nil {
		t.Fatalf("SendOnce failed: %v", err)
	}

	if gotAuth != "Bearer node-tok-123" {
		t.Fatalf("unexpected Authorization header: %q", gotAuth)
	}
	if gotPayload.NodeID != "vm100" || gotPayload.AllowlistHash == "" || gotPayload.Mode != "dry_run" {
		t.Fatalf("unexpected payload: %+v", gotPayload)
	}
	var parsedAllowlist map[string]interface{}
	if err := json.Unmarshal(gotPayload.Allowlist, &parsedAllowlist); err != nil || parsedAllowlist["node_id"] != "vm100" {
		t.Fatalf("expected heartbeat to include parsed allowlist JSON, got %s (err=%v)", string(gotPayload.Allowlist), err)
	}
}
