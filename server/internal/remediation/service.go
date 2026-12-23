package remediation

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-server/internal/notify"
	"github.com/ozyshield/ozyshield-shared/catalog"
	"github.com/ozyshield/ozyshield-shared/envelope"
)

const (
	// MaxAttemptsPerIncident caps automated remediation attempts before locking to manual.
	MaxAttemptsPerIncident = 3
	// ApprovalTTL is how long a signed approval remains valid.
	ApprovalTTL = 15 * time.Minute
	// EnrollTTL is how long a one-time QR device enrollment token remains valid.
	EnrollTTL = 10 * time.Minute
)

var (
	ErrIncidentNotFound = errors.New("incident not found")
	ErrMaxAttempts      = errors.New("maximum remediation attempts reached")
	ErrTOTPRequired     = errors.New("valid TOTP code required")
	ErrReplayNonce      = errors.New("nonce already used")
	ErrDeviceRevoked    = errors.New("device is revoked or not found")
	ErrIncidentClosed   = errors.New("incident is already closed")
)

// Service orchestrates device enrollment, signed approvals, long-poll action dispatch, and verification.
type Service struct {
	store     db.Store
	diagnoser engine.Diagnoser
	notifier  notify.Notifier
	mu        sync.Mutex
	waiters   map[string][]chan struct{}
}

// NewService creates a remediation Service.
func NewService(store db.Store, diagnoser engine.Diagnoser, notifier notify.Notifier) *Service {
	if notifier == nil {
		notifier = notify.NoopNotifier{}
	}
	return &Service{
		store:     store,
		diagnoser: diagnoser,
		notifier:  notifier,
		waiters:   make(map[string][]chan struct{}),
	}
}

// StartDeviceEnroll issues a single-use 10-minute enrollment token for QR pairing.
func (s *Service) StartDeviceEnroll(ctx context.Context, userID string) (string, time.Time, error) {
	raw, err := auth.RandomToken(24)
	if err != nil {
		return "", time.Time{}, err
	}
	exp := time.Now().UTC().Add(EnrollTTL)
	if err := s.store.SaveEnrollToken(ctx, db.EnrollTokenRecord{
		TokenHash: auth.HashToken(raw),
		UserID:    userID,
		ExpiresAt: exp,
	}); err != nil {
		return "", time.Time{}, err
	}
	return raw, exp, nil
}

// CompleteDeviceEnroll verifies the one-time token, owner TOTP, and ECDSA P-256 public key.
func (s *Service) CompleteDeviceEnroll(ctx context.Context, userID, enrollToken, totpCode, deviceName, pubKeyPEM string) (db.DeviceRecord, error) {
	user, found, err := s.store.GetUserByID(ctx, userID)
	if err != nil || !found {
		return db.DeviceRecord{}, errors.New("user not found")
	}
	if !user.TOTPEnabled || !auth.VerifyTOTP(user.TOTPSecret, totpCode) {
		return db.DeviceRecord{}, ErrTOTPRequired
	}

	rec, ok, err := s.store.ConsumeEnrollToken(ctx, auth.HashToken(enrollToken))
	if err != nil || !ok || rec.UserID != userID {
		return db.DeviceRecord{}, errors.New("invalid or expired enrollment token")
	}

	pub, err := envelope.ParsePublicKeyPEM([]byte(pubKeyPEM))
	if err != nil {
		return db.DeviceRecord{}, fmt.Errorf("invalid public key: %w", err)
	}
	fp, err := envelope.KeyFingerprint(pub)
	if err != nil {
		return db.DeviceRecord{}, err
	}

	devTok, _ := auth.RandomToken(6)
	dev := db.DeviceRecord{
		ID:           "dev_" + devTok,
		UserID:       userID,
		Name:         deviceName,
		PublicKeyPEM: pubKeyPEM,
		Fingerprint:  fp,
		CreatedAt:    time.Now().UTC(),
	}
	if err := s.store.SaveDevice(ctx, dev); err != nil {
		return db.DeviceRecord{}, err
	}
	_ = s.store.AppendAudit(ctx, db.AuditEntry{
		ActorType:  "user",
		ActorID:    userID,
		Event:      "device.enrolled",
		TargetType: "device",
		TargetID:   dev.ID,
		Details:    map[string]string{"fingerprint": fp},
	})
	return dev, nil
}

// SubmitApproval verifies JWT owner, device ECDSA P-256 signature, TOTP (if high risk), nonce, and allowlist.
func (s *Service) SubmitApproval(ctx context.Context, userID string, signed envelope.SignedEnvelope, totpCode string) (db.ActionRecord, error) {
	// Peek device_id by decoding payload first to fetch registered public key
	var preview struct {
		DeviceID string `json:"device_id"`
	}
	rawPayload, err := decodeBase64(signed.PayloadB64)
	if err != nil || json.Unmarshal(rawPayload, &preview) != nil || preview.DeviceID == "" {
		return db.ActionRecord{}, envelope.ErrInvalidEnvelope
	}

	dev, ok, err := s.store.GetDevice(ctx, preview.DeviceID)
	if err != nil || !ok || dev.RevokedAt != nil || dev.UserID != userID {
		return db.ActionRecord{}, ErrDeviceRevoked
	}
	pub, err := envelope.ParsePublicKeyPEM([]byte(dev.PublicKeyPEM))
	if err != nil {
		return db.ActionRecord{}, ErrDeviceRevoked
	}

	env, err := envelope.Verify(signed, "", map[string]*ecdsa.PublicKey{dev.ID: pub}, time.Now().UTC())
	if err != nil {
		return db.ActionRecord{}, err
	}

	inc, found, err := s.store.GetIncident(ctx, env.IncidentID)
	if err != nil || !found {
		return db.ActionRecord{}, ErrIncidentNotFound
	}
	if env.NodeID != inc.NodeID {
		return db.ActionRecord{}, envelope.ErrWrongNode
	}
	if inc.Status == "resolved" || inc.Status == "annulled" || inc.Status == "rejected" {
		return db.ActionRecord{}, ErrIncidentClosed
	}
	if inc.AttemptCount >= MaxAttemptsPerIncident {
		return db.ActionRecord{}, ErrMaxAttempts
	}

	// Verify TOTP for high-risk actions
	totpVerified := false
	if catalog.RequiresTOTP(env.ActionID) {
		user, uFound, uErr := s.store.GetUserByID(ctx, userID)
		if uErr != nil || !uFound || !user.TOTPEnabled || !auth.VerifyTOTP(user.TOTPSecret, totpCode) {
			return db.ActionRecord{}, ErrTOTPRequired
		}
		totpVerified = true
	}

	// Validate action against shared catalog & node allowlist (if reported)
	al := s.nodeAllowlist(ctx, env.NodeID)
	if err := catalog.Validate(env.ActionID, env.Params, al); err != nil {
		return db.ActionRecord{}, err
	}

	// Anti-replay nonce check
	unused, err := s.store.ConsumeNonce(ctx, env.Nonce, env.ExpiresAt)
	if err != nil || !unused {
		return db.ActionRecord{}, ErrReplayNonce
	}

	spec, _ := catalog.GetSpec(env.ActionID)
	actTok, _ := auth.RandomToken(6)
	act := db.ActionRecord{
		ID:            "act_" + actTok,
		IncidentID:    inc.ID,
		NodeID:        env.NodeID,
		ActionID:      env.ActionID,
		Params:        env.Params,
		Risk:          string(spec.Risk),
		SelfImpacting: catalog.IsSelfImpacting(env.ActionID, env.Params, al),
		Status:        "approved",
		PayloadB64:    signed.PayloadB64,
		SigB64:        signed.SigB64,
		CreatedAt:     time.Now().UTC(),
		ExpiresAt:     env.ExpiresAt,
	}
	if err := s.store.CreateAction(ctx, act); err != nil {
		return db.ActionRecord{}, err
	}

	_ = s.store.SaveApproval(ctx, db.ApprovalRecord{
		ID:           env.ApprovalID,
		ActionID:     act.ID,
		IncidentID:   inc.ID,
		DeviceID:     dev.ID,
		UserID:       userID,
		PayloadB64:   signed.PayloadB64,
		SigB64:       signed.SigB64,
		Nonce:        env.Nonce,
		TOTPVerified: totpVerified,
		Decision:     "approved",
		CreatedAt:    time.Now().UTC(),
		ExpiresAt:    env.ExpiresAt,
	})

	inc.Status = "approved"
	inc.AttemptCount++
	_ = s.store.UpdateIncidentDiagnosis(ctx, inc)

	_ = s.store.AppendAudit(ctx, db.AuditEntry{
		ActorType:  "user",
		ActorID:    userID,
		Event:      "remediation.approved",
		TargetType: "action",
		TargetID:   act.ID,
		Details:    map[string]string{"incident_id": inc.ID, "action_id": act.ActionID, "device_id": dev.ID},
	})

	s.wakeNode(env.NodeID)
	return act, nil
}

// WaitForNodeActions performs a long-poll up to waitSec seconds for approved actions targeting nodeID.
func (s *Service) WaitForNodeActions(ctx context.Context, nodeID string, waitSec int) ([]db.ActionRecord, error) {
	if waitSec < 0 {
		waitSec = 0
	}
	if waitSec > 25 {
		waitSec = 25
	}

	if acts, err := s.claimPending(ctx, nodeID); err != nil || len(acts) > 0 || waitSec == 0 {
		return acts, err
	}

	ch := s.registerWaiter(nodeID)
	defer s.unregisterWaiter(nodeID, ch)

	// Re-check after registering to avoid missed wakeup race
	if acts, err := s.claimPending(ctx, nodeID); err != nil || len(acts) > 0 {
		return acts, err
	}

	timer := time.NewTimer(time.Duration(waitSec) * time.Second)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return []db.ActionRecord{}, nil
	case <-ch:
		return s.claimPending(ctx, nodeID)
	}
}

func (s *Service) claimPending(ctx context.Context, nodeID string) ([]db.ActionRecord, error) {
	pending, err := s.store.ListPendingActionsForNode(ctx, nodeID)
	if err != nil || len(pending) == 0 {
		return pending, err
	}
	var claimed []db.ActionRecord
	for _, a := range pending {
		ok, err := s.store.MarkActionExecuting(ctx, a.ID)
		if err == nil && ok {
			a.Status = "executing"
			claimed = append(claimed, a)
		}
	}
	return claimed, nil
}

// RecordActionResult processes execution + post-action verification, updates incident status, and notifies owner.
func (s *Service) RecordActionResult(ctx context.Context, nodeID, actionID string, exitCode int, output string, verified bool, newLogs string) error {
	act, ok, err := s.store.GetAction(ctx, actionID)
	if err != nil || !ok {
		return errors.New("action not found")
	}
	if act.NodeID != nodeID {
		return errors.New("node_id mismatch")
	}

	finalActStatus := "failed"
	incStatus := "remediation_failed"
	pushType := "remediation_failed"
	if exitCode == 0 && verified {
		finalActStatus = "completed"
		incStatus = "resolved"
		pushType = "resolved"
	}

	if err := s.store.CompleteAction(ctx, actionID, finalActStatus, exitCode, output); err != nil {
		return err
	}

	inc, found, err := s.store.GetIncident(ctx, act.IncidentID)
	if err == nil && found {
		inc.Status = incStatus
		if incStatus == "remediation_failed" && inc.AttemptCount < MaxAttemptsPerIncident && s.diagnoser != nil {
			if newLogs != "" {
				inc.ContextLogs = newLogs
			}
			diag, dErr := s.diagnoser.Diagnose(ctx, engine.IncidentContext{
				NodeID:      inc.NodeID,
				Kind:        inc.Kind,
				Resource:    inc.Resource,
				Service:     inc.Service,
				LogLine:     inc.LogLine,
				ContextLogs: inc.ContextLogs,
				Allowlist:   s.nodeAllowlist(ctx, inc.NodeID),
			})
			if dErr == nil {
				inc.Diagnosis = diag.Cause
				inc.Remediation = diag.Evidence
				inc.Plan = diag.Plan
				inc.Verification = diag.Verification
				inc.ProposedAction = diag.ActionID
				inc.ProposedParams = diag.Params
				inc.ManualOnly = diag.ManualOnly
			}
		} else if inc.AttemptCount >= MaxAttemptsPerIncident && incStatus == "remediation_failed" {
			inc.ManualOnly = true
			inc.ProposedAction = nil
		}
		_ = s.store.UpdateIncidentDiagnosis(ctx, inc)
	}

	_ = s.store.AppendAudit(ctx, db.AuditEntry{
		ActorType:  "agent",
		ActorID:    nodeID,
		Event:      "remediation." + finalActStatus,
		TargetType: "action",
		TargetID:   actionID,
		Details:    map[string]string{"incident_id": act.IncidentID, "verified": fmt.Sprintf("%v", verified)},
	})

	if tokens, err := s.store.ListOwnerFCMTokens(ctx); err == nil && len(tokens) > 0 {
		_ = s.notifier.SendEvent(ctx, tokens, pushType, act.IncidentID)
	}
	return nil
}

func (s *Service) nodeAllowlist(ctx context.Context, nodeID string) catalog.NodeAllowlist {
	al := catalog.NodeAllowlist{
		Version:            1,
		Mode:               "dry_run",
		NodeID:             nodeID,
		Containers:         []string{".*"},
		SystemdUnits:       []string{"docker", "tailscaled", "qemu-guest-agent"},
		JournalVacuumSizes: []string{"200M", "500M", "1G"},
		AllowedVMIDs:       []string{"100"},
	}
	node, ok, err := s.store.GetNode(ctx, nodeID)
	if err == nil && ok && len(node.Allowlist) > 0 && string(node.Allowlist) != "{}" {
		var parsed catalog.NodeAllowlist
		if json.Unmarshal(node.Allowlist, &parsed) == nil && parsed.NodeID != "" {
			return parsed
		}
	}
	return al
}

func (s *Service) registerWaiter(nodeID string) chan struct{} {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.waiters[nodeID] = append(s.waiters[nodeID], ch)
	s.mu.Unlock()
	return ch
}

func (s *Service) unregisterWaiter(nodeID string, ch chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.waiters[nodeID]
	for i, w := range list {
		if w == ch {
			s.waiters[nodeID] = append(list[:i], list[i+1:]...)
			break
		}
	}
}

func (s *Service) wakeNode(nodeID string) {
	s.mu.Lock()
	list := s.waiters[nodeID]
	s.waiters[nodeID] = nil
	s.mu.Unlock()
	for _, ch := range list {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
