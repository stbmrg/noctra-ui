package web

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/ipguard"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type settingsData struct {
	Settings             map[string]string
	Forced               bool
	Forced2FA            bool
	Audit                []store.AuditEntry
	BBR                  string
	BBRAvailable         bool
	MonitoringEnabled    bool
	MonitoringToken      string
	UpdateChannel        string
	AutoPanel            string
	AutoMita             string
	AutoTime             string
	AutoLastPanel        string
	AutoLastMita         string
	TOTPEnabled          bool
	TOTPPending          bool
	TOTPQR               string
	RecoveryCodes        []string
	Require2FA           bool
	TelegramEnabled      bool
	TelegramTokenSet     bool
	TelegramChats        string
	TelegramProxy        string
	TelegramEvents       string
	TelegramAdminEnabled bool
	TelegramAdminChats   string

	SubguardEnabled      bool
	SubguardLimit        int
	SubguardWindowH      int
	SubguardAction       string
	SubguardSuspendMin   int
	SubguardAutoUnban    bool
	SubguardWhitelist    string
	GlobalguardEnabled   bool
	GlobalguardMode      string
	GlobalguardLimit     int
	GlobalguardWindowM   int
	GlobalguardTimeoutM  int
	GlobalguardAvailable bool
	GlobalguardApplied   bool
	GlobalguardCount     int
	GlobalguardError     string
	GlobalguardPorts     string

	ShieldEnabled   bool
	ShieldMode      string
	ShieldTrapPorts string
	ShieldTrapCount int
	ShieldGenerated string
	ShieldWindowMin int
	ShieldBanHours  int
	ShieldWhitelist string
	ShieldAvailable bool
	ShieldApplied   bool
	ShieldScanners  int
	ShieldBanned    int
	ShieldBans      []shieldBanView
	ShieldError     string

	TLSCertPath       string
	TLSKeyPath        string
	TLSStatus         certStatus
	TLSCurrentlyHTTPS bool
	ActiveTab         string
}

// shieldBanView is a banned address with a human-readable time to live.
type shieldBanView struct {
	IP      string
	Expires string
}

// normalizeSettingsTab keeps tab links and redirects limited to known panels.
func normalizeSettingsTab(tab string) string {
	switch strings.TrimSpace(tab) {
	case "network", "security", "notifications", "protection", "audit":
		return strings.TrimSpace(tab)
	default:
		return "general"
	}
}

func (s *Server) settingsData(r *http.Request) *settingsData {
	all, _ := s.st.AllSettings()
	audit, _ := s.st.RecentAudit(30)
	d := &settingsData{
		Settings:             all,
		Forced:               r.URL.Query().Get("force") == "1",
		Forced2FA:            r.URL.Query().Get("force") == "2fa",
		Audit:                audit,
		BBR:                  checkBBR(context.Background()),
		BBRAvailable:         bbrAvailable(),
		MonitoringEnabled:    s.monitoringEnabled(),
		MonitoringToken:      s.monitoringToken(),
		UpdateChannel:        s.panelChannel(),
		AutoPanel:            s.setting("auto_panel_update", "off"),
		AutoMita:             s.setting("auto_mita_update", "off"),
		AutoTime:             s.setting("auto_update_time", "04:00"),
		AutoLastPanel:        s.setting("auto_update_last_panel", ""),
		AutoLastMita:         s.setting("auto_update_last_mita", ""),
		Require2FA:           s.require2FA(),
		TelegramEnabled:      s.telegramEnabled(),
		TelegramTokenSet:     s.telegramToken() != "",
		TelegramChats:        s.setting("telegram_chat_ids", ""),
		TelegramProxy:        s.setting("telegram_proxy", ""),
		TelegramEvents:       s.setting("telegram_events", ""),
		TelegramAdminEnabled: s.telegramAdminEnabled(),
		TelegramAdminChats:   s.setting("telegram_admin_chats", ""),

		SubguardEnabled:      s.subguardEnabled(),
		SubguardLimit:        s.subguardLimit(),
		SubguardWindowH:      int(s.subguardWindow().Hours()),
		SubguardAction:       s.subguardAction(),
		SubguardSuspendMin:   s.subguardSuspendMin(),
		SubguardAutoUnban:    s.subguardAutoUnban(),
		SubguardWhitelist:    s.setting("subguard_whitelist", ""),
		GlobalguardEnabled:   s.globalGuardEnabled(),
		GlobalguardMode:      s.globalGuardMode(),
		GlobalguardLimit:     s.globalGuardLimit(),
		GlobalguardWindowM:   int(s.globalGuardWindow().Minutes()),
		GlobalguardTimeoutM:  int(s.globalGuardTimeout().Minutes()),
		GlobalguardAvailable: s.nft().Available(),
		GlobalguardPorts:     strings.Join(s.mieruPortTokens(), ", "),

		ShieldEnabled:   s.shieldEnabled(),
		ShieldMode:      s.shieldMode(),
		ShieldTrapPorts: ipguard.FormatPortList(s.shieldTrapPorts()),
		ShieldTrapCount: len(s.shieldTrapPorts()),
		ShieldGenerated: s.setting("shield_ports_generated_at", ""),
		ShieldWindowMin: int(s.shieldWindow().Minutes()),
		ShieldBanHours:  s.shieldBanHours(),
		ShieldWhitelist: s.setting("shield_whitelist", ""),
		ShieldAvailable: s.nft().Available(),
	}
	d.GlobalguardCount, d.GlobalguardApplied, d.GlobalguardError = s.guardStatus()
	d.TLSCertPath = s.setting(tlsCertPathKey, s.cfg.TLSCert)
	d.TLSKeyPath = s.setting(tlsKeyPathKey, s.cfg.TLSKey)
	d.TLSStatus = inspectTLSCert(d.TLSCertPath, d.TLSKeyPath)
	d.TLSCurrentlyHTTPS = strings.TrimSpace(s.cfg.TLSCert) != "" && strings.TrimSpace(s.cfg.TLSKey) != ""
	d.ActiveTab = normalizeSettingsTab(r.URL.Query().Get("tab"))
	if d.GlobalguardEnabled && d.GlobalguardMode == "enforce" && d.GlobalguardAvailable {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		d.GlobalguardApplied = s.nft().Applied(ctx, ipguard.Table)
		cancel()
	}
	d.ShieldScanners, d.ShieldBanned, d.ShieldApplied, d.ShieldError = s.shieldStatus()
	for _, b := range s.shieldBannedList() {
		if len(d.ShieldBans) >= 100 {
			break
		}
		d.ShieldBans = append(d.ShieldBans, shieldBanView{IP: b.Value, Expires: humanSeconds(b.Expires)})
	}
	if d.ShieldEnabled && d.ShieldAvailable {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		d.ShieldApplied = s.nft().Applied(ctx, ipguard.ShieldTable)
		cancel()
	}
	if admin := adminFrom(r); admin != nil {
		d.TOTPEnabled = admin.TOTPEnabled
		if admin.TOTPSecretEnc != "" && !admin.TOTPEnabled {
			if secret, err := cryptox.Decrypt(s.key, admin.TOTPSecretEnc); err == nil && secret != "" {
				d.TOTPPending = true
				d.TOTPQR = qrDataURL(totpProvisioningURL("Noctra UI", admin.Username, secret))
			}
		}
	}
	return d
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

func validProxyList(raw string) bool {
	for _, entry := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' || r == '\t' }) {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, _, err := net.ParseCIDR(entry); err != nil {
				return false
			}
			continue
		}
		if net.ParseIP(entry) == nil {
			return false
		}
	}
	return true
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "settings", pageData{Title: T(s.lang(r), "settings.title"), Active: "settings", Data: s.settingsData(r)})
}

func (s *Server) handleLang(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if code != "ru" && code != "en" {
		code = "ru"
	}
	http.SetCookie(w, &http.Cookie{Name: "noctra_lang", Value: code, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode, Secure: s.requestSecure(r)})
	redirectBack(w, r)
}

func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != "dark" && name != "light" {
		name = "dark"
	}
	http.SetCookie(w, &http.Cookie{Name: "noctra_theme", Value: name, Path: "/", MaxAge: 365 * 24 * 3600, SameSite: http.SameSiteLaxMode, Secure: s.requestSecure(r)})
	redirectBack(w, r)
}

func redirectBack(w http.ResponseWriter, r *http.Request) {
	// Only same-origin relative paths are allowed as an explicit target.
	if next := strings.TrimSpace(r.URL.Query().Get("next")); next != "" {
		if u, err := url.Parse(next); err == nil && u.Scheme == "" && u.Host == "" &&
			strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
	}
	// Fall back to the same-origin referer, otherwise to the dashboard. The
	// host is compared exactly: a substring match would allow
	// https://evil/?x=://panel.example.com style open redirects.
	if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
		if u, err := url.Parse(ref); err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host) {
			http.Redirect(w, r, ref, http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	theme := s.theme(r)
	updates := map[string]string{}
	// Each tab posts its own form. Only update fields that were actually
	// submitted, otherwise saving one tab would wipe fields from another.
	if r.Form.Has("lang") {
		lang = r.FormValue("lang")
		if lang != "ru" && lang != "en" {
			lang = "ru"
		}
		updates["panel_lang"] = lang
	}
	if r.Form.Has("theme") {
		theme = r.FormValue("theme")
		if theme != "dark" && theme != "light" {
			theme = "dark"
		}
		updates["panel_theme"] = theme
	}
	if r.Form.Has("public_host") {
		updates["public_host"] = strings.TrimSpace(r.FormValue("public_host"))
	}
	if r.Form.Has("panel_base_url") {
		updates["panel_base_url"] = strings.TrimRight(strings.TrimSpace(r.FormValue("panel_base_url")), "/")
	}
	if r.Form.Has("panel_title") {
		updates["panel_title"] = strings.TrimSpace(r.FormValue("panel_title"))
	}
	if r.Form.Has("default_mtu") {
		updates["default_mtu"] = strings.TrimSpace(r.FormValue("default_mtu"))
	}
	if r.Form.Has("default_handshake") {
		updates["default_handshake"] = r.FormValue("default_handshake")
	}
	if r.Form.Has("default_multiplexing") {
		updates["default_multiplexing"] = r.FormValue("default_multiplexing")
	}
	if r.Form.Has("sub_base_path") {
		subPath := strings.Trim(strings.TrimSpace(r.FormValue("sub_base_path")), "/")
		if !validSubPath(subPath) {
			s.render(w, r, "settings", pageData{
				Title: T(lang, "settings.title"), Active: "settings",
				Error: T(lang, "settings.invalid_sub_path"), Data: s.settingsData(r),
			})
			return
		}
		updates["sub_base_path"] = subPath
	}
	if r.Form.Has("trusted_proxies") {
		proxies := strings.TrimSpace(r.FormValue("trusted_proxies"))
		if proxies == "" {
			proxies = "127.0.0.1/32,::1/128"
		}
		if !validProxyList(proxies) {
			s.render(w, r, "settings", pageData{
				Title: T(lang, "settings.title"), Active: "settings",
				Error: T(lang, "settings.invalid_trusted_proxies"), Data: s.settingsData(r),
			})
			return
		}
		updates["trusted_proxies"] = proxies
	}
	if r.Form.Has("routing_mode") {
		mode := strings.TrimSpace(r.FormValue("routing_mode"))
		if mode != "ru-direct" {
			mode = "all"
		}
		updates["routing_mode"] = mode
	}
	if r.Form.Has("routing_direct") {
		updates["routing_direct"] = strings.TrimSpace(r.FormValue("routing_direct"))
	}
	if r.Form.Has("routing_proxy") {
		updates["routing_proxy"] = strings.TrimSpace(r.FormValue("routing_proxy"))
	}
	if r.Form.Has("routing_block") {
		updates["routing_block"] = strings.TrimSpace(r.FormValue("routing_block"))
	}
	for k, v := range updates {
		if err := s.st.SetSetting(k, v); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}
	if updates["routing_mode"] == "ru-direct" && s.rules != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			_ = s.rules.Sync(ctx)
		}()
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
	secure := s.requestSecure(r)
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
