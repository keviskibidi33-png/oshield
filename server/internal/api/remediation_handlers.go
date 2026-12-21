package api

import (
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
	writeJSON(w, http.StatusCreated, dev)
}

// ListDevices returns all enrolled approval devices (owner only).
func (api *ServerAPI) ListDevices(w http.ResponseWriter, r *http.Request) {
	devs, err := api.Store.ListDevices(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list devices")
		return
	}
	if devs == nil {
		devs = []db.DeviceRecord{}
	}
	writeJSON(w, http.StatusOK, devs)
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
