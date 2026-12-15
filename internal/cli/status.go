package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/ops"
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/warp"
)

// Exit codes for `noctra-ui status` / `noctra-ui doctor`.
const (
	ExitOK    = 0
	ExitWarn  = 1
	ExitFail  = 2
	ExitUsage = 3
)

// Check is one status check result.
type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok | warn | fail
	Detail string `json:"detail,omitempty"`
}

// StatusReport is the machine-readable output of `status --json`.
type StatusReport struct {
	Status      string  `json:"status"`
	ExitCode    int     `json:"exit_code"`
	Version     string  `json:"version"`
	DataDir     string  `json:"data_dir"`
	PanelURL    string  `json:"panel_url,omitempty"`
	MitaVersion string  `json:"mita_version,omitempty"`
	MitaStatus  string  `json:"mita_status,omitempty"`
	UsersTotal  int     `json:"users_total"`
	UsersActive int     `json:"users_active"`
	ExitMode    string  `json:"exit_mode,omitempty"`
	ExitIP      string  `json:"exit_ip,omitempty"`
	WARP        bool    `json:"warp"`
	Checks      []Check `json:"checks"`
	GeneratedAt string  `json:"generated_at"`
}

type exitInfo struct {
	ConfigPresent bool
	InterfaceUp   bool
	ExitIP        string
	Warp          bool
	Err           error
}

type statusDeps struct {
	now        func() time.Time
	systemctl  func(ctx context.Context, args ...string) (string, error)
	access     func() accessInfo
	openStore  func(dataDir string) (*store.Store, error)
	makeRunner func(mitaBin string) mita.Runner
	probeExit  func(ctx context.Context) exitInfo
}

func defaultExitInfo(ctx context.Context) exitInfo {
	m := warp.NewManager()
	info := exitInfo{ConfigPresent: m.ConfigPresent(), InterfaceUp: m.InterfaceUp(ctx)}
	p := m.Probe(ctx)
	info.ExitIP = p.ExitIP
	info.Warp = p.Warp
	if p.Error != "" {
		info.Err = fmt.Errorf("%s", p.Error)
	}
	return info
}

func defaultStatusDeps() statusDeps {
	return statusDeps{
		now: time.Now,
		systemctl: func(ctx context.Context, args ...string) (string, error) {
			cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			out, err := exec.CommandContext(cctx, "systemctl", args...).CombinedOutput()
			return strings.TrimSpace(string(out)), err
		},
		access: accessDetails,
		openStore: func(dataDir string) (*store.Store, error) {
			st, err := store.Open(filepath.Join(dataDir, "panel.db"))
			if err != nil {
				return nil, err
			}
			if err := st.Migrate(); err != nil {
				_ = st.Close()
				return nil, err
			}
			return st, nil
		},
		makeRunner: func(mitaBin string) mita.Runner { return mita.NewCLI(mitaBin) },
		probeExit:  defaultExitInfo,
	}
}

func buildStatus(ctx context.Context, dataDir, version, mitaBin string, deps statusDeps) StatusReport {
	if deps.now == nil {
		deps.now = time.Now
	}
	rep := StatusReport{Version: version, DataDir: dataDir, GeneratedAt: deps.now().UTC().Format(time.RFC3339)}
	add := func(name, status, detail string) {
		rep.Checks = append(rep.Checks, Check{Name: name, Status: status, Detail: detail})
	}

	dbPath := filepath.Join(dataDir, "panel.db")
	var st *store.Store
	if fi, err := os.Stat(dbPath); err != nil || fi.IsDir() {
		add("database", "fail", "panel.db not found at "+dbPath)
	} else if deps.openStore == nil {
		add("database", "fail", "store opener is unavailable")
	} else if opened, err := deps.openStore(dataDir); err != nil {
		add("database", "fail", err.Error())
	} else {
		st = opened
		defer st.Close()
		add("database", "ok", dbPath)
	}

	exitMode := "direct"
	if st != nil {
		if v, ok, _ := st.GetSetting("exit_mode"); ok && strings.TrimSpace(v) != "" {
			exitMode = strings.TrimSpace(v)
		}
		if users, err := st.ListUsers(); err == nil {
			rep.UsersTotal = len(users)
			now := deps.now()
			for _, u := range users {
				if ops.UserActive(u, now) {
					rep.UsersActive++
				}
			}
		}
	}

	if deps.systemctl != nil {
		out, _ := deps.systemctl(ctx, "is-active", "noctra-ui")
		state := strings.TrimSpace(out)
		if state == "active" {
			add("panel_service", "ok", "noctra-ui is active")
		} else {
			if state == "" {
				state = "inactive"
			}
			add("panel_service", "fail", "noctra-ui is "+state)
		}
	}

	if deps.access != nil {
		info := deps.access()
		rep.PanelURL = info.URL
		switch {
		case strings.HasPrefix(info.URL, "https://") && info.TLSSelfSigned:
			add("panel_tls", "warn", "self-signed certificate: browsers warn, PWA cannot be installed")
		case strings.HasPrefix(info.URL, "https://"):
			add("panel_tls", "ok", "HTTPS")
		case info.URL != "":
			add("panel_tls", "warn", "HTTP only: enable TLS for PWA and secure login")
		}
	}

	var runner mita.Runner
	if deps.makeRunner != nil {
		runner = deps.makeRunner(mitaBin)
	} else {
		runner = mita.NewCLI(mitaBin)
	}
	if runner == nil || !runner.Available() {
		add("mita_installed", "fail", "mita binary not found ("+mitaBin+")")
	} else {
		add("mita_installed", "ok", mitaBin)
		if v, err := runner.Version(ctx); err == nil {
			rep.MitaVersion = strings.TrimSpace(v)
			add("mita_version", "ok", rep.MitaVersion)
		} else {
			add("mita_version", "warn", "cannot read mita version: "+err.Error())
		}
		if deps.systemctl != nil {
			out, _ := deps.systemctl(ctx, "is-active", "mita")
			state := strings.TrimSpace(out)
			if state == "active" {
				add("mita_service", "ok", "mita is active")
			} else {
				if state == "" {
					state = "inactive"
				}
				add("mita_service", "fail", "mita service is "+state)
			}
		}
		if status, err := runner.Status(ctx); err == nil {
			rep.MitaStatus = status
			switch {
			case status == "RUNNING":
				add("mita_proxy", "ok", "RUNNING")
			case rep.UsersActive == 0:
				add("mita_proxy", "warn", "no active users")
			default:
				add("mita_proxy", "fail", "mita proxy state is "+status)
			}
		} else {
			add("mita_proxy", "fail", "mita status: "+err.Error())
		}
	}

	if st != nil {
		if rep.UsersActive == 0 {
			add("users", "warn", "no active users")
		} else {
			add("users", "ok", fmt.Sprintf("%d active / %d total", rep.UsersActive, rep.UsersTotal))
		}
	}

	rep.ExitMode = exitMode
	if deps.probeExit != nil {
		info := deps.probeExit(ctx)
		rep.ExitIP = info.ExitIP
		rep.WARP = info.Warp
		switch {
		case exitMode == "warp" && !info.ConfigPresent:
			add("exit", "fail", "WARP mode is selected but config files are missing")
		case exitMode == "warp" && !info.InterfaceUp:
			add("exit", "fail", "WARP interface is down")
		case exitMode == "warp" && info.Err != nil:
			add("exit", "fail", info.Err.Error())
		case exitMode == "warp" && !info.Warp:
			add("exit", "fail", "traffic does not exit through WARP (warp=off)")
		case exitMode == "warp" && info.ExitIP != "":
			add("exit", "ok", "WARP exit: "+info.ExitIP)
		case exitMode == "warp":
			add("exit", "warn", "WARP exit IP is unknown")
		case info.Err != nil:
			add("exit", "warn", "exit check failed: "+info.Err.Error())
		case info.ExitIP != "":
			add("exit", "ok", "direct exit: "+info.ExitIP)
		default:
			add("exit", "warn", "exit IP is unknown")
		}
	}

	rep.Status = "ok"
	rep.ExitCode = ExitOK
	for _, c := range rep.Checks {
		if c.Status == "fail" {
			rep.Status = "fail"
			rep.ExitCode = ExitFail
			break
		}
		if c.Status == "warn" {
			rep.Status = "warn"
			rep.ExitCode = ExitWarn
		}
	}
	return rep
}
