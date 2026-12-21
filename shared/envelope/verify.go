package envelope

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// Verify decodes, checks structural integrity, validates ECDSA P-256 signature against trustedKeys,
// and enforces expiration and target node_id. Nonce replay checking is handled by the caller's store.
func Verify(signed SignedEnvelope, expectedNodeID string, trustedKeys map[string]*ecdsa.PublicKey, now time.Time) (*ApprovalEnvelope, error) {
	raw, err := base64.StdEncoding.DecodeString(signed.PayloadB64)
	if err != nil {
		return nil, fmt.Errorf("%w: payload base64", ErrInvalidEnvelope)
	}
	sig, err := base64.StdEncoding.DecodeString(signed.SigB64)
	if err != nil {
		return nil, fmt.Errorf("%w: sig base64", ErrInvalidEnvelope)
	}

	var env ApprovalEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidEnvelope, err)
	}

	if env.V != CurrentVersion || env.ApprovalID == "" || env.ActionID == "" || env.Nonce == "" || env.DeviceID == "" {
		return nil, fmt.Errorf("%w: missing required fields", ErrInvalidEnvelope)
	}
	if expectedNodeID != "" && env.NodeID != expectedNodeID {
		return nil, fmt.Errorf("%w: got %q want %q", ErrWrongNode, env.NodeID, expectedNodeID)
	}
	if !env.ExpiresAt.After(env.IssuedAt) {
		return nil, fmt.Errorf("%w: invalid timestamps", ErrInvalidEnvelope)
	}
	if now.After(env.ExpiresAt) {
		return nil, ErrExpired
	}
	if env.IssuedAt.After(now.Add(MaxClockSkew)) {
		return nil, fmt.Errorf("%w: issued_at in future", ErrInvalidEnvelope)
	}

	pub, ok := trustedKeys[env.DeviceID]
	if !ok || pub == nil {
		return nil, fmt.Errorf("%w: %s", ErrUntrustedDevice, env.DeviceID)
	}

	digest := sha256.Sum256(raw)
	if !ecdsa.VerifyASN1(pub, digest[:], sig) {
		return nil, ErrInvalidSig
	}

	return &env, nil
}
