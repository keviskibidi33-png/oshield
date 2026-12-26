package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-shared/catalog"
)

// Heartbeat updates node liveness, agent version, mode, and reported allowlist.
func (api *ServerAPI) Heartbeat(w http.ResponseWriter, r *http.Request) {
	type HeartbeatPayload struct {
		NodeID        string            `json:"node_id"`
		AgentVersion  string            `json:"agent_version"`
		UptimeSeconds int64             `json:"uptime_seconds"`
		Mode          string            `json:"mode"`
		AllowlistHash string            `json:"allowlist_hash"`
		Allowlist     json.RawMessage   `json:"allowlist,omitempty"`
		Telemetry     *db.NodeTelemetry `json:"telemetry,omitempty"`
	}
	var p HeartbeatPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	authNodeID, _ := auth.AgentNodeFromContext(r.Context())
	if p.NodeID == "" {
		p.NodeID = authNodeID
	}
	if p.NodeID == "" || (authNodeID != "" && p.NodeID != authNodeID) {
		writeAPIError(w, http.StatusForbidden, "node_id mismatch")
		return
	}

	if err := api.Store.TouchNodeHeartbeat(r.Context(), p.NodeID, p.AgentVersion, p.Mode, p.Allowlist); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to record heartbeat")
		return
	}
	var normalized db.NodeTelemetry
	if p.Telemetry != nil {
		normalized = db.NormalizeNodeTelemetry(*p.Telemetry)
		if err := api.Store.UpdateNodeTelemetry(r.Context(), p.NodeID, normalized); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "failed to record telemetry")
			return
		}
		if normalized.Activity != nil && len(normalized.Activity.Events) > 0 {
			if err := api.Store.UpsertActivityEvents(r.Context(), p.NodeID, normalized.Activity.Events); err != nil {
				slog.Warn("failed to store node activity events", "node_id", p.NodeID, "error", err)
			}
		}
	}
	api.reconcileNodeIncidents(r.Context(), p.NodeID, normalized)

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ReportAgentIncident ingests a structured anomaly (docker, disk, pve, log) deduplicated by fingerprint.
func (api *ServerAPI) ReportAgentIncident(w http.ResponseWriter, r *http.Request) {
	type AgentIncidentPayload struct {
		NodeID      string    `json:"node_id"`
		Kind        string    `json:"kind"`
		Resource    string    `json:"resource"`
		LogLine     string    `json:"log_line"`
		ContextLogs string    `json:"context_logs"`
		Service     string    `json:"service"`
		Timestamp   time.Time `json:"timestamp"`
	}
	var p AgentIncidentPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	authNodeID, _ := auth.AgentNodeFromContext(r.Context())
	if p.NodeID == "" {
		p.NodeID = authNodeID
	}
	if p.NodeID == "" || p.Kind == "" || p.LogLine == "" {
		writeAPIError(w, http.StatusBadRequest, "missing node_id, kind, or log_line")
		return
	}
	if authNodeID != "" && p.NodeID != authNodeID {
		writeAPIError(w, http.StatusForbidden, "node_id mismatch")
		return
	}

	fingerprint := p.NodeID + ":" + p.Kind + ":" + p.Resource
	var nodeAllowlist catalog.NodeAllowlist
	if node, ok, _ := api.Store.GetNode(r.Context(), p.NodeID); ok {
		nodeAllowlist = engine.ResolveNodeAllowlist(p.NodeID, node.Allowlist)
	} else {
		nodeAllowlist = catalog.NodeAllowlist{NodeID: p.NodeID}
	}
	diag, err := api.Diagnoser.Diagnose(r.Context(), engine.IncidentContext{
		NodeID:      p.NodeID,
		Kind:        p.Kind,
		Resource:    p.Resource,
		Service:     p.Service,
		LogLine:     p.LogLine,
		ContextLogs: p.ContextLogs,
		Allowlist:   nodeAllowlist,
	})
	if err != nil {
		diag = engine.Diagnosis{Cause: "Error ejecutando diagnóstico", ManualOnly: true}
	}

	tok, _ := auth.RandomToken(6)
	inc := db.Incident{
		ID:             "inc_" + time.Now().UTC().Format("20060102150405") + "_" + strings.ToLower(tok),
		NodeID:         p.NodeID,
		Fingerprint:    fingerprint,
		Kind:           p.Kind,
		Resource:       p.Resource,
		LogLine:        p.LogLine,
		ContextLogs:    p.ContextLogs,
		Service:        p.Service,
		Diagnosis:      diag.Cause,
		Remediation:    diag.Evidence,
		Plan:           diag.Plan,
		Verification:   diag.Verification,
		ProposedAction: diag.ActionID,
		ProposedParams: diag.Params,
		ManualOnly:     diag.ManualOnly,
		Status:         "diagnosed",
		Timestamp:      p.Timestamp,
	}

	saved, created, err := api.Store.UpsertIncidentByFingerprint(r.Context(), inc)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to save incident")
		return
	}

	statusCode := http.StatusOK
	if created {
		statusCode = http.StatusCreated
		slog.Info("agent incident created", "incident_id", saved.ID, "node_id", p.NodeID, "kind", p.Kind)
		if tokens, err := api.Store.ListOwnerFCMTokens(r.Context()); err == nil && len(tokens) > 0 && api.Notifier != nil {
			_ = api.Notifier.SendEvent(r.Context(), tokens, "incident", saved.ID)
		}
	}
	writeJSON(w, statusCode, saved)
}
