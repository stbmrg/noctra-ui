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
	Addr     string
	DataDir  string
	Demo     bool
	TLSCert  string
	TLSKey   string
	MitaBin  string
	Version  string
	PanelURL string
}

// Version is set at build time with -ldflags "-X .../internal/config.Version=...".
var Version = "0.1.0"

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func defaultDataDir() string {
	if os.Geteuid() == 0 {
		return "/etc/mieru-panel"
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "./data"
	}
	return filepath.Join(home, ".mieru-panel")
}

// Load parses command line flags and environment variables.
func Load() *Config {
	c := &Config{}
	var showVersion bool
	flag.StringVar(&c.Addr, "addr", env("MP_ADDR", ":2096"), "listen address, e.g. :2096 or 127.0.0.1:2096")
	flag.StringVar(&c.DataDir, "data-dir", env("MP_DATA_DIR", defaultDataDir()), "directory for database and secrets")
	flag.BoolVar(&c.Demo, "demo", false, "run with a mock mita backend (for UI development)")
	flag.StringVar(&c.TLSCert, "tls-cert", env("MP_TLS_CERT", ""), "path to TLS certificate (PEM)")
	flag.StringVar(&c.TLSKey, "tls-key", env("MP_TLS_KEY", ""), "path to TLS private key (PEM)")
	flag.StringVar(&c.MitaBin, "mita-bin", env("MP_MITA_BIN", "/usr/bin/mita"), "path to the mita binary")
	flag.StringVar(&c.PanelURL, "panel-url", env("MP_PANEL_URL", ""), "public panel URL used for subscription links, e.g. https://panel.example.com")
	flag.BoolVar(&showVersion, "version", false, "print version and exit")
	flag.Parse()

	c.Version = Version
	if showVersion {
		fmt.Println("mieru-panel", Version)
		os.Exit(0)
	}
	if c.Demo {
		c.MitaBin = ""
	}
	return c
}
