package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/migrations"
	"github.com/pressly/goose/v3"
)

// Store implements db.Store backed by PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// incidentDiagnosisMeta is the JSON shape persisted in incidents.diagnosis_obj.
// It matches the public Incident JSON contract (plan/proposed_action/proposed_params/manual_only).
type incidentDiagnosisMeta struct {
	Plan           []string          `json:"plan,omitempty"`
	Verification   string            `json:"verification,omitempty"`
	ProposedAction *string           `json:"proposed_action"`
	ProposedParams map[string]string `json:"proposed_params"`
	ManualOnly     bool              `json:"manual_only"`
}

func encodeIncidentDiagnosisMeta(inc db.Incident) []byte {
	raw, err := json.Marshal(incidentDiagnosisMeta{
		Plan:           inc.Plan,
		Verification:   inc.Verification,
		ProposedAction: inc.ProposedAction,
		ProposedParams: inc.ProposedParams,
		ManualOnly:     inc.ManualOnly,
	})
	if err != nil {
		return []byte("{}")
	}
	return raw
}

func applyIncidentDiagnosisMeta(inc *db.Incident, raw []byte) {
	if inc == nil || len(raw) == 0 || string(raw) == "null" {
		return
	}
	// Accept legacy keys written by older builds as a read-only fallback.
	var meta struct {
		Plan           []string          `json:"plan"`
		Verification   string            `json:"verification"`
		ProposedAction *string           `json:"proposed_action"`
		ProposedParams map[string]string `json:"proposed_params"`
		ActionID       *string           `json:"action_id"`
		Params         map[string]string `json:"params"`
		ManualOnly     bool              `json:"manual_only"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return
	}
	if meta.ProposedAction == nil {
		meta.ProposedAction = meta.ActionID
	}
	if meta.ProposedParams == nil {
		meta.ProposedParams = meta.Params
	}
	inc.Plan = meta.Plan
	inc.Verification = meta.Verification
	inc.ProposedAction = meta.ProposedAction
	inc.ProposedParams = meta.ProposedParams
	inc.ManualOnly = meta.ManualOnly
}

// Open connects to PostgreSQL, runs embedded versioned migrations, and returns a Store.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("pgxpool.New: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		pool.Close()
		return nil, fmt.Errorf("goose dialect: %w", err)
	}
	if err := goose.Up(sqlDB, "."); err != nil {
		pool.Close()
		return nil, fmt.Errorf("goose up: %w", err)
	}

	return &Store{pool: pool}, nil
}

// Close releases the underlying PostgreSQL connection pool.
func (s *Store) Close() {
	if s.pool != nil {
		s.pool.Close()
	}
}

// RegisterNode upserts node metadata and updates last_seen.
func (s *Store) RegisterNode(node db.Node) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if node.Name == "" {
		node.Name = node.NodeID
	}
	svcJSON, err := json.Marshal(node.Services)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO nodes (node_id, name, os, platform, cpu_count, services, agent_version, mode, last_seen)
		VALUES ($1, $2, $3, $4, $5, $6, $7, COALESCE(NULLIF($8, ''), 'dry_run'), NOW())
		ON CONFLICT (node_id) DO UPDATE SET
			name = EXCLUDED.name,
			os = EXCLUDED.os,
			platform = EXCLUDED.platform,
			cpu_count = EXCLUDED.cpu_count,
			services = EXCLUDED.services,
			agent_version = COALESCE(NULLIF(EXCLUDED.agent_version, ''), nodes.agent_version),
			mode = COALESCE(NULLIF(EXCLUDED.mode, ''), nodes.mode),
			last_seen = NOW()
	`, node.NodeID, node.Name, node.OS, node.Platform, node.CPUCount, svcJSON, node.AgentVersion, node.Mode)
	return err
}

// ListNodes returns all registered nodes ordered by last_seen descending.
func (s *Store) ListNodes() ([]db.Node, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := s.pool.Query(ctx, `
		SELECT node_id, name, os, platform, cpu_count, services, allowlist, telemetry, agent_version, mode, last_seen
		FROM nodes ORDER BY last_seen DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []db.Node
	for rows.Next() {
		var n db.Node
		var svcJSON, allowJSON, telJSON []byte
		if err := rows.Scan(&n.NodeID, &n.Name, &n.OS, &n.Platform, &n.CPUCount, &svcJSON, &allowJSON, &telJSON, &n.AgentVersion, &n.Mode, &n.LastSeen); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(svcJSON, &n.Services)
		n.Allowlist = allowJSON
		n.Telemetry = decodeNodeTelemetry(telJSON)
		out = append(out, n)
	}
	return out, rows.Err()
}

// AddIncident persists a new incident record.
func (s *Store) AddIncident(inc db.Incident) (db.Incident, error) {
	if inc.ID == "" {
		return inc, errors.New("incident ID cannot be empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if inc.Timestamp.IsZero() {
		inc.Timestamp = time.Now().UTC()
	}
	if inc.Kind == "" {
		inc.Kind = "log"
	}
	if inc.Occurrences <= 0 {
		inc.Occurrences = 1
	}
	remJSON, err := json.Marshal(inc.Remediation)
	if err != nil {
		return inc, err
	}
	diagObjJSON := encodeIncidentDiagnosisMeta(inc)
	_, err = s.pool.Exec(ctx, `
		INSERT INTO incidents (id, node_id, fingerprint, kind, resource, log_line, context_logs, service, diagnosis, diagnosis_obj, remediation, status, attempt_count, occurrences, assigned_team, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$16)
	`, inc.ID, inc.NodeID, inc.Fingerprint, inc.Kind, inc.Resource, inc.LogLine, inc.ContextLogs, inc.Service, inc.Diagnosis, diagObjJSON, remJSON, inc.Status, inc.AttemptCount, inc.Occurrences, inc.AssignedTeam, inc.Timestamp)
	return inc, err
}

// ListIncidents returns incidents ordered newest first.
func (s *Store) ListIncidents() ([]db.Incident, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := s.pool.Query(ctx, `
		SELECT id, node_id, fingerprint, kind, resource, log_line, context_logs, service, diagnosis, diagnosis_obj, remediation, status, attempt_count, occurrences, assigned_team, created_at
		FROM incidents ORDER BY created_at DESC LIMIT 500
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []db.Incident
	for rows.Next() {
		var inc db.Incident
		var diagObjJSON []byte
		var remJSON []byte
		if err := rows.Scan(&inc.ID, &inc.NodeID, &inc.Fingerprint, &inc.Kind, &inc.Resource, &inc.LogLine, &inc.ContextLogs, &inc.Service, &inc.Diagnosis, &diagObjJSON, &remJSON, &inc.Status, &inc.AttemptCount, &inc.Occurrences, &inc.AssignedTeam, &inc.Timestamp); err != nil {
			return nil, err
		}
		applyIncidentDiagnosisMeta(&inc, diagObjJSON)
		_ = json.Unmarshal(remJSON, &inc.Remediation)
		out = append(out, inc)
	}
	return out, rows.Err()
}

// UpdateIncident changes the status of an incident.
func (s *Store) UpdateIncident(id string, status string) (db.Incident, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var inc db.Incident
	var diagObjJSON []byte
	var remJSON []byte
	err := s.pool.QueryRow(ctx, `
		UPDATE incidents SET status = $2, updated_at = NOW()
		WHERE id = $1
		RETURNING id, node_id, fingerprint, kind, resource, log_line, context_logs, service, diagnosis, diagnosis_obj, remediation, status, attempt_count, occurrences, assigned_team, created_at
	`, id, status).Scan(&inc.ID, &inc.NodeID, &inc.Fingerprint, &inc.Kind, &inc.Resource, &inc.LogLine, &inc.ContextLogs, &inc.Service, &inc.Diagnosis, &diagObjJSON, &remJSON, &inc.Status, &inc.AttemptCount, &inc.Occurrences, &inc.AssignedTeam, &inc.Timestamp)
	if errors.Is(err, pgx.ErrNoRows) {
		return inc, errors.New("incident not found")
	}
	applyIncidentDiagnosisMeta(&inc, diagObjJSON)
	_ = json.Unmarshal(remJSON, &inc.Remediation)
	return inc, err
}

// UpdateIncidentTeam assigns an incident to a team.
func (s *Store) UpdateIncidentTeam(id string, team string) (db.Incident, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var inc db.Incident
	var diagObjJSON []byte
	var remJSON []byte
	err := s.pool.QueryRow(ctx, `
		UPDATE incidents
		SET assigned_team = $2,
		    status = CASE WHEN status = 'critical' THEN 'acknowledged' ELSE status END,
		    updated_at = NOW()
		WHERE id = $1
		RETURNING id, node_id, fingerprint, kind, resource, log_line, context_logs, service, diagnosis, diagnosis_obj, remediation, status, attempt_count, occurrences, assigned_team, created_at
	`, id, team).Scan(&inc.ID, &inc.NodeID, &inc.Fingerprint, &inc.Kind, &inc.Resource, &inc.LogLine, &inc.ContextLogs, &inc.Service, &inc.Diagnosis, &diagObjJSON, &remJSON, &inc.Status, &inc.AttemptCount, &inc.Occurrences, &inc.AssignedTeam, &inc.Timestamp)
	if errors.Is(err, pgx.ErrNoRows) {
		return inc, errors.New("incident not found")
	}
	applyIncidentDiagnosisMeta(&inc, diagObjJSON)
	_ = json.Unmarshal(remJSON, &inc.Remediation)
	return inc, err
}

// ClearAll is a no-op in production PostgreSQL to prevent accidental data loss.
func (s *Store) ClearAll() error {
	return errors.New("ClearAll is disabled on PostgreSQL store")
}

// UpsertUser inserts or updates a user account.
func (s *Store) UpsertUser(ctx context.Context, u db.UserRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id, name, email, password_hash, role, totp_secret, totp_pending_secret, totp_enabled, avatar)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			email = EXCLUDED.email,
			password_hash = EXCLUDED.password_hash,
			role = EXCLUDED.role,
			totp_secret = EXCLUDED.totp_secret,
			totp_pending_secret = EXCLUDED.totp_pending_secret,
			totp_enabled = EXCLUDED.totp_enabled,
			avatar = EXCLUDED.avatar,
			updated_at = NOW()
	`, u.ID, u.Name, u.Email, u.PasswordHash, u.Role, u.TOTPSecret, u.TOTPPendingSecret, u.TOTPEnabled, u.Avatar)
	return err
}

// GetUserByID retrieves a user by ID.
func (s *Store) GetUserByID(ctx context.Context, id string) (db.UserRecord, bool, error) {
	return s.scanUser(ctx, `SELECT id, name, email, password_hash, role, totp_secret, totp_pending_secret, totp_enabled, avatar, created_at FROM users WHERE id = $1`, id)
}

// GetUserByEmail retrieves a user by email.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (db.UserRecord, bool, error) {
	return s.scanUser(ctx, `SELECT id, name, email, password_hash, role, totp_secret, totp_pending_secret, totp_enabled, avatar, created_at FROM users WHERE email = $1`, email)
}

func (s *Store) scanUser(ctx context.Context, query, arg string) (db.UserRecord, bool, error) {
	var u db.UserRecord
	err := s.pool.QueryRow(ctx, query, arg).Scan(&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Role, &u.TOTPSecret, &u.TOTPPendingSecret, &u.TOTPEnabled, &u.Avatar, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, false, nil
	}
	return u, err == nil, err
}

// ListUsers returns all users without password hashes.
func (s *Store) ListUsers(ctx context.Context) ([]db.UserRecord, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, email, role, totp_enabled, avatar, created_at FROM users ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.UserRecord
	for rows.Next() {
		var u db.UserRecord
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.TOTPEnabled, &u.Avatar, &u.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// DeleteUser removes a non-owner user.
func (s *Store) DeleteUser(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1 AND role <> 'owner'`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SaveRefreshToken stores a refresh token hash.
func (s *Store) SaveRefreshToken(ctx context.Context, rec db.RefreshTokenRecord) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO refresh_tokens (token_hash, user_id, expires_at) VALUES ($1,$2,$3)`, rec.TokenHash, rec.UserID, rec.ExpiresAt)
	return err
}

// GetRefreshToken retrieves a refresh token by hash.
func (s *Store) GetRefreshToken(ctx context.Context, tokenHash string) (db.RefreshTokenRecord, bool, error) {
	var rec db.RefreshTokenRecord
	err := s.pool.QueryRow(ctx, `SELECT token_hash, user_id, expires_at, revoked_at FROM refresh_tokens WHERE token_hash = $1`, tokenHash).
		Scan(&rec.TokenHash, &rec.UserID, &rec.ExpiresAt, &rec.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return rec, false, nil
	}
	return rec, err == nil, err
}

// RevokeRefreshToken marks a refresh token as revoked.
func (s *Store) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	return err
}

// UpsertNodeToken registers or replaces a node's agent token hash.
func (s *Store) UpsertNodeToken(ctx context.Context, rec db.NodeTokenRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO node_tokens (token_hash, node_id, label)
		VALUES ($1,$2,$3)
		ON CONFLICT (node_id) DO UPDATE SET
			token_hash = EXCLUDED.token_hash,
			label = EXCLUDED.label,
			revoked_at = NULL,
			created_at = NOW()
	`, rec.TokenHash, rec.NodeID, rec.Label)
	return err
}

// ValidateAgentToken checks whether tokenHash matches an active node token.
func (s *Store) ValidateAgentToken(ctx context.Context, tokenHash string) (string, bool) {
	var nodeID string
	err := s.pool.QueryRow(ctx, `SELECT node_id FROM node_tokens WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash).Scan(&nodeID)
	return nodeID, err == nil && nodeID != ""
}

// TouchNodeHeartbeat updates a node's last_seen, version, mode and reported allowlist.
func (s *Store) TouchNodeHeartbeat(ctx context.Context, nodeID, version, mode string, allowlistJSON []byte) error {
	if len(allowlistJSON) == 0 {
		allowlistJSON = []byte("{}")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO nodes (node_id, name, agent_version, mode, allowlist, last_seen)
		VALUES ($1, $1, $2, COALESCE(NULLIF($3, ''), 'dry_run'), $4::jsonb, NOW())
		ON CONFLICT (node_id) DO UPDATE SET
			agent_version = COALESCE(NULLIF(EXCLUDED.agent_version, ''), nodes.agent_version),
			mode = COALESCE(NULLIF(EXCLUDED.mode, ''), nodes.mode),
			allowlist = CASE WHEN EXCLUDED.allowlist = '{}'::jsonb THEN nodes.allowlist ELSE EXCLUDED.allowlist END,
			last_seen = NOW()
	`, nodeID, version, mode, string(allowlistJSON))
	return err
}

// UpdateNodeTelemetry persists the latest normalized read-only node telemetry.
func (s *Store) UpdateNodeTelemetry(ctx context.Context, nodeID string, telemetry db.NodeTelemetry) error {
	raw, err := json.Marshal(db.NormalizeNodeTelemetry(telemetry))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE nodes SET telemetry = $2::jsonb WHERE node_id = $1`, nodeID, string(raw))
	return err
}

func decodeNodeTelemetry(raw []byte) *db.NodeTelemetry {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == "null" {
		return nil
	}
	var tel db.NodeTelemetry
	if err := json.Unmarshal(raw, &tel); err != nil {
		return nil
	}
	if tel.CollectedAt.IsZero() {
		return nil
	}
	normalized := db.NormalizeNodeTelemetry(tel)
	return &normalized
}

// UpsertIncidentByFingerprint deduplicates active incidents sharing the same fingerprint.
func (s *Store) UpsertIncidentByFingerprint(ctx context.Context, inc db.Incident) (db.Incident, bool, error) {
	if inc.ID == "" {
		return inc, false, errors.New("incident ID cannot be empty")
	}
	if inc.Timestamp.IsZero() {
		inc.Timestamp = time.Now().UTC()
	}
	if inc.Kind == "" {
		inc.Kind = "log"
	}
	if inc.Occurrences <= 0 {
		inc.Occurrences = 1
	}
	if inc.Fingerprint != "" {
		var existing db.Incident
		var diagObjJSON []byte
		var remJSON []byte
		err := s.pool.QueryRow(ctx, `
			UPDATE incidents
			SET log_line = $2,
			    context_logs = CASE WHEN $3 <> '' THEN $3 ELSE context_logs END,
			    occurrences = GREATEST(occurrences, 1) + 1,
			    updated_at = NOW()
			WHERE fingerprint = $1 AND status NOT IN ('resolved', 'annulled', 'rejected', 'cancelled')
			RETURNING id, node_id, fingerprint, kind, resource, log_line, context_logs, service, diagnosis, diagnosis_obj, remediation, status, attempt_count, occurrences, assigned_team, created_at
		`, inc.Fingerprint, inc.LogLine, inc.ContextLogs).Scan(
			&existing.ID, &existing.NodeID, &existing.Fingerprint, &existing.Kind, &existing.Resource,
			&existing.LogLine, &existing.ContextLogs, &existing.Service, &existing.Diagnosis,
			&diagObjJSON, &remJSON, &existing.Status, &existing.AttemptCount, &existing.Occurrences, &existing.AssignedTeam, &existing.Timestamp,
		)
		if err == nil {
			applyIncidentDiagnosisMeta(&existing, diagObjJSON)
			_ = json.Unmarshal(remJSON, &existing.Remediation)
			return existing, false, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return inc, false, err
		}
	}

	created, err := s.AddIncident(inc)
	return created, err == nil, err
}

// AppendAudit inserts an immutable audit log entry.
func (s *Store) AppendAudit(ctx context.Context, entry db.AuditEntry) error {
	detailsJSON, err := json.Marshal(entry.Details)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO audit_log (actor_type, actor_id, event, target_type, target_id, details)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, entry.ActorType, entry.ActorID, entry.Event, entry.TargetType, entry.TargetID, detailsJSON)
	return err
}

// ListAuditLogs returns the latest audit log entries.
func (s *Store) ListAuditLogs(ctx context.Context, limit int) ([]db.AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT seq, ts, actor_type, actor_id, event, target_type, target_id, details
		FROM audit_log ORDER BY seq DESC LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []db.AuditEntry
	for rows.Next() {
		var e db.AuditEntry
		var detailsJSON []byte
		if err := rows.Scan(&e.Seq, &e.Timestamp, &e.ActorType, &e.ActorID, &e.Event, &e.TargetType, &e.TargetID, &detailsJSON); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(detailsJSON, &e.Details)
		out = append(out, e)
	}
	return out, rows.Err()
}
