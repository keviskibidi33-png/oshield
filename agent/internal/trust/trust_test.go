package trust

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"path/filepath"
	"testing"
	"time"
)

func TestTrustDeviceAndNonceReplay(t *testing.T) {
	dir := t.TempDir()
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})

	fp, err := TrustDeviceFile(dir, "dev_pixel", pemBytes)
	if err != nil || len(fp) != 16 {
		t.Fatalf("TrustDeviceFile failed: fp=%q err=%v", fp, err)
	}

	keys, err := LoadTrustedKeys(dir)
	if err != nil || keys["dev_pixel"] == nil {
		t.Fatalf("LoadTrustedKeys failed: %v", err)
	}

	ns := NewNonceStore(filepath.Join(dir, "nonces.json"))
	now := time.Now().UTC()
	if !ns.Consume("n1", now.Add(10*time.Minute), now) {
		t.Fatal("first consume must succeed")
	}
	if ns.Consume("n1", now.Add(10*time.Minute), now) {
		t.Fatal("replay consume must fail")
	}

	// Reload from disk and verify replay still blocked
	ns2 := NewNonceStore(filepath.Join(dir, "nonces.json"))
	if ns2.Consume("n1", now.Add(10*time.Minute), now.Add(1*time.Minute)) {
		t.Fatal("reloaded nonce store must still block replay")
	}
}
