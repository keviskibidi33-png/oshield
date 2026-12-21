package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"strings"
)

// deriveAES256Key derives a 32-byte AES-256 key from the provided secret using SHA-256.
func deriveAES256Key(secret string) ([]byte, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("encryption secret must not be empty")
	}
	sum := sha256.Sum256([]byte(secret))
	return sum[:], nil
}

// EncryptSecret encrypts plaintext using AES-256-GCM with a key derived from secret (OZY_JWT_SECRET).
// The returned slice contains the 12-byte random nonce followed by the ciphertext.
func EncryptSecret(plaintext, secret string) ([]byte, error) {
	key, err := deriveAES256Key(secret)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return ciphertext, nil
}

// DecryptSecret decrypts ciphertext produced by EncryptSecret using AES-256-GCM.
func DecryptSecret(ciphertext []byte, secret string) (string, error) {
	key, err := deriveAES256Key(secret)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return "", errors.New("ciphertext too short")
	}
	nonce, data := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// MaskAPIKey returns a masked representation of an API key, preserving a short prefix and suffix.
func MaskAPIKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:4] + "****" + trimmed[len(trimmed)-4:]
}
