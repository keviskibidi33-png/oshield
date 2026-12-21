package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

// UserResponse is the safe user representation sent to clients (no secrets).
type UserResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
	Avatar      string `json:"avatar"`
}

func toResponse(u db.UserRecord) UserResponse {
	return UserResponse{
		ID:          u.ID,
		Name:        u.Name,
		Email:       u.Email,
		Role:        u.Role,
		TOTPEnabled: u.TOTPEnabled,
		Avatar:      u.Avatar,
	}
}

func toResponseList(users []db.UserRecord) []UserResponse {
	out := make([]UserResponse, len(users))
	for i, u := range users {
		out[i] = toResponse(u)
	}
	return out
}

// ListUsers returns all users (owner only).
func (api *ServerAPI) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := api.Store.ListUsers(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list users")
		return
	}
	writeJSON(w, http.StatusOK, toResponseList(users))
}

// GetCurrentUser returns the authenticated user from JWT context.
func (api *ServerAPI) GetCurrentUser(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	user, found, err := api.Store.GetUserByID(r.Context(), claims.UserID)
	if err != nil || !found {
		writeAPIError(w, http.StatusNotFound, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, toResponse(user))
}

// CreateUser creates a new user when registration is enabled (owner only).
func (api *ServerAPI) CreateUser(w http.ResponseWriter, r *http.Request) {
	if !api.Cfg.EnableRegister {
		writeAPIError(w, http.StatusForbidden, "user registration is disabled")
		return
	}

	type CreatePayload struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	var p CreatePayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}

	p.Name = strings.TrimSpace(p.Name)
	p.Email = strings.TrimSpace(strings.ToLower(p.Email))
	if p.Name == "" || p.Email == "" || len(p.Password) < 10 {
		writeAPIError(w, http.StatusBadRequest, "name, email and password (>= 10 chars) are required")
		return
	}

	if _, exists, err := api.Store.GetUserByEmail(r.Context(), p.Email); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to check email")
		return
	} else if exists {
		writeAPIError(w, http.StatusConflict, "email already exists")
		return
	}

	hash, err := auth.HashPassword(p.Password)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to hash password")
		return
	}

	// Never allow creating another owner via API; default to member.
	role := auth.RoleMember
	if p.Role == auth.RoleMember {
		role = auth.RoleMember
	}

	idTok, _ := auth.RandomToken(8)
	u := db.UserRecord{
		ID:           "usr_" + idTok,
		Name:         p.Name,
		Email:        p.Email,
		PasswordHash: hash,
		Role:         role,
	}
	if err := api.Store.UpsertUser(r.Context(), u); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to create user")
		return
	}

	actor, _ := auth.UserFromContext(r.Context())
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    actor.UserID,
		Event:      "user.created",
		TargetType: "user",
		TargetID:   u.ID,
	})

	writeJSON(w, http.StatusCreated, toResponse(u))
}

// GetConfig returns non-sensitive public configuration flags.
func (api *ServerAPI) GetConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"registration_enabled": api.Cfg.EnableRegister,
		"default_role":         api.Cfg.DefaultRole,
	})
}

// DeleteUser removes a non-owner user (owner only).
func (api *ServerAPI) DeleteUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	deleted, err := api.Store.DeleteUser(r.Context(), userID)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to delete user")
		return
	}
	if !deleted {
		writeAPIError(w, http.StatusForbidden, "cannot delete user")
		return
	}
	actor, _ := auth.UserFromContext(r.Context())
	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    actor.UserID,
		Event:      "user.deleted",
		TargetType: "user",
		TargetID:   userID,
	})
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ListAuditLogs returns recent immutable audit entries (owner only).
func (api *ServerAPI) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	entries, err := api.Store.ListAuditLogs(r.Context(), 100)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to list audit logs")
		return
	}
	writeJSON(w, http.StatusOK, entries)
}
