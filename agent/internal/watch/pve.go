package watch

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	pveStatusTimeout    = 10 * time.Second
	pveFailureThreshold = 3
)

// CommandRunner abstracts read-only command execution for testability.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// PVEWatcher monitors Proxmox VM status in read-only mode via qm status.
type PVEWatcher struct {
	vmIDs    []string
	runner   CommandRunner
	failures map[string]int
}

// NewPVEWatcher creates a PVEWatcher for the given VM IDs (e.g. ["100"]).
func NewPVEWatcher(vmIDs []string) *PVEWatcher {
	return &PVEWatcher{
		vmIDs:    vmIDs,
		failures: make(map[string]int),
		runner: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			if name == "qm" {
				return exec.CommandContext(ctx, "sudo", append([]string{"-n", "qm"}, args...)...).CombinedOutput()
			}
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
}

// CheckOnce runs `qm status <vmid>` for each configured VM. A single probe
// timeout is retried before reporting an unknown-state warning; vm_down is
// emitted only after a successful status query explicitly reports non-running.
func (w *PVEWatcher) CheckOnce(ctx context.Context) []Anomaly {
	if w.failures == nil {
		w.failures = make(map[string]int)
	}
	var anomalies []Anomaly
	for _, id := range w.vmIDs {
		cmdCtx, cancel := context.WithTimeout(ctx, pveStatusTimeout)
		out, err := w.runner(cmdCtx, "qm", "status", id)
		timedOut := cmdCtx.Err() == context.DeadlineExceeded
		cancel()
		if err != nil {
			w.failures[id]++
			if w.failures[id] < pveFailureThreshold {
				continue
			}
			reason := strings.TrimSpace(err.Error())
			if timedOut {
				reason = fmt.Sprintf("timeout tras %s", pveStatusTimeout)
			}
			if len(reason) > 180 {
				reason = reason[:180]
			}
			anomalies = append(anomalies, Anomaly{
				Kind:     "pve_probe_failed",
				Resource: id,
				Severity: "warning",
				Service:  "pve",
				Summary: fmt.Sprintf("No se pudo consultar qm status %s tras %d intentos (%s); estado de la VM desconocido",
					id, w.failures[id], reason),
			})
			continue
		}
		w.failures[id] = 0
		statusLine := strings.ToLower(strings.TrimSpace(string(out)))
		if !strings.Contains(statusLine, "status: running") {
			anomalies = append(anomalies, Anomaly{
				Kind:     "vm_down",
				Resource: id,
				Severity: "critical",
				Service:  "pve",
				Summary:  fmt.Sprintf("VM %s is not running (%s)", id, statusLine),
			})
		}
	}
	return anomalies
}
