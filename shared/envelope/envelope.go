package envelope

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"time"
)

const (
	// CurrentVersion is the supported approval envelope schema version.
	CurrentVersion = 1
	// MaxClockSkew allows minor drift between mobile device and node clocks.
	MaxClockSkew = 2 * time.Minute
)

var (
	ErrInvalidEnvelope = errors.New("invalid approval envelope")
	ErrUntrustedDevice = errors.New("untrusted device_id")
	ErrInvalidSig      = errors.New("invalid cryptographic signature")
	ErrExpired         = errors.New("approval envelope expired")
	ErrWrongNode       = errors.New("envelope node_id mismatch")
)

// ApprovalEnvelope is the exact payload signed by the mobile device hardware key.
type ApprovalEnvelope struct {
	V          int               `json:"v"`
	ApprovalID string            `json:"approval_id"`
	IncidentID string            `json:"incident_id"`
	NodeID     string            `json:"node_id"`
	ActionID   string            `json:"action_id"`
	Params     map[string]string `json:"params"`
	Nonce      string            `json:"nonce"`
	IssuedAt   time.Time         `json:"issued_at"`
	ExpiresAt  time.Time         `json:"expires_at"`
	DeviceID   string            `json:"device_id"`
}

// SignedEnvelope transports exact base64-encoded bytes and their ASN.1 ECDSA P-256 signature.
type SignedEnvelope struct {
	PayloadB64 string `json:"payload_b64"`
	SigB64     string `json:"sig_b64"`
}

// Sign serializes env and signs the exact UTF-8 JSON bytes using ECDSA SHA-256.
func Sign(env ApprovalEnvelope, priv *ecdsa.PrivateKey) (SignedEnvelope, error) {
	if priv == nil {
		return SignedEnvelope{}, errors.New("nil private key")
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return SignedEnvelope{}, err
	}
	digest := sha256.Sum256(raw)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		return SignedEnvelope{}, err
	}
	return SignedEnvelope{
		PayloadB64: base64.StdEncoding.EncodeToString(raw),
		SigB64:     base64.StdEncoding.EncodeToString(sig),
	}, nil
}

// ParsePublicKeyPEM parses a PKIX PEM-encoded ECDSA P-256 public key.
func ParsePublicKeyPEM(pemBytes []byte) (*ecdsa.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	pub, ok := pubAny.(*ecdsa.PublicKey)
	if !ok {
		return nil, errors.New("public key is not ECDSA")
	}
	return pub, nil
}

// KeyFingerprint returns the short SHA-256 hex fingerprint of a PKIX public key.
func KeyFingerprint(pub *ecdsa.PublicKey) (string, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(der)
	return fmt.Sprintf("%x", sum[:8]), nil
}
