package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ozyshield/ozyshield-server/internal/auth"
	"github.com/ozyshield/ozyshield-server/internal/db"
)

// Login authenticates a user with email + password (bcrypt) and issues short-lived JWT + rotating refresh token.
func (api *ServerAPI) Login(w http.ResponseWriter, r *http.Request) {
	type LoginPayload struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	var p LoginPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	p.Email = strings.TrimSpace(strings.ToLower(p.Email))
	if p.Email == "" || p.Password == "" {
		writeAPIError(w, http.StatusBadRequest, "missing email or password")
		return
	}

	user, found, err := api.Store.GetUserByEmail(r.Context(), p.Email)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "auth lookup failed")
		return
	}
	if !found || !auth.VerifyPassword(user.PasswordHash, p.Password) {
		_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
			ActorType:  "anonymous",
			ActorID:    p.Email,
			Event:      "auth.login_failed",
			TargetType: "user",
			TargetID:   p.Email,
		})
		writeAPIError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	accessTok, err := api.Tokens.IssueAccessToken(user.ID, user.Email, user.Role)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to issue access token")
		return
	}

	refreshRaw, err := auth.RandomToken(32)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to issue refresh token")
		return
	}
	if err := api.Store.SaveRefreshToken(r.Context(), db.RefreshTokenRecord{
		TokenHash: auth.HashToken(refreshRaw),
		UserID:    user.ID,
		ExpiresAt: time.Now().UTC().Add(auth.RefreshTokenTTL),
	}); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to persist session")
		return
	}

	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    user.ID,
		Event:      "auth.login_success",
		TargetType: "user",
		TargetID:   user.ID,
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"access_token":  accessTok,
		"refresh_token": refreshRaw,
		"expires_in":    int(auth.AccessTokenTTL.Seconds()),
		"user":          toResponse(user),
	})
}

// RefreshSession rotates a valid refresh token and issues a new access + refresh token pair.
func (api *ServerAPI) RefreshSession(w http.ResponseWriter, r *http.Request) {
	type RefreshPayload struct {
		RefreshToken string `json:"refresh_token"`
	}
	var p RefreshPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.RefreshToken == "" {
		writeAPIError(w, http.StatusBadRequest, "missing refresh_token")
		return
	}

	oldHash := auth.HashToken(p.RefreshToken)
	rec, ok, err := api.Store.GetRefreshToken(r.Context(), oldHash)
	if err != nil || !ok || rec.RevokedAt != nil || time.Now().UTC().After(rec.ExpiresAt) {
		writeAPIError(w, http.StatusUnauthorized, "invalid or expired refresh token")
		return
	}

	if err := api.Store.RevokeRefreshToken(r.Context(), oldHash); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to rotate session")
		return
	}

	user, found, err := api.Store.GetUserByID(r.Context(), rec.UserID)
	if err != nil || !found {
		writeAPIError(w, http.StatusUnauthorized, "user not found")
		return
	}

	accessTok, err := api.Tokens.IssueAccessToken(user.ID, user.Email, user.Role)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to issue access token")
		return
	}
	newRefresh, err := auth.RandomToken(32)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to issue refresh token")
		return
	}
	if err := api.Store.SaveRefreshToken(r.Context(), db.RefreshTokenRecord{
		TokenHash: auth.HashToken(newRefresh),
		UserID:    user.ID,
		ExpiresAt: time.Now().UTC().Add(auth.RefreshTokenTTL),
	}); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to persist session")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"access_token":  accessTok,
		"refresh_token": newRefresh,
		"expires_in":    int(auth.AccessTokenTTL.Seconds()),
	})
}

// Logout revokes the provided refresh token.
func (api *ServerAPI) Logout(w http.ResponseWriter, r *http.Request) {
	type LogoutPayload struct {
		RefreshToken string `json:"refresh_token"`
	}
	var p LogoutPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err == nil && p.RefreshToken != "" {
		_ = api.Store.RevokeRefreshToken(r.Context(), auth.HashToken(p.RefreshToken))
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

// EnrollTOTP generates a pending TOTP secret and otpauth URI for the authenticated owner.
func (api *ServerAPI) EnrollTOTP(w http.ResponseWriter, r *http.Request) {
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

	setup, err := auth.GenerateTOTPSecret(user.Email)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to generate TOTP secret")
		return
	}
	user.TOTPPendingSecret = setup.Secret
	if err := api.Store.UpsertUser(r.Context(), user); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to save TOTP setup")
		return
	}

	writeJSON(w, http.StatusOK, setup)
}

// VerifyTOTPEnrollment confirms the pending TOTP secret with a 6-digit code and activates TOTP.
func (api *ServerAPI) VerifyTOTPEnrollment(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	type VerifyPayload struct {
		Code string `json:"code"`
	}
	var p VerifyPayload
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.Code == "" {
		writeAPIError(w, http.StatusBadRequest, "missing code")
		return
	}

	user, found, err := api.Store.GetUserByID(r.Context(), claims.UserID)
	if err != nil || !found {
		writeAPIError(w, http.StatusNotFound, "user not found")
		return
	}
	if user.TOTPPendingSecret == "" {
		writeAPIError(w, http.StatusBadRequest, "no pending TOTP enrollment")
		return
	}
	if !auth.VerifyTOTP(user.TOTPPendingSecret, p.Code) {
		writeAPIError(w, http.StatusForbidden, "invalid TOTP code")
		return
	}

	user.TOTPSecret = user.TOTPPendingSecret
	user.TOTPPendingSecret = ""
	user.TOTPEnabled = true
	if err := api.Store.UpsertUser(r.Context(), user); err != nil {
		writeAPIError(w, http.StatusInternalServerError, "failed to activate TOTP")
		return
	}

	_ = api.Store.AppendAudit(r.Context(), db.AuditEntry{
		ActorType:  "user",
		ActorID:    user.ID,
		Event:      "auth.totp_enrolled",
		TargetType: "user",
		TargetID:   user.ID,
	})

	writeJSON(w, http.StatusOK, map[string]bool{"totp_enabled": true})
}

// ValidateToken verifies the caller's Bearer JWT and returns their profile.
func (api *ServerAPI) ValidateToken(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeAPIError(w, http.StatusUnauthorized, "invalid token")
		return
	}
	user, found, err := api.Store.GetUserByID(r.Context(), claims.UserID)
	if err != nil || !found {
		writeAPIError(w, http.StatusUnauthorized, "user not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"valid": true,
		"user":  toResponse(user),
	})
}
