package trust

import (
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ozyshield/ozyshield-shared/envelope"
)

// LoadTrustedKeys loads all <device_id>.pem ECDSA P-256 public keys from dir.
func LoadTrustedKeys(dir string) (map[string]*ecdsa.PublicKey, error) {
	keys := make(map[string]*ecdsa.PublicKey)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return keys, nil
		}
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".pem") {
			continue
		}
		deviceID := strings.TrimSuffix(e.Name(), ".pem")
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		pub, err := envelope.ParsePublicKeyPEM(raw)
		if err != nil {
			continue
		}
		keys[deviceID] = pub
	}
	return keys, nil
}

// TrustDeviceFile pins a device public key PEM under dir/<deviceID>.pem and returns its fingerprint.
func TrustDeviceFile(dir, deviceID string, pemBytes []byte) (string, error) {
	if deviceID == "" || strings.ContainsAny(deviceID, "/\\..") {
		return "", fmt.Errorf("invalid device_id %q", deviceID)
	}
	pub, err := envelope.ParsePublicKeyPEM(pemBytes)
	if err != nil {
		return "", err
	}
	fp, err := envelope.KeyFingerprint(pub)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	target := filepath.Join(dir, deviceID+".pem")
	if err := os.WriteFile(target, pemBytes, 0644); err != nil {
		return "", err
	}
	return fp, nil
}

// NonceStore tracks consumed nonces on disk until expiration to prevent replay attacks.
type NonceStore struct {
	mu     sync.Mutex
	path   string
	nonces map[string]time.Time
}

// NewNonceStore loads or initializes a persistent NonceStore at path.
func NewNonceStore(path string) *NonceStore {
	ns := &NonceStore{
		path:   path,
		nonces: make(map[string]time.Time),
	}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &ns.nonces)
	}
	return ns
}

// Consume records nonce if unseen and unexpired; returns false on replay.
func (ns *NonceStore) Consume(nonce string, expiresAt time.Time, now time.Time) bool {
	ns.mu.Lock()
	defer ns.mu.Unlock()

	for k, exp := range ns.nonces {
		if now.After(exp) {
			delete(ns.nonces, k)
		}
	}
	if _, exists := ns.nonces[nonce]; exists {
		return false
	}
	ns.nonces[nonce] = expiresAt
	if ns.path != "" {
		_ = os.MkdirAll(filepath.Dir(ns.path), 0755)
		if data, err := json.Marshal(ns.nonces); err == nil {
			_ = os.WriteFile(ns.path, data, 0600)
		}
	}
	return true
}
