package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

// CreateChatSession stores a new chat session.
func (s *Store) CreateChatSession(ctx context.Context, sess db.ChatSession) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO chat_sessions (id, user_id, title) VALUES ($1,$2,$3)
	`, sess.ID, sess.UserID, sess.Title)
	return err
}

// ListChatSessions returns sessions owned by userID ordered newest first.
func (s *Store) ListChatSessions(ctx context.Context, userID string) ([]db.ChatSession, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, user_id, title, created_at, updated_at
		FROM chat_sessions WHERE user_id = $1 ORDER BY updated_at DESC LIMIT 50
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []db.ChatSession
	for rows.Next() {
		var item db.ChatSession
		if err := rows.Scan(&item.ID, &item.UserID, &item.Title, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetChatSession returns a chat session by ID.
func (s *Store) GetChatSession(ctx context.Context, sessionID string) (db.ChatSession, bool, error) {
	var item db.ChatSession
	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, title, created_at, updated_at FROM chat_sessions WHERE id = $1
	`, sessionID).Scan(&item.ID, &item.UserID, &item.Title, &item.CreatedAt, &item.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return item, false, nil
	}
	return item, err == nil, err
}

// DeleteChatSession removes a session owned by userID.
func (s *Store) DeleteChatSession(ctx context.Context, sessionID, userID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM chat_sessions WHERE id = $1 AND user_id = $2`, sessionID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("session not found")
	}
	return nil
}

type chatMessageMeta struct {
	SnapshotMeta     map[string]string         `json:"snapshot_meta,omitempty"`
	IncidentFeedback []db.ChatIncidentFeedback `json:"incident_feedback,omitempty"`
	ReferencedNodes  []string                  `json:"referenced_nodes,omitempty"`
	AuditHighlights  []db.ChatAuditHighlight   `json:"audit_highlights,omitempty"`
	Provider         string                    `json:"provider,omitempty"`
	Fallback         bool                      `json:"fallback,omitempty"`
	FallbackReason   string                    `json:"fallback_reason,omitempty"`
}

// AppendChatMessage persists a message and updates the session timestamp.
func (s *Store) AppendChatMessage(ctx context.Context, msg db.ChatMessage) error {
	tipsJSON, _ := json.Marshal(msg.PreventiveTips)
	metaJSON, _ := json.Marshal(chatMessageMeta{
		SnapshotMeta:     msg.SnapshotMeta,
		IncidentFeedback: msg.IncidentFeedback,
		ReferencedNodes:  msg.ReferencedNodes,
		AuditHighlights:  msg.AuditHighlights,
		Provider:         msg.Provider,
		Fallback:         msg.Fallback,
		FallbackReason:   msg.FallbackReason,
	})
	_, err := s.pool.Exec(ctx, `
		INSERT INTO chat_messages (id, session_id, role, content, health_status, preventive_tips, model, snapshot_meta)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, msg.ID, msg.SessionID, msg.Role, msg.Content, msg.HealthStatus, tipsJSON, msg.Model, metaJSON)
	if err != nil {
		return err
	}
	_, _ = s.pool.Exec(ctx, `UPDATE chat_sessions SET updated_at = NOW() WHERE id = $1`, msg.SessionID)
	return nil
}

// ListChatMessages returns ordered messages and associated proposals for a session.
func (s *Store) ListChatMessages(ctx context.Context, sessionID string) ([]db.ChatMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, session_id, role, content, health_status, preventive_tips, model, snapshot_meta, created_at
		FROM chat_messages WHERE session_id = $1 ORDER BY created_at ASC LIMIT 100
	`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []db.ChatMessage
	for rows.Next() {
		var m db.ChatMessage
		var tipsJSON, metaJSON []byte
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.HealthStatus, &tipsJSON, &m.Model, &metaJSON, &m.CreatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(tipsJSON, &m.PreventiveTips)
		var meta chatMessageMeta
		if err := json.Unmarshal(metaJSON, &meta); err == nil {
			m.SnapshotMeta = meta.SnapshotMeta
			m.IncidentFeedback = meta.IncidentFeedback
			m.ReferencedNodes = meta.ReferencedNodes
			m.AuditHighlights = meta.AuditHighlights
			m.Provider = meta.Provider
			m.Fallback = meta.Fallback
			m.FallbackReason = meta.FallbackReason
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	pRows, err := s.pool.Query(ctx, `
		SELECT p.id, p.message_id, p.node_id, COALESCE(p.incident_id, ''), p.action_id, p.params, p.risk, p.self_impacting, p.rationale, p.status, p.created_at
		FROM chat_proposals p
		JOIN chat_messages m ON m.id = p.message_id
		WHERE m.session_id = $1
		ORDER BY p.created_at ASC
	`, sessionID)
	if err != nil {
		return out, nil
	}
	defer pRows.Close()

	byMsg := make(map[string][]db.ChatProposal)
	for pRows.Next() {
		var p db.ChatProposal
		var paramsJSON []byte
		if err := pRows.Scan(&p.ID, &p.MessageID, &p.NodeID, &p.IncidentID, &p.ActionID, &paramsJSON, &p.Risk, &p.SelfImpacting, &p.Rationale, &p.Status, &p.CreatedAt); err == nil {
			_ = json.Unmarshal(paramsJSON, &p.Params)
			byMsg[p.MessageID] = append(byMsg[p.MessageID], p)
		}
	}
	for i := range out {
		out[i].Proposals = byMsg[out[i].ID]
	}
	return out, nil
}

// SaveChatProposals inserts catalog-validated proposals.
func (s *Store) SaveChatProposals(ctx context.Context, proposals []db.ChatProposal) error {
	for _, p := range proposals {
		paramsJSON, _ := json.Marshal(p.Params)
		_, err := s.pool.Exec(ctx, `
			INSERT INTO chat_proposals (id, message_id, node_id, incident_id, action_id, params, risk, self_impacting, rationale, status)
			VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10)
		`, p.ID, p.MessageID, p.NodeID, p.IncidentID, p.ActionID, paramsJSON, p.Risk, p.SelfImpacting, p.Rationale, p.Status)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetChatProposal retrieves a proposal by ID.
func (s *Store) GetChatProposal(ctx context.Context, proposalID string) (db.ChatProposal, bool, error) {
	var p db.ChatProposal
	var paramsJSON []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, message_id, node_id, COALESCE(incident_id, ''), action_id, params, risk, self_impacting, rationale, status, created_at
		FROM chat_proposals WHERE id = $1
	`, proposalID).Scan(&p.ID, &p.MessageID, &p.NodeID, &p.IncidentID, &p.ActionID, &paramsJSON, &p.Risk, &p.SelfImpacting, &p.Rationale, &p.Status, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	_ = json.Unmarshal(paramsJSON, &p.Params)
	return p, true, nil
}

// MarkChatProposalMaterialized links a proposal to its materialized Incident.
func (s *Store) MarkChatProposalMaterialized(ctx context.Context, proposalID, incidentID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE chat_proposals SET status = 'materialized', incident_id = $2 WHERE id = $1
	`, proposalID, incidentID)
	return err
}
