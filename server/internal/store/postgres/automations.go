package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

// CreateAutomation inserts an automation row.
func (s *Store) CreateAutomation(ctx context.Context, auto db.Automation) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO automations (id, name, prompt, schedule, timezone, scope_node_id, model, enabled,
			notify_push, notify_email, email_to, next_run_at, last_run_at, last_status, last_error, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,NOW(),NOW())
	`, auto.ID, auto.Name, auto.Prompt, auto.Schedule, auto.Timezone, auto.ScopeNodeID, auto.Model, auto.Enabled,
		auto.NotifyPush, auto.NotifyEmail, auto.EmailTo, auto.NextRunAt, auto.LastRunAt, auto.LastStatus, auto.LastError, auto.CreatedBy)
	return err
}

// ListAutomations returns all automations newest first.
func (s *Store) ListAutomations(ctx context.Context) ([]db.Automation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, prompt, schedule, timezone, scope_node_id, model, enabled,
			notify_push, notify_email, email_to, next_run_at, last_run_at, last_status, last_error, created_by, created_at, updated_at
		FROM automations ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.Automation
	for rows.Next() {
		var auto db.Automation
		if err := rows.Scan(&auto.ID, &auto.Name, &auto.Prompt, &auto.Schedule, &auto.Timezone, &auto.ScopeNodeID, &auto.Model, &auto.Enabled,
			&auto.NotifyPush, &auto.NotifyEmail, &auto.EmailTo, &auto.NextRunAt, &auto.LastRunAt, &auto.LastStatus, &auto.LastError,
			&auto.CreatedBy, &auto.CreatedAt, &auto.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, auto)
	}
	return out, rows.Err()
}

// GetAutomation returns an automation by ID.
func (s *Store) GetAutomation(ctx context.Context, id string) (db.Automation, bool, error) {
	var auto db.Automation
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, prompt, schedule, timezone, scope_node_id, model, enabled,
			notify_push, notify_email, email_to, next_run_at, last_run_at, last_status, last_error, created_by, created_at, updated_at
		FROM automations WHERE id = $1
	`, id).Scan(&auto.ID, &auto.Name, &auto.Prompt, &auto.Schedule, &auto.Timezone, &auto.ScopeNodeID, &auto.Model, &auto.Enabled,
		&auto.NotifyPush, &auto.NotifyEmail, &auto.EmailTo, &auto.NextRunAt, &auto.LastRunAt, &auto.LastStatus, &auto.LastError,
		&auto.CreatedBy, &auto.CreatedAt, &auto.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return auto, false, nil
	}
	return auto, err == nil, err
}

// UpdateAutomation updates the editable automation fields.
func (s *Store) UpdateAutomation(ctx context.Context, auto db.Automation) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE automations SET name=$2, prompt=$3, schedule=$4, timezone=$5, scope_node_id=$6, model=$7,
			enabled=$8, notify_push=$9, notify_email=$10, email_to=$11, next_run_at=$12, updated_at=NOW()
		WHERE id=$1
	`, auto.ID, auto.Name, auto.Prompt, auto.Schedule, auto.Timezone, auto.ScopeNodeID, auto.Model,
		auto.Enabled, auto.NotifyPush, auto.NotifyEmail, auto.EmailTo, auto.NextRunAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("automation not found")
	}
	return nil
}

// DeleteAutomation removes an automation by ID.
func (s *Store) DeleteAutomation(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM automations WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("automation not found")
	}
	return nil
}

// ClaimDueAutomation atomically claims a due automation and advances its next run.
func (s *Store) ClaimDueAutomation(ctx context.Context, id string, now, nextRun time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE automations SET next_run_at=$3, last_status='running', last_error='', updated_at=NOW()
		WHERE id=$1 AND enabled=TRUE AND next_run_at IS NOT NULL AND next_run_at <= $2
	`, id, now.UTC(), nextRun.UTC())
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// UpdateAutomationRunState updates next/last run timestamps and status.
func (s *Store) UpdateAutomationRunState(ctx context.Context, id string, nextRun, lastRun *time.Time, status, errMsg string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE automations SET
			next_run_at = COALESCE($2, next_run_at),
			last_run_at = COALESCE($3, last_run_at),
			last_status = CASE WHEN $4 = '' THEN last_status ELSE $4 END,
			last_error = $5,
			updated_at = NOW()
		WHERE id=$1
	`, id, nextRun, lastRun, status, errMsg)
	return err
}

// CreateAutomationRun persists a run start.
func (s *Store) CreateAutomationRun(ctx context.Context, run db.AutomationRun) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO automation_runs (id, automation_id, trigger, status, summary, report, findings, critical_findings, error, started_at, completed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, run.ID, run.AutomationID, run.Trigger, run.Status, run.Summary, run.Report, run.Findings, run.CriticalFindings, run.Error, run.StartedAt, run.CompletedAt)
	return err
}

// UpdateAutomationRun updates a run record.
func (s *Store) UpdateAutomationRun(ctx context.Context, run db.AutomationRun) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE automation_runs SET status=$2, summary=$3, report=$4, findings=$5, critical_findings=$6, error=$7, completed_at=$8
		WHERE id=$1
	`, run.ID, run.Status, run.Summary, run.Report, run.Findings, run.CriticalFindings, run.Error, run.CompletedAt)
	return err
}

// ListAutomationRuns returns newest runs for an automation.
func (s *Store) ListAutomationRuns(ctx context.Context, automationID string, limit int) ([]db.AutomationRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, automation_id, trigger, status, summary, report, findings, critical_findings, error, started_at, completed_at, created_at
		FROM automation_runs WHERE automation_id=$1 ORDER BY started_at DESC LIMIT $2
	`, automationID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.AutomationRun
	for rows.Next() {
		var r db.AutomationRun
		if err := rows.Scan(&r.ID, &r.AutomationID, &r.Trigger, &r.Status, &r.Summary, &r.Report, &r.Findings, &r.CriticalFindings, &r.Error, &r.StartedAt, &r.CompletedAt, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetAutomationRun returns a run by ID.
func (s *Store) GetAutomationRun(ctx context.Context, id string) (db.AutomationRun, bool, error) {
	var r db.AutomationRun
	err := s.pool.QueryRow(ctx, `
		SELECT id, automation_id, trigger, status, summary, report, findings, critical_findings, error, started_at, completed_at, created_at
		FROM automation_runs WHERE id=$1
	`, id).Scan(&r.ID, &r.AutomationID, &r.Trigger, &r.Status, &r.Summary, &r.Report, &r.Findings, &r.CriticalFindings, &r.Error, &r.StartedAt, &r.CompletedAt, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, false, nil
	}
	return r, err == nil, err
}
