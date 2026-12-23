package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-agent/internal/collect"
	"github.com/ozyshield/ozyshield-agent/internal/executor"
	"github.com/ozyshield/ozyshield-agent/internal/trust"
	"github.com/ozyshield/ozyshield-shared/envelope"
)

// PulledAction matches the action payload returned by GET /v1/agent/actions.
type PulledAction struct {
	ID         string            `json:"id"`
	IncidentID string            `json:"incident_id"`
	NodeID     string            `json:"node_id"`
	ActionID   string            `json:"action_id"`
	Params     map[string]string `json:"params"`
	PayloadB64 string            `json:"payload_b64"`
	SigB64     string            `json:"sig_b64"`
}

// ExecFunc invokes ozy-exec (via sudo in production) and returns its parsed Result.
type ExecFunc func(ctx context.Context, signed envelope.SignedEnvelope) (executor.Result, error)

// Puller long-polls the central server for approved actions, verifies signatures locally,
// executes via ozy-exec, verifies health, and reports the result.
type Puller struct {
	serverURL      string
	clientToken    string
	nodeID         string
	trustedKeysDir string
	httpClient     *http.Client
	execFn         ExecFunc
	verifier       *Verifier
	collector      *collect.Collector
}

// NewPuller creates a Puller using sudo /usr/local/bin/ozy-exec.
func NewPuller(serverURL, clientToken, nodeID, trustedKeysDir, dockerProxyURL string) *Puller {
	return &Puller{
		serverURL:      strings.TrimRight(serverURL, "/"),
		clientToken:    clientToken,
		nodeID:         nodeID,
		trustedKeysDir: trustedKeysDir,
		httpClient:     &http.Client{Timeout: 35 * time.Second},
		execFn:         sudoOzyExec,
		verifier:       NewVerifier(dockerProxyURL),
		collector:      collect.NewCollector(dockerProxyURL),
	}
}

func sudoOzyExec(ctx context.Context, signed envelope.SignedEnvelope) (executor.Result, error) {
	inBytes, err := json.Marshal(signed)
	if err != nil {
		return executor.Result{ExitCode: 1}, err
	}
	cmd := exec.CommandContext(ctx, "sudo", "/usr/local/bin/ozy-exec")
	cmd.Stdin = bytes.NewReader(inBytes)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	var res executor.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		res.ExitCode = 1
		res.Output = stderr.String()
	}
	return res, runErr
}

// Run continuously long-polls for approved actions until ctx is canceled.
func (p *Puller) Run(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		if err := p.PollOnce(ctx, 25); err != nil && ctx.Err() == nil {
			slog.Warn("action pull failed", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}
}

// PollOnce performs one long-poll cycle and processes any returned actions.
func (p *Puller) PollOnce(ctx context.Context, waitSec int) error {
	url := fmt.Sprintf("%s/v1/agent/actions?wait=%d", p.serverURL, waitSec)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.clientToken)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("poll returned status %d", resp.StatusCode)
	}

	var body struct {
		Actions []PulledAction `json:"actions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return err
	}

	for _, act := range body.Actions {
		p.handleAction(ctx, act)
	}
	return nil
}

func (p *Puller) handleAction(ctx context.Context, act PulledAction) {
	signed := envelope.SignedEnvelope{
		PayloadB64: act.PayloadB64,
		SigB64:     act.SigB64,
	}

	// Pre-verify cryptographic signature against locally pinned keys before even invoking sudo
	keys, err := trust.LoadTrustedKeys(p.trustedKeysDir)
	if err != nil {
		_ = p.reportResult(ctx, act.ID, 1, "failed to load trusted keys", false, "")
		return
	}
	env, err := envelope.Verify(signed, p.nodeID, keys, time.Now().UTC())
	if err != nil {
		slog.Warn("rejected untrusted or invalid action envelope", "action_id", act.ID, "error", err)
		_ = p.reportResult(ctx, act.ID, 1, "signature verification failed: "+err.Error(), false, "")
		return
	}

	preDisk := p.verifier.CaptureDiskState(env.ActionID)
	res, execErr := p.execFn(ctx, signed)
	if execErr != nil && res.ExitCode == 0 {
		res.ExitCode = 1
	}

	verified := false
	newLogs := ""
	if res.ExitCode == 0 {
		if res.DryRun {
			verified = true
		} else if isDiskCleanupAction(env.ActionID) {
			verified = p.verifier.VerifyDiskRecovery(ctx, env.ActionID, preDisk)
		} else {
			verified = p.verifier.VerifyHealth(ctx, env.ActionID, env.Params)
		}
	}
	if !verified && p.collector != nil && strings.HasPrefix(env.ActionID, "docker.") {
		newLogs = p.collector.DockerLogs(ctx, env.Params["container"])
	}

	_ = p.reportResult(ctx, act.ID, res.ExitCode, res.Output, verified, newLogs)
}

func (p *Puller) reportResult(ctx context.Context, actionID string, exitCode int, output string, verified bool, newLogs string) error {
	payload, _ := json.Marshal(map[string]interface{}{
		"exit_code": exitCode,
		"output":    output,
		"verified":  verified,
		"new_logs":  newLogs,
	})
	url := fmt.Sprintf("%s/v1/agent/actions/%s/result", p.serverURL, actionID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.clientToken)

	c := &http.Client{Timeout: 10 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}
