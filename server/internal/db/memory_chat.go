package db

import (
	"context"
	"errors"
	"sort"
	"time"
)

// CreateChatSession stores a new chat session.
func (ms *MemoryStore) CreateChatSession(_ context.Context, sess ChatSession) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	now := time.Now().UTC()
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = now
	}
	if sess.UpdatedAt.IsZero() {
		sess.UpdatedAt = now
	}
	ms.chatSessions[sess.ID] = sess
	return nil
}

// ListChatSessions returns sessions owned by userID ordered newest first.
func (ms *MemoryStore) ListChatSessions(_ context.Context, userID string) ([]ChatSession, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	var out []ChatSession
	for _, s := range ms.chatSessions {
		if s.UserID == userID {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

// GetChatSession returns a chat session by ID.
func (ms *MemoryStore) GetChatSession(_ context.Context, sessionID string) (ChatSession, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	s, ok := ms.chatSessions[sessionID]
	return s, ok, nil
}

// DeleteChatSession removes a session owned by userID.
func (ms *MemoryStore) DeleteChatSession(_ context.Context, sessionID, userID string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	s, ok := ms.chatSessions[sessionID]
	if !ok || s.UserID != userID {
		return errors.New("session not found")
	}
	delete(ms.chatSessions, sessionID)
	delete(ms.chatMessages, sessionID)
	return nil
}

// AppendChatMessage appends a message to a session and updates UpdatedAt.
func (ms *MemoryStore) AppendChatMessage(_ context.Context, msg ChatMessage) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	ms.chatMessages[msg.SessionID] = append(ms.chatMessages[msg.SessionID], msg)
	if s, ok := ms.chatSessions[msg.SessionID]; ok {
		s.UpdatedAt = msg.CreatedAt
		ms.chatSessions[msg.SessionID] = s
	}
	return nil
}

// ListChatMessages returns messages and their proposals for a session.
func (ms *MemoryStore) ListChatMessages(_ context.Context, sessionID string) ([]ChatMessage, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	msgs := ms.chatMessages[sessionID]
	out := make([]ChatMessage, len(msgs))
	for i, m := range msgs {
		out[i] = m
		var props []ChatProposal
		for _, p := range ms.chatProposals {
			if p.MessageID == m.ID {
				props = append(props, p)
			}
		}
		out[i].Proposals = props
	}
	return out, nil
}

// SaveChatProposals persists catalog-validated chat proposals.
func (ms *MemoryStore) SaveChatProposals(_ context.Context, proposals []ChatProposal) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	for _, p := range proposals {
		if p.CreatedAt.IsZero() {
			p.CreatedAt = time.Now().UTC()
		}
		ms.chatProposals[p.ID] = p
	}
	return nil
}

// GetChatProposal retrieves a chat proposal by ID.
func (ms *MemoryStore) GetChatProposal(_ context.Context, proposalID string) (ChatProposal, bool, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()
	p, ok := ms.chatProposals[proposalID]
	return p, ok, nil
}

// MarkChatProposalMaterialized links a proposal to its materialized Incident.
func (ms *MemoryStore) MarkChatProposalMaterialized(_ context.Context, proposalID, incidentID string) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()
	p, ok := ms.chatProposals[proposalID]
	if !ok {
		return errors.New("proposal not found")
	}
	p.Status = "materialized"
	p.IncidentID = incidentID
	ms.chatProposals[proposalID] = p
	return nil
}
