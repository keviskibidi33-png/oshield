package catalog

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// ParseAllowlist decodes allowlist.yaml bytes and validates required fields.
func ParseAllowlist(data []byte) (NodeAllowlist, error) {
	var al NodeAllowlist
	if err := yaml.Unmarshal(data, &al); err != nil {
		return NodeAllowlist{}, fmt.Errorf("invalid allowlist yaml: %w", err)
	}
	if al.Version != 1 {
		return NodeAllowlist{}, fmt.Errorf("unsupported allowlist version: %d", al.Version)
	}
	if al.Mode == "" {
		al.Mode = "dry_run"
	}
	if al.Mode != "dry_run" && al.Mode != "enforce" {
		return NodeAllowlist{}, fmt.Errorf("invalid allowlist mode: %q", al.Mode)
	}
	if al.NodeID == "" {
		return NodeAllowlist{}, fmt.Errorf("allowlist node_id is required")
	}
	return al, nil
}

// LoadAllowlistFile reads and parses /etc/ozyshield/allowlist.yaml from disk.
func LoadAllowlistFile(path string) (NodeAllowlist, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return NodeAllowlist{}, err
	}
	return ParseAllowlist(raw)
}
