package nodeagent

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
)

const (
	DefaultDir = "/etc/noctra-node"
)

// InitOptions controls the one-time agent initialisation.
type InitOptions struct {
	Dir            string
	Listen         string
	MitaBin        string
	AllowCIDRs     []string
	Force          bool
	PanelURL       string
	EnrollmentCode string
	PanelCA        string
	AgentVersion   string
}

// InitResult is printed by `noctra-node init`. The token and fingerprint are
// the two values the administrator enters into the panel for manual setup.
type InitResult struct {
	ConfigPath  string
	Listen      string
	Token       string
	Fingerprint string
	Enrolled    bool
}

func LoadConfig(path string) (Config, error) {
	var cfg Config
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	if strings.TrimSpace(cfg.MitaBin) == "" {
		cfg.MitaBin = "/usr/bin/mita"
	}
	return cfg, nil
}

// Init creates a token, a self-signed certificate and a private config file.
// The certificate is pinned by fingerprint in the panel, so it does not need
// to be trusted by a public CA.
func Init(opts InitOptions) (*InitResult, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = DefaultDir
	}
	listen := strings.TrimSpace(opts.Listen)
	if listen == "" {
		listen = DefaultListen
	}
	if _, _, err := net.SplitHostPort(listen); err != nil {
		return nil, fmt.Errorf("invalid listen address %q: %w", listen, err)
	}
	mitaBin := strings.TrimSpace(opts.MitaBin)
	if mitaBin == "" {
		mitaBin = "/usr/bin/mita"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	configPath := filepath.Join(dir, "config.json")
	if !opts.Force {
		if _, err := os.Stat(configPath); err == nil {
			return nil, fmt.Errorf("%s already exists; use --force to replace it", configPath)
		}
	}

	panelURL := strings.TrimSpace(opts.PanelURL)
	enrollmentCode := strings.TrimSpace(opts.EnrollmentCode)
	if (panelURL == "") != (enrollmentCode == "") {
		return nil, fmt.Errorf("--panel and --code must be used together")
	}
	certPath := filepath.Join(dir, "agent.crt")
	keyPath := filepath.Join(dir, "agent.key")
	certPEM, keyPEM, fingerprint, err := generateCert(listen)
	if err != nil {
		return nil, err
	}
	token := ""
	enrolled := false
	if panelURL != "" {
		token, err = enrollWithPanel(panelURL, enrollmentCode, opts.PanelCA, "sha256:"+fingerprint, opts.AgentVersion)
		if err != nil {
			return nil, fmt.Errorf("enroll with panel: %w", err)
		}
		enrolled = true
	} else {
		token = cryptox.RandomPassword(40)
	}
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return nil, err
	}
	if err := os.Chmod(certPath, 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return nil, err
	}
	if err := os.Chmod(keyPath, 0o600); err != nil {
		return nil, err
	}
	cfg := Config{
		Listen: listen, Token: token, TLSCert: certPath, TLSKey: keyPath,
		MitaBin: mitaBin, AllowCIDRs: opts.AllowCIDRs,
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		return nil, err
	}
	if err := os.Chmod(configPath, 0o600); err != nil {
		return nil, err
	}
	return &InitResult{
		ConfigPath: configPath, Listen: listen, Token: token,
		Fingerprint: "sha256:" + fingerprint, Enrolled: enrolled,
	}, nil
}

func generateCert(listen string) (certPEM, keyPEM []byte, fingerprint string, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, "", err
	}
	host, _, _ := net.SplitHostPort(listen)
	host = strings.Trim(host, "[]")
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "noctra-node", Organization: []string{"Noctra UI"}},
		NotBefore:             time.Now().Add(-5 * time.Minute),
		NotAfter:              time.Now().Add(3650 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"noctra-node", "localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	if ip := net.ParseIP(host); ip != nil {
		tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
	} else if host != "" && host != "0.0.0.0" && host != "::" {
		tmpl.DNSNames = append(tmpl.DNSNames, host)
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, "", err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, "", err
	}
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8})
	sum := sha256.Sum256(der)
	return certPEM, keyPEM, hex.EncodeToString(sum[:]), nil
}
