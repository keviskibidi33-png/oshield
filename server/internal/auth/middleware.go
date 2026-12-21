package auth

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type contextKey string

const (
	userClaimsKey contextKey = "ozy_user_claims"
	agentNodeKey  contextKey = "ozy_agent_node_id"
)

// AgentTokenValidator resolves an agent token hash to its registered node_id.
type AgentTokenValidator interface {
	ValidateAgentToken(ctx context.Context, tokenHash string) (nodeID string, ok bool)
}

// UserFromContext extracts authenticated UserClaims from the request context.
func UserFromContext(ctx context.Context) (*UserClaims, bool) {
	claims, ok := ctx.Value(userClaimsKey).(*UserClaims)
	return claims, ok && claims != nil
}

// AgentNodeFromContext extracts the authenticated node_id from the request context.
func AgentNodeFromContext(ctx context.Context) (string, bool) {
	nodeID, ok := ctx.Value(agentNodeKey).(string)
	return nodeID, ok && nodeID != ""
}

// RequireUser enforces a valid Bearer access JWT and optionally checks allowed roles.
func RequireUser(tm *TokenManager, allowedRoles ...string) func(http.HandlerFunc) http.HandlerFunc {
	roleSet := make(map[string]struct{}, len(allowedRoles))
	for _, r := range allowedRoles {
		roleSet[r] = struct{}{}
	}
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			tokenStr := extractBearer(r)
			if tokenStr == "" {
				writeJSONError(w, http.StatusUnauthorized, "missing bearer token")
				return
			}
			claims, err := tm.VerifyAccessToken(tokenStr)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, "invalid or expired token")
				return
			}
			if len(roleSet) > 0 {
				if _, ok := roleSet[claims.Role]; !ok {
					writeJSONError(w, http.StatusForbidden, "insufficient permissions")
					return
				}
			}
			ctx := context.WithValue(r.Context(), userClaimsKey, claims)
			next(w, r.WithContext(ctx))
		}
	}
}

// RequireAgent enforces a valid per-node Bearer token (compared via SHA-256 hash).
func RequireAgent(validator AgentTokenValidator) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			tokenStr := extractBearer(r)
			if tokenStr == "" || validator == nil {
				writeJSONError(w, http.StatusUnauthorized, "missing agent token")
				return
			}
			nodeID, ok := validator.ValidateAgentToken(r.Context(), HashToken(tokenStr))
			if !ok {
				writeJSONError(w, http.StatusUnauthorized, "invalid agent token")
				return
			}
			ctx := context.WithValue(r.Context(), agentNodeKey, nodeID)
			next(w, r.WithContext(ctx))
		}
	}
}

// MaxBody limits the maximum request body bytes read by a handler.
func MaxBody(limit int64) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next(w, r)
		}
	}
}

// RateLimiter provides a simple per-IP sliding window limiter for auth endpoints.
type RateLimiter struct {
	mu      sync.Mutex
	maxHits int
	window  time.Duration
	hits    map[string][]time.Time
}

// NewRateLimiter creates a per-IP rate limiter allowing maxHits requests per window.
func NewRateLimiter(maxHits int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		maxHits: maxHits,
		window:  window,
		hits:    make(map[string][]time.Time),
	}
}

// Limit rejects requests exceeding the per-IP rate limit with HTTP 429.
func (rl *RateLimiter) Limit(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		now := time.Now()
		cutoff := now.Add(-rl.window)

		rl.mu.Lock()
		recent := rl.hits[ip][:0]
		for _, ts := range rl.hits[ip] {
			if ts.After(cutoff) {
				recent = append(recent, ts)
			}
		}
		if len(recent) >= rl.maxHits {
			rl.hits[ip] = recent
			rl.mu.Unlock()
			writeJSONError(w, http.StatusTooManyRequests, "too many requests")
			return
		}
		rl.hits[ip] = append(recent, now)
		rl.mu.Unlock()

		next(w, r)
	}
}

func extractBearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + msg + `"}`))
}
