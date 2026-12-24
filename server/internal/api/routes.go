package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

// RegisterRoutes binds all endpoints with explicit authentication and CORS policies.
func RegisterRoutes(mux *http.ServeMux, api *ServerAPI) {
	loginLimiter := auth.NewRateLimiter(10, time.Minute)
	chatLimiter := auth.NewRateLimiter(20, time.Minute)
	cors := api.corsMiddleware()
	maxBody := auth.MaxBody(maxRequestBodyBytes)

	requireAnyUser := auth.RequireUser(api.Tokens, auth.RoleOwner, auth.RoleMember)
	requireOwner := auth.RequireUser(api.Tokens, auth.RoleOwner)
	requireAgent := auth.RequireAgent(api.Store)

	// 1. Public health & auth endpoints (no unauthenticated admin/data routes)
	mux.HandleFunc("GET /v1/health", chain(api.GetHealth, cors))
	mux.HandleFunc("GET /v1/config", chain(api.GetConfig, cors))
	mux.HandleFunc("POST /v1/auth/login", chain(api.Login, cors, maxBody, loginLimiter.Limit))
	mux.HandleFunc("POST /v1/auth/refresh", chain(api.RefreshSession, cors, maxBody, loginLimiter.Limit))
	mux.HandleFunc("POST /v1/auth/logout", chain(api.Logout, cors, maxBody))

	// 2. Authenticated user session & TOTP endpoints
	mux.HandleFunc("POST /v1/auth/validate", chain(api.ValidateToken, cors, requireAnyUser))
	mux.HandleFunc("POST /v1/auth/totp/enroll", chain(api.EnrollTOTP, cors, requireOwner))
	mux.HandleFunc("POST /v1/auth/totp/verify", chain(api.VerifyTOTPEnrollment, cors, maxBody, requireOwner))

	// 3. Agent-facing endpoints (per-node Bearer token)
	mux.HandleFunc("POST /v1/discovery", chain(api.RegisterDiscovery, cors, maxBody, requireAgent))
	mux.HandleFunc("POST /v1/telemetry", chain(api.IngestTelemetry, cors, maxBody, requireAgent))
	mux.HandleFunc("POST /v1/agent/heartbeat", chain(api.Heartbeat, cors, maxBody, requireAgent))
	mux.HandleFunc("GET /v1/agent/install.sh", chain(api.GetAgentInstallScript, cors, requireAgent))
	mux.HandleFunc("GET /v1/agent/artifacts/{name}", chain(api.GetAgentArtifact, cors, requireAgent))
	mux.HandleFunc("POST /v1/agent/incidents", chain(api.ReportAgentIncident, cors, maxBody, requireAgent))
	mux.HandleFunc("GET /v1/agent/actions", chain(api.PullAgentActions, cors, requireAgent))
	mux.HandleFunc("POST /v1/agent/actions/{id}/result", chain(api.ReportActionResult, cors, maxBody, requireAgent))

	// 3b. Device enrollment, FCM, and HITL approvals (owner only)
	mux.HandleFunc("POST /v1/devices/enroll/start", chain(api.StartDeviceEnroll, cors, requireOwner))
	mux.HandleFunc("POST /v1/devices/enroll/complete", chain(api.CompleteDeviceEnroll, cors, maxBody, requireOwner))
	mux.HandleFunc("GET /v1/devices", chain(api.ListDevices, cors, requireOwner))
	mux.HandleFunc("POST /v1/devices/{id}/revoke", chain(api.RevokeDevice, cors, requireOwner))
	mux.HandleFunc("POST /v1/devices/fcm", chain(api.RegisterFCMToken, cors, maxBody, requireAnyUser))
	mux.HandleFunc("POST /v1/approvals", chain(api.SubmitApproval, cors, maxBody, requireOwner))
	mux.HandleFunc("POST /v1/approvals/{id}/reject", chain(api.RejectApproval, cors, requireOwner))
	mux.HandleFunc("GET /v1/actions", chain(api.ListActions, cors, requireOwner))
	mux.HandleFunc("POST /v1/actions/{id}/cancel", chain(api.CancelAction, cors, requireOwner))

	// 4. Dashboard / mobile app endpoints (authenticated users)
	mux.HandleFunc("GET /v1/install.sh", chain(api.GetInstallScript, cors, requireOwner))
	mux.HandleFunc("GET /v1/nodes", chain(api.ListNodes, cors, requireAnyUser))
	mux.HandleFunc("POST /v1/nodes/{id}/token", chain(api.IssueNodeToken, cors, requireOwner))
	mux.HandleFunc("GET /v1/incidents", chain(api.ListIncidents, cors, requireAnyUser))
	mux.HandleFunc("GET /v1/activity", chain(api.ListActivity, cors, requireAnyUser))
	mux.HandleFunc("PUT /v1/incidents/{id}", chain(api.UpdateIncidentStatus, cors, maxBody, requireOwner))
	mux.HandleFunc("PUT /v1/incidents/{id}/team", chain(api.AssignIncidentToTeam, cors, maxBody, requireOwner))
	mux.HandleFunc("POST /v1/incidents/{id}/rediagnose", chain(api.RediagnoseIncident, cors, requireOwner))
	mux.HandleFunc("POST /v1/simulate-crash", chain(api.SimulateCrash, cors, maxBody, requireOwner))

	// 5. Teams (owner manages, members can read)
	mux.HandleFunc("GET /v1/teams", chain(api.ListTeams, cors, requireAnyUser))
	mux.HandleFunc("POST /v1/teams", chain(api.CreateTeam, cors, maxBody, requireOwner))
	mux.HandleFunc("PUT /v1/teams/{id}", chain(api.UpdateTeam, cors, maxBody, requireOwner))
	mux.HandleFunc("DELETE /v1/teams/{id}", chain(api.DeleteTeam, cors, requireOwner))

	// 6. Users & Audit (owner only)
	mux.HandleFunc("GET /v1/users", chain(api.ListUsers, cors, requireOwner))
	mux.HandleFunc("GET /v1/users/me", chain(api.GetCurrentUser, cors, requireAnyUser))
	mux.HandleFunc("POST /v1/users", chain(api.CreateUser, cors, maxBody, requireOwner))
	mux.HandleFunc("DELETE /v1/users/{id}", chain(api.DeleteUser, cors, requireOwner))
	mux.HandleFunc("GET /v1/audit", chain(api.ListAuditLogs, cors, requireOwner))
	mux.HandleFunc("GET /v1/ai/models", chain(api.ListAIModels, cors, requireOwner))
	mux.HandleFunc("GET /v1/ai/settings", chain(api.GetAISettings, cors, requireOwner))
	mux.HandleFunc("PUT /v1/ai/settings", chain(api.UpdateAISettings, cors, maxBody, requireOwner))
	mux.HandleFunc("POST /v1/ai/test", chain(api.TestAISettings, cors, maxBody, requireOwner))
	mux.HandleFunc("GET /v1/runbooks", chain(api.ListRunbooks, cors, requireAnyUser))
	mux.HandleFunc("GET /v1/runbooks/{slug}", chain(api.GetRunbook, cors, requireAnyUser))

	// 6b. Scheduled read-only AI automations (owner only)
	mux.HandleFunc("GET /v1/automations", chain(api.ListAutomations, cors, requireOwner))
	mux.HandleFunc("POST /v1/automations", chain(api.CreateAutomation, cors, maxBody, requireOwner))
	mux.HandleFunc("PUT /v1/automations/{id}", chain(api.UpdateAutomation, cors, maxBody, requireOwner))
	mux.HandleFunc("DELETE /v1/automations/{id}", chain(api.DeleteAutomation, cors, requireOwner))
	mux.HandleFunc("POST /v1/automations/{id}/run", chain(api.RunAutomationNow, cors, maxBody, requireOwner))
	mux.HandleFunc("GET /v1/automations/{id}/runs", chain(api.ListAutomationRuns, cors, requireOwner))

	// 7. Proactive AI Chat (authenticated users; materializing proposals is owner-only)
	mux.HandleFunc("GET /v1/chat/sessions", chain(api.ListChatSessions, cors, requireAnyUser))
	mux.HandleFunc("POST /v1/chat/sessions", chain(api.CreateChatSession, cors, maxBody, requireAnyUser))
	mux.HandleFunc("GET /v1/chat/sessions/{id}/messages", chain(api.ListChatMessages, cors, requireAnyUser))
	mux.HandleFunc("DELETE /v1/chat/sessions/{id}", chain(api.DeleteChatSession, cors, requireAnyUser))
	mux.HandleFunc("POST /v1/chat/messages", chain(api.PostChatMessage, cors, maxBody, chatLimiter.Limit, requireAnyUser))
	mux.HandleFunc("POST /v1/chat/health-brief", chain(api.PostChatHealthBrief, cors, maxBody, chatLimiter.Limit, requireAnyUser))
	mux.HandleFunc("POST /v1/chat/proposals/{id}/materialize", chain(api.MaterializeChatProposal, cors, maxBody, requireOwner))

	// 8. Production SPA serving from the same origin when OZY_WEB_DIR is configured.
	if api.Cfg != nil && api.Cfg.WebDir != "" {
		if info, err := os.Stat(api.Cfg.WebDir); err == nil && info.IsDir() {
			mux.HandleFunc("GET /", chain(serveSPA(api.Cfg.WebDir), cors))
		}
	}
}

func serveSPA(webDir string) http.HandlerFunc {
	fs := http.FileServer(http.Dir(webDir))
	indexPath := filepath.Join(webDir, "index.html")
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1" || strings.HasPrefix(r.URL.Path, "/v1/") {
			writeAPIError(w, http.StatusNotFound, "not found")
			return
		}
		clean := filepath.Clean("/" + r.URL.Path)
		target := filepath.Join(webDir, filepath.FromSlash(clean))
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, indexPath)
	}
}

func chain(h http.HandlerFunc, mws ...func(http.HandlerFunc) http.HandlerFunc) http.HandlerFunc {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

func (api *ServerAPI) corsMiddleware() func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" && api.isAllowedOrigin(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
			isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
			if isHTTPS {
				w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
			}
			if strings.HasPrefix(r.URL.Path, "/v1/") {
				w.Header().Set("Cache-Control", "no-store")
			} else {
				w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' https://fonts.gstatic.com data:; img-src 'self' data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
			}
			if isHTTPS {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next(w, r)
		}
	}
}

func (api *ServerAPI) isAllowedOrigin(origin string) bool {
	if strings.HasPrefix(origin, "https://") && strings.HasSuffix(origin, ".ts.net") {
		return true
	}
	for _, allowed := range api.Cfg.CORSOrigins {
		if origin == allowed {
			return true
		}
	}
	return false
}
