package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-shared/catalog"
)

// GetAISettings returns the active AI engine configuration with the API key masked.
func (api *ServerAPI) GetAISettings(w http.ResponseWriter, r *http.Request) {
	rec, ok, err := api.Store.GetAISettings(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to load ai settings")
		return
	}

	var status engine.DynamicStatus
	if dd, isDyn := api.Diagnoser.(*engine.DynamicDiagnoser); isDyn {
		status = dd.Status()
	}

	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"provider":       status.Provider,
			"base_url":       status.BaseURL,
			"api_key_masked": "",
			"has_api_key":    false,
			"model":          status.Model,
			"active":         status.Active,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"provider":       rec.Provider,
		"base_url":       rec.BaseURL,
		"api_key_masked": rec.APIKeyMasked,
		"has_api_key":    len(rec.APIKeyEnc) > 0,
		"model":          rec.Model,
		"updated_by":     rec.UpdatedBy,
		"updated_at":     rec.UpdatedAt,
		"active":         status.Active,
	})
}

// UpdateAISettings validates, encrypts, persists, and hot-reloads the AI engine configuration.
func (api *ServerAPI) UpdateAISettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider string `json:"provider"`
		BaseURL  string `json:"base_url"`
		APIKey   string `json:"api_key"`
		Model    string `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	provider := strings.ToLower(strings.TrimSpace(body.Provider))
	if provider == "" {
		provider = "heuristic"
	}
	if provider != "heuristic" && provider != "openai_compat" {
		writeAPIError(w, http.StatusBadRequest, "unsupported provider")
		return
	}

	var normURL string
	var apiKey string
	var apiKeyEnc []byte
	var apiKeyMasked string

	if provider == "openai_compat" {
		var err error
		normURL, err = engine.ValidateAndNormalizeBaseURL(body.BaseURL)
		if err != nil {
			writeAPIError(w, http.StatusBadRequest, err.Error())
			return
		}

		apiKey = strings.TrimSpace(body.APIKey)
		if apiKey == "" {
			if existing, ok, err := api.Store.GetAISettings(r.Context()); err == nil && ok && len(existing.APIKeyEnc) > 0 {
				dec, err := auth.DecryptSecret(existing.APIKeyEnc, api.Cfg.JWTSecret)
				if err != nil {
					writeAPIError(w, http.StatusInternalServerError, "failed to decrypt existing api key")
					return
				}
				apiKey = dec
				apiKeyEnc = existing.APIKeyEnc
				apiKeyMasked = existing.APIKeyMasked
			} else {
				writeAPIError(w, http.StatusBadRequest, "api_key is required for openai_compat")
				return
			}
		} else {
			enc, err := auth.EncryptSecret(apiKey, api.Cfg.JWTSecret)
			if err != nil {
				writeAPIError(w, http.StatusInternalServerError, "failed to encrypt api key")
				return
			}
			apiKeyEnc = enc
			apiKeyMasked = auth.MaskAPIKey(apiKey)
		}
		if err := validateProviderPair(normURL, apiKey); err != nil {
			writeAPIError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	claims, _ := auth.UserFromContext(r.Context())
	updatedBy := ""
	if claims != nil {
		updatedBy = claims.Email
	}
	rec := db.AISettingsRecord{
		Provider:     provider,
		BaseURL:      normURL,
		APIKeyEnc:    apiKeyEnc,
		APIKeyMasked: apiKeyMasked,
		Model:        strings.TrimSpace(body.Model),
		UpdatedBy:    updatedBy,
		UpdatedAt:    time.Now().UTC(),
	}

	if err := api.Store.UpsertAISettings(r.Context(), rec); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to save ai settings")
		return
	}

	if dd, ok := api.Diagnoser.(*engine.DynamicDiagnoser); ok {
		dd.Reload(rec.Provider, rec.BaseURL, apiKey, rec.Model)
	}
	active := rec.Provider == "openai_compat" && apiKey != ""
	if dd, ok := api.Diagnoser.(*engine.DynamicDiagnoser); ok {
		active = dd.Status().Active
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"provider":       rec.Provider,
		"base_url":       rec.BaseURL,
		"api_key_masked": rec.APIKeyMasked,
		"has_api_key":    len(rec.APIKeyEnc) > 0,
		"model":          rec.Model,
		"updated_by":     rec.UpdatedBy,
		"updated_at":     rec.UpdatedAt,
		"active":         active,
	})
}

// TestAISettings tests connectivity to an OpenAI-compatible endpoint without persisting changes.
func (api *ServerAPI) TestAISettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		BaseURL string `json:"base_url"`
		APIKey  string `json:"api_key"`
		Model   string `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	apiKey := strings.TrimSpace(body.APIKey)
	if apiKey == "" {
		if existing, ok, err := api.Store.GetAISettings(r.Context()); err == nil && ok && len(existing.APIKeyEnc) > 0 {
			if dec, err := auth.DecryptSecret(existing.APIKeyEnc, api.Cfg.JWTSecret); err == nil {
				apiKey = dec
			}
		}
	}

	normURL, err := engine.ValidateAndNormalizeBaseURL(body.BaseURL)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateProviderPair(normURL, apiKey); err != nil {
		writeAPIError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	models, usedModel, latencyMs, err := engine.TestOpenAICompatConnection(ctx, normURL, apiKey, body.Model)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"ok":         false,
			"error":      err.Error(),
			"latency_ms": latencyMs,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"models":     models,
		"used_model": usedModel,
		"latency_ms": latencyMs,
	})
}

// RediagnoseIncident re-runs the active Diagnoser on an existing incident and returns the updated diagnosis.
func (api *ServerAPI) RediagnoseIncident(w http.ResponseWriter, r *http.Request) {
	incidentID := r.PathValue("id")
	if incidentID == "" {
		writeAPIError(w, http.StatusBadRequest, "missing incident id")
		return
	}

	incidents, err := api.Store.ListIncidents()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to load incidents")
		return
	}

	var target *db.Incident
	for i := range incidents {
		if incidents[i].ID == incidentID {
			target = &incidents[i]
			break
		}
	}
	if target == nil {
		writeAPIError(w, http.StatusNotFound, "incident not found")
		return
	}

	nodeAllowlist := catalog.NodeAllowlist{NodeID: target.NodeID}
	if node, ok, _ := api.Store.GetNode(r.Context(), target.NodeID); ok {
		nodeAllowlist = engine.ResolveNodeAllowlist(target.NodeID, node.Allowlist)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	diag, err := api.Diagnoser.Diagnose(ctx, engine.IncidentContext{
		NodeID:      target.NodeID,
		Kind:        target.Kind,
		Resource:    target.Resource,
		Service:     target.Service,
		LogLine:     target.LogLine,
		ContextLogs: target.ContextLogs,
		Allowlist:   nodeAllowlist,
	})
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "rediagnosis failed")
		return
	}

	target.Diagnosis = diag.Cause
	target.Remediation = diag.Evidence
	target.Plan = diag.Plan
	target.ProposedAction = diag.ActionID
	target.ProposedParams = diag.Params
	target.ManualOnly = diag.ManualOnly
	if err := api.Store.UpdateIncidentDiagnosis(r.Context(), *target); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to persist rediagnosis")
		return
	}
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    claimsIDOrEmpty(r),
		Event:      "incident.rediagnosed",
		TargetType: "incident",
		TargetID:   target.ID,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"incident_id":   target.ID,
		"diagnosis":     target.Diagnosis,
		"diagnosis_obj": diag,
		"incident":      target,
	})
}

func claimsIDOrEmpty(r *http.Request) string {
	if claims, ok := auth.UserFromContext(r.Context()); ok && claims != nil {
		return claims.UserID
	}
	return ""
}

func validateProviderPair(baseURL, apiKey string) error {
	lowerURL := strings.ToLower(strings.TrimSpace(baseURL))
	key := strings.TrimSpace(apiKey)
	if strings.Contains(lowerURL, "api.openai.com") && strings.HasPrefix(key, "oc_") {
		return fmt.Errorf("la API key parece ser de OpenCode; selecciona OpenCode Go u OpenCode Console como URL base")
	}
	return nil
}
