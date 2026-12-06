package web

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"html/template"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestValidCheckTarget(t *testing.T) {
	valid := []string{"1.1.1.1", "example.com", "localhost", "2001:db8::1", "[2001:db8::1]", "a-b.example"}
	for _, target := range valid {
		if !validCheckTarget(target) {
			t.Errorf("validCheckTarget(%q) = false, want true", target)
		}
	}
	invalid := []string{"", "-example.com", "example.com;id", "exa mple.com", "a..b", "example.com:443", "a-"}
	for _, target := range invalid {
		if validCheckTarget(target) {
			t.Errorf("validCheckTarget(%q) = true, want false", target)
		}
	}
}

func TestLimitNetstatOutput(t *testing.T) {
	long := strings.Repeat("x", 70<<10)
	got := limitNetstatOutput(long)
	if len(got) > 64<<10+4 || !strings.HasSuffix(got, "…") {
		t.Fatalf("limitNetstatOutput length = %d, suffix = %q", len(got), got[len(got)-1:])
	}
	if short := limitNetstatOutput("tcp 0 0.0.0.0:22"); short != "tcp 0 0.0.0.0:22" {
		t.Fatalf("short output changed: %q", short)
	}
}

func TestInspectTLSCertSelfSigned(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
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

	got := inspectTLSCert(certPath, keyPath)
	if !got.Enabled || !got.SelfSigned || got.Trusted {
		t.Fatalf("unexpected status: %+v", got)
	}
	if got.Names != "IP:127.0.0.1" {
		t.Fatalf("Names = %q, want IP:127.0.0.1", got.Names)
	}
	if got.NotAfter == "" || got.Error != "" {
		t.Fatalf("unexpected expiry/error: %+v", got)
	}

	missing := inspectTLSCert(filepath.Join(dir, "missing.crt"), filepath.Join(dir, "missing.key"))
	if !missing.Enabled || missing.Error == "" {
		t.Fatalf("missing certificate should expose an error: %+v", missing)
	}
	if got := inspectTLSCert("", ""); got.Enabled {
		t.Fatalf("empty TLS config should be disabled: %+v", got)
	}
}

func TestDiagnosticsCertificateCard(t *testing.T) {
	funcs := template.FuncMap{
		"human": func(v int64) string { return "" }, "shortTime": func(v string) string { return "" },
		"upper": strings.ToUpper, "lower": strings.ToLower, "join": strings.Join,
		"pct": func(a, b int64) int { return 0 }, "add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b }, "splitTags": func(v string) []string { return nil },
		"default": func(a, b string) string {
			if b == "" {
				return a
			}
			return b
		}, "u64": func(v uint64) int64 { return int64(v) },
		"f1": func(v float64) string { return "" }, "f2": func(v float64) string { return "" },
		"rate": func(v float64) string { return "" }, "div": func(a, b int) int { return 0 },
		"list": func(items ...string) []string { return items }, "safeURL": func(v string) template.URL { return template.URL(v) },
		"statusText": func(a, b string) string { return "" }, "systemdText": func(a, b string) string { return "" },
		"ntpText": func(a, b string) string { return "" }, "shortVersion": func(v string) string { return v },
	}
	tpl := buildTemplates(funcs, []string{"diagnostics"})["diagnostics"]
	var out bytes.Buffer
	err := tpl.ExecuteTemplate(&out, "content", pageData{
		Translate: Translator("ru"),
		Data: &diagnosticsData{
			Overview: &overviewData{},
			Cert: certStatus{
				Enabled:  true,
				Issuer:   "Let's Encrypt",
				Names:    "IP:83.98.165.193",
				NotAfter: "13.12.2026 12:09",
				DaysLeft: 6,
				Trusted:  true,
			},
		},
	})
	if err != nil {
		t.Fatalf("render diagnostics: %v", err)
	}
	got := out.String()
	for _, want := range []string{T("ru", "diag.cert_title"), "Let", "Encrypt", "IP:83.98.165.193", T("ru", "diag.cert_browser_hint")} {
		if !strings.Contains(got, want) {
			t.Fatalf("diagnostics certificate card is missing %q", want)
		}
	}
	helpPos := strings.Index(got, T("ru", "diag.status_help_title"))
	certPos := strings.Index(got, T("ru", "diag.cert_title"))
	if helpPos < 0 || certPos < 0 || helpPos > certPos {
		t.Fatalf("certificate card must be below the parameter descriptions (help=%d cert=%d)", helpPos, certPos)
	}
}

func TestDiagnosticsTemplateParses(t *testing.T) {
	funcs := template.FuncMap{
		"human": func(v int64) string { return "" }, "shortTime": func(v string) string { return "" },
		"upper": strings.ToUpper, "lower": strings.ToLower, "join": strings.Join,
		"pct": func(a, b int64) int { return 0 }, "add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b }, "splitTags": func(v string) []string { return nil },
		"default": func(a, b string) string { return a }, "u64": func(v uint64) int64 { return int64(v) },
		"f1": func(v float64) string { return "" }, "f2": func(v float64) string { return "" },
		"rate": func(v float64) string { return "" }, "div": func(a, b int) int { return 0 },
		"list": func(items ...string) []string { return items }, "safeURL": func(v string) template.URL { return template.URL(v) },
		"statusText": func(a, b string) string { return "" }, "systemdText": func(a, b string) string { return "" },
		"ntpText": func(a, b string) string { return "" }, "shortVersion": func(v string) string { return v },
	}
	_ = buildTemplates(funcs, []string{"diagnostics"})
}

func TestDiagCheckRejectsInvalidTarget(t *testing.T) {
	out, command, errText := diagCheck(context.Background(), "ru", "ping", "example.com;id", "")
	if out != "" || command != "ping" || errText == "" {
		t.Fatalf("unexpected result: out=%q command=%q err=%q", out, command, errText)
	}
}

func TestDiagCheckTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	out, command, errText := diagCheck(context.Background(), "ru", "tcp", "127.0.0.1", port)
	if errText != "" {
		t.Fatalf("unexpected error: %s", errText)
	}
	if command != "tcp" || !strings.Contains(out, "установлено") {
		t.Fatalf("unexpected result: out=%q command=%q", out, command)
	}
}
