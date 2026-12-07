package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/ipguard"
	"github.com/stbmrg/noctra-ui/internal/mita"
)

// ---------- settings helpers ----------

func (s *Server) subguardEnabled() bool {
	return s.setting("subguard_enabled", "off") == "on"
}

func (s *Server) subguardLimit() int {
	return clampInt(parseIntDefault(s.setting("subguard_limit", "5"), 5), 1, 100)
}

func (s *Server) subguardWindow() time.Duration {
	h := clampInt(parseIntDefault(s.setting("subguard_window_h", "24"), 24), 1, 168)
	return time.Duration(h) * time.Hour
}

func (s *Server) subguardAction() string {
	if s.setting("subguard_action", "notify") == "suspend" {
		return "suspend"
	}
	return "notify"
}

func (s *Server) subguardSuspendMin() int {
	return clampInt(parseIntDefault(s.setting("subguard_suspend_min", "60"), 60), 5, 10080)
}

func (s *Server) subguardAutoUnban() bool {
	return s.setting("subguard_auto_unban", "on") == "on"
}

func (s *Server) globalGuardEnabled() bool {
	return s.setting("globalguard_enabled", "off") == "on"
}

func (s *Server) globalGuardMode() string {
	if s.setting("globalguard_mode", "monitor") == "enforce" {
		return "enforce"
	}
	return "monitor"
}

func (s *Server) globalGuardLimit() int {
	return clampInt(parseIntDefault(s.setting("globalguard_limit", "500"), 500), 10, 100000)
}

func (s *Server) globalGuardWindow() time.Duration {
	m := clampInt(parseIntDefault(s.setting("globalguard_window_min", "10"), 10), 1, 120)
	return time.Duration(m) * time.Minute
}

func (s *Server) globalGuardTimeout() time.Duration {
	m := clampInt(parseIntDefault(s.setting("globalguard_timeout_min", "15"), 15), 1, 120)
	return time.Duration(m) * time.Minute
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (s *Server) nft() ipguard.NFT {
	return ipguard.NFT{}
}

// mieruPortTokens returns the ports mita listens on, defaulting to the panel
// default when the server config has not been saved yet.
func (s *Server) mieruPortTokens() []string {
	raw, _ := s.st.GetServerConfig()
	var cfg mita.ServerConfig
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	var singles []int
	var ranges []string
	for _, pb := range cfg.PortBindings {
		if strings.TrimSpace(pb.PortRange) != "" {
			ranges = append(ranges, pb.PortRange)
			continue
		}
		if pb.Port > 0 {
			singles = append(singles, int(pb.Port))
		}
	}
	tokens := ipguard.PortTokens(singles, ranges)
	if len(tokens) == 0 {
		tokens = []string{"42242"}
	}
	return tokens
}

func (s *Server) mieruPortRanges() ([]ipguard.PortRange, error) {
	return ipguard.ParsePortRanges(s.mieruPortTokens())
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

// ---------- HTTP handlers ----------

func (s *Server) renderGuardError(w http.ResponseWriter, r *http.Request, msg string) {
	s.render(w, r, "settings", pageData{
		Title: T(s.lang(r), "settings.title"), Active: "settings",
		Error: msg, Data: s.settingsData(r),
	})
}

func (s *Server) handleSubguardSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	limit := clampInt(parseIntDefault(r.FormValue("subguard_limit"), 5), 1, 100)
	hours := clampInt(parseIntDefault(r.FormValue("subguard_window_h"), 24), 1, 168)
	suspendMin := clampInt(parseIntDefault(r.FormValue("subguard_suspend_min"), 60), 5, 10080)
	action := r.FormValue("subguard_action")
	if action != "suspend" {
		action = "notify"
	}
	whitelist := strings.TrimSpace(r.FormValue("subguard_whitelist"))
	if _, err := ipguard.ParseCIDRs(whitelist); err != nil {
		s.renderGuardError(w, r, T(lang, "settings.guard_invalid_cidr"))
		return
	}
	enabled := r.FormValue("subguard_enabled") == "on"
	autoUnban := "off"
	if r.FormValue("subguard_auto_unban") == "on" {
		autoUnban = "on"
	}
	values := map[string]string{
		"subguard_enabled":     onOff(enabled),
		"subguard_limit":       strconv.Itoa(limit),
		"subguard_window_h":    strconv.Itoa(hours),
		"subguard_action":      action,
		"subguard_suspend_min": strconv.Itoa(suspendMin),
		"subguard_auto_unban":  autoUnban,
		"subguard_whitelist":   whitelist,
	}
	for k, v := range values {
		if err := s.st.SetSetting(k, v); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}
	if !enabled {
		s.releaseSubguardSuspensions(r.Context())
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "subguard_settings", onOff(enabled), s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.guard_saved", http.StatusSeeOther)
}

func (s *Server) handleGlobalguardSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	wasEnabled := s.globalGuardEnabled()
	enabled := r.FormValue("globalguard_enabled") == "on"
	mode := r.FormValue("globalguard_mode")
	if mode != "enforce" {
		mode = "monitor"
	}
	limit := clampInt(parseIntDefault(r.FormValue("globalguard_limit"), 500), 10, 100000)
	windowMin := clampInt(parseIntDefault(r.FormValue("globalguard_window_min"), 10), 1, 120)
	timeoutMin := clampInt(parseIntDefault(r.FormValue("globalguard_timeout_min"), 15), 1, 120)
	if enabled && !wasEnabled && r.FormValue("globalguard_confirm") != "on" {
		s.renderGuardError(w, r, T(lang, "settings.guard_confirm_required"))
		return
	}
	if enabled && mode == "enforce" && !s.nft().Available() {
		s.renderGuardError(w, r, T(lang, "settings.guard_nft_missing"))
		return
	}
	for k, v := range map[string]string{
		"globalguard_enabled":     onOff(enabled),
		"globalguard_mode":        mode,
		"globalguard_limit":       strconv.Itoa(limit),
		"globalguard_window_min":  strconv.Itoa(windowMin),
		"globalguard_timeout_min": strconv.Itoa(timeoutMin),
	} {
		if err := s.st.SetSetting(k, v); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if enabled && mode == "enforce" {
		if err := s.applyGlobalNFT(ctx); err != nil {
			_ = s.st.SetSetting("globalguard_enabled", "off")
			s.renderGuardError(w, r, T(lang, "settings.guard_nft_error")+": "+err.Error())
			return
		}
	} else {
		s.removeGlobalNFT(ctx)
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "globalguard_settings",
		onOff(enabled)+" "+mode, s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.guard_saved", http.StatusSeeOther)
}
