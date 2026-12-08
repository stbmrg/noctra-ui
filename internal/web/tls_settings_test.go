package web

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTLSFixture(t *testing.T, notAfter time.Time) (string, string, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(42),
		Subject:               pkix.Name{CommonName: "panel.example.com"},
		DNSNames:              []string{"panel.example.com"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certPath := filepath.Join(dir, "panel.crt")
	keyPath := filepath.Join(dir, "panel.key")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certPath, keyPath, key
}

func TestValidateTLSPair(t *testing.T) {
	certPath, keyPath, _ := writeTLSFixture(t, time.Now().Add(48*time.Hour))
	status, err := validateTLSPair(certPath, keyPath)
	if err != nil {
		t.Fatalf("valid pair rejected: %v", err)
	}
	if !status.SelfSigned || !status.Enabled || status.Expired {
		t.Fatalf("unexpected status: %+v", status)
	}

	if _, err := validateTLSPair("", ""); err == nil {
		t.Fatal("empty paths should be rejected")
	}
	if _, err := validateTLSPair(certPath, filepath.Join(t.TempDir(), "missing.key")); err == nil {
		t.Fatal("missing key should be rejected")
	}

	expiredCert, expiredKey, _ := writeTLSFixture(t, time.Now().Add(-time.Hour))
	if _, err := validateTLSPair(expiredCert, expiredKey); err == nil {
		t.Fatal("expired certificate should be rejected")
	}

	// A key that belongs to a different certificate must be rejected by
	// tls.LoadX509KeyPair rather than producing a broken listener.
	_, _, otherKey := writeTLSFixture(t, time.Now().Add(48*time.Hour))
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: mustMarshalECKey(t, otherKey)}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := validateTLSPair(certPath, keyPath); err == nil {
		t.Fatal("mismatched key should be rejected")
	}
}

func TestNormalizeSettingsTab(t *testing.T) {
	cases := map[string]string{
		"":              "general",
		"general":       "general",
		"network":       "network",
		"security":      "security",
		"notifications": "notifications",
		"protection":    "protection",
		"audit":         "audit",
		"../etc/passwd": "general",
		"unknown":       "general",
	}
	for in, want := range cases {
		if got := normalizeSettingsTab(in); got != want {
			t.Errorf("normalizeSettingsTab(%q) = %q, want %q", in, got, want)
		}
	}
}

func mustMarshalECKey(t *testing.T, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	b, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
