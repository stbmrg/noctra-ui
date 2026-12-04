package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func runCmd(ctx context.Context, timeout time.Duration, name string, args ...string) string {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func checkNTPSynced(ctx context.Context) string {
	out := runCmd(ctx, 5*time.Second, "timedatectl", "show", "-p", "NTPSynchronized", "--value")
	return strings.TrimSpace(out)
}

func checkBBR(ctx context.Context) string {
	out := strings.TrimSpace(runCmd(ctx, 5*time.Second, "sysctl", "-n", "net.ipv4.tcp_congestion_control"))
	if strings.Contains(strings.ToLower(out), "unknown oid") || strings.Contains(strings.ToLower(out), "not found") {
		return ""
	}
	return out
}

func listeningPorts(ctx context.Context) string {
	out := runCmd(ctx, 5*time.Second, "ss", "-H", "-tulpn")
	if out == "" {
		out = runCmd(ctx, 5*time.Second, "netstat", "-tulpn")
	}
	var mitaLines, listenLines []string
	for _, l := range strings.Split(out, "\n") {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "mita") {
			mitaLines = append(mitaLines, trimmed)
			continue
		}
		if strings.Contains(strings.ToUpper(trimmed), "LISTEN") && len(listenLines) < 40 {
			listenLines = append(listenLines, trimmed)
		}
	}
	if len(mitaLines) > 0 {
		return strings.Join(mitaLines, "\n")
	}
	if len(listenLines) > 0 {
		return strings.Join(listenLines, "\n")
	}
	return ""
}

func journalTail(ctx context.Context, lines int) string {
	return runCmd(ctx, 8*time.Second, "journalctl", "-u", "mita", "-n", fmt.Sprint(lines), "--no-pager", "-o", "short-iso")
}

type diagnosticsData struct {
	Overview        *overviewData
	NTP             string
	BBR             string
	Ports           string
	Metrics         string
	Logs            string
	Audit           []store.AuditEntry
	JobID           string
	LatestMita      string
	UpdateAvailable bool
	UpdateChecked   string
	ServiceStatus   string
}

func (s *Server) diagnosticsData(ctx context.Context, lang, jobID string) *diagnosticsData {
	d := &diagnosticsData{
		Overview: s.loadOverview(ctx, lang),
		NTP:      checkNTPSynced(ctx),
		BBR:      checkBBR(ctx),
		Ports:    listeningPorts(ctx),
		Logs:     journalTail(ctx, 200),
		JobID:    jobID,
	}
	d.LatestMita, d.UpdateAvailable, d.UpdateChecked = s.mitaUpdateInfo()
	if d.NTP == "" {
		d.NTP = "n/a"
	}
	if d.BBR == "" {
		d.BBR = "n/a"
	}
	if s.mita.Available() {
		if m, err := s.mita.GetMetrics(ctx); err == nil {
			d.Metrics = m
		}
	}
	if a, err := s.st.RecentAudit(50); err == nil {
		d.Audit = a
	}
	return d
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	d := s.diagnosticsData(r.Context(), lang, r.URL.Query().Get("job"))
	s.render(w, r, "diagnostics", pageData{Title: T(lang, "diag.title"), Active: "diagnostics", Data: d})
}

func (s *Server) handleDiagAction(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	action := r.FormValue("action")
	admin := adminFrom(r)
	actor := ""
	if admin != nil {
		actor = admin.Username
	}
	lang := s.lang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	var err error
	switch action {
	case "reload":
		if st, sterr := s.mita.Status(ctx); sterr == nil && st != "RUNNING" {
			err = s.applyConfig(ctx)
		} else {
			err = s.mita.Reload(ctx)
		}
	case "restart":
		// Apply the panel configuration first, then force a full restart.
		err = s.applyConfig(ctx)
		if err == nil {
			err = s.mita.Stop(ctx)
		}
		if err == nil {
			err = s.mita.Start(ctx)
		}
	case "start":
		// Writing the configuration also starts the proxy.
		err = s.applyConfig(ctx)
	case "stop":
		err = s.mita.Stop(ctx)
		if err != nil && (strings.Contains(strings.ToLower(err.Error()), "not running") || strings.Contains(err.Error(), "IDLE")) {
			err = nil
		}
	case "check_update":
		var out string
		out, err = s.mita.CheckUpdate(ctx)
		if err == nil {
			_ = s.st.Audit(actor, "mita_check_update", out, s.clientIP(r))
			msg := "diag.update_available_msg"
			low := strings.ToLower(out)
			if strings.Contains(low, "up to date") || strings.Contains(low, "latest version") || strings.Contains(low, "no update") {
				msg = "diag.update_none"
			}
			http.Redirect(w, r, "/diagnostics?m="+msg, http.StatusSeeOther)
			return
		}
	case "service_status":
		d := s.diagnosticsData(ctx, lang, "")
		d.ServiceStatus = runCmd(ctx, 10*time.Second, "systemctl", "status", "mita", "--no-pager", "-l", "--lines=80")
		s.render(w, r, "diagnostics", pageData{
			Title: T(lang, "diag.title"), Active: "diagnostics", Data: d,
		})
		return
	case "sync":
		err = s.applyConfig(ctx)
	default:
		err = fmt.Errorf("unknown action %q", action)
	}
	if err != nil {
		_ = s.st.Audit(actor, "mita_"+action, err.Error(), s.clientIP(r))
		msg := T(lang, "diag.action_failed") + ": " + err.Error()
		if errors.Is(err, errNoActiveUsers) {
			msg = T(lang, "errors.no_active_users")
		}
		dctx, dcancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer dcancel()
		s.render(w, r, "diagnostics", pageData{
			Title: T(lang, "diag.title"), Active: "diagnostics",
			Error: msg,
			Data:  s.diagnosticsData(dctx, lang, ""),
		})
		return
	}
	_ = s.st.Audit(actor, "mita_"+action, "", s.clientIP(r))
	http.Redirect(w, r, "/diagnostics?m=diag.action_done", http.StatusSeeOther)
}

func (s *Server) handleInstall(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	version := strings.TrimSpace(r.FormValue("version"))
	admin := adminFrom(r)
	actor := ""
	if admin != nil {
		actor = admin.Username
	}
	_ = s.st.Audit(actor, "mita_install", version, s.clientIP(r))
	job := s.jobs.start("mita-install", func(logf func(string, ...any)) error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
		defer cancel()
		if err := mita.InstallMita(ctx, mita.InstallOptions{Version: version, Log: logf}); err != nil {
			return err
		}
		logf("Applying the Noctra UI server configuration…")
		if err := s.applyConfig(ctx); err != nil {
			if errors.Is(err, errNoActiveUsers) {
				logf("mita is installed. Create your first user — the proxy will start automatically.")
				return nil
			}
			return fmt.Errorf("mita is installed, but applying the configuration failed: %w", err)
		}
		logf("mita started with the panel configuration")
		return nil
	})
	http.Redirect(w, r, "/diagnostics?job="+job.ID, http.StatusSeeOther)
}
