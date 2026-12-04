package mita

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Runner abstracts the mita CLI so the panel can run with a mock in demo mode.
type Runner interface {
	Available() bool
	Version(ctx context.Context) (string, error)
	Status(ctx context.Context) (string, error)
	SystemdActive(ctx context.Context) (string, error)
	DescribeConfig(ctx context.Context) ([]byte, error)
	GetUsers(ctx context.Context) ([]UserUsage, error)
	GetQuotas(ctx context.Context) ([]QuotaUsage, error)
	GetConnections(ctx context.Context) ([]Connection, error)
	GetMetrics(ctx context.Context) (string, error)
	ReplaceConfig(ctx context.Context, data []byte) error
	ApplyConfig(ctx context.Context, data []byte) error
	Reload(ctx context.Context) error
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	SystemctlStart(ctx context.Context) error
	CheckUpdate(ctx context.Context) (string, error)
}

type CLI struct {
	Bin     string
	Timeout time.Duration
}

func NewCLI(bin string) *CLI {
	if bin == "" {
		bin = "/usr/bin/mita"
	}
	return &CLI{Bin: bin, Timeout: 30 * time.Second}
}

func (c *CLI) Available() bool {
	if _, err := os.Stat(c.Bin); err == nil {
		return true
	}
	_, err := exec.LookPath("mita")
	return err == nil
}

func (c *CLI) bin() string {
	if _, err := os.Stat(c.Bin); err == nil {
		return c.Bin
	}
	if p, err := exec.LookPath("mita"); err == nil {
		return p
	}
	return c.Bin
}

func (c *CLI) run(ctx context.Context, args ...string) (string, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, c.bin(), args...)
	cmd.Env = append(os.Environ(), "MITA_LOG_NO_TIMESTAMP=1")
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if cctx.Err() == context.DeadlineExceeded {
			return text, fmt.Errorf("mita %s: timeout after %s", strings.Join(args, " "), timeout)
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return text, fmt.Errorf("mita %s: %s", strings.Join(args, " "), firstNonEmpty(text, err.Error()))
		}
		return text, fmt.Errorf("mita %s: %w", strings.Join(args, " "), err)
	}
	return text, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (c *CLI) Version(ctx context.Context) (string, error) {
	out, err := c.run(ctx, "version")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func (c *CLI) Status(ctx context.Context) (string, error) {
	out, err := c.run(ctx, "status")
	up := strings.ToUpper(out)
	switch {
	case strings.Contains(up, "RUNNING"):
		return "RUNNING", nil
	case strings.Contains(up, "IDLE"):
		return "IDLE", nil
	case strings.Contains(up, "STOPPED"), strings.Contains(up, "NOT RUNNING"):
		return "STOPPED", nil
	}
	if err != nil {
		return "UNKNOWN", err
	}
	return "UNKNOWN", nil
}

func (c *CLI) SystemdActive(ctx context.Context) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "systemctl", "is-active", "mita")
	out, _ := cmd.Output()
	s := strings.TrimSpace(string(out))
	if s == "" {
		s = "unknown"
	}
	return s, nil
}

func (c *CLI) DescribeConfig(ctx context.Context) ([]byte, error) {
	out, err := c.run(ctx, "describe", "config")
	if err != nil {
		return nil, err
	}
	start := strings.Index(out, "{")
	end := strings.LastIndex(out, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("mita describe config: unexpected output: %s", truncate(out, 300))
	}
	return []byte(out[start : end+1]), nil
}

func (c *CLI) GetUsers(ctx context.Context) ([]UserUsage, error) {
	out, err := c.run(ctx, "get", "users")
	if err != nil {
		return nil, err
	}
	return ParseUsers(out)
}

func (c *CLI) GetQuotas(ctx context.Context) ([]QuotaUsage, error) {
	out, err := c.run(ctx, "get", "quotas")
	if err != nil {
		return nil, err
	}
	return ParseQuotas(out)
}

func (c *CLI) GetConnections(ctx context.Context) ([]Connection, error) {
	out, err := c.run(ctx, "get", "connections")
	if err != nil {
		return nil, err
	}
	return ParseConnections(out)
}

func (c *CLI) GetMetrics(ctx context.Context) (string, error) {
	return c.run(ctx, "get", "metrics")
}

func (c *CLI) writeTemp(data []byte) (string, error) {
	f, err := os.CreateTemp(os.TempDir(), "mieru-panel-*.json")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if err := f.Chmod(0o600); err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		return "", err
	}
	return f.Name(), nil
}

func (c *CLI) ReplaceConfig(ctx context.Context, data []byte) error {
	path, err := c.writeTemp(data)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	_, err = c.run(ctx, "replace", "config", path)
	return err
}

func (c *CLI) ApplyConfig(ctx context.Context, data []byte) error {
	path, err := c.writeTemp(data)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	_, err = c.run(ctx, "apply", "config", path)
	return err
}

func (c *CLI) Reload(ctx context.Context) error {
	_, err := c.run(ctx, "reload")
	return err
}

func (c *CLI) Start(ctx context.Context) error {
	_, err := c.run(ctx, "start")
	return err
}

func (c *CLI) Stop(ctx context.Context) error {
	_, err := c.run(ctx, "stop")
	return err
}

func (c *CLI) SystemctlStart(ctx context.Context) error {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "systemctl", "start", "mita").CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl start mita: %s", firstNonEmpty(string(out), err.Error()))
	}
	return nil
}

func (c *CLI) CheckUpdate(ctx context.Context) (string, error) {
	return c.run(ctx, "check", "update")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ConfigPath is the daemon config location (informational only).
const ConfigPath = "/etc/mita/server.conf.pb"

// BinaryPath returns the resolved mita binary path.
func (c *CLI) BinaryPath() string { return filepath.Clean(c.bin()) }
