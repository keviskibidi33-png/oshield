package api

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

var nodeIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

var allowedArtifacts = map[string]struct{}{
	"ozyagent-linux-amd64":    {},
	"ozyagent-linux-arm64":    {},
	"ozy-exec-linux-amd64":    {},
	"ozy-exec-linux-arm64":    {},
	"SHA256SUMS":              {},
	"allowlist-docker.yaml":   {},
	"allowlist-pve.yaml":      {},
	"docker-socket-proxy.yml": {},
}

// IssueNodeToken generates or rotates the per-node agent token (owner only).
// The plaintext token is returned exactly once and only its SHA-256 hash is stored.
func (api *ServerAPI) IssueNodeToken(w http.ResponseWriter, r *http.Request) {
	nodeID := strings.TrimSpace(r.PathValue("id"))
	if !nodeIDPattern.MatchString(nodeID) {
		writeAPIError(w, http.StatusBadRequest, "invalid node id")
		return
	}
	claims, _ := auth.UserFromContext(r.Context())
	raw, err := auth.RandomToken(24)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to generate node token")
		return
	}
	hash := auth.HashToken(raw)
	if err := api.Store.UpsertNodeToken(r.Context(), db.NodeTokenRecord{
		TokenHash: hash,
		NodeID:    nodeID,
		Label:     "issued-by-owner",
		CreatedAt: time.Now().UTC(),
	}); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to store node token")
		return
	}
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    claimsUserID(claims),
		Event:      "node.token_issued",
		TargetType: "node",
		TargetID:   nodeID,
		Details:    map[string]string{"fingerprint": hash[:12]},
	})
	writeJSON(w, http.StatusCreated, map[string]string{
		"node_id": nodeID,
		"token":   raw,
	})
}

func claimsUserID(claims *auth.UserClaims) string {
	if claims == nil {
		return ""
	}
	return claims.UserID
}

func (api *ServerAPI) artifactDir() string {
	if api.Cfg != nil && api.Cfg.ArtifactDir != "" {
		return api.Cfg.ArtifactDir
	}
	return "/app/artifacts"
}

// GetAgentInstallScript serves the node installer to authenticated agents.
func (api *ServerAPI) GetAgentInstallScript(w http.ResponseWriter, r *http.Request) {
	content, err := os.ReadFile(filepath.Join(api.artifactDir(), "install.sh"))
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "install script not available")
		return
	}
	w.Header().Set("Content-Type", "text/x-shellscript")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

// GetAgentArtifact serves a whitelisted agent binary, checksum list or allowlist template.
func (api *ServerAPI) GetAgentArtifact(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, ok := allowedArtifacts[name]; !ok {
		writeAPIError(w, http.StatusNotFound, "artifact not found")
		return
	}
	path := filepath.Join(api.artifactDir(), name)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		writeAPIError(w, http.StatusNotFound, "artifact not found")
		return
	}
	if strings.HasSuffix(name, "SHA256SUMS") || strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	http.ServeFile(w, r, path)
}
