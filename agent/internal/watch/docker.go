package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	restartLoopThreshold = 3
	restartLoopWindow    = 5 * time.Minute
)

type dockerContainer struct {
	ID     string   `json:"Id"`
	Names  []string `json:"Names"`
	State  string   `json:"State"`  // "running", "exited", "restarting", "dead"
	Status string   `json:"Status"` // e.g., "Up 2 hours (unhealthy)" or "Exited (1) 5 seconds ago"
}

type dockerInspect struct {
	RestartCount int `json:"RestartCount"`
	State        struct {
		Status   string `json:"Status"`
		ExitCode int    `json:"ExitCode"`
		Health   *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
}

// DockerWatcher polls a read-only docker-socket-proxy for container failures and restart loops.
type DockerWatcher struct {
	proxyURL   string
	httpClient *http.Client
	mu         sync.Mutex
	restarts   map[string][]time.Time
	lastCount  map[string]int
	ignored    map[string]bool
	nowFn      func() time.Time
}

// NewDockerWatcher creates a DockerWatcher targeting proxyURL (e.g. http://127.0.0.1:2375).
func NewDockerWatcher(proxyURL string, ignore ...string) *DockerWatcher {
	ig := make(map[string]bool, len(ignore))
	for _, name := range ignore {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			ig[trimmed] = true
		}
	}
	return &DockerWatcher{
		proxyURL:   strings.TrimRight(proxyURL, "/"),
		httpClient: &http.Client{Timeout: 5 * time.Second},
		restarts:   make(map[string][]time.Time),
		lastCount:  make(map[string]int),
		ignored:    ig,
		nowFn:      time.Now,
	}
}

// CheckOnce inspects all containers via the read-only Docker proxy and returns detected anomalies.
func (w *DockerWatcher) CheckOnce(ctx context.Context) ([]Anomaly, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.proxyURL+"/containers/json?all=1", nil)
	if err != nil {
		return nil, err
	}
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("docker proxy status %d", resp.StatusCode)
	}

	var containers []dockerContainer
	if err := json.NewDecoder(resp.Body).Decode(&containers); err != nil {
		return nil, err
	}

	var anomalies []Anomaly
	now := w.nowFn().UTC()

	for _, c := range containers {
		name := cleanContainerName(c)
		if w.ignored[name] {
			continue
		}
		insp, err := w.inspect(ctx, c.ID)
		if err != nil {
			continue
		}

		// 1. Track restart count delta for restart loop detection
		if w.recordRestarts(name, insp.RestartCount, now) >= restartLoopThreshold {
			anomalies = append(anomalies, Anomaly{
				Kind:     "docker_restart_loop",
				Resource: name,
				Severity: "critical",
				Service:  "docker",
				Summary:  fmt.Sprintf("Container %s restarted >=%d times in 5m", name, restartLoopThreshold),
			})
		}

		// 2. Exited with non-zero code or dead
		if (c.State == "exited" && insp.State.ExitCode != 0) || c.State == "dead" {
			anomalies = append(anomalies, Anomaly{
				Kind:     "docker_down",
				Resource: name,
				Severity: "critical",
				Service:  "docker",
				Summary:  fmt.Sprintf("Container %s is %s (exit=%d)", name, c.State, insp.State.ExitCode),
			})
			continue
		}

		// 3. Unhealthy
		if (insp.State.Health != nil && insp.State.Health.Status == "unhealthy") || strings.Contains(strings.ToLower(c.Status), "(unhealthy)") {
			anomalies = append(anomalies, Anomaly{
				Kind:     "docker_unhealthy",
				Resource: name,
				Severity: "critical",
				Service:  "docker",
				Summary:  fmt.Sprintf("Container %s healthcheck is unhealthy", name),
			})
		}
	}

	return anomalies, nil
}

func (w *DockerWatcher) inspect(ctx context.Context, id string) (dockerInspect, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, w.proxyURL+"/containers/"+id+"/json", nil)
	if err != nil {
		return dockerInspect{}, err
	}
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return dockerInspect{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return dockerInspect{}, fmt.Errorf("inspect status %d", resp.StatusCode)
	}
	var out dockerInspect
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out, err
}

func (w *DockerWatcher) recordRestarts(name string, currentCount int, now time.Time) int {
	w.mu.Lock()
	defer w.mu.Unlock()

	prev, seen := w.lastCount[name]
	w.lastCount[name] = currentCount
	if seen && currentCount > prev {
		delta := currentCount - prev
		for i := 0; i < delta; i++ {
			w.restarts[name] = append(w.restarts[name], now)
		}
	}

	cutoff := now.Add(-restartLoopWindow)
	var recent []time.Time
	for _, ts := range w.restarts[name] {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	w.restarts[name] = recent
	return len(recent)
}

func cleanContainerName(c dockerContainer) string {
	if len(c.Names) > 0 {
		return strings.TrimPrefix(c.Names[0], "/")
	}
	if len(c.ID) > 12 {
		return c.ID[:12]
	}
	return c.ID
}
