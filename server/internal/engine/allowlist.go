package engine

import (
	"encoding/json"

	"github.com/ozyshield/ozyshield-shared/catalog"
)

// ResolveNodeAllowlist parses a node's reported JSON allowlist into a catalog.NodeAllowlist,
// falling back to an empty NodeAllowlist for nodeID when the JSON is empty or invalid.
func ResolveNodeAllowlist(nodeID string, raw json.RawMessage) catalog.NodeAllowlist {
	al := catalog.NodeAllowlist{NodeID: nodeID}
	if len(raw) == 0 || string(raw) == "null" {
		return al
	}
	var parsed catalog.NodeAllowlist
	if err := json.Unmarshal(raw, &parsed); err == nil {
		if parsed.NodeID == "" {
			parsed.NodeID = nodeID
		}
		return parsed
	}
	return al
}
