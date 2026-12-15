package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/stbmrg/noctra-ui/internal/backup"
	"github.com/stbmrg/noctra-ui/internal/cli"
	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/web"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "status", "doctor":
			os.Exit(cli.RunStatus(os.Args[2:], os.Stdout, os.Stderr))
		case "show":
			os.Exit(cli.RunShow(os.Args[2:], os.Stdout, os.Stderr))
		case "user":
			os.Exit(cli.RunUser(os.Args[2:], os.Stdout, os.Stderr))
		}
	}
	if len(os.Args) == 1 && cli.IsInteractive() {
		if err := cli.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		if err := backup.RunRestoreCLI(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "rollback-check" {
		if err := rollbackCheck(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	cfg := config.Load()
	if err := run(cfg); err != nil {
		log.Fatalf("noctra-ui: %v", err)
	}
}

func run(cfg *config.Config) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	key, err := cryptox.LoadOrCreateKey(filepath.Join(cfg.DataDir, "secret.key"))
	if err != nil {
		return fmt.Errorf("secret key: %w", err)
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "panel.db"))
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if err := seed(st, cfg); err != nil {
		return err
	}
	applyStoredTLS(st, cfg)
	username, password, created, err := ensureAdmin(st, cfg.DataDir, key)
	if err != nil {
		return err
	}
	if created {
		banner := fmt.Sprintf(`
┌──────────────────────────────────────────────────────────────┐
│  Noctra UI создан. Данные для первого входа:              │
│    логин:  %-48s│
│    пароль: %-48s│
│  Файл: %-53s│
│  Смените пароль после входа.                                │
└──────────────────────────────────────────────────────────────┘
`, username, password, filepath.Join(cfg.DataDir, "initial_admin.txt"))
		fmt.Println(banner)
	}

	var runner mita.Runner
	if cfg.Demo {
		runner = mita.NewMock()
		log.Println("DEMO mode: mita is emulated, no system changes are made")
	} else {
		runner = mita.NewCLI(cfg.MitaBin)
	}

	srv := web.New(cfg, st, runner, key)
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	errCh := make(chan error, 2)
	go func() {
		if cfg.TLSCert != "" && cfg.TLSKey != "" {
			cert, err := tls.LoadX509KeyPair(cfg.TLSCert, cfg.TLSKey)
			if err != nil {
				errCh <- fmt.Errorf("tls: %w", err)
				return
			}
			httpSrv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
			log.Printf("Noctra UI listening on https://%s", cfg.Addr)
			errCh <- httpSrv.ListenAndServeTLS("", "")
			return
		}
		log.Printf("Noctra UI listening on http://%s", cfg.Addr)
		errCh <- httpSrv.ListenAndServe()
	}()

	var localSrv *http.Server
	if cfg.LocalAddr != "" {
		localSrv = &http.Server{
			Addr:              cfg.LocalAddr,
			Handler:           srv.LocalHandler(),
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		go func() {
			log.Printf("Noctra UI local health/metrics on http://%s", cfg.LocalAddr)
			errCh <- localSrv.ListenAndServe()
		}()
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case sig := <-stop:
		log.Printf("received %s, shutting down", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
		if localSrv != nil {
			_ = localSrv.Shutdown(ctx)
		}
	}
	return nil
}

func applyStoredTLS(st *store.Store, cfg *config.Config) {
	cert, certOK, _ := st.GetSetting("tls_cert_path")
	key, keyOK, _ := st.GetSetting("tls_key_path")
	cert = strings.TrimSpace(cert)
	key = strings.TrimSpace(key)
	if !certOK || !keyOK || cert == "" || key == "" {
		return
	}
	if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
		log.Printf("stored TLS certificate ignored: %v", err)
		return
	}
	cfg.TLSCert = cert
	cfg.TLSKey = key
}

func seed(st *store.Store, cfg *config.Config) error {
	defaults := map[string]string{
		"panel_lang":           "ru",
		"panel_theme":          "dark",
		"panel_title":          "Noctra UI",
		"public_host":          "",
		"panel_base_url":       cfg.PanelURL,
		"default_mtu":          "1400",
		"default_multiplexing": "MULTIPLEXING_HIGH",
		"default_handshake":    "HANDSHAKE_NO_WAIT",
		"traffic_preset":       "light",
		"panel_update_channel": "stable",
		"auto_panel_update":    "off",
		"auto_mita_update":     "off",
		"auto_update_time":     "04:00",
		"monitoring_enabled":   "off",
		"trusted_proxies":      "127.0.0.1/32,::1/128",
		"sub_base_path":        "sub",
		"routing_mode":         "ru-direct",
		"routing_direct":       "",
		"routing_proxy":        "",
		"routing_block":        "",
		"require_2fa":          "off",
	}
	for k, v := range defaults {
		if _, ok, err := st.GetSetting(k); err != nil {
			return err
		} else if !ok {
			if err := st.SetSetting(k, v); err != nil {
				return err
			}
		}
	}
	if cur, err := st.GetServerConfig(); err != nil {
		return err
	} else if cur == "" {
		tcpPort := 42242
		if v, err := strconv.Atoi(strings.TrimSpace(cfg.InitialTCPPort)); err == nil && v >= 1025 && v <= 65535 {
			tcpPort = v
		}
		bindings := fmt.Sprintf(`{"port": %d, "protocol": "TCP"}`, tcpPort)
		udpRange := strings.TrimSpace(cfg.InitialUDPRange)
		if udpRange == "" {
			udpRange = "20200-20210"
		}
		if udpRange != "none" && udpRange != "off" {
			valid := false
			if parts := strings.SplitN(udpRange, "-", 2); len(parts) == 2 {
				lo, err1 := strconv.Atoi(parts[0])
				hi, err2 := strconv.Atoi(parts[1])
				valid = err1 == nil && err2 == nil && lo >= 1025 && hi <= 65535 && lo < hi
			}
			if !valid {
				udpRange = "20200-20210"
			}
			bindings += fmt.Sprintf(`, {"portRange": %q, "protocol": "UDP"}`, udpRange)
		}
		initial := fmt.Sprintf(`{
  "portBindings": [%s],
  "loggingLevel": "INFO",
  "mtu": 1400,
  "dns": {"dualStack": "PREFER_IPv4"},
  "advancedSettings": {
    "userHintIsMandatory": true,
    "metricsLoggingInterval": "10m",
    "tcpIdleTimeout": "15m"
  }
}`, bindings)
		if err := st.SetServerConfig(initial); err != nil {
			return err
		}
	}
	return nil
}

func ensureAdmin(st *store.Store, dataDir string, key []byte) (string, string, bool, error) {
	n, err := st.CountAdmins()
	if err != nil {
		return "", "", false, err
	}
	if n > 0 {
		return "", "", false, nil
	}
	username := "admin"
	password := cryptox.RandomPassword(18)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", "", false, err
	}
	if _, err := st.CreateAdmin(username, string(hash), true); err != nil {
		return "", "", false, err
	}
	enc, err := cryptox.Encrypt(key, password)
	if err != nil {
		return "", "", false, err
	}
	if err := st.SetSetting(store.AdminPasswordEncKey, enc); err != nil {
		return "", "", false, err
	}
	path := filepath.Join(dataDir, "initial_admin.txt")
	content := fmt.Sprintf("Noctra UI — initial credentials\nlogin: %s\npassword: %s\nPlease change the password after the first login.\n", username, password)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", "", false, err
	}
	return username, password, true, nil
}
