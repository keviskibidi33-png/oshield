package db

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

// GetNode returns a node by ID.
func (ms *MemoryStore) GetNode(_ context.Context, nodeID string) (Node, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	n, ok := ms.nodes[nodeID]
	return n, ok, nil
}

// GetIncident returns an incident by ID.
func (ms *MemoryStore) GetIncident(_ context.Context, id string) (Incident, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	for _, inc := range ms.incidents {
		if inc.ID == id {
			return inc, true, nil
		}
	}
	return Incident{}, false, nil
}

// UpdateIncidentDiagnosis updates diagnosis fields, proposed action, status, and attempt count.
func (ms *MemoryStore) UpdateIncidentDiagnosis(_ context.Context, inc Incident) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	for i := range ms.incidents {
		if ms.incidents[i].ID == inc.ID {
			ms.incidents[i].Diagnosis = inc.Diagnosis
			ms.incidents[i].Remediation = inc.Remediation
			ms.incidents[i].Plan = inc.Plan
			ms.incidents[i].Verification = inc.Verification
			ms.incidents[i].ProposedAction = inc.ProposedAction
			ms.incidents[i].ProposedParams = inc.ProposedParams
			ms.incidents[i].ManualOnly = inc.ManualOnly
			ms.incidents[i].Status = inc.Status
			ms.incidents[i].AttemptCount = inc.AttemptCount
			return nil
		}
	}
	return errors.New("incident not found")
}

// SaveEnrollToken stores a single-use device enrollment token.
func (ms *MemoryStore) SaveEnrollToken(_ context.Context, rec EnrollTokenRecord) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	ms.enrollTokens[rec.TokenHash] = rec
	return nil
}

// ConsumeEnrollToken atomically marks a valid enrollment token as used.
func (ms *MemoryStore) ConsumeEnrollToken(_ context.Context, tokenHash string) (EnrollTokenRecord, bool, error) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	rec, ok := ms.enrollTokens[tokenHash]
	if !ok || rec.UsedAt != nil || time.Now().UTC().After(rec.ExpiresAt) {
		return EnrollTokenRecord{}, false, nil
	}
	now := time.Now().UTC()
	rec.UsedAt = &now
	ms.enrollTokens[tokenHash] = rec
	return rec, true, nil
}

// SaveDevice persists a trusted mobile device.
func (ms *MemoryStore) SaveDevice(_ context.Context, dev DeviceRecord) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if dev.CreatedAt.IsZero() {
		dev.CreatedAt = time.Now().UTC()
	}
	ms.devices[dev.ID] = dev
	return nil
}

// GetDevice returns a registered device by ID.
func (ms *MemoryStore) GetDevice(_ context.Context, deviceID string) (DeviceRecord, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	d, ok := ms.devices[deviceID]
	return d, ok, nil
}

// ListDevices returns devices owned by userID enriched with signature usage.
func (ms *MemoryStore) ListDevices(_ context.Context, userID string) ([]DeviceRecord, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	out := make([]DeviceRecord, 0, len(ms.devices))
	for _, d := range ms.devices {
		if d.UserID != userID {
			continue
		}
		for _, a := range ms.approvals {
			if a.DeviceID != d.ID || a.Decision != "approved" {
				continue
			}
			d.ApprovalCount++
			created := a.CreatedAt
			if d.LastUsedAt == nil || created.After(*d.LastUsedAt) {
				d.LastUsedAt = &created
			}
		}
		out = append(out, d)
	}
	return out, nil
}

// RevokeDevice marks a device as revoked.
func (ms *MemoryStore) RevokeDevice(_ context.Context, deviceID string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	d, ok := ms.devices[deviceID]
	if !ok {
		return errors.New("device not found")
	}
	now := time.Now().UTC()
	d.RevokedAt = &now
	ms.devices[deviceID] = d
	return nil
}

// SaveFCMToken registers or updates an FCM device token.
func (ms *MemoryStore) SaveFCMToken(_ context.Context, userID, _ string, fcmToken string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	ms.fcmTokens[fcmToken] = userID
	return nil
}

// ListOwnerFCMTokens returns all FCM tokens belonging to owner accounts.
func (ms *MemoryStore) ListOwnerFCMTokens(_ context.Context) ([]string, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	var out []string
	for tok, uid := range ms.fcmTokens {
		if u, ok := ms.users[uid]; ok && u.Role == "owner" {
			out = append(out, tok)
		}
	}
	return out, nil
}

// CreateAction stores a new remediation action.
func (ms *MemoryStore) CreateAction(_ context.Context, act ActionRecord) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if act.CreatedAt.IsZero() {
		act.CreatedAt = time.Now().UTC()
	}
	ms.actions[act.ID] = act
	return nil
}

// GetAction returns an action by ID.
func (ms *MemoryStore) GetAction(_ context.Context, id string) (ActionRecord, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	a, ok := ms.actions[id]
	return a, ok, nil
}

// ListActions returns recent actions ordered by creation time descending.
func (ms *MemoryStore) ListActions(_ context.Context, limit int) ([]ActionRecord, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	out := make([]ActionRecord, 0, len(ms.actions))
	for _, a := range ms.actions {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// CancelAction cancels an action that has not been picked up by the agent yet.
func (ms *MemoryStore) CancelAction(_ context.Context, id string) (bool, error) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	a, ok := ms.actions[id]
	if !ok {
		return false, errors.New("action not found")
	}
	if a.Status != "approved" {
		return false, nil
	}
	now := time.Now().UTC()
	a.Status = "cancelled"
	a.CompletedAt = &now
	ms.actions[id] = a
	return true, nil
}

// ListPendingActionsForNode returns non-expired approved actions awaiting execution by nodeID.
func (ms *MemoryStore) ListPendingActionsForNode(_ context.Context, nodeID string) ([]ActionRecord, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	now := time.Now().UTC()
	var out []ActionRecord
	for _, a := range ms.actions {
		if a.NodeID == nodeID && a.Status == "approved" && now.Before(a.ExpiresAt) {
			out = append(out, a)
		}
	}
	return out, nil
}

// MarkActionExecuting transitions an approved action to executing.
func (ms *MemoryStore) MarkActionExecuting(_ context.Context, id string) (bool, error) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	a, ok := ms.actions[id]
	if !ok || a.Status != "approved" {
		return false, nil
	}
	a.Status = "executing"
	ms.actions[id] = a
	return true, nil
}

// CompleteAction records execution exit code, output, and final status.
func (ms *MemoryStore) CompleteAction(_ context.Context, id string, status string, exitCode int, output string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	a, ok := ms.actions[id]
	if !ok {
		return errors.New("action not found")
	}
	now := time.Now().UTC()
	a.Status = status
	a.ExitCode = &exitCode
	a.Output = output
	a.CompletedAt = &now
	ms.actions[id] = a
	return nil
}

// SaveApproval stores an approval/rejection record.
func (ms *MemoryStore) SaveApproval(_ context.Context, apr ApprovalRecord) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	ms.approvals[apr.ID] = apr
	return nil
}

// ConsumeNonce records a nonce if unseen, returning false if already used.
func (ms *MemoryStore) ConsumeNonce(_ context.Context, nonce string, expiresAt time.Time) (bool, error) {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if exp, exists := ms.nonces[nonce]; exists && time.Now().UTC().Before(exp) {
		return false, nil
	}
	ms.nonces[nonce] = expiresAt
	return true, nil
}

// Keep unused encoding/json import satisfied when TouchNodeHeartbeat stores allowlist later.
var _ = json.RawMessage(nil)
