package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-shared/catalog"
)

// ListChatSessions returns chat sessions owned by the authenticated user.
func (api *ServerAPI) ListChatSessions(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sessions, err := api.Store.ListChatSessions(r.Context(), claims.UserID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list chat sessions")
		return
	}
	writeJSON(w, http.StatusOK, sessions)
}

// CreateChatSession creates a new chat conversation for the authenticated user.
func (api *ServerAPI) CreateChatSession(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var p struct {
		Title string `json:"title"`
	}
	_ = json.NewDecoder(r.Body).Decode(&p)
	tok, _ := auth.RandomToken(8)
	sess := db.ChatSession{
		ID:        "chat_" + tok,
		UserID:    claims.UserID,
		Title:     strings.TrimSpace(p.Title),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	if err := api.Store.CreateChatSession(r.Context(), sess); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to create chat session")
		return
	}
	writeJSON(w, http.StatusCreated, sess)
}

// ListChatMessages returns messages and proposals for a session owned by the caller.
func (api *ServerAPI) ListChatMessages(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sessionID := r.PathValue("id")
	sess, found, err := api.Store.GetChatSession(r.Context(), sessionID)
	if err != nil || !found || sess.UserID != claims.UserID {
		writeAPIError(w, http.StatusNotFound, "chat session not found")
		return
	}
	msgs, err := api.Store.ListChatMessages(r.Context(), sessionID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list messages")
		return
	}
	writeJSON(w, http.StatusOK, msgs)
}

// DeleteChatSession deletes a chat session owned by the caller.
func (api *ServerAPI) DeleteChatSession(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sessionID := r.PathValue("id")
	if err := api.Store.DeleteChatSession(r.Context(), sessionID, claims.UserID); err != nil {
		writeAPIError(w, http.StatusNotFound, "chat session not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// PostChatMessage handles an interactive user query against the live infrastructure snapshot.
func (api *ServerAPI) PostChatMessage(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var p struct {
		SessionID string `json:"session_id"`
		Message   string `json:"message"`
		NodeID    string `json:"node_id"`
		Lang      string `json:"lang"`
		Model     string `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || strings.TrimSpace(p.Message) == "" {
		writeAPIError(w, http.StatusBadRequest, "message is required")
		return
	}
	p.Message = strings.TrimSpace(p.Message)
	if p.Lang != "en" {
		p.Lang = "es"
	}

	sessionID := p.SessionID
	if sessionID == "" {
		tok, _ := auth.RandomToken(8)
		sessionID = "chat_" + tok
		title := p.Message
		if len(title) > 48 {
			title = title[:48]
		}
		if err := api.Store.CreateChatSession(r.Context(), db.ChatSession{
			ID:     sessionID,
			UserID: claims.UserID,
			Title:  title,
		}); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "failed to create session")
			return
		}
	} else {
		sess, found, err := api.Store.GetChatSession(r.Context(), sessionID)
		if err != nil || !found || sess.UserID != claims.UserID {
			writeAPIError(w, http.StatusNotFound, "chat session not found")
			return
		}
	}

	priorMsgs, _ := api.Store.ListChatMessages(r.Context(), sessionID)
	var history []engine.ChatHistoryTurn
	for _, m := range priorMsgs {
		history = append(history, engine.ChatHistoryTurn{Role: m.Role, Content: m.Content})
	}

	userMsgTok, _ := auth.RandomToken(8)
	_ = api.Store.AppendChatMessage(r.Context(), db.ChatMessage{
		ID:        "msg_" + userMsgTok,
		SessionID: sessionID,
		Role:      "user",
		Content:   p.Message,
	})

	snap := engine.BuildInfrastructureSnapshot(r.Context(), api.Store, p.NodeID)
	reply, err := api.Assistant.Chat(r.Context(), engine.ChatRequest{
		Message:  p.Message,
		Lang:     p.Lang,
		Model:    p.Model,
		History:  history,
		Snapshot: snap,
	})
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "assistant unavailable")
		return
	}

	asstTok, _ := auth.RandomToken(8)
	asstMsgID := "msg_" + asstTok

	var proposals []db.ChatProposal
	for _, pa := range reply.ProposedActions {
		ptok, _ := auth.RandomToken(6)
		proposals = append(proposals, db.ChatProposal{
			ID:            "prop_" + ptok,
			MessageID:     asstMsgID,
			NodeID:        pa.NodeID,
			IncidentID:    pa.IncidentID,
			ActionID:      pa.ActionID,
			Params:        pa.Params,
			Risk:          pa.Risk,
			SelfImpacting: pa.SelfImpacting,
			Rationale:     pa.Rationale,
			Status:        "proposed",
			CreatedAt:     time.Now().UTC(),
		})
	}

	asstMsg := db.ChatMessage{
		ID:             asstMsgID,
		SessionID:      sessionID,
		Role:           "assistant",
		Content:        reply.Reply,
		HealthStatus:   reply.HealthStatus,
		PreventiveTips: reply.PreventiveTips,
		Model:          reply.Model,
		Proposals:      proposals,
		CreatedAt:      time.Now().UTC(),
	}
	if err := api.Store.AppendChatMessage(r.Context(), asstMsg); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to store assistant message")
		return
	}
	if len(proposals) > 0 {
		_ = api.Store.SaveChatProposals(r.Context(), proposals)
	}

	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    claims.UserID,
		Event:      "chat.query",
		TargetType: "chat_session",
		TargetID:   sessionID,
		Details:    map[string]string{"health_status": reply.HealthStatus},
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"session_id": sessionID,
		"message":    asstMsg,
	})
}

// PostChatHealthBrief returns an immediate proactive infrastructure health briefing.
func (api *ServerAPI) PostChatHealthBrief(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var p struct {
		NodeID string `json:"node_id"`
		Lang   string `json:"lang"`
		Model  string `json:"model"`
	}
	_ = json.NewDecoder(r.Body).Decode(&p)
	if p.Lang != "en" {
		p.Lang = "es"
	}

	prompt := "Dame un diagnóstico proactivo completo: ¿todo está en orden con mis nodos y servicios, o hay algo que prevenir o corregir?"
	if p.Lang == "en" {
		prompt = "Give me a complete proactive health brief: is everything healthy across my nodes and services, or is there anything to prevent or fix?"
	}
	snap := engine.BuildInfrastructureSnapshot(r.Context(), api.Store, p.NodeID)
	reply, err := api.Assistant.Chat(r.Context(), engine.ChatRequest{
		Message:  prompt,
		Lang:     p.Lang,
		Model:    p.Model,
		Snapshot: snap,
	})
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "assistant unavailable")
		return
	}

	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    claims.UserID,
		Event:      "chat.health_brief",
		TargetType: "cluster",
		TargetID:   p.NodeID,
		Details:    map[string]string{"health_status": reply.HealthStatus},
	})

	writeJSON(w, http.StatusOK, reply)
}

// MaterializeChatProposal converts a catalog-validated chat proposal into an awaiting_approval Incident (owner only).
func (api *ServerAPI) MaterializeChatProposal(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	propID := r.PathValue("id")
	prop, found, err := api.Store.GetChatProposal(r.Context(), propID)
	if err != nil || !found {
		writeAPIError(w, http.StatusNotFound, "proposal not found")
		return
	}

	// If already linked to an active incident, return it directly
	if prop.IncidentID != "" {
		if existing, ok, _ := api.Store.GetIncident(r.Context(), prop.IncidentID); ok {
			writeJSON(w, http.StatusOK, existing)
			return
		}
	}

	// Re-validate against catalog + node allowlist before creating Incident
	snap := engine.BuildInfrastructureSnapshot(r.Context(), api.Store, prop.NodeID)
	al, ok := snap.Allowlists[prop.NodeID]
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "target node not registered")
		return
	}
	if err := catalog.Validate(prop.ActionID, prop.Params, al); err != nil {
		writeAPIError(w, http.StatusForbidden, "proposal rejected by catalog/allowlist")
		return
	}

	tok, _ := auth.RandomToken(6)
	actID := prop.ActionID
	inc := db.Incident{
		ID:             "inc_chat_" + tok,
		NodeID:         prop.NodeID,
		Fingerprint:    prop.NodeID + ":chat_proactive:" + prop.ID,
		Kind:           "chat_proactive",
		Resource:       prop.ActionID,
		LogLine:        "Proactive AI recommendation: " + prop.Rationale,
		Service:        "assistant",
		Diagnosis:      prop.Rationale,
		Remediation:    []string{prop.Rationale},
		ProposedAction: &actID,
		ProposedParams: prop.Params,
		ManualOnly:     false,
		Status:         "awaiting_approval",
		Timestamp:      time.Now().UTC(),
	}
	saved, err := api.Store.AddIncident(inc)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to materialize incident")
		return
	}
	_ = api.Store.MarkChatProposalMaterialized(r.Context(), prop.ID, saved.ID)

	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    claims.UserID,
		Event:      "chat.proposal.materialized",
		TargetType: "incident",
		TargetID:   saved.ID,
		Details:    map[string]string{"proposal_id": prop.ID, "action_id": prop.ActionID},
	})

	writeJSON(w, http.StatusCreated, saved)
}
