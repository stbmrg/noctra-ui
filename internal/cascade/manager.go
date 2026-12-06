package cascade

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

// Manager owns the mieru client processes and their systemd units.
type Manager struct {
	DataDir       string
	MieruBin      string
	SystemdDir    string
	SystemctlBin  string
	CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func NewManager(dataDir, mieruBin string) *Manager {
	if strings.TrimSpace(mieruBin) == "" {
		mieruBin = "/usr/local/bin/mieru"
	}
	return &Manager{
		DataDir:      dataDir,
		MieruBin:     mieruBin,
		SystemdDir:   "/etc/systemd/system",
		SystemctlBin: "systemctl",
		CommandRunner: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
	}
}

func (m *Manager) unitName(c *store.Cascade) string {
	return fmt.Sprintf("noctra-cascade@%d.service", c.ID)
}

func (m *Manager) configDir(c *store.Cascade) string {
	return filepath.Join(m.DataDir, "cascade", strconv.FormatInt(c.ID, 10))
}

func (m *Manager) configPath(c *store.Cascade) string {
	return filepath.Join(m.configDir(c), "client.json")
}

func (m *Manager) unitTemplatePath() string {
	return filepath.Join(m.SystemdDir, "noctra-cascade@.service")
}

func (m *Manager) ensureUnitTemplate() error {
	content := fmt.Sprintf(`[Unit]
Description=Noctra UI cascade connector %%i
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
Environment=MIERU_CONFIG_JSON_FILE=%s/%%i/client.json
ExecStart=%s run
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true

[Install]
WantedBy=multi-user.target
`, filepath.Join(m.DataDir, "cascade"), m.MieruBin)
	if err := os.MkdirAll(m.SystemdDir, 0o755); err != nil {
		return err
	}
	if old, err := os.ReadFile(m.unitTemplatePath()); err == nil && string(old) == content {
		return nil
	}
	return os.WriteFile(m.unitTemplatePath(), []byte(content), 0o644)
}

func (m *Manager) run(ctx context.Context, name string, args ...string) error {
	if m.CommandRunner == nil {
		m.CommandRunner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		}
	}
	out, err := m.CommandRunner(ctx, name, args...)
	if err != nil {
		return fmt.Errorf("%s %s: %s: %w", name, strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

// Sync writes the connector config and reconciles its systemd unit.
func (m *Manager) Sync(ctx context.Context, c *store.Cascade, link string) error {
	if c == nil || c.ID == 0 {
		return fmt.Errorf("cascade is not saved")
	}
	if !c.Enabled {
		return m.Stop(ctx, c)
	}
	if m.MieruBin == "" {
		return fmt.Errorf("mieru client binary is not configured")
	}
	if _, err := os.Stat(m.MieruBin); err != nil {
		return fmt.Errorf("mieru client binary %s: %w", m.MieruBin, err)
	}
	data, err := BuildClientConfig(ctx, m.MieruBin, link, c.LocalSocksPort, c.RPCPort)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(m.configDir(c), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(m.configPath(c), data, 0o600); err != nil {
		return err
	}
	if err := m.ensureUnitTemplate(); err != nil {
		return err
	}
	if err := m.run(ctx, m.SystemctlBin, "daemon-reload"); err != nil {
		return err
	}
	if err := m.run(ctx, m.SystemctlBin, "enable", m.unitName(c)); err != nil {
		return err
	}
	if err := m.run(ctx, m.SystemctlBin, "restart", m.unitName(c)); err != nil {
		return err
	}
	return nil
}

func (m *Manager) Stop(ctx context.Context, c *store.Cascade) error {
	if c == nil || c.ID == 0 {
		return nil
	}
	_ = m.run(ctx, m.SystemctlBin, "disable", "--now", m.unitName(c))
	return nil
}

// Remove stops the connector and deletes its local client config, which
// contains the exit link password.
func (m *Manager) Remove(ctx context.Context, c *store.Cascade) error {
	if c == nil || c.ID == 0 {
		return nil
	}
	_ = m.Stop(ctx, c)
	return os.RemoveAll(m.configDir(c))
}

func (m *Manager) Status(ctx context.Context, c *store.Cascade) (string, error) {
	if c == nil || c.ID == 0 {
		return "", nil
	}
	if m.CommandRunner == nil {
		m.CommandRunner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := m.CommandRunner(cctx, m.SystemctlBin, "is-active", m.unitName(c))
	status := strings.TrimSpace(string(out))
	if err != nil && status == "" {
		return "", err
	}
	return status, nil
}

// RefreshStatus updates the persisted connector state without failing the
// caller when systemd is unavailable (for example in tests/demo mode).
func (m *Manager) RefreshStatus(ctx context.Context, c *store.Cascade, st *store.Store) {
	if c == nil || st == nil {
		return
	}
	status, err := m.Status(ctx, c)
	msg := c.LastError
	if err != nil {
		msg = err.Error()
	} else if status == "active" {
		msg = ""
	}
	_ = st.SetCascadeStatus(c.ID, status, msg)
}

// WaitForSocks waits until the local connector starts accepting TCP.
func WaitForSocks(ctx context.Context, c *store.Cascade) error {
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := CheckLocalSocks(c); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("cascade connector did not open local SOCKS5 port %d", c.LocalSocksPort)
		case <-ticker.C:
		}
	}
}
