package actions

import (
	"context"
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Verifier checks post-action service/container/VM health up to a 60s window.
type Verifier struct {
	dockerProxyURL string
	httpClient     *http.Client
	cmdRunner      func(ctx context.Context, name string, args ...string) ([]byte, error)
	diskUsageFn    func(path string) (total, free uint64, err error)
	pollInterval   time.Duration
	maxWindow      time.Duration
}

type diskSample struct {
	total uint64
	free  uint64
}

// NewVerifier creates a health Verifier with default 60s window and 5s polling interval.
func NewVerifier(dockerProxyURL string) *Verifier {
	return &Verifier{
		dockerProxyURL: strings.TrimRight(dockerProxyURL, "/"),
		httpClient:     &http.Client{Timeout: 4 * time.Second},
		cmdRunner: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
		diskUsageFn:  statDiskUsage,
		pollInterval: 5 * time.Second,
		maxWindow:    60 * time.Second,
	}
}

func isDiskCleanupAction(actionID string) bool {
	switch actionID {
	case "docker.image_prune", "logs.journal_vacuum", "logs.docker_truncate":
		return true
	default:
		return false
	}
}

func cleanupTargetPaths(actionID string) []string {
	switch actionID {
	case "docker.image_prune", "logs.docker_truncate":
		return []string{"/var/lib/docker", "/"}
	case "logs.journal_vacuum":
		return []string{"/var/log/journal", "/"}
	default:
		return []string{"/"}
	}
}

// CaptureDiskState records filesystem usage before a cleanup action so success can be verified.
func (v *Verifier) CaptureDiskState(actionID string) map[string]diskSample {
	if !isDiskCleanupAction(actionID) {
		return nil
	}
	out := make(map[string]diskSample)
	for _, path := range cleanupTargetPaths(actionID) {
		total, free, err := v.diskUsageFn(path)
		if err != nil || total == 0 {
			continue
		}
		if _, dup := out[path]; dup {
			continue
		}
		out[path] = diskSample{total: total, free: free}
	}
	return out
}

// VerifyDiskRecovery polls until a filesystem actually frees space or drops below critical usage.
func (v *Verifier) VerifyDiskRecovery(ctx context.Context, actionID string, pre map[string]diskSample) bool {
	if len(pre) == 0 {
		return false
	}
	deadline := time.Now().Add(v.maxWindow)
	for {
		if v.checkDiskOnce(actionID, pre) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(v.pollInterval):
		}
	}
}

func (v *Verifier) checkDiskOnce(actionID string, pre map[string]diskSample) bool {
	for path, before := range pre {
		total, free, err := v.diskUsageFn(path)
		if err != nil || total == 0 || before.total == 0 {
			continue
		}
		beforeUsed := uint64(0)
		if before.total > before.free {
			beforeUsed = before.total - before.free
		}
		afterUsed := uint64(0)
		if total > free {
			afterUsed = total - free
		}
		afterPct := float64(afterUsed) / float64(total) * 100
		if afterPct < 90 || (afterUsed < beforeUsed && beforeUsed > 0) {
			return true
		}
	}
	return false
}

// VerifyHealth polls target health after an action executes until healthy or maxWindow expires.
func (v *Verifier) VerifyHealth(ctx context.Context, actionID string, params map[string]string) bool {
	deadline := time.Now().Add(v.maxWindow)
	for {
		if v.checkOnce(ctx, actionID, params) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(v.pollInterval):
		}
	}
}

func (v *Verifier) checkOnce(ctx context.Context, actionID string, params map[string]string) bool {
	switch actionID {
	case "docker.restart", "docker.start":
		return v.isContainerHealthy(ctx, params["container"])
	case "docker.stop":
		return v.isContainerStopped(ctx, params["container"])
	case "systemd.restart":
		out, err := v.cmdRunner(ctx, "systemctl", "is-active", params["unit"])
		return err == nil && strings.TrimSpace(string(out)) == "active"
	case "vm.start", "vm.reboot":
		out, err := v.cmdRunner(ctx, "qm", "status", params["vmid"])
		return err == nil && strings.Contains(strings.ToLower(string(out)), "status: running")
	default:
		// image_prune, journal_vacuum, docker_truncate succeed on exit_code 0
		return true
	}
}

func (v *Verifier) isContainerStopped(ctx context.Context, container string) bool {
	if v.dockerProxyURL == "" || container == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.dockerProxyURL+"/containers/"+container+"/json", nil)
	if err != nil {
		return false
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var insp struct {
		State struct {
			Running bool `json:"Running"`
		} `json:"State"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&insp); err != nil {
		return false
	}
	return !insp.State.Running
}

func (v *Verifier) isContainerHealthy(ctx context.Context, container string) bool {
	if v.dockerProxyURL == "" || container == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.dockerProxyURL+"/containers/"+container+"/json", nil)
	if err != nil {
		return false
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var insp struct {
		State struct {
			Running bool `json:"Running"`
			Health  *struct {
				Status string `json:"Status"`
			} `json:"Health"`
		} `json:"State"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&insp); err != nil {
		return false
	}
	if !insp.State.Running {
		return false
	}
	if insp.State.Health != nil && insp.State.Health.Status != "" {
		return insp.State.Health.Status == "healthy"
	}
	return true
}
