package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/automation"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

type automationPayload struct {
	Name        string `json:"name"`
	Prompt      string `json:"prompt"`
	Schedule    string `json:"schedule"`
	Timezone    string `json:"timezone"`
	ScopeNodeID string `json:"scope_node_id"`
	Model       string `json:"model"`
	EmailTo     string `json:"email_to"`
	Enabled     *bool  `json:"enabled"`
	NotifyPush  *bool  `json:"notify_push"`
	NotifyEmail *bool  `json:"notify_email"`
}

func boolOr(ptr *bool, fallback bool) bool {
	if ptr == nil {
		return fallback
	}
	return *ptr
}

func validateAutomationPayload(p automationPayload) (automationPayload, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Prompt = strings.TrimSpace(p.Prompt)
	p.Schedule = strings.TrimSpace(p.Schedule)
	p.Timezone = strings.TrimSpace(p.Timezone)
	p.ScopeNodeID = strings.TrimSpace(p.ScopeNodeID)
	p.Model = strings.TrimSpace(p.Model)
	p.EmailTo = strings.TrimSpace(p.EmailTo)
	if p.Name == "" || len(p.Name) > 120 {
		return p, errors.New("name is required and must be <= 120 chars")
	}
	if p.Prompt == "" || len(p.Prompt) > 4000 {
		return p, errors.New("prompt is required and must be <= 4000 chars")
	}
	if p.Timezone == "" {
		p.Timezone = "America/Lima"
	}
	if len(p.Timezone) > 64 {
		return p, errors.New("invalid timezone")
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return p, errors.New("invalid timezone")
	}
	if _, err := automation.NextRun(p.Schedule, p.Timezone, time.Now().UTC()); err != nil {
		return p, errors.New("invalid schedule: " + err.Error())
	}
	if p.Model == "" {
		p.Model = "auto"
	}
	if len(p.Model) > 100 || len(p.ScopeNodeID) > 128 {
		return p, errors.New("model or scope_node_id too long")
	}
	if p.EmailTo != "" && (len(p.EmailTo) > 200 || strings.ContainsAny(p.EmailTo, "\r\n,;") || !strings.Contains(p.EmailTo, "@")) {
		return p, errors.New("invalid email_to")
	}
	if boolOr(p.NotifyEmail, false) && p.EmailTo == "" {
		return p, errors.New("email_to is required when notify_email is enabled")
	}
	return p, nil
}

// ListAutomations returns scheduled AI automations (owner only).
func (api *ServerAPI) ListAutomations(w http.ResponseWriter, r *http.Request) {
	items, err := api.Store.ListAutomations(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list automations")
		return
	}
	if items == nil {
		items = []db.Automation{}
	}
	writeJSON(w, http.StatusOK, items)
}

// CreateAutomation creates a scheduled read-only AI audit (owner only).
func (api *ServerAPI) CreateAutomation(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var payload automationPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	payload, err := validateAutomationPayload(payload)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	tok, _ := auth.RandomToken(8)
	auto := db.Automation{
		ID:          "auto_" + tok,
		Name:        payload.Name,
		Prompt:      payload.Prompt,
		Schedule:    payload.Schedule,
		Timezone:    payload.Timezone,
		ScopeNodeID: payload.ScopeNodeID,
		Model:       payload.Model,
		Enabled:     boolOr(payload.Enabled, true),
		NotifyPush:  boolOr(payload.NotifyPush, true),
		NotifyEmail: boolOr(payload.NotifyEmail, false),
		EmailTo:     payload.EmailTo,
		LastStatus:  "idle",
		CreatedBy:   claims.UserID,
	}
	now := time.Now().UTC()
	if next, err := automation.NextRun(auto.Schedule, auto.Timezone, now); err == nil && auto.Enabled {
		auto.NextRunAt = &next
	}
	if err := api.Store.CreateAutomation(r.Context(), auto); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to create automation")
		return
	}
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType: "user", ActorID: claims.UserID, Event: "automation.created",
		TargetType: "automation", TargetID: auto.ID,
		Details: map[string]string{"schedule": auto.Schedule, "timezone": auto.Timezone, "enabled": strconv.FormatBool(auto.Enabled)},
	})
	stored, _, _ := api.Store.GetAutomation(r.Context(), auto.ID)
	writeJSON(w, http.StatusCreated, stored)
}

// UpdateAutomation updates an automation and recalculates its next run (owner only).
func (api *ServerAPI) UpdateAutomation(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := r.PathValue("id")
	existing, found, err := api.Store.GetAutomation(r.Context(), id)
	if err != nil || !found {
		writeAPIError(w, http.StatusNotFound, "automation not found")
		return
	}
	var payload automationPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	payload.Enabled = boolPtrOr(payload.Enabled, existing.Enabled)
	payload.NotifyPush = boolPtrOr(payload.NotifyPush, existing.NotifyPush)
	payload.NotifyEmail = boolPtrOr(payload.NotifyEmail, existing.NotifyEmail)
	if payload.EmailTo == "" {
		payload.EmailTo = existing.EmailTo
	}
	payload, err = validateAutomationPayload(payload)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing.Name = payload.Name
	existing.Prompt = payload.Prompt
	existing.Schedule = payload.Schedule
	existing.Timezone = payload.Timezone
	existing.ScopeNodeID = payload.ScopeNodeID
	existing.Model = payload.Model
	existing.Enabled = boolOr(payload.Enabled, existing.Enabled)
	existing.NotifyPush = boolOr(payload.NotifyPush, existing.NotifyPush)
	existing.NotifyEmail = boolOr(payload.NotifyEmail, existing.NotifyEmail)
	existing.EmailTo = payload.EmailTo
	if existing.Enabled {
		next, err := automation.NextRun(existing.Schedule, existing.Timezone, time.Now().UTC())
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, "invalid schedule")
			return
		}
		existing.NextRunAt = &next
	} else {
		existing.NextRunAt = nil
	}
	if err := api.Store.UpdateAutomation(r.Context(), existing); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to update automation")
		return
	}
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType: "user", ActorID: claims.UserID, Event: "automation.updated",
		TargetType: "automation", TargetID: existing.ID,
		Details: map[string]string{"enabled": strconv.FormatBool(existing.Enabled), "schedule": existing.Schedule},
	})
	updated, _, _ := api.Store.GetAutomation(r.Context(), id)
	writeJSON(w, http.StatusOK, updated)
}

func boolPtrOr(ptr *bool, fallback bool) *bool {
	if ptr == nil {
		v := fallback
		return &v
	}
	return ptr
}

// DeleteAutomation removes an automation and its run history (owner only).
func (api *ServerAPI) DeleteAutomation(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := r.PathValue("id")
	if err := api.Store.DeleteAutomation(r.Context(), id); err != nil {
		writeAPIError(w, http.StatusNotFound, "automation not found")
		return
	}
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType: "user", ActorID: claims.UserID, Event: "automation.deleted",
		TargetType: "automation", TargetID: id,
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// RunAutomationNow queues an immediate read-only execution (owner only).
func (api *ServerAPI) RunAutomationNow(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := r.PathValue("id")
	if _, found, err := api.Store.GetAutomation(r.Context(), id); err != nil || !found {
		writeAPIError(w, http.StatusNotFound, "automation not found")
		return
	}
	if api.Automation == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "automation service unavailable")
		return
	}
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType: "user", ActorID: claims.UserID, Event: "automation.run_requested",
		TargetType: "automation", TargetID: id,
	})
	go func(automationID string) {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if err := api.Automation.RunNow(ctx, automationID); err != nil && !errors.Is(err, automation.ErrAlreadyRunning) {
			slog.Warn("manual automation run failed", "automation_id", automationID, "error", err)
		}
	}(id)
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued", "automation_id": id})
}

// ListAutomationRuns returns recent execution history and reports for an automation (owner only).
func (api *ServerAPI) ListAutomationRuns(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, found, err := api.Store.GetAutomation(r.Context(), id); err != nil || !found {
		writeAPIError(w, http.StatusNotFound, "automation not found")
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	runs, err := api.Store.ListAutomationRuns(r.Context(), id, limit)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list automation runs")
		return
	}
	if runs == nil {
		runs = []db.AutomationRun{}
	}
	writeJSON(w, http.StatusOK, runs)
}
