package engine

import (
	"context"

	"github.com/ozyshield/ozyshield-shared/catalog"
)

// IncidentContext carries sanitized incident telemetry and node allowlist metadata for diagnosis.
type IncidentContext struct {
	NodeID      string
	Kind        string
	Resource    string
	Service     string
	LogLine     string
	ContextLogs string
	Allowlist   catalog.NodeAllowlist
}

// Diagnosis is the structured output produced by a Diagnoser.
type Diagnosis struct {
	Cause      string            `json:"cause"`
	Evidence   []string          `json:"evidence"`
	Confidence float64           `json:"confidence"`
	ActionID   *string           `json:"action_id"`
	Params     map[string]string `json:"params"`
	ManualOnly bool              `json:"manual_only"`
}

// Diagnoser analyzes read-only incident context and proposes a catalog-validated remediation.
type Diagnoser interface {
	Diagnose(ctx context.Context, in IncidentContext) (Diagnosis, error)
}

// ValidateAndClampAction verifies any proposed ActionID and Params against the shared catalog
// and node allowlist. Invalid or disallowed proposals are cleared so only manual guidance remains.
func ValidateAndClampAction(d Diagnosis, al catalog.NodeAllowlist) Diagnosis {
	if d.ActionID == nil || *d.ActionID == "" {
		d.ActionID = nil
		d.Params = nil
		d.ManualOnly = true
		return d
	}
	if d.Params == nil {
		d.Params = map[string]string{}
	}
	if err := catalog.Validate(*d.ActionID, d.Params, al); err != nil {
		d.ActionID = nil
		d.Params = nil
		d.ManualOnly = true
		return d
	}
	d.ManualOnly = false
	return d
}
