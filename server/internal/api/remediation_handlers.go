package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-shared/envelope"
)

// StartDeviceEnroll generates a one-time QR enrollment token (owner only).
func (api *ServerAPI) StartDeviceEnroll(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	tok, exp, err := api.Remediation.StartDeviceEnroll(r.Context(), claims.UserID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to start device enrollment")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"enroll_token": tok,
		"expires_at":   exp.Format(time.RFC3339),
	})
}

// CompleteDeviceEnroll verifies the QR token, owner TOTP, and registers the ECDSA P-256 device key.
func (api *ServerAPI) CompleteDeviceEnroll(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var p struct {
		EnrollToken  string `json:"enroll_token"`
		TOTPCode     string `json:"totp_code"`
		DeviceName   string `json:"device_name"`
		PublicKeyPEM string `json:"public_key_pem"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if p.EnrollToken == "" || p.PublicKeyPEM == "" || p.DeviceName == "" {
		writeAPIError(w, http.StatusBadRequest, "missing required enrollment fields")
		return
	}
	dev, err := api.Remediation.CompleteDeviceEnroll(r.Context(), claims.UserID, p.EnrollToken, p.TOTPCode, p.DeviceName, p.PublicKeyPEM)
	if err != nil {
		writeAPIError(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, decorateDevice(dev))
}

func decorateDevice(dev db.DeviceRecord) db.DeviceRecord {
	dev.PublicKeyAlgorithm = "ECDSA P-256"
	dev.Capabilities = []string{"biometric_signature", "hitl_approval", "totp_high_risk", "catalog_only"}
	return dev
}

// ListDevices returns all enrolled approval devices owned by the caller (owner only).
func (api *ServerAPI) ListDevices(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	devs, err := api.Store.ListDevices(r.Context(), claims.UserID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list devices")
		return
	}
	if devs == nil {
		devs = []db.DeviceRecord{}
	}
	for i := range devs {
		devs[i] = decorateDevice(devs[i])
	}
	writeJSON(w, http.StatusOK, devs)
}

// RevokeDevice unlinks an enrolled approval device from the owner account (owner only).
func (api *ServerAPI) RevokeDevice(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	deviceID := r.PathValue("id")
	if deviceID == "" {
		writeAPIError(w, http.StatusBadRequest, "missing device id")
		return
	}
	dev, found, err := api.Store.GetDevice(r.Context(), deviceID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to load device")
		return
	}
	if !found {
		writeAPIError(w, http.StatusNotFound, "device not found")
		return
	}
	if dev.UserID != claims.UserID {
		writeAPIError(w, http.StatusForbidden, "cannot revoke another user's device")
		return
	}
	alreadyRevoked := dev.RevokedAt != nil
	if !alreadyRevoked {
		if err := api.Store.RevokeDevice(r.Context(), deviceID); err != nil {
			writeAPIError(w, http.StatusInternalServerError, "failed to revoke device")
			return
		}
		_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
			ActorType:  "user",
			ActorID:    claims.UserID,
			Event:      "device.revoked",
			TargetType: "device",
			TargetID:   deviceID,
			Details:    map[string]string{"fingerprint": dev.Fingerprint},
		})
	}
	updated, found, err := api.Store.GetDevice(r.Context(), deviceID)
	if err != nil || !found {
		writeAPIError(w, http.StatusInternalServerError, "failed to load revoked device")
		return
	}
	enriched := decorateDevice(updated)
	if devs, err := api.Store.ListDevices(r.Context(), claims.UserID); err == nil {
		for _, d := range devs {
			if d.ID == deviceID {
				enriched = decorateDevice(d)
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, enriched)
}

// RegisterFCMToken stores or updates the mobile app's FCM push token.
func (api *ServerAPI) RegisterFCMToken(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var p struct {
		DeviceID string `json:"device_id"`
		FCMToken string `json:"fcm_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.FCMToken == "" {
		writeAPIError(w, http.StatusBadRequest, "missing fcm_token")
		return
	}
	if err := api.Store.SaveFCMToken(r.Context(), claims.UserID, p.DeviceID, p.FCMToken); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to save fcm token")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "registered"})
}

// SubmitApproval verifies a signed ECDSA P-256 approval envelope from the owner's mobile device.
func (api *ServerAPI) SubmitApproval(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var p struct {
		PayloadB64 string `json:"payload_b64"`
		SigB64     string `json:"sig_b64"`
		TOTPCode   string `json:"totp_code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.PayloadB64 == "" || p.SigB64 == "" {
		writeAPIError(w, http.StatusBadRequest, "missing payload_b64 or sig_b64")
		return
	}
	act, err := api.Remediation.SubmitApproval(r.Context(), claims.UserID, envelope.SignedEnvelope{
		PayloadB64: p.PayloadB64,
		SigB64:     p.SigB64,
	}, p.TOTPCode)
	if err != nil {
		writeAPIError(w, http.StatusForbidden, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, act)
}

// RejectApproval marks an incident's proposed remediation as rejected by the owner.
func (api *ServerAPI) RejectApproval(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	incID := r.PathValue("id")
	if incID == "" {
		writeAPIError(w, http.StatusBadRequest, "missing incident id")
		return
	}
	updated, err := api.Store.UpdateIncident(incID, "rejected")
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "incident not found")
		return
	}
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    claims.UserID,
		Event:      "remediation.rejected",
		TargetType: "incident",
		TargetID:   incID,
	})
	writeJSON(w, http.StatusOK, updated)
}

// actionView is the owner-facing execution detail for an approved remediation action.
type actionView struct {
	ID                string            `json:"id"`
	IncidentID        string            `json:"incident_id"`
	NodeID            string            `json:"node_id"`
	ActionID          string            `json:"action_id"`
	Params            map[string]string `json:"params"`
	Risk              string            `json:"risk"`
	SelfImpacting     bool              `json:"self_impacting"`
	Status            string            `json:"status"`
	ExitCode          *int              `json:"exit_code,omitempty"`
	Output            string            `json:"output,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	ExpiresAt         time.Time         `json:"expires_at"`
	CompletedAt       *time.Time        `json:"completed_at,omitempty"`
	IncidentStatus    string            `json:"incident_status,omitempty"`
	IncidentService   string            `json:"incident_service,omitempty"`
	IncidentKind      string            `json:"incident_kind,omitempty"`
	IncidentResource  string            `json:"incident_resource,omitempty"`
	IncidentDiagnosis string            `json:"incident_diagnosis,omitempty"`
	NodeMode          string            `json:"node_mode,omitempty"`
	Cancellable       bool              `json:"cancellable"`
}

func (api *ServerAPI) buildActionView(ctx context.Context, act db.ActionRecord) actionView {
	view := actionView{
		ID:            act.ID,
		IncidentID:    act.IncidentID,
		NodeID:        act.NodeID,
		ActionID:      act.ActionID,
		Params:        act.Params,
		Risk:          act.Risk,
		SelfImpacting: act.SelfImpacting,
		Status:        act.Status,
		ExitCode:      act.ExitCode,
		Output:        act.Output,
		CreatedAt:     act.CreatedAt,
		ExpiresAt:     act.ExpiresAt,
		CompletedAt:   act.CompletedAt,
		Cancellable:   act.Status == "approved",
	}
	if inc, found, err := api.Store.GetIncident(ctx, act.IncidentID); err == nil && found {
		view.IncidentStatus = inc.Status
		view.IncidentService = inc.Service
		view.IncidentKind = inc.Kind
		view.IncidentResource = inc.Resource
		view.IncidentDiagnosis = inc.Diagnosis
	}
	if node, found, err := api.Store.GetNode(ctx, act.NodeID); err == nil && found {
		view.NodeMode = node.Mode
	}
	return view
}

// ListActions returns recent remediation actions with execution details (owner only).
func (api *ServerAPI) ListActions(w http.ResponseWriter, r *http.Request) {
	acts, err := api.Store.ListActions(r.Context(), 20)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list actions")
		return
	}
	views := make([]actionView, 0, len(acts))
	for _, act := range acts {
		views = append(views, api.buildActionView(r.Context(), act))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"actions": views})
}

// CancelAction cancels a queued action that has not been claimed by the agent yet (owner only).
func (api *ServerAPI) CancelAction(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	actionID := r.PathValue("id")
	if actionID == "" {
		writeAPIError(w, http.StatusBadRequest, "missing action id")
		return
	}
	act, found, err := api.Store.GetAction(r.Context(), actionID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to load action")
		return
	}
	if !found {
		writeAPIError(w, http.StatusNotFound, "action not found")
		return
	}
	if act.Status == "cancelled" {
		writeJSON(w, http.StatusOK, api.buildActionView(r.Context(), act))
		return
	}
	if act.Status != "approved" {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "la acción ya está en ejecución o finalizada y no se puede cancelar",
			"code":  "action_not_cancellable",
		})
		return
	}
	cancelled, err := api.Store.CancelAction(r.Context(), actionID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to cancel action")
		return
	}
	if !cancelled {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "la acción ya fue recogida por el agente y no se puede cancelar",
			"code":  "action_not_cancellable",
		})
		return
	}
	_, _ = api.Store.UpdateIncident(act.IncidentID, "cancelled")
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    claims.UserID,
		Event:      "remediation.cancelled",
		TargetType: "action",
		TargetID:   actionID,
		Details:    map[string]string{"incident_id": act.IncidentID, "action_id": act.ActionID},
	})
	updated, _, _ := api.Store.GetAction(r.Context(), actionID)
	writeJSON(w, http.StatusOK, api.buildActionView(r.Context(), updated))
}

// PullAgentActions long-polls for approved signed actions targeting the authenticated agent node.
func (api *ServerAPI) PullAgentActions(w http.ResponseWriter, r *http.Request) {
	nodeID, ok := auth.AgentNodeFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	waitSec := 25
	if raw := r.URL.Query().Get("wait"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			waitSec = parsed
		}
	}
	acts, err := api.Remediation.WaitForNodeActions(r.Context(), nodeID, waitSec)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to poll actions")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"actions": acts})
}

// ReportActionResult records execution output and post-action health verification from the agent.
func (api *ServerAPI) ReportActionResult(w http.ResponseWriter, r *http.Request) {
	nodeID, ok := auth.AgentNodeFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	actionID := r.PathValue("id")
	if actionID == "" {
		writeAPIError(w, http.StatusBadRequest, "missing action id")
		return
	}
	var p struct {
		ExitCode int    `json:"exit_code"`
		Output   string `json:"output"`
		Verified bool   `json:"verified"`
		NewLogs  string `json:"new_logs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	if err := api.Remediation.RecordActionResult(r.Context(), nodeID, actionID, p.ExitCode, p.Output, p.Verified, p.NewLogs); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "recorded"})
}
