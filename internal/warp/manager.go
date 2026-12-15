package warp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Runner executes system commands; tests can replace it with a fake.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// ExecRunner runs commands with CombinedOutput.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return out, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, msg)
		}
		return out, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out, nil
}

// Manager installs and removes the WARP WireGuard exit.
type Manager struct {
	NetworkDir    string
	Runner        Runner
	HTTP          *http.Client
	API           *Client
	LookupUser    func(name string) (uid, gid int, err error)
	Sleep         func(time.Duration)
	TraceEndpoint string
}

// NewManager returns a manager with production defaults.
func NewManager() *Manager {
	return &Manager{
		NetworkDir:    "/etc/systemd/network",
		Runner:        ExecRunner{},
		HTTP:          &http.Client{Timeout: 8 * time.Second},
		API:           NewClient(),
		LookupUser:    lookupSystemUser,
		Sleep:         time.Sleep,
		TraceEndpoint: TraceURL,
	}
}

func (m *Manager) traceEndpoint() string {
	if m != nil && strings.TrimSpace(m.TraceEndpoint) != "" {
		return m.TraceEndpoint
	}
	return TraceURL
}

func (m *Manager) runner() Runner {
	if m != nil && m.Runner != nil {
		return m.Runner
	}
	return ExecRunner{}
}

func (m *Manager) networkDir() string {
	if m != nil && strings.TrimSpace(m.NetworkDir) != "" {
		return m.NetworkDir
	}
	return "/etc/systemd/network"
}

func (m *Manager) sleep(d time.Duration) {
	if m != nil && m.Sleep != nil {
		m.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (m *Manager) httpClient() *http.Client {
	if m != nil && m.HTTP != nil {
		return m.HTTP
	}
	return &http.Client{Timeout: 8 * time.Second}
}

func (m *Manager) lookupUser(name string) (int, int, error) {
	if m != nil && m.LookupUser != nil {
		return m.LookupUser(name)
	}
	return lookupSystemUser(name)
}

func lookupSystemUser(name string) (int, int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, err
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, 0, err
	}
	gid, err := strconv.Atoi(u.Gid)
	if err != nil {
		return 0, 0, err
	}
	return uid, gid, nil
}

// MitaUser returns the uid and gid of the mita service user.
func (m *Manager) MitaUser() (int, int, error) {
	return m.lookupUser("mita")
}

// Supported reports whether this host can use the WARP exit mode.
func (m *Manager) Supported(ctx context.Context) (bool, string) {
	if _, err := m.runner().Run(ctx, "networkctl", "--version"); err != nil {
		return false, "networkctl is not installed (systemd-networkd is required)"
	}
	out, err := m.runner().Run(ctx, "systemctl", "is-active", "systemd-networkd")
	st := strings.TrimSpace(string(out))
	if err != nil || st != "active" {
		if st == "" {
			st = "inactive"
		}
		return false, "systemd-networkd is " + st
	}
	if _, _, err := m.MitaUser(); err != nil {
		return false, "mita user was not found"
	}
	if _, err := m.runner().Run(ctx, "setpriv", "--version"); err != nil {
		return false, "setpriv is not installed (util-linux is required)"
	}
	return true, ""
}

func (m *Manager) netdevPath() string  { return filepath.Join(m.networkDir(), NetdevFileName) }
func (m *Manager) networkPath() string { return filepath.Join(m.networkDir(), NetworkFileName) }

// ConfigPresent reports whether the networkd WARP config files exist.
func (m *Manager) ConfigPresent() bool {
	_, err := os.Stat(m.netdevPath())
	return err == nil
}

// InterfaceUp reports whether the WARP interface exists and is up.
func (m *Manager) InterfaceUp(ctx context.Context) bool {
	out, err := m.runner().Run(ctx, "ip", "-o", "link", "show", "dev", IfaceName)
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "UP")
}

func (m *Manager) pickPriority(ctx context.Context) int {
	out, err := m.runner().Run(ctx, "ip", "rule", "show")
	if err != nil {
		return DefaultPriority
	}
	return freePriority(string(out))
}

func (m *Manager) writeConfigs(p *Profile, opts RouteOptions) error {
	dir := m.networkDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := writeNetworkFile(m.netdevPath(), RenderNetdev(p)); err != nil {
		return err
	}
	if err := writeNetworkFile(m.networkPath(), RenderNetwork(p, opts)); err != nil {
		_ = os.Remove(m.netdevPath())
		return err
	}
	return nil
}

// writeNetworkFile creates a systemd-networkd config readable by the
// systemd-network user (networkd drops privileges), while keeping the
// WireGuard private key away from other local users.
func writeNetworkFile(path, content string) error {
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return err
	}
	if g, err := user.LookupGroup("systemd-network"); err == nil {
		if gid, err := strconv.Atoi(g.Gid); err == nil {
			if err := os.Chown(path, 0, gid); err == nil {
				_ = os.Chmod(path, 0o640)
			}
		}
	}
	return nil
}

func (m *Manager) removeConfigs() (bool, error) {
	removed := false
	for _, path := range []string{m.netdevPath(), m.networkPath()} {
		if err := os.Remove(path); err == nil {
			removed = true
		} else if !errors.Is(err, os.ErrNotExist) {
			return removed, err
		}
	}
	return removed, nil
}

// Enable writes networkd configs, reloads systemd-networkd and waits for the
// WARP table to appear.
func (m *Manager) Enable(ctx context.Context, p *Profile, opts RouteOptions) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if opts.UID == 0 {
		uid, _, err := m.MitaUser()
		if err != nil {
			return fmt.Errorf("mita user not found: %w", err)
		}
		opts.UID = uid
	}
	if opts.Priority == 0 {
		opts.Priority = m.pickPriority(ctx)
	}
	if err := m.writeConfigs(p, opts); err != nil {
		return err
	}
	if _, err := m.runner().Run(ctx, "networkctl", "reload"); err != nil {
		_, _ = m.removeConfigs()
		return fmt.Errorf("networkctl reload: %w", err)
	}
	if err := m.waitReady(ctx, 12*time.Second); err != nil {
		_, _ = m.removeConfigs()
		_, _ = m.runner().Run(ctx, "networkctl", "reload")
		return err
	}
	return nil
}

func (m *Manager) waitReady(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		out, err := m.runner().Run(ctx, "ip", "route", "show", "table", strconv.Itoa(RouteTableID))
		if err == nil {
			lastErr = nil
			if strings.Contains(string(out), "default") && m.InterfaceUp(ctx) {
				return nil
			}
		} else {
			lastErr = err
		}
		if time.Now().After(deadline) {
			if lastErr != nil {
				return fmt.Errorf("WARP interface did not come up: %w", lastErr)
			}
			return fmt.Errorf("WARP interface did not come up in %s", timeout)
		}
		m.sleep(300 * time.Millisecond)
	}
}

// Disable removes the networkd configs and brings the WARP interface down.
func (m *Manager) Disable(ctx context.Context) error {
	removed, err := m.removeConfigs()
	if err != nil {
		return err
	}
	ifaceExists := false
	if _, err := m.runner().Run(ctx, "ip", "link", "show", "dev", IfaceName); err == nil {
		ifaceExists = true
	}
	if !removed && !ifaceExists {
		return nil
	}
	if _, err := m.runner().Run(ctx, "networkctl", "reload"); err != nil {
		return fmt.Errorf("networkctl reload: %w", err)
	}
	if ifaceExists {
		_, _ = m.runner().Run(ctx, "ip", "link", "del", "dev", IfaceName)
	}
	return nil
}

// ProbeResult reports which IP addresses sites see directly and via mita.
type ProbeResult struct {
	DirectIP  string `json:"direct_ip"`
	ExitIP    string `json:"exit_ip"`
	Warp      bool   `json:"warp"`
	CheckedAt string `json:"checked_at"`
	Error     string `json:"error,omitempty"`
}

// Probe asks Cloudflare's trace endpoint directly and as the mita user.
func (m *Manager) Probe(ctx context.Context) ProbeResult {
	res := ProbeResult{CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	if tr, err := m.fetchTrace(ctx); err == nil {
		res.DirectIP = tr.IP
	} else {
		res.Error = "direct: " + err.Error()
	}
	uid, gid, err := m.MitaUser()
	if err != nil {
		res.Error = joinErr(res.Error, "mita user not found")
		return res
	}
	out, err := m.runner().Run(ctx, "setpriv",
		fmt.Sprintf("--reuid=%d", uid), fmt.Sprintf("--regid=%d", gid), "--clear-groups",
		"curl", "-fsS", "--max-time", "12", m.traceEndpoint())
	if err != nil {
		res.Error = joinErr(res.Error, err.Error())
		return res
	}
	tr := ParseTrace(string(out))
	res.ExitIP = tr.IP
	res.Warp = tr.Warp
	return res
}

func joinErr(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + "; " + b
}

func (m *Manager) fetchTrace(ctx context.Context) (Trace, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.traceEndpoint(), nil)
	if err != nil {
		return Trace{}, err
	}
	resp, err := m.httpClient().Do(req)
	if err != nil {
		return Trace{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Trace{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return Trace{}, err
	}
	return ParseTrace(string(raw)), nil
}
