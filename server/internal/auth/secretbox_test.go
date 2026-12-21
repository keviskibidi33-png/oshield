package auth

import (
	"testing"
)

func TestEncryptDecryptSecret(t *testing.T) {
	secret := "super-secret-jwt-key-for-testing"
	plaintext := "sk-opencode-1234567890abcdef"

	enc, err := EncryptSecret(plaintext, secret)
	if err != nil {
		t.Fatalf("EncryptSecret failed: %v", err)
	}
	if len(enc) == 0 {
		t.Fatal("expected non-empty ciphertext")
	}

	dec, err := DecryptSecret(enc, secret)
	if err != nil {
		t.Fatalf("DecryptSecret failed: %v", err)
	}
	if dec != plaintext {
		t.Fatalf("got %q, want %q", dec, plaintext)
	}
}

func TestEncryptDecryptSecretErrors(t *testing.T) {
	if _, err := EncryptSecret("abc", ""); err == nil {
		t.Fatal("expected error for empty secret in EncryptSecret")
	}
	if _, err := DecryptSecret([]byte("short"), "secret"); err == nil {
		t.Fatal("expected error for short ciphertext")
	}
	if _, err := DecryptSecret([]byte("1234567890123456"), ""); err == nil {
		t.Fatal("expected error for empty secret in DecryptSecret")
	}

	enc, err := EncryptSecret("hello", "secret-1")
	if err != nil {
		t.Fatalf("EncryptSecret failed: %v", err)
	}
	if _, err := DecryptSecret(enc, "secret-2"); err == nil {
		t.Fatal("expected error when decrypting with wrong secret")
	}
}

func TestMaskAPIKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"short", "****"},
		{"12345678", "****"},
		{"sk-1234567890abcd", "sk-1****abcd"},
	}
	for _, tc := range cases {
		if got := MaskAPIKey(tc.in); got != tc.want {
			t.Errorf("MaskAPIKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
