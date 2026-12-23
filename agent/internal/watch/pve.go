package watch

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// CommandRunner abstracts read-only command execution for testability.
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// PVEWatcher monitors Proxmox VM status in read-only mode via qm status.
type PVEWatcher struct {
	vmIDs  []string
	runner CommandRunner
}

// NewPVEWatcher creates a PVEWatcher for the given VM IDs (e.g. ["100"]).
func NewPVEWatcher(vmIDs []string) *PVEWatcher {
	return &PVEWatcher{
		vmIDs: vmIDs,
		runner: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			if name == "qm" {
				return exec.CommandContext(ctx, "sudo", append([]string{"-n", "qm"}, args...)...).CombinedOutput()
			}
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
}

// CheckOnce runs `qm status <vmid>` for each configured VM and reports stopped VMs.
func (w *PVEWatcher) CheckOnce(ctx context.Context) []Anomaly {
	var anomalies []Anomaly
	for _, id := range w.vmIDs {
		cmdCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		out, err := w.runner(cmdCtx, "qm", "status", id)
		cancel()
		if err != nil {
			anomalies = append(anomalies, Anomaly{
				Kind:     "vm_down",
				Resource: id,
				Severity: "critical",
				Service:  "pve",
				Summary:  fmt.Sprintf("Failed to query qm status %s: %v", id, err),
			})
			continue
		}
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
