package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/ipguard"
)

// addIPToWhitelist appends the current administrator address as a /32 or /128
// entry unless it is already covered.
func addIPToWhitelist(raw, ip string) string {
	a, ok := ipguard.Addr(ip)
	if !ok {
		return raw
	}
	prefixes, _ := ipguard.ParseCIDRs(raw)
	for _, p := range prefixes {
		if p.Contains(a) {
			return raw
		}
	}
	bits := 32
	if a.Is6() {
		bits = 128
	}
	entry := fmt.Sprintf("%s/%d", a.String(), bits)
	if strings.TrimSpace(raw) == "" {
		return entry
	}
	return strings.TrimSpace(raw) + "\n" + entry
}

func (s *Server) handleShieldSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	wasEnabled := s.shieldEnabled()
	enabled := r.FormValue("shield_enabled") == "on"
	mode := r.FormValue("shield_mode")
	if mode != "enforce" {
		mode = "monitor"
	}
	windowMin := clampInt(parseIntDefault(r.FormValue("shield_window_min"), 10), 1, 120)
	banHours := clampInt(parseIntDefault(r.FormValue("shield_ban_hours"), 24), 1, 720)
	whitelist := strings.TrimSpace(r.FormValue("shield_whitelist"))
	if _, err := ipguard.ParseCIDRs(whitelist); err != nil {
		s.renderGuardError(w, r, T(lang, "settings.shield_invalid_cidr"))
		return
	}
	if enabled {
		if !wasEnabled && r.FormValue("shield_confirm") != "on" {
			s.renderGuardError(w, r, T(lang, "settings.shield_confirm_required"))
			return
		}
		if !s.nft().Available() {
			s.renderGuardError(w, r, T(lang, "settings.shield_nft_missing"))
			return
		}
		ports := s.shieldTrapPorts()
		if len(ports) == 0 {
			s.renderGuardError(w, r, T(lang, "settings.shield_no_ports"))
			return
		}
		if reason := s.shieldConflict(ports, true); reason != "" {
			s.renderGuardError(w, r, T(lang, "settings.shield_conflict")+": "+reason)
			return
		}
		whitelist = addIPToWhitelist(whitelist, s.clientIP(r))
	}
	for k, v := range map[string]string{
		"shield_enabled":    onOff(enabled),
		"shield_mode":       mode,
		"shield_window_min": strconv.Itoa(windowMin),
		"shield_ban_hours":  strconv.Itoa(banHours),
		"shield_whitelist":  whitelist,
	} {
		if err := s.st.SetSetting(k, v); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if enabled {
		if err := s.shieldApply(ctx); err != nil {
			_ = s.st.SetSetting("shield_enabled", "off")
			s.renderGuardError(w, r, T(lang, "settings.shield_nft_error")+": "+err.Error())
			return
		}
	} else {
		s.shieldRemove(ctx)
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "shield_settings", onOff(enabled)+" "+mode, s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.shield_saved", http.StatusSeeOther)
}

func (s *Server) handleShieldRegenerate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	if s.shieldEnabled() {
		s.renderGuardError(w, r, T(lang, "settings.shield_regenerate_disabled"))
		return
	}
	old := s.shieldTrapPorts()
	var ports []int
	for attempt := 0; attempt < 5; attempt++ {
		candidate, err := s.generateShieldPorts(old)
		if err != nil {
			s.renderGuardError(w, r, T(lang, "settings.shield_regenerate_error")+": "+err.Error())
			return
		}
		if s.shieldConflict(candidate, true) == "" {
			ports = candidate
			break
		}
	}
	if len(ports) == 0 {
		s.renderGuardError(w, r, T(lang, "settings.shield_regenerate_error"))
		return
	}
	if err := s.st.SetSetting("shield_trap_ports", ipguard.FormatPortList(ports)); err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.SetSetting("shield_ports_generated_at", time.Now().UTC().Format(time.RFC3339))
	_ = s.st.Audit(actorName(adminFrom(r)), "shield_ports_regenerated", ipguard.FormatPortList(ports), s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.shield_regenerated", http.StatusSeeOther)
}

func (s *Server) handleShieldUnban(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	ip := strings.TrimSpace(r.FormValue("ip"))
	if _, ok := ipguard.Addr(ip); !ok {
		s.renderGuardError(w, r, T(lang, "settings.shield_invalid_ip"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.shieldDeleteBan(ctx, ip); err != nil {
		s.renderGuardError(w, r, T(lang, "settings.shield_unban_error")+": "+err.Error())
		return
	}
	if a, ok := ipguard.Addr(ip); ok {
		set := "scanners4"
		if a.Is6() {
			set = "scanners6"
		}
		_ = s.nft().DeleteElement(ctx, ipguard.ShieldTable, set, ip)
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "shield_unban", ip, s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.shield_saved", http.StatusSeeOther)
}

func (s *Server) handleShieldUnbanAll(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.shieldFlushBans(ctx); err != nil {
		s.renderGuardError(w, r, T(lang, "settings.shield_unban_error")+": "+err.Error())
		return
	}
	for _, set := range []string{"scanners4", "scanners6"} {
		_ = s.nft().FlushSet(ctx, ipguard.ShieldTable, set)
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "shield_unban_all", "", s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.shield_saved", http.StatusSeeOther)
}
