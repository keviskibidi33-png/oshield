package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/automation"
	"github.com/ozyshield/ozyshield-server/internal/config"
	"github.com/ozyshield/ozyshield-server/internal/coolify"
	"github.com/ozyshield/ozyshield-server/internal/db"
	"github.com/ozyshield/ozyshield-server/internal/engine"
	"github.com/ozyshield/ozyshield-server/internal/knowledge"
	"github.com/ozyshield/ozyshield-server/internal/notify"
	"github.com/ozyshield/ozyshield-server/internal/remediation"
	"github.com/ozyshield/ozyshield-shared/catalog"
	"github.com/ozyshield/ozyshield-shared/logsig"
)

// ServerAPI encapsulates the store, auth token manager, diagnoser, assistant, remediation service, and cache.
type ServerAPI struct {
	Store       db.Store
	Cache       *engine.DiagnosticsCache
	Diagnoser   engine.Diagnoser
	Assistant   engine.Assistant
	Notifier    notify.Notifier
	Remediation *remediation.Service
	Automation  *automation.Service
	Knowledge   *knowledge.Store
	Coolify     *coolify.Client
	Tokens      *auth.TokenManager
	teams       *TeamStore
	Cfg         *config.Config
	StartedAt   time.Time
}

// NewServerAPI initializes a ServerAPI instance and ensures the configured owner account exists.
func NewServerAPI(store db.Store, cache *engine.DiagnosticsCache, cfg *config.Config) *ServerAPI {
	if cfg == nil {
		cfg = &config.Config{DefaultRole: auth.RoleMember}
	}
	diag := engine.NewDynamicDiagnoser()
	if store != nil && cfg.JWTSecret != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if rec, ok, err := store.GetAISettings(ctx); err == nil && ok {
			var apiKey string
			if len(rec.APIKeyEnc) > 0 {
				if dec, err := auth.DecryptSecret(rec.APIKeyEnc, cfg.JWTSecret); err == nil {
					apiKey = dec
				}
			}
			diag.Reload(rec.Provider, rec.BaseURL, apiKey, rec.Model)
		}
		cancel()
	}
	notif := notify.NewDefaultNotifier()
	assistant := engine.NewAssistant(diag)
	kb := loadRunbooks(cfg.RunbookDir)
	api := &ServerAPI{
		Store:       store,
		Cache:       cache,
		Diagnoser:   diag,
		Assistant:   assistant,
		Notifier:    notif,
		Remediation: remediation.NewService(store, diag, notif),
		Knowledge:   kb,
		Tokens:      auth.NewTokenManager(cfg.JWTSecret),
		teams:       NewTeamStore(),
		Cfg:         cfg,
		StartedAt:   time.Now().UTC(),
	}
	api.Automation = automation.NewService(store, assistant, notif, kb, automation.SMTPConfig{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Pass: cfg.SMTPPass, From: cfg.SMTPFrom,
	})
	api.Coolify = loadCoolifyClient(cfg)
	api.Automation.Coolify = api.Coolify
	api.ensureOwnerUser()
	return api
}

func loadCoolifyClient(cfg *config.Config) *coolify.Client {
	if cfg == nil || strings.TrimSpace(cfg.CoolifyAPIURL) == "" || strings.TrimSpace(cfg.CoolifyTokenFile) == "" {
		return nil
	}
	raw, err := os.ReadFile(cfg.CoolifyTokenFile)
	if err != nil {
		slog.Warn("coolify read-only token file unavailable; integration disabled")
		return nil
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		slog.Warn("coolify read-only token file is empty; integration disabled")
		return nil
	}
	return coolify.NewClient(cfg.CoolifyAPIURL, token)
}

func loadRunbooks(primary string) *knowledge.Store {
	candidates := []string{
		primary,
		"docs/runbooks",
		"../docs/runbooks",
		"../../docs/runbooks",
		"../../../docs/runbooks",
		"../../../../docs/runbooks",
	}
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			if store := knowledge.Load(dir); len(store.List()) > 0 {
				return store
			}
		}
	}
	return knowledge.Load("")
}

func (api *ServerAPI) ensureOwnerUser() {
	if api.Cfg.AdminEmail == "" || api.Cfg.AdminPassword == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	email := strings.TrimSpace(strings.ToLower(api.Cfg.AdminEmail))
	if _, found, err := api.Store.GetUserByEmail(ctx, email); err == nil && found {
		return
	}
	hash, err := auth.HashPassword(api.Cfg.AdminPassword)
	if err != nil {
		slog.Error("failed to hash owner password", "error", err)
		return
	}
	if err := api.Store.UpsertUser(ctx, db.UserRecord{
		ID:           "owner-001",
		Name:         "Owner",
		Email:        email,
		PasswordHash: hash,
		Role:         auth.RoleOwner,
	}); err != nil {
		slog.Error("failed to seed owner user", "error", err)
	}
}

// GetHealth returns basic service liveness and uptime.
func (api *ServerAPI) GetHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":         "ok",
		"version":        "0.2.0",
		"uptime_seconds": int(time.Since(api.StartedAt).Seconds()),
	})
}

// GetInstallScript serves the install.sh script without embedding secrets in URLs.
func (api *ServerAPI) GetInstallScript(w http.ResponseWriter, r *http.Request) {
	installPath := "install.sh"
	if _, err := os.Stat(installPath); os.IsNotExist(err) {
		installPath = filepath.Join("..", "install.sh")
	}

	content, err := os.ReadFile(installPath)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "install.sh not found on server")
		return
	}

	w.Header().Set("Content-Type", "text/x-shellscript")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

// RegisterDiscovery registers VM system mapping metrics sent by an authenticated agent.
func (api *ServerAPI) RegisterDiscovery(w http.ResponseWriter, r *http.Request) {
	type DiscoveryPayload struct {
		NodeID    string `json:"node_id"`
		SystemMap struct {
			Hostname  string            `json:"hostname"`
			OS        string            `json:"os"`
			Platform  string            `json:"platform"`
			CPUCount  int               `json:"cpu_count"`
			Services  map[string]string `json:"services"`
			Timestamp time.Time         `json:"timestamp"`
		} `json:"system_map"`
	}

	var payload DiscoveryPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	authNodeID, _ := auth.AgentNodeFromContext(r.Context())
	if payload.NodeID == "" {
		payload.NodeID = authNodeID
	}
	if payload.NodeID == "" || (authNodeID != "" && payload.NodeID != authNodeID) {
		writeAPIError(w, http.StatusForbidden, "node_id mismatch")
		return
	}

	node := db.Node{
		NodeID:   payload.NodeID,
		Name:     payload.SystemMap.Hostname,
		OS:       payload.SystemMap.OS,
		Platform: payload.SystemMap.Platform,
		CPUCount: payload.SystemMap.CPUCount,
		Services: payload.SystemMap.Services,
	}

	if err := api.Store.RegisterNode(node); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to register node")
		return
	}

	slog.Info("node discovery registered", "node_id", node.NodeID, "os", node.OS)
	writeJSON(w, http.StatusOK, map[string]string{"status": "registered"})
}

// IngestTelemetry receives sanitized log error strings, diagnoses them, and records incidents.
func (api *ServerAPI) IngestTelemetry(w http.ResponseWriter, r *http.Request) {
	type TelemetryPayload struct {
		NodeID    string    `json:"node_id"`
		LogLine   string    `json:"log_line"`
		Service   string    `json:"service"`
		Timestamp time.Time `json:"timestamp"`
	}

	var payload TelemetryPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	authNodeID, _ := auth.AgentNodeFromContext(r.Context())
	if payload.NodeID == "" {
		payload.NodeID = authNodeID
	}
	if payload.NodeID == "" || payload.LogLine == "" {
		writeAPIError(w, http.StatusBadRequest, "missing node_id or log_line")
		return
	}
	if authNodeID != "" && payload.NodeID != authNodeID {
		writeAPIError(w, http.StatusForbidden, "node_id mismatch")
		return
	}

	if !logsig.Actionable(payload.LogLine) {
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "ignored", "reason": "non-actionable log noise"})
		return
	}
	service := strings.TrimSpace(payload.Service)
	if service == "" {
		service = "system"
	}
	if payload.Timestamp.IsZero() {
		payload.Timestamp = time.Now().UTC()
	}
	signature := logsig.Signature(service, payload.LogLine)
	var nodeAllowlist catalog.NodeAllowlist
	if node, ok, _ := api.Store.GetNode(r.Context(), payload.NodeID); ok {
		nodeAllowlist = engine.ResolveNodeAllowlist(payload.NodeID, node.Allowlist)
	} else {
		nodeAllowlist = catalog.NodeAllowlist{NodeID: payload.NodeID}
	}
	diag, err := engine.HeuristicDiagnoser{}.Diagnose(r.Context(), engine.IncidentContext{
		NodeID:    payload.NodeID,
		Kind:      "log",
		Resource:  signature,
		Service:   service,
		LogLine:   payload.LogLine,
		Allowlist: nodeAllowlist,
	})
	if err != nil {
		diag = engine.Diagnosis{
			Cause:      "Log de error detectado; la causa raíz no está confirmada automáticamente.",
			Plan:       []string{"Confirmar el contexto y el estado actual del servicio antes de concluir un fallo."},
			ManualOnly: true,
		}
	}

	incidentID := "inc_" + time.Now().UTC().Format("20060102150405") + "_" + strings.ToLower(payload.NodeID[:min(len(payload.NodeID), 4)])
	incident := db.Incident{
		ID:             incidentID,
		NodeID:         payload.NodeID,
		Fingerprint:    payload.NodeID + ":log:" + signature,
		Kind:           "log",
		Resource:       signature,
		LogLine:        payload.LogLine,
		Service:        service,
		Diagnosis:      diag.Cause,
		Remediation:    append([]string{payload.LogLine}, diag.Evidence...),
		Plan:           diag.Plan,
		Verification:   diag.Verification,
		ProposedAction: diag.ActionID,
		ProposedParams: diag.Params,
		ManualOnly:     diag.ManualOnly,
		Status:         "critical",
		Occurrences:    1,
		Timestamp:      payload.Timestamp,
	}

	savedIncident, created, err := api.Store.UpsertIncidentByFingerprint(r.Context(), incident)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to save incident")
		return
	}
	if !created {
		slog.Info("log incident grouped", "incident_id", savedIncident.ID, "node_id", payload.NodeID, "signature", signature, "occurrences", savedIncident.Occurrences)
	}
	writeJSON(w, http.StatusAccepted, savedIncident)
}

// ListNodes serves all registered nodes.
func (api *ServerAPI) ListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := api.Store.ListNodes()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list nodes")
		return
	}
	writeJSON(w, http.StatusOK, nodes)
}

// ListIncidents serves all telemetry incidents.
func (api *ServerAPI) ListIncidents(w http.ResponseWriter, r *http.Request) {
	incidents, err := api.Store.ListIncidents()
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list incidents")
		return
	}
	writeJSON(w, http.StatusOK, incidents)
}

// SimulateCrash triggers a mock telemetry incident for testing (owner only).
func (api *ServerAPI) SimulateCrash(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Scenario string `json:"scenario"`
		NodeID   string `json:"node_id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}

	scenario := strings.TrimSpace(body.Scenario)
	if scenario == "" {
		scenario = "postgres_lock"
	}

	nodeID := strings.TrimSpace(body.NodeID)
	var kind, resource, service, logLine, contextLogs string

	switch scenario {
	case "supabase_auth_down":
		if nodeID == "" {
			nodeID = "vm100"
		}
		kind = "docker_down"
		resource = "supabase-auth"
		service = "supabase-auth"
		logLine = "[CRITICAL] container supabase-auth exited with code 137 (OOMKilled)."
		contextLogs = "2026-12-21T17:00:00Z ERROR gotrue: database connection refused"
	case "disk_critical":
		if nodeID == "" {
			nodeID = "vm100"
		}
		kind = "disk_critical"
		resource = "/var/lib/docker"
		service = "docker"
		logLine = "[CRITICAL] disk usage on /var/lib/docker reached 96%."
		contextLogs = "Filesystem /dev/sda1 96% used; docker overlay2 consuming 42GB"
	case "pve_vm_down":
		if nodeID == "" {
			nodeID = "pve1"
		}
		kind = "vm_down"
		resource = "102"
		service = "qemu-server"
		logLine = "[CRITICAL] Proxmox VM 102 is stopped unexpectedly."
		contextLogs = "qm status 102: stopped; last exit status: 1"
	default: // postgres_lock
		if nodeID == "" {
			nodeID = "vm-primary-postgres"
		}
		kind = "log"
		resource = "postgresql"
		service = "postgresql"
		logLine = "[CRITICAL] postgresql database query failed: lock timeout after 10000ms. transaction blocked."
		contextLogs = "ERROR: canceling statement due to lock timeout"
	}

	allowlist := simulatedAllowlist(nodeID, scenario)
	node, nodeFound, _ := api.Store.GetNode(r.Context(), nodeID)
	if nodeFound {
		if existing := engine.ResolveNodeAllowlist(nodeID, node.Allowlist); !isAllowlistEmpty(existing) {
			allowlist = existing
		}
	} else {
		_ = api.Store.RegisterNode(db.Node{
			NodeID:   nodeID,
			Name:     nodeID,
			OS:       "linux",
			Platform: "amd64",
			CPUCount: 2,
			Services: simulatedNodeServices(scenario),
			Mode:     "dry_run",
		})
	}
	// Persist a safe simulator allowlist when the node has never reported one,
	// so subsequent approvals and re-diagnoses evaluate the same catalog rules.
	if current, ok, _ := api.Store.GetNode(r.Context(), nodeID); ok {
		if isAllowlistEmpty(engine.ResolveNodeAllowlist(nodeID, current.Allowlist)) {
			if raw, err := json.Marshal(allowlist); err == nil {
				_ = api.Store.TouchNodeHeartbeat(r.Context(), nodeID, "simulator", "dry_run", raw)
			}
		}
	}

	diag, err := api.Diagnoser.Diagnose(r.Context(), engine.IncidentContext{
		NodeID:      nodeID,
		Kind:        kind,
		Resource:    resource,
		Service:     service,
		LogLine:     logLine,
		ContextLogs: contextLogs,
		Allowlist:   allowlist,
	})
	if err != nil {
		diag = engine.Diagnosis{Cause: "Error ejecutando diagnóstico", ManualOnly: true}
	}

	incidentID := "inc_sim_" + time.Now().UTC().Format("150405.000")
	incidentID = strings.ReplaceAll(incidentID, ".", "")
	incident := db.Incident{
		ID:             incidentID,
		NodeID:         nodeID,
		Kind:           kind,
		Resource:       resource,
		LogLine:        logLine,
		ContextLogs:    contextLogs,
		Service:        service,
		Diagnosis:      diag.Cause,
		Remediation:    diag.Evidence,
		Plan:           diag.Plan,
		Verification:   diag.Verification,
		ProposedAction: diag.ActionID,
		ProposedParams: diag.Params,
		ManualOnly:     diag.ManualOnly,
		Status:         "critical",
		Timestamp:      time.Now().UTC(),
	}

	savedIncident, err := api.Store.AddIncident(incident)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to save simulated incident")
		return
	}
	writeJSON(w, http.StatusOK, savedIncident)
}

func simulatedAllowlist(nodeID, scenario string) catalog.NodeAllowlist {
	al := catalog.NodeAllowlist{
		Version:            1,
		Mode:               "dry_run",
		NodeID:             nodeID,
		Containers:         []string{".*"},
		SystemdUnits:       []string{"docker", "tailscaled", "qemu-guest-agent"},
		JournalVacuumSizes: []string{"200M", "500M", "1G"},
		AllowedVMIDs:       []string{"100"},
	}
	switch scenario {
	case "supabase_auth_down":
		al.Containers = []string{"^supabase-auth$"}
	case "pve_vm_down":
		al.AllowedVMIDs = []string{"100", "102"}
	}
	return al
}

func simulatedNodeServices(scenario string) map[string]string {
	switch scenario {
	case "supabase_auth_down":
		return map[string]string{"docker": "active", "supabase-auth": "active"}
	case "disk_critical":
		return map[string]string{"docker": "active"}
	case "pve_vm_down":
		return map[string]string{"qemu-server": "active"}
	default:
		return map[string]string{"postgresql": "active"}
	}
}

func isAllowlistEmpty(al catalog.NodeAllowlist) bool {
	return len(al.Containers) == 0 && len(al.SystemdUnits) == 0 &&
		len(al.JournalVacuumSizes) == 0 && len(al.AllowedVMIDs) == 0
}

// UpdateIncidentStatus updates an incident's workflow status.
func (api *ServerAPI) UpdateIncidentStatus(w http.ResponseWriter, r *http.Request) {
	type StatusPayload struct {
		Status string `json:"status"`
	}
	var payload StatusPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	switch payload.Status {
	case "acknowledged", "resolved", "critical", "annulled":
	default:
		writeAPIError(w, http.StatusBadRequest, "invalid status")
		return
	}

	incidentID := r.PathValue("id")
	if incidentID == "" {
		writeAPIError(w, http.StatusBadRequest, "missing incident id")
		return
	}

	updated, err := api.Store.UpdateIncident(incidentID, payload.Status)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "incident not found")
		return
	}

	slog.Info("incident status updated", "incident_id", incidentID, "status", payload.Status)
	writeJSON(w, http.StatusOK, updated)
}

// AssignIncidentToTeam assigns an incident to a specific team.
func (api *ServerAPI) AssignIncidentToTeam(w http.ResponseWriter, r *http.Request) {
	type TeamPayload struct {
		Team string `json:"team"`
	}
	var payload TeamPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Team == "" {
		writeAPIError(w, http.StatusBadRequest, "missing team name")
		return
	}

	incidentID := r.PathValue("id")
	if incidentID == "" {
		writeAPIError(w, http.StatusBadRequest, "missing incident id")
		return
	}

	updated, err := api.Store.UpdateIncidentTeam(incidentID, payload.Team)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "incident not found")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

// ListAIModels fetches available models from the configured OpenAI-compatible provider (owner only).
func (api *ServerAPI) ListAIModels(w http.ResponseWriter, r *http.Request) {
	lister, ok := api.Diagnoser.(interface {
		ListModels(ctx context.Context) ([]string, error)
	})
	if !ok {
		writeJSON(w, http.StatusOK, map[string]interface{}{"models": []string{}, "mode": "heuristic"})
		return
	}
	models, err := lister.ListModels(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, "failed to fetch models from AI provider")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"models": models, "mode": "openai_compat"})
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeAPIError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
