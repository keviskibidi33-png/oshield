package engine

import (
	"context"
	"strings"
)

// HeuristicDiagnoser provides deterministic local diagnostics and catalog proposals as fallback.
type HeuristicDiagnoser struct{}

// Diagnose maps known anomaly kinds and log signatures to structured diagnoses.
func (HeuristicDiagnoser) Diagnose(_ context.Context, in IncidentContext) (Diagnosis, error) {
	var diag Diagnosis

	switch in.Kind {
	case "docker_down":
		act := "docker.start"
		diag = Diagnosis{
			Cause:      "El contenedor Docker se detuvo inesperadamente.",
			Evidence:   []string{in.LogLine},
			Confidence: 0.85,
			ActionID:   &act,
			Params:     map[string]string{"container": in.Resource},
		}
	case "docker_unhealthy", "docker_restart_loop":
		act := "docker.restart"
		diag = Diagnosis{
			Cause:      "El contenedor Docker presenta fallos de salud o reinicios repetidos.",
			Evidence:   []string{in.LogLine},
			Confidence: 0.78,
			ActionID:   &act,
			Params:     map[string]string{"container": in.Resource},
		}
	case "disk_critical", "disk_warning":
		act := "docker.image_prune"
		diag = Diagnosis{
			Cause:      "Uso elevado de espacio en disco en el punto de montaje reportado.",
			Evidence:   []string{in.LogLine},
			Confidence: 0.70,
			ActionID:   &act,
			Params:     map[string]string{},
		}
	case "vm_down":
		act := "vm.start"
		diag = Diagnosis{
			Cause:      "La máquina virtual Proxmox no se encuentra en ejecución.",
			Evidence:   []string{in.LogLine},
			Confidence: 0.90,
			ActionID:   &act,
			Params:     map[string]string{"vmid": in.Resource},
		}
	default:
		legacy := analyzeHeuristic(in.LogLine, in.Service)
		diag = Diagnosis{
			Cause:      legacy.Cause,
			Evidence:   legacy.Steps,
			Confidence: 0.60,
			ManualOnly: true,
		}
		if strings.Contains(strings.ToLower(in.LogLine), "out of memory") {
			diag.Evidence = append([]string{in.LogLine}, diag.Evidence...)
		}
	}

	return ValidateAndClampAction(diag, in.Allowlist), nil
}
