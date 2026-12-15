package config

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config holds process level configuration (flags + environment).
type Config struct {
	Addr            string
	LocalAddr       string
	DataDir         string
	Demo            bool
	TLSCert         string
	TLSKey          string
	MitaBin         string
	InitialTCPPort  string
	InitialUDPRange string
	MieruBin        string
	Version         string
	PanelURL        string
}

// Version is set at build time with -ldflags "-X .../internal/config.Version=...".
var Version = "1.2.0"

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func defaultDataDir() string {
	if os.Geteuid() == 0 {
		return "/etc/noctra-ui"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "./data"
	}
	return filepath.Join(home, ".noctra-ui")
}

// DefaultDataDir returns the default data directory for the current user.
func DefaultDataDir() string { return defaultDataDir() }

// EnvOr returns the environment value for key or def when it is empty.
func EnvOr(key, def string) string { return env(key, def) }

// Load parses command line flags and environment variables.
func Load() *Config {
	c := &Config{}
	var showVersion bool
	flag.StringVar(&c.Addr, "addr", env("NOCTRA_ADDR", ":2096"), "listen address, e.g. :2096 or 127.0.0.1:2096")
	flag.StringVar(&c.LocalAddr, "local-addr", env("NOCTRA_LOCAL_ADDR", ""), "optional local-only listen address for /healthz and /metrics, e.g. 127.0.0.1:2088")
	flag.StringVar(&c.DataDir, "data-dir", env("NOCTRA_DATA_DIR", defaultDataDir()), "directory for database and secrets")
	flag.BoolVar(&c.Demo, "demo", false, "run with a mock mita backend (for UI development)")
	flag.StringVar(&c.TLSCert, "tls-cert", env("NOCTRA_TLS_CERT", ""), "path to TLS certificate (PEM)")
	flag.StringVar(&c.TLSKey, "tls-key", env("NOCTRA_TLS_KEY", ""), "path to TLS private key (PEM)")
	flag.StringVar(&c.InitialTCPPort, "tcp-port", env("NOCTRA_TCP_PORT", "42242"), "initial mieru TCP port (first install only)")
	flag.StringVar(&c.InitialUDPRange, "udp-range", env("NOCTRA_UDP_RANGE", "20200-20210"), "initial mieru UDP range, e.g. 20200-20210 or none (first install only)")
	flag.StringVar(&c.MitaBin, "mita-bin", env("NOCTRA_MITA_BIN", "/usr/bin/mita"), "path to the mita binary")
	flag.StringVar(&c.MieruBin, "mieru-bin", env("NOCTRA_MIERU_BIN", "/usr/local/bin/mieru"), "path to the mieru client binary used by cascades")
	flag.StringVar(&c.PanelURL, "panel-url", env("NOCTRA_PANEL_URL", ""), "public panel URL used for subscription links, e.g. https://panel.example.com")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.Parse()

	c.Version = Version
	if showVersion {
		fmt.Println("noctra-ui", Version)
		os.Exit(0)
	}
	if c.Demo {
		c.MitaBin = ""
	}
	return c
}
