package web

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/store"
)

type settingsData struct {
	Settings     map[string]string
	Forced       bool
	Audit        []store.AuditEntry
	BBR          string
	BBRAvailable bool
}

func (s *Server) settingsData(r *http.Request) *settingsData {
	all, _ := s.st.AllSettings()
	audit, _ := s.st.RecentAudit(30)
	return &settingsData{
		Settings:     all,
		Forced:       r.URL.Query().Get("force") == "1",
		Audit:        audit,
		BBR:          checkBBR(context.Background()),
		BBRAvailable: bbrAvailable(),
	}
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
