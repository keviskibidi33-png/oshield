package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// AccessTokenTTL is the lifetime of a short-lived access JWT.
	AccessTokenTTL = 10 * time.Minute
	// RefreshTokenTTL is the lifetime of a rotating refresh token.
	RefreshTokenTTL = 7 * 24 * time.Hour

	RoleOwner  = "owner"
	RoleMember = "member"
)

var (
	ErrInvalidToken = errors.New("invalid or expired token")
)

// UserClaims represents the authenticated user identity embedded in an access JWT.
type UserClaims struct {
	UserID string `json:"uid"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

// TokenManager issues and verifies short-lived JWT access tokens and opaque refresh tokens.
type TokenManager struct {
	secret []byte
	issuer string
	nowFn  func() time.Time
}

// NewTokenManager creates a TokenManager with the provided HMAC-SHA256 signing secret.
func NewTokenManager(secret string) *TokenManager {
	return &TokenManager{
		secret: []byte(secret),
		issuer: "ozyshield",
		nowFn:  time.Now,
	}
}

// IssueAccessToken signs a new 10-minute access JWT for the given user.
func (tm *TokenManager) IssueAccessToken(userID, email, role string) (string, error) {
	if len(tm.secret) == 0 {
		return "", errors.New("empty jwt secret")
	}
	now := tm.nowFn().UTC()
	jti, err := RandomToken(16)
	if err != nil {
		return "", err
	}
	claims := UserClaims{
		UserID: userID,
		Email:  email,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tm.issuer,
			Subject:   userID,
			ID:        jti,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenTTL)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(tm.secret)
}

// VerifyAccessToken validates an access JWT signature, issuer, and expiration.
func (tm *TokenManager) VerifyAccessToken(tokenStr string) (*UserClaims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &UserClaims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return tm.secret, nil
	}, jwt.WithIssuer(tm.issuer), jwt.WithTimeFunc(tm.nowFn))
	if err != nil {
		return nil, ErrInvalidToken
	}
	claims, ok := tok.Claims.(*UserClaims)
	if !ok || !tok.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// RandomToken returns a URL-safe base64-encoded cryptographic random token of nBytes.
func RandomToken(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken returns the hex-encoded SHA-256 hash of a bearer or refresh token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
