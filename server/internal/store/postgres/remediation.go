package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

// GetNode returns a node by ID.
func (s *Store) GetNode(ctx context.Context, nodeID string) (db.Node, bool, error) {
	var n db.Node
	var svcJSON, allowJSON, telJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT node_id, name, os, platform, cpu_count, services, allowlist, telemetry, agent_version, mode, last_seen
		FROM nodes WHERE node_id = $1
	`, nodeID).Scan(&n.NodeID, &n.Name, &n.OS, &n.Platform, &n.CPUCount, &svcJSON, &allowJSON, &telJSON, &n.AgentVersion, &n.Mode, &n.LastSeen)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, false, nil
	}
	if err != nil {
		return n, false, err
	}
	_ = json.Unmarshal(svcJSON, &n.Services)
	n.Allowlist = allowJSON
	n.Telemetry = decodeNodeTelemetry(telJSON)
	return n, true, nil
}

// GetIncident returns an incident by ID.
func (s *Store) GetIncident(ctx context.Context, id string) (db.Incident, bool, error) {
	var inc db.Incident
	var remJSON, diagObjJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, node_id, fingerprint, kind, resource, log_line, context_logs, service, diagnosis, remediation, diagnosis_obj, status, attempt_count, occurrences, assigned_team, created_at
		FROM incidents WHERE id = $1
	`, id).Scan(&inc.ID, &inc.NodeID, &inc.Fingerprint, &inc.Kind, &inc.Resource, &inc.LogLine, &inc.ContextLogs, &inc.Service, &inc.Diagnosis, &remJSON, &diagObjJSON, &inc.Status, &inc.AttemptCount, &inc.Occurrences, &inc.AssignedTeam, &inc.Timestamp)
	if errors.Is(err, pgx.ErrNoRows) {
		return inc, false, nil
	}
	if err != nil {
		return inc, false, err
	}
	_ = json.Unmarshal(remJSON, &inc.Remediation)
	applyIncidentDiagnosisMeta(&inc, diagObjJSON)
	return inc, true, nil
}

// UpdateIncidentDiagnosis updates diagnosis details, proposed action, status, and attempt count.
func (s *Store) UpdateIncidentDiagnosis(ctx context.Context, inc db.Incident) error {
	remJSON, _ := json.Marshal(inc.Remediation)
	diagObjJSON := encodeIncidentDiagnosisMeta(inc)
	_, err := s.pool.Exec(ctx, `
		UPDATE incidents
		SET diagnosis = $2, remediation = $3, diagnosis_obj = $4, status = $5, attempt_count = $6, updated_at = NOW()
		WHERE id = $1
	`, inc.ID, inc.Diagnosis, remJSON, diagObjJSON, inc.Status, inc.AttemptCount)
	return err
}

// SaveEnrollToken stores a single-use device enrollment token.
func (s *Store) SaveEnrollToken(ctx context.Context, rec db.EnrollTokenRecord) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO device_enroll_tokens (token_hash, user_id, expires_at) VALUES ($1,$2,$3)`, rec.TokenHash, rec.UserID, rec.ExpiresAt)
	return err
}

// ConsumeEnrollToken atomically consumes a valid enrollment token.
func (s *Store) ConsumeEnrollToken(ctx context.Context, tokenHash string) (db.EnrollTokenRecord, bool, error) {
	var rec db.EnrollTokenRecord
	err := s.pool.QueryRow(ctx, `
		UPDATE device_enroll_tokens SET used_at = NOW()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > NOW()
		RETURNING token_hash, user_id, expires_at, used_at
	`, tokenHash).Scan(&rec.TokenHash, &rec.UserID, &rec.ExpiresAt, &rec.UsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return rec, false, nil
	}
	return rec, err == nil, err
}

// SaveDevice persists a trusted mobile device.
func (s *Store) SaveDevice(ctx context.Context, dev db.DeviceRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO devices (id, user_id, name, public_key_pem, fingerprint)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, public_key_pem = EXCLUDED.public_key_pem, fingerprint = EXCLUDED.fingerprint, revoked_at = NULL
	`, dev.ID, dev.UserID, dev.Name, dev.PublicKeyPEM, dev.Fingerprint)
	return err
}

// GetDevice returns a device by ID.
func (s *Store) GetDevice(ctx context.Context, deviceID string) (db.DeviceRecord, bool, error) {
	var d db.DeviceRecord
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, name, public_key_pem, fingerprint, created_at, revoked_at
		FROM devices WHERE id = $1
	`, deviceID).Scan(&d.ID, &d.UserID, &d.Name, &d.PublicKeyPEM, &d.Fingerprint, &d.CreatedAt, &d.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, false, nil
	}
	return d, err == nil, err
}

// ListDevices returns devices owned by userID enriched with signature usage.
func (s *Store) ListDevices(ctx context.Context, userID string) ([]db.DeviceRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT d.id, d.user_id, d.name, d.public_key_pem, d.fingerprint, d.created_at, d.revoked_at,
		       COUNT(a.id) FILTER (WHERE a.decision = 'approved') AS approval_count,
		       MAX(a.created_at) AS last_used_at
		FROM devices d
		LEFT JOIN approvals a ON a.device_id = d.id
		WHERE d.user_id = $1
		GROUP BY d.id
		ORDER BY d.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.DeviceRecord
	for rows.Next() {
		var d db.DeviceRecord
		var approvalCount int64
		if err := rows.Scan(&d.ID, &d.UserID, &d.Name, &d.PublicKeyPEM, &d.Fingerprint, &d.CreatedAt, &d.RevokedAt, &approvalCount, &d.LastUsedAt); err != nil {
			return nil, err
		}
		d.ApprovalCount = int(approvalCount)
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevokeDevice marks a device as revoked.
func (s *Store) RevokeDevice(ctx context.Context, deviceID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE devices SET revoked_at = NOW() WHERE id = $1`, deviceID)
	return err
}

// SaveFCMToken upserts a mobile FCM push token.
func (s *Store) SaveFCMToken(ctx context.Context, userID, deviceID, fcmToken string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO fcm_tokens (token, user_id, device_id, updated_at)
		VALUES ($1,$2,$3,NOW())
		ON CONFLICT (token) DO UPDATE SET user_id = EXCLUDED.user_id, device_id = EXCLUDED.device_id, updated_at = NOW()
	`, fcmToken, userID, deviceID)
	return err
}

// ListOwnerFCMTokens returns all FCM tokens for owner accounts.
func (s *Store) ListOwnerFCMTokens(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT f.token FROM fcm_tokens f
		JOIN users u ON u.id = f.user_id
		WHERE u.role = 'owner'
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateAction stores an approved remediation action.
func (s *Store) CreateAction(ctx context.Context, act db.ActionRecord) error {
	paramsJSON, _ := json.Marshal(act.Params)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO actions (id, incident_id, node_id, action_id, params, risk, self_impacting, status, payload_b64, sig_b64, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, act.ID, act.IncidentID, act.NodeID, act.ActionID, paramsJSON, act.Risk, act.SelfImpacting, act.Status, act.PayloadB64, act.SigB64, act.ExpiresAt)
	return err
}

// GetAction returns an action by ID.
func (s *Store) GetAction(ctx context.Context, id string) (db.ActionRecord, bool, error) {
	var a db.ActionRecord
	var paramsJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, incident_id, node_id, action_id, params, risk, self_impacting, status, payload_b64, sig_b64, exit_code, output, created_at, expires_at, completed_at
		FROM actions WHERE id = $1
	`, id).Scan(&a.ID, &a.IncidentID, &a.NodeID, &a.ActionID, &paramsJSON, &a.Risk, &a.SelfImpacting, &a.Status, &a.PayloadB64, &a.SigB64, &a.ExitCode, &a.Output, &a.CreatedAt, &a.ExpiresAt, &a.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	_ = json.Unmarshal(paramsJSON, &a.Params)
	return a, true, nil
}

// ListActions returns recent remediation actions ordered newest first.
func (s *Store) ListActions(ctx context.Context, limit int) ([]db.ActionRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, node_id, action_id, params, risk, self_impacting, status, exit_code, output, created_at, expires_at, completed_at
		FROM actions
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.ActionRecord
	for rows.Next() {
		var a db.ActionRecord
		var paramsJSON []byte
		if err := rows.Scan(&a.ID, &a.IncidentID, &a.NodeID, &a.ActionID, &paramsJSON, &a.Risk, &a.SelfImpacting, &a.Status, &a.ExitCode, &a.Output, &a.CreatedAt, &a.ExpiresAt, &a.CompletedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(paramsJSON, &a.Params)
		out = append(out, a)
	}
	return out, rows.Err()
}

// CancelAction cancels an action that has not been claimed by the agent yet.
func (s *Store) CancelAction(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE actions
		SET status = 'cancelled', completed_at = NOW()
		WHERE id = $1 AND status = 'approved'
	`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ListPendingActionsForNode returns non-expired approved actions awaiting execution.
func (s *Store) ListPendingActionsForNode(ctx context.Context, nodeID string) ([]db.ActionRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, incident_id, node_id, action_id, params, risk, self_impacting, status, payload_b64, sig_b64, created_at, expires_at
		FROM actions
		WHERE node_id = $1 AND status = 'approved' AND expires_at > NOW()
		ORDER BY created_at ASC
	`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.ActionRecord
	for rows.Next() {
		var a db.ActionRecord
		var paramsJSON []byte
		if err := rows.Scan(&a.ID, &a.IncidentID, &a.NodeID, &a.ActionID, &paramsJSON, &a.Risk, &a.SelfImpacting, &a.Status, &a.PayloadB64, &a.SigB64, &a.CreatedAt, &a.ExpiresAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(paramsJSON, &a.Params)
		out = append(out, a)
	}
	return out, rows.Err()
}

// MarkActionExecuting transitions an approved action to executing.
func (s *Store) MarkActionExecuting(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE actions SET status = 'executing' WHERE id = $1 AND status = 'approved'`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// CompleteAction records execution result.
func (s *Store) CompleteAction(ctx context.Context, id string, status string, exitCode int, output string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE actions SET status = $2, exit_code = $3, output = $4, completed_at = NOW()
		WHERE id = $1
	`, id, status, exitCode, output)
	return err
}

// SaveApproval persists a signed human approval or rejection record.
func (s *Store) SaveApproval(ctx context.Context, apr db.ApprovalRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO approvals (id, action_id, incident_id, device_id, user_id, payload_b64, sig_b64, nonce, totp_verified, decision, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, apr.ID, apr.ActionID, apr.IncidentID, apr.DeviceID, apr.UserID, apr.PayloadB64, apr.SigB64, apr.Nonce, apr.TOTPVerified, apr.Decision, apr.ExpiresAt)
	return err
}

// ConsumeNonce inserts a nonce if not already present, returning false on replay.
func (s *Store) ConsumeNonce(ctx context.Context, nonce string, expiresAt time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `INSERT INTO nonces (nonce, expires_at) VALUES ($1,$2) ON CONFLICT (nonce) DO NOTHING`, nonce, expiresAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
