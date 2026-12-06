package web

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

type settingsData struct {
	Settings          map[string]string
	Forced            bool
	Audit             []store.AuditEntry
	BBR               string
	BBRAvailable      bool
	MonitoringEnabled bool
	MonitoringToken   string
	UpdateChannel     string
	AutoPanel         string
	AutoMita          string
	AutoTime          string
	AutoLastPanel     string
	AutoLastMita      string
}

func (s *Server) settingsData(r *http.Request) *settingsData {
	all, _ := s.st.AllSettings()
	audit, _ := s.st.RecentAudit(30)
	return &settingsData{
		Settings:          all,
		Forced:            r.URL.Query().Get("force") == "1",
		Audit:             audit,
		BBR:               checkBBR(context.Background()),
		BBRAvailable:      bbrAvailable(),
		MonitoringEnabled: s.monitoringEnabled(),
		MonitoringToken:   s.monitoringToken(),
		UpdateChannel:     s.panelChannel(),
		AutoPanel:         s.setting("auto_panel_update", "off"),
		AutoMita:          s.setting("auto_mita_update", "off"),
		AutoTime:          s.setting("auto_update_time", "04:00"),
		AutoLastPanel:     s.setting("auto_update_last_panel", ""),
		AutoLastMita:      s.setting("auto_update_last_mita", ""),
	}
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	channel := strings.ToLower(strings.TrimSpace(r.FormValue("panel_update_channel")))
	if channel != "stable" && channel != "beta" {
		channel = "stable"
	}
	autoPanel := strings.ToLower(strings.TrimSpace(r.FormValue("auto_panel_update")))
	if autoPanel != "daily" && autoPanel != "weekly" {
		autoPanel = "off"
	}
	autoMita := strings.ToLower(strings.TrimSpace(r.FormValue("auto_mita_update")))
	if autoMita != "daily" && autoMita != "weekly" {
		autoMita = "off"
	}
	autoTime := strings.TrimSpace(r.FormValue("auto_update_time"))
	if len(autoTime) == 4 && autoTime[1] == ':' {
		autoTime = "0" + autoTime
	}
	if t, err := time.Parse("15:04", autoTime); err != nil {
		autoTime = "04:00"
	} else {
		autoTime = t.Format("15:04")
	}
	previousChannel, _, _ := s.st.GetSetting("panel_update_channel")
	_ = s.st.SetSetting("panel_update_channel", channel)
	_ = s.st.SetSetting("auto_panel_update", autoPanel)
	_ = s.st.SetSetting("auto_mita_update", autoMita)
	_ = s.st.SetSetting("auto_update_time", autoTime)
	if previousChannel != channel {
		for _, key := range []string{"panel_latest_version", "panel_latest_name", "panel_latest_body", "panel_latest_url", "panel_latest_channel", "panel_latest_published_at", "panel_latest_updated_at", "panel_latest_fingerprint", "panel_update_checked_at"} {
			_ = s.st.SetSetting(key, "")
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_ = s.checkPanelUpdates(ctx, true)
		}()
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "update_settings", channel+"/"+autoPanel+"/"+autoMita+"/"+autoTime, s.clientIP(r))
	target := "/settings"
	if strings.TrimSpace(r.FormValue("next")) == "/updates" {
		target = "/updates"
	}
	http.Redirect(w, r, target+"?m=settings.saved", http.StatusSeeOther)
}
func bbrAvailable() bool {
	out, err := exec.Command("sysctl", "-n", "net.ipv4.tcp_available_congestion_control").Output()
	if err == nil && strings.Contains(string(out), "bbr") {
		return true
	}
	// Try to load the module when the kernel ships it separately.
	_ = exec.Command("modprobe", "tcp_bbr").Run()
	out, err = exec.Command("sysctl", "-n", "net.ipv4.tcp_available_congestion_control").Output()
	return err == nil && strings.Contains(string(out), "bbr")
}

func applyBBR(enable bool) error {
	const path = "/etc/sysctl.d/99-noctra-bbr.conf"
	if enable && !bbrAvailable() {
		return fmt.Errorf("BBR is not available in this kernel (tcp_bbr module is missing)")
	}
	cc := "cubic"
	qdisc := "fq_codel"
	if enable {
		cc = "bbr"
		qdisc = "fq"
	}
	content := fmt.Sprintf("net.core.default_qdisc=%s\nnet.ipv4.tcp_congestion_control=%s\n", qdisc, cc)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return err
	}
	if err := exec.Command("sysctl", "-w", "net.core.default_qdisc="+qdisc).Run(); err != nil {
		return err
	}
	if err := exec.Command("sysctl", "-w", "net.ipv4.tcp_congestion_control="+cc).Run(); err != nil {
		return err
	}
	return nil
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "settings", pageData{Title: T(s.lang(r), "settings.title"), Active: "settings", Data: s.settingsData(r)})
}

func (s *Server) handleLang(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if code != "ru" && code != "en" {
		code = "ru"
	}
	http.SetCookie(w, &http.Cookie{Name: "noctra_lang", Value: code, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
	redirectBack(w, r)
}

func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != "dark" && name != "light" {
		name = "dark"
	}
	http.SetCookie(w, &http.Cookie{Name: "noctra_theme", Value: name, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
	redirectBack(w, r)
}

func redirectBack(w http.ResponseWriter, r *http.Request) {
	if next := r.URL.Query().Get("next"); strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	// Fall back to the same-origin referer, otherwise to the dashboard.
	target := r.Header.Get("Referer")
	if target == "" || (!strings.HasPrefix(target, "/") && !strings.Contains(target, "://"+r.Host)) {
		target = "/"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := r.FormValue("lang")
	if lang != "ru" && lang != "en" {
		lang = "ru"
	}
	theme := r.FormValue("theme")
	if theme != "dark" && theme != "light" {
		theme = "dark"
	}
	updates := map[string]string{
		"panel_lang":           lang,
		"panel_theme":          theme,
		"public_host":          strings.TrimSpace(r.FormValue("public_host")),
		"panel_base_url":       strings.TrimRight(strings.TrimSpace(r.FormValue("panel_base_url")), "/"),
		"panel_title":          strings.TrimSpace(r.FormValue("panel_title")),
		"default_mtu":          strings.TrimSpace(r.FormValue("default_mtu")),
		"default_handshake":    r.FormValue("default_handshake"),
		"default_multiplexing": r.FormValue("default_multiplexing"),
	}
	for k, v := range updates {
		if err := s.st.SetSetting(k, v); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}
	if r.FormValue("bbr_present") == "1" && r.FormValue("bbr_available") == "1" {
		enabled := r.FormValue("bbr") == "on"
		if err := applyBBR(enabled); err != nil {
			s.render(w, r, "settings", pageData{
				Title: T(lang, "settings.title"), Active: "settings",
				Error: T(lang, "settings.bbr_error") + ": " + err.Error(),
				Data:  s.settingsData(r),
			})
			return
		}
	}
	secure := r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
	http.SetCookie(w, &http.Cookie{Name: "noctra_lang", Value: lang, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode, Secure: secure})
	http.SetCookie(w, &http.Cookie{Name: "noctra_theme", Value: theme, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode, Secure: secure})
	if admin := adminFrom(r); admin != nil {
		_ = s.st.Audit(admin.Username, "settings_update", "", s.clientIP(r))
		if r.FormValue("logout_all") == "on" {
			if sess := sessionFrom(r); sess != nil {
				_ = s.st.DeleteAdminSessions(admin.ID, sess.TokenHash)
			}
		}
	}
	http.Redirect(w, r, "/settings?m=settings.saved", http.StatusSeeOther)
}
