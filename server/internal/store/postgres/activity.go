package postgres

import (
	"context"
	"strings"

	"github.com/ozyshield/ozyshield-server/internal/db"
)

// UpsertActivityEvents stores historical command/login events deduplicated per node.
func (s *Store) UpsertActivityEvents(ctx context.Context, nodeID string, events []db.ActivityEvent) error {
	for i, ev := range events {
		if i >= 120 {
			break
		}
		eventKey := db.ActivityEventKey(nodeID, ev)
		_, err := s.pool.Exec(ctx, `
			INSERT INTO node_activity_events (event_key, node_id, occurred_at, user_name, target_user, command, kind, result, source, tty, workdir)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
			ON CONFLICT (node_id, event_key) DO NOTHING
		`, eventKey, nodeID, ev.OccurredAt.UTC(), ev.User, ev.TargetUser, ev.Command, ev.Kind, ev.Result, ev.Source, ev.TTY, ev.Workdir)
		if err != nil {
			return err
		}
	}
	return nil
}

// ListActivityEvents returns newest activity events filtered by node, user, command text and kind.
func (s *Store) ListActivityEvents(ctx context.Context, filter db.ActivityFilter) ([]db.ActivityEvent, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	nodeID := strings.TrimSpace(filter.NodeID)
	user := strings.TrimSpace(filter.User)
	query := strings.TrimSpace(filter.Query)
	kind := strings.TrimSpace(filter.Kind)
	rows, err := s.pool.Query(ctx, `
		SELECT node_id, occurred_at, user_name, target_user, command, kind, result, source, tty, workdir
		FROM node_activity_events
		WHERE ($1 = '' OR node_id = $1)
			AND ($2 = '' OR kind = $2)
			AND ($3 = '' OR user_name ILIKE '%' || $3 || '%' OR target_user ILIKE '%' || $3 || '%')
			AND ($4 = '' OR command ILIKE '%' || $4 || '%')
		ORDER BY occurred_at DESC
		LIMIT $5
	`, nodeID, kind, user, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []db.ActivityEvent{}
	for rows.Next() {
		var ev db.ActivityEvent
		if err := rows.Scan(&ev.NodeID, &ev.OccurredAt, &ev.User, &ev.TargetUser, &ev.Command, &ev.Kind, &ev.Result, &ev.Source, &ev.TTY, &ev.Workdir); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}
