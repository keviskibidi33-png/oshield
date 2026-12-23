package heartbeat

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/ozyshield/ozyshield-shared/catalog"
)

// DefaultInterval is the periodic heartbeat cadence.
const DefaultInterval = 30 * time.Second

// Payload is sent by the agent to POST /v1/agent/heartbeat.
type Payload struct {
	NodeID        string          `json:"node_id"`
	AgentVersion  string          `json:"agent_version"`
	UptimeSeconds int64           `json:"uptime_seconds"`
	Mode          string          `json:"mode"`
	AllowlistHash string          `json:"allowlist_hash"`
	Allowlist     json.RawMessage `json:"allowlist,omitempty"`
	Telemetry     json.RawMessage `json:"telemetry,omitempty"`
}

// Sender dispatches periodic heartbeats to the central server.
type Sender struct {
	serverURL     string
	clientToken   string
	nodeID        string
	version       string
	mode          string
	allowlistPath string
	startedAt     time.Time
	telemetryFn   func() json.RawMessage
	httpClient    *http.Client
}

// NewSender creates a heartbeat Sender.
func NewSender(serverURL, clientToken, nodeID, version, mode, allowlistPath string) *Sender {
	return &Sender{
		serverURL:     serverURL,
		clientToken:   clientToken,
		nodeID:        nodeID,
		version:       version,
		mode:          mode,
		allowlistPath: allowlistPath,
		startedAt:     time.Now().UTC(),
		httpClient:    &http.Client{Timeout: 10 * time.Second},
	}
}

// SetTelemetryProvider attaches a read-only telemetry callback to each heartbeat.
func (s *Sender) SetTelemetryProvider(fn func() json.RawMessage) {
	s.telemetryFn = fn
}

// Run sends an initial heartbeat immediately and then every interval until ctx is canceled.
func (s *Sender) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultInterval
	}
	if err := s.SendOnce(ctx); err != nil {
		slog.Warn("initial heartbeat failed", "error", err)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.SendOnce(ctx); err != nil {
				slog.Warn("heartbeat failed", "error", err)
			}
		}
	}
}

// SendOnce sends a single heartbeat request.
func (s *Sender) SendOnce(ctx context.Context) error {
	hash := ""
	mode := s.mode
	var allowlistJSON json.RawMessage
	if s.allowlistPath != "" {
		if raw, err := os.ReadFile(s.allowlistPath); err == nil {
			sum := sha256.Sum256(raw)
			hash = hex.EncodeToString(sum[:])
			if parsed, parseErr := catalog.ParseAllowlist(raw); parseErr == nil {
				if parsed.Mode != "" {
					mode = parsed.Mode
				}
				if encoded, encErr := json.Marshal(parsed); encErr == nil {
					allowlistJSON = encoded
				}
			}
		}
	}

	var telemetryJSON json.RawMessage
	if s.telemetryFn != nil {
		telemetryJSON = s.telemetryFn()
	}

	p := Payload{
		NodeID:        s.nodeID,
		AgentVersion:  s.version,
		UptimeSeconds: int64(time.Since(s.startedAt).Seconds()),
		Mode:          mode,
		AllowlistHash: hash,
		Allowlist:     allowlistJSON,
		Telemetry:     telemetryJSON,
	}
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.serverURL+"/v1/agent/heartbeat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.clientToken)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("heartbeat returned status %d", resp.StatusCode)
	}
	return nil
}
