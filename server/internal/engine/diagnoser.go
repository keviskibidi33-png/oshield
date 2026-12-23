package engine

import (
	"context"
	"strings"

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
	Cause        string            `json:"cause"`
	Evidence     []string          `json:"evidence"`
	Plan         []string          `json:"plan"`
	Verification string            `json:"verification,omitempty"`
	Confidence   float64           `json:"confidence"`
	ActionID     *string           `json:"action_id"`
	Params       map[string]string `json:"params"`
	ManualOnly   bool              `json:"manual_only"`
}

// Diagnoser analyzes read-only incident context and proposes a catalog-validated remediation.
type Diagnoser interface {
	Diagnose(ctx context.Context, in IncidentContext) (Diagnosis, error)
}

// ValidateAndClampAction verifies any proposed ActionID and Params against the shared catalog
// and node allowlist. Invalid or disallowed proposals are cleared so only manual guidance remains.
// It also guarantees a concrete remediation plan is always present.
func ValidateAndClampAction(d Diagnosis, al catalog.NodeAllowlist) Diagnosis {
	d.Plan = normalizePlanSteps(d.Plan)
	if d.ActionID == nil || *d.ActionID == "" {
		d.ActionID = nil
		d.Params = nil
		d.ManualOnly = true
	} else {
		if d.Params == nil {
			d.Params = map[string]string{}
		}
		if err := catalog.Validate(*d.ActionID, d.Params, al); err != nil {
			d.ActionID = nil
			d.Params = nil
			d.ManualOnly = true
		} else {
			d.ManualOnly = false
			d.Verification = catalog.VerificationFor(*d.ActionID, d.Params)
		}
	}
	if len(d.Plan) == 0 {
		d.Plan = fallbackPlan(d)
	}
	if strings.TrimSpace(d.Verification) == "" {
		d.Verification = catalog.VerificationFor("", nil)
	}
	if len(d.Verification) > 400 {
		d.Verification = d.Verification[:400]
	}
	return d
}

func normalizePlanSteps(steps []string) []string {
	out := make([]string, 0, len(steps))
	seen := make(map[string]struct{}, len(steps))
	for _, step := range steps {
		clean := strings.Join(strings.Fields(strings.TrimSpace(step)), " ")
		if clean == "" {
			continue
		}
		if len(clean) > 400 {
			clean = clean[:400]
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
		if len(out) >= 10 {
			break
		}
	}
	return out
}

func fallbackPlan(d Diagnosis) []string {
	if d.ActionID != nil {
		if spec, ok := catalog.GetSpec(*d.ActionID); ok {
			return []string{
				spec.Description,
				"Revisar el plan y firmar la aprobación HITL con biometría (y TOTP si es riesgo alto).",
				"Verificar la salud del servicio después de la ejecución.",
			}
		}
	}
	if len(d.Evidence) > 0 {
		return normalizePlanSteps(d.Evidence)
	}
	return []string{
		"Revisar el diagnóstico y la evidencia del incidente.",
		"Aplicar la corrección manual necesaria y verificar la salud del servicio.",
	}
}
