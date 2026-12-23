package deadman

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2/google"
)

const (
	// DefaultInterval is the dead-man health probe cadence.
	DefaultInterval = 15 * time.Second
	// FailureThreshold triggers an alert after 4 consecutive probe failures.
	FailureThreshold = 4
	fcmScope         = "https://www.googleapis.com/auth/firebase.messaging"
)

// AlertRecord stores a local dead-man event for break-glass status display.
type AlertRecord struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Summary   string    `json:"summary"`
}

// Switch monitors VM 100 / OzyShield health from pve and sends direct FCM alerts if down.
type Switch struct {
	healthURL      string
	vmID           string
	fcmSAFile      string
	fcmTokensFile  string
	httpClient     *http.Client
	cmdRunner      func(ctx context.Context, name string, args ...string) ([]byte, error)
	isStoppingFn   func(ctx context.Context) bool
	sendFCMFn      func(ctx context.Context, eventType, node string) error
	mu             sync.Mutex
	failures       int
	alerted        bool
	recentAlerts   []AlertRecord
}

// NewSwitch creates a dead-man Switch for pve mode.
func NewSwitch(healthURL, vmID, fcmSAFile, fcmTokensFile string) *Switch {
	s := &Switch{
		healthURL:     strings.TrimRight(healthURL, "/") + "/v1/health",
		vmID:          vmID,
		fcmSAFile:     fcmSAFile,
		fcmTokensFile: fcmTokensFile,
		httpClient:    &http.Client{Timeout: 4 * time.Second},
		cmdRunner: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			if name == "qm" {
				return exec.CommandContext(ctx, "sudo", append([]string{"-n", "qm"}, args...)...).CombinedOutput()
			}
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
	s.isStoppingFn = s.defaultIsStopping
	s.sendFCMFn = s.defaultSendFCM
	return s
}

// RecentAlerts returns a copy of the latest local dead-man alerts.
func (s *Switch) RecentAlerts() []AlertRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AlertRecord, len(s.recentAlerts))
	copy(out, s.recentAlerts)
	return out
}

// Run polls VM 100 health every interval until ctx is canceled.
func (s *Switch) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.CheckOnce(ctx)
		}
	}
}

// CheckOnce probes /v1/health and `qm status <vmid>`, respecting host shutdown state.
func (s *Switch) CheckOnce(ctx context.Context) {
	if s.isStoppingFn(ctx) {
		return
	}

	healthy := s.probeHealth(ctx) && s.probeQM(ctx)

	s.mu.Lock()
	if healthy {
		s.failures = 0
		s.alerted = false
		s.mu.Unlock()
		return
	}
	s.failures++
	shouldAlert := s.failures >= FailureThreshold && !s.alerted
	if shouldAlert {
		s.alerted = true
		s.recentAlerts = append([]AlertRecord{{
			Timestamp: time.Now().UTC(),
			Type:      "vm_down",
			Summary:   fmt.Sprintf("VM %s / OzyShield unreachable (%d consecutive failures)", s.vmID, s.failures),
		}}, s.recentAlerts...)
		if len(s.recentAlerts) > 20 {
			s.recentAlerts = s.recentAlerts[:20]
		}
	}
	s.mu.Unlock()

	if shouldAlert {
		slog.Warn("deadman triggered vm_down alert", "vmid", s.vmID)
		if err := s.sendFCMFn(ctx, "vm_down", "vm"+s.vmID); err != nil {
			slog.Warn("deadman direct FCM alert failed", "error", err)
		}
	}
}

func (s *Switch) probeHealth(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.healthURL, nil)
	if err != nil {
		return false
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (s *Switch) probeQM(ctx context.Context) bool {
	out, err := s.cmdRunner(ctx, "qm", "status", s.vmID)
	return err == nil && strings.Contains(strings.ToLower(string(out)), "status: running")
}

// defaultIsStopping avoids false vm_down alerts when pve itself is shutting down at 18:30 / Sundays.
func (s *Switch) defaultIsStopping(ctx context.Context) bool {
	if _, err := os.Stat("/run/systemd/shutdown/scheduled"); err == nil {
		return true
	}
	out, _ := s.cmdRunner(ctx, "systemctl", "is-system-running")
	return strings.TrimSpace(string(out)) == "stopping"
}

func (s *Switch) defaultSendFCM(ctx context.Context, eventType, node string) error {
	if s.fcmSAFile == "" || s.fcmTokensFile == "" {
		return nil
	}
	saBytes, err := os.ReadFile(s.fcmSAFile)
	if err != nil {
		return err
	}
	var meta struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(saBytes, &meta); err != nil || meta.ProjectID == "" {
		return fmt.Errorf("invalid fcm service account")
	}
	tokBytes, err := os.ReadFile(s.fcmTokensFile)
	if err != nil {
		return err
	}
	var tokens []string
	if err := json.Unmarshal(tokBytes, &tokens); err != nil {
		return err
	}
	creds, err := google.CredentialsFromJSONWithType(ctx, saBytes, google.ServiceAccount, fcmScope)
	if err != nil {
		return err
	}
	oauthTok, err := creds.TokenSource.Token()
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", meta.ProjectID)
	for _, devTok := range tokens {
		if devTok == "" {
			continue
		}
		body, _ := json.Marshal(map[string]interface{}{
			"message": map[string]interface{}{
				"token": devTok,
				"data": map[string]string{
					"type": eventType,
					"id":   node,
				},
				"notification": map[string]string{
					"title": "OzyShield",
					"body":  "Alerta de VM o servicio caído.",
				},
				"android": map[string]interface{}{"priority": "high"},
			},
		})
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+oauthTok.AccessToken)
		resp, err := s.httpClient.Do(req)
		if err == nil {
			resp.Body.Close()
		}
	}
	return nil
}
