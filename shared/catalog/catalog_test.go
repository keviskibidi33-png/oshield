package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testAllowlist() NodeAllowlist {
	return NodeAllowlist{
		Version:                 1,
		Mode:                    "dry_run",
		NodeID:                  "vm100",
		Containers:              []string{"^supabase-(auth|rest)-.*$", "^coolify-proxy$"},
		SystemdUnits:            []string{"docker", "tailscaled", "qemu-guest-agent"},
		JournalVacuumSizes:      []string{"200M", "500M", "1G"},
		SelfImpactingContainers: []string{"^ozyshield-.*$"},
		AllowedVMIDs:            []string{"100"},
	}
}

func TestValidateActions(t *testing.T) {
	al := testAllowlist()

	tests := []struct {
		name     string
		actionID string
		params   map[string]string
		wantErr  error
	}{
		{"valid docker restart", "docker.restart", map[string]string{"container": "supabase-auth-abc123"}, nil},
		{"valid docker start", "docker.start", map[string]string{"container": "coolify-proxy"}, nil},
		{"valid docker stop", "docker.stop", map[string]string{"container": "coolify-proxy"}, nil},
		{"valid image prune", "docker.image_prune", map[string]string{}, nil},
		{"valid journal vacuum", "logs.journal_vacuum", map[string]string{"size": "500M"}, nil},
		{"valid systemd restart", "systemd.restart", map[string]string{"unit": "docker"}, nil},
		{"valid vm start", "vm.start", map[string]string{"vmid": "100"}, nil},
		{"valid vm reboot", "vm.reboot", map[string]string{"vmid": "100"}, nil},

		{"unknown action", "shell.exec", map[string]string{"cmd": "id"}, ErrUnknownAction},
		{"shell injection container", "docker.restart", map[string]string{"container": "supabase-auth; rm -rf /"}, ErrInvalidParam},
		{"path traversal container", "docker.restart", map[string]string{"container": "../etc/passwd"}, ErrInvalidParam},
		{"unlisted container", "docker.restart", map[string]string{"container": "postgres-other"}, ErrNotAllowedByNode},
		{"extra params prune", "docker.image_prune", map[string]string{"force": "all"}, ErrInvalidParam},
		{"invalid journal size", "logs.journal_vacuum", map[string]string{"size": "10G"}, ErrInvalidParam},
		{"unlisted unit", "systemd.restart", map[string]string{"unit": "ssh"}, ErrNotAllowedByNode},
		{"unlisted vmid", "vm.start", map[string]string{"vmid": "101"}, ErrNotAllowedByNode},
		{"non-numeric vmid", "vm.start", map[string]string{"vmid": "100;id"}, ErrInvalidParam},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := Validate(tc.actionID, tc.params, al)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestRiskAndSelfImpacting(t *testing.T) {
	al := testAllowlist()
	al.Containers = append(al.Containers, "^ozyshield-.*$")

	if RequiresTOTP("docker.restart") {
		t.Fatal("docker.restart should not require TOTP")
	}
	if !RequiresTOTP("systemd.restart") || !RequiresTOTP("vm.start") || !RequiresTOTP("vm.reboot") {
		t.Fatal("high-risk actions must require TOTP")
	}
	if !IsSelfImpacting("systemd.restart", map[string]string{"unit": "docker"}, al) {
		t.Fatal("systemd.restart docker must be self-impacting")
	}
	if !IsSelfImpacting("docker.restart", map[string]string{"container": "ozyshield-server-1"}, al) {
		t.Fatal("restarting ozyshield container must be self-impacting")
	}
	if !IsSelfImpacting("docker.stop", map[string]string{"container": "ozyshield-server-1"}, al) {
		t.Fatal("stopping ozyshield container must be self-impacting")
	}
	if !IsSelfImpacting("vm.reboot", map[string]string{"vmid": "100"}, al) {
		t.Fatal("vm.reboot must be self-impacting")
	}
	if IsSelfImpacting("docker.restart", map[string]string{"container": "supabase-auth-1"}, al) {
		t.Fatal("restarting supabase-auth should not be self-impacting")
	}
	if _, ok := GetSpec("docker.restart"); !ok {
		t.Fatal("expected GetSpec(docker.restart) to exist")
	}
	if len(AllSpecs()) < 9 {
		t.Fatalf("expected at least 9 specs, got %d", len(AllSpecs()))
	}
}

func TestParseAndLoadAllowlist(t *testing.T) {
	yamlData := `
version: 1
mode: dry_run
node_id: vm100
containers:
  - "^supabase-auth-.*$"
systemd_units: [docker, tailscaled]
journal_vacuum_sizes: [200M, 500M, 1G]
`
	tmp := filepath.Join(t.TempDir(), "allowlist.yaml")
	if err := os.WriteFile(tmp, []byte(yamlData), 0644); err != nil {
		t.Fatal(err)
	}
	al, err := LoadAllowlistFile(tmp)
	if err != nil {
		t.Fatalf("LoadAllowlistFile failed: %v", err)
	}
	if al.NodeID != "vm100" || al.Mode != "dry_run" {
		t.Fatalf("unexpected allowlist: %+v", al)
	}
	if _, err := ParseAllowlist([]byte("version: 2\nnode_id: vm100\n")); err == nil {
		t.Fatal("expected unsupported version error")
	}
	if _, err := ParseAllowlist([]byte("version: 1\nmode: invalid\nnode_id: vm100\n")); err == nil {
		t.Fatal("expected invalid mode error")
	}
}
