package web

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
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

// serviceStatus returns a useful systemd view instead of an empty string.
// It uses its own context so a slow diagnostics page cannot turn the status
// card into "n/a".
func (s *Server) serviceStatus(_ context.Context, lang string) string {
	if !s.mita.Available() {
		return T(lang, "diag.service_not_installed")
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return T(lang, "diag.service_unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if out := runCmd(ctx, 10*time.Second, "systemctl", "status", "mita", "--no-pager", "-l", "--lines=80"); out != "" {
		return out
	}
	if out := runCmd(ctx, 10*time.Second, "systemctl", "show", "mita", "--no-pager", "-p", "LoadState", "-p", "ActiveState", "-p", "SubState", "-p", "MainPID", "-p", "ExecMainStartTimestamp"); out != "" {
		return out
	}
	return T(lang, "diag.service_status_empty")
}

type certStatus struct {
	Enabled    bool
	Subject    string
	Issuer     string
	Names      string
	NotAfter   string
	DaysLeft   int
	Trusted    bool
	SelfSigned bool
	Expired    bool
	Error      string
}

// inspectTLSCert reads the configured certificate without touching the live
// listener. The panel uses it on the diagnostics page so an operator can tell
// a real chain/hostname problem from a browser that cached an old warning.
func inspectTLSCert(certPath, keyPath string) certStatus {
	var out certStatus
	if strings.TrimSpace(certPath) == "" || strings.TrimSpace(keyPath) == "" {
		return out
	}
	out.Enabled = true

	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		out.Error = truncateCertError(err.Error())
		return out
	}
	if len(pair.Certificate) == 0 {
		out.Error = "certificate file is empty"
		return out
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		out.Error = truncateCertError(err.Error())
		return out
	}

	out.Subject = strings.TrimSpace(leaf.Subject.String())
	if out.Subject == "" {
		out.Subject = "—"
	}
	out.Issuer = strings.TrimSpace(leaf.Issuer.String())
	out.NotAfter = leaf.NotAfter.Local().Format("02.01.2006 15:04")
	out.Expired = time.Now().After(leaf.NotAfter)
	if d := int(time.Until(leaf.NotAfter).Hours() / 24); d > 0 {
		out.DaysLeft = d
	}
	out.SelfSigned = leaf.Subject.String() == leaf.Issuer.String() &&
		leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) == nil

	var names []string
	for _, dns := range leaf.DNSNames {
		names = append(names, "DNS:"+dns)
	}
	for _, ip := range leaf.IPAddresses {
		names = append(names, "IP:"+ip.String())
	}
	sort.Strings(names)
	if len(names) == 0 {
		out.Names = "—"
	} else {
		out.Names = strings.Join(names, " · ")
	}

	if out.SelfSigned {
		return out
	}

	intermediates := x509.NewCertPool()
	for _, raw := range pair.Certificate[1:] {
		if cert, err := x509.ParseCertificate(raw); err == nil {
			intermediates.AddCert(cert)
		}
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		Intermediates: intermediates,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}); err != nil {
		out.Error = truncateCertError(err.Error())
		return out
	}
	out.Trusted = true
	return out
}

func truncateCertError(s string) string {
	const max = 240
	s = strings.TrimSpace(s)
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}

type diagnosticsData struct {
	Overview      *overviewData
	NTP           string
	BBR           string
	Ports         string
	Metrics       string
	Logs          string
	Cert          certStatus
	Audit         []store.AuditEntry
	Recent        []store.AuditEntry
	JobID         string
	ServiceStatus string
	CheckKind     string
	CheckTarget   string
	CheckPort     string
	CheckOutput   string
	CheckError    string
	CheckCommand  string
}

func validCheckTarget(target string) bool {
	target = strings.TrimSpace(target)
	if target == "" || len(target) > 253 || strings.HasPrefix(target, "-") {
		return false
	}
	host := strings.TrimSuffix(strings.Trim(target, "[]"), ".")
	if ip := net.ParseIP(host); ip != nil {
		return true
	}
	if host == "" || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for i, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
				if r == '-' && (i == 0 || i == len(label)-1) {
					return false
				}
				continue
			}
			return false
		}
	}
	return true
}

func checkHost(target string) string {
	return strings.TrimSuffix(strings.Trim(strings.TrimSpace(target), "[]"), ".")
}

func limitCheckOutput(out, lang string) string {
	const max = 16 * 1024
	if len(out) <= max {
		return out
	}
	return out[:max] + "\n" + T(lang, "diag.check_truncated")
}

func checkDuration(d time.Duration, lang string) string {
	if d < time.Millisecond {
		return fmt.Sprintf(T(lang, "diag.check_duration_us"), d.Microseconds())
	}
	return fmt.Sprintf(T(lang, "diag.check_duration_ms"), d.Milliseconds())
}

func runCheckCommand(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func diagCheck(ctx context.Context, lang, kind, target, port string) (output, command, errText string) {
	target = strings.TrimSpace(target)
	host := checkHost(target)
	if !validCheckTarget(target) {
		return "", kind, T(lang, "diag.check_invalid_target")
	}

	switch kind {
	case "ping":
		command = "ping"
		if _, err := exec.LookPath(command); err != nil {
			return "", command, fmt.Sprintf(T(lang, "diag.check_tool_missing"), command)
		}
		args := []string{"-c", "4"}
		if runtime.GOOS == "darwin" {
			args = append(args, "-W", "2000", "-t", "10")
		} else {
			args = append(args, "-W", "2", "-w", "10")
		}
		args = append(args, host)
		out, err := runCheckCommand(ctx, 15*time.Second, command, args...)
		if out == "" && err != nil {
			return "", command, err.Error()
		}
		return limitCheckOutput(out, lang), command, ""

	case "tcp":
		command = "tcp"
		p, err := strconv.Atoi(strings.TrimSpace(port))
		if err != nil || p < 1 || p > 65535 {
			return "", command, T(lang, "diag.check_invalid_port")
		}
		addr := net.JoinHostPort(host, strconv.Itoa(p))
		start := time.Now()
		conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", addr)
		elapsed := time.Since(start)
		if err != nil {
			return fmt.Sprintf(T(lang, "diag.check_tcp_failed"), addr, err.Error()), command, ""
		}
		_ = conn.Close()
		return fmt.Sprintf(T(lang, "diag.check_tcp_ok"), addr, checkDuration(elapsed, lang)), command, ""

	case "trace":
		command = "traceroute"
		args := []string{"-n", "-m", "15", "-w", "1", host}
		if _, err := exec.LookPath(command); err != nil {
			command = "mtr"
			args = []string{"-r", "-w", "-c", "1", "-m", "15", "-n", "-Z", "2", host}
			if _, err := exec.LookPath(command); err != nil {
				command = "tracepath"
				args = []string{"-n", "-m", "15", host}
				if _, err := exec.LookPath(command); err != nil {
					return "", command, fmt.Sprintf(T(lang, "diag.check_tool_missing"), "traceroute / mtr / tracepath")
				}
			}
		}
		out, err := runCheckCommand(ctx, 25*time.Second, command, args...)
		if out == "" && err != nil {
			return "", command, err.Error()
		}
		return limitCheckOutput(out, lang), command, ""

	default:
		return "", kind, T(lang, "diag.check_unknown")
	}
}

func (s *Server) diagnosticsData(ctx context.Context, lang, jobID string) *diagnosticsData {
	d := &diagnosticsData{
		Overview:      s.loadOverview(ctx, lang),
		NTP:           checkNTPSynced(ctx),
		BBR:           checkBBR(ctx),
		Ports:         listeningPorts(ctx),
		Logs:          journalTail(ctx, 200),
		Cert:          inspectTLSCert(s.cfg.TLSCert, s.cfg.TLSKey),
		JobID:         s.visibleJobID(jobID),
		ServiceStatus: s.serviceStatus(ctx, lang),
	}
	if d.NTP == "" {
		d.NTP = "unknown"
	}
	if s.mita.Available() {
		if m, err := s.mita.GetMetrics(ctx); err == nil {
			d.Metrics = m
		}
	}
	if a, err := s.st.RecentAudit(50); err == nil {
		d.Audit = a
		if len(a) > 10 {
			d.Recent = a[:10]
		} else {
			d.Recent = a
		}
	}
	return d
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	d := s.diagnosticsData(r.Context(), lang, r.URL.Query().Get("job"))
	s.render(w, r, "diagnostics", pageData{Title: T(lang, "diag.title"), Active: "diagnostics", Data: d})
}

func (s *Server) handleDiagNetstat(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	output, command, errText := diagNetstat(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"command": command,
		"output":  output,
		"error":   errText,
	})
}

func diagNetstat(ctx context.Context) (output, command, errText string) {
	command = "netstat -tulpn"
	out, err := runFixedCommand(ctx, command)
	if err == nil {
		return limitNetstatOutput(out), command, ""
	}
	// Minimal images often ship ss but not net-tools. Keep the requested
	// netstat command first, then show a useful fallback instead of an empty box.
	if errors.Is(err, exec.ErrNotFound) || strings.Contains(strings.ToLower(out), "not found") || strings.Contains(strings.ToLower(err.Error()), "executable file not found") {
		if ssOut, ssErr := runFixedCommand(ctx, "ss -H -tulpn"); ssErr == nil {
			return limitNetstatOutput(ssOut), "ss -H -tulpn", ""
		}
	}
	if out != "" {
		return limitNetstatOutput(out), command, err.Error()
	}
	return "", command, err.Error()
}

func runFixedCommand(ctx context.Context, command string) (string, error) {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return "", fmt.Errorf("empty command")
	}
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, fields[0], fields[1:]...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func limitNetstatOutput(s string) string {
	const max = 64 << 10
	if len(s) > max {
		return s[:max] + "\n…"
	}
	return s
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
		status := s.serviceStatus(ctx, lang)
		dctx, dcancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer dcancel()
		d := s.diagnosticsData(dctx, lang, "")
		d.ServiceStatus = status
		s.render(w, r, "diagnostics", pageData{
			Title: T(lang, "diag.title"), Active: "diagnostics", Data: d,
		})
		return
	case "check":
		kind := strings.TrimSpace(r.FormValue("check_kind"))
		if kind == "" {
			kind = "ping"
		}
		target := strings.TrimSpace(r.FormValue("check_target"))
		port := strings.TrimSpace(r.FormValue("check_port"))
		output, command, checkErr := diagCheck(ctx, lang, kind, target, port)
		if output == "" && checkErr == "" {
			output = T(lang, "diag.check_empty")
		}
		_ = s.st.Audit(actor, "diag_check_"+kind, target, s.clientIP(r))
		dctx, dcancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer dcancel()
		d := s.diagnosticsData(dctx, lang, "")
		d.CheckKind = kind
		d.CheckTarget = target
		d.CheckPort = port
		d.CheckOutput = output
		d.CheckError = checkErr
		d.CheckCommand = command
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
	if s.cascadeUpdateNeedsConfirmation(r) {
		target := "/diagnostics?w=updates.cascade_confirm_required"
		if strings.HasPrefix(r.URL.Path, "/updates/") {
			target = "/updates?w=updates.cascade_confirm_required"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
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
	target := "/diagnostics?job=" + job.ID
	if strings.HasPrefix(r.URL.Path, "/updates/") {
		target = "/updates?job=" + job.ID
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}
