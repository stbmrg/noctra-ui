package web

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/warp"
)

const (
	exitModeSetting    = "exit_mode"
	warpProfileSetting = "warp_profile"
)

func (s *Server) exitMode() string {
	if s.setting(exitModeSetting, "direct") == "warp" {
		return "warp"
	}
	return "direct"
}

func (s *Server) warpProfile() (*warp.Profile, error) {
	enc := s.setting(warpProfileSetting, "")
	if strings.TrimSpace(enc) == "" {
		return nil, nil
	}
	raw, err := cryptox.Decrypt(s.key, enc)
	if err != nil {
		return nil, err
	}
	var p warp.Profile
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Server) saveWarpProfile(p *warp.Profile) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	enc, err := cryptox.Encrypt(s.key, string(raw))
	if err != nil {
		return err
	}
	return s.st.SetSetting(warpProfileSetting, enc)
}

type exitPageData struct {
	Mode          string
	ModeWarp      bool
	ProfileReady  bool
	Supported     bool
	SupportReason string
	ConfigPresent bool
	InterfaceUp   bool
	ExitIP        string
	DirectIP      string
	WarpOn        bool
	CheckedAt     string
	CheckError    string
	DNSStub       bool
	UID           int
}

func resolvConfIsStub() bool {
	b, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return false
	}
	text := string(b)
	return strings.Contains(text, "127.0.0.53") || strings.Contains(text, "systemd-resolved stub")
}

func (s *Server) exitData(ctx context.Context) *exitPageData {
	d := &exitPageData{
		Mode:          s.exitMode(),
		DNSStub:       resolvConfIsStub(),
		ConfigPresent: s.warp.ConfigPresent(),
	}
	d.ModeWarp = d.Mode == "warp"
	if p, err := s.warpProfile(); err == nil && p != nil {
		d.ProfileReady = p.Validate() == nil
	}
	if uid, _, err := s.warp.MitaUser(); err == nil {
		d.UID = uid
	}
	if s.cfg.Demo {
		return d
	}
	d.Supported, d.SupportReason = s.warp.Supported(ctx)
	if !d.Supported {
		return d
	}
	d.InterfaceUp = s.warp.InterfaceUp(ctx)
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	probe := s.warp.Probe(pctx)
	d.ExitIP = probe.ExitIP
	d.DirectIP = probe.DirectIP
	d.WarpOn = probe.Warp
	d.CheckedAt = probe.CheckedAt
	d.CheckError = probe.Error
	return d
}

func (s *Server) handleExitPage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	s.render(w, r, "exit", pageData{
		Title:  T(s.lang(r), "exit.title"),
		Active: "exit",
		Data:   s.exitData(ctx),
	})
}

func (s *Server) renderExitError(w http.ResponseWriter, r *http.Request, msg string) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	s.render(w, r, "exit", pageData{
		Title:  T(s.lang(r), "exit.title"),
		Active: "exit",
		Error:  msg,
		Data:   s.exitData(ctx),
	})
}

func (s *Server) handleExitCheck(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/exit", http.StatusSeeOther)
}

func (s *Server) handleExitSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	mode := "direct"
	if r.FormValue("mode") == "warp" {
		mode = "warp"
	}
	if s.cfg.Demo {
		s.renderExitError(w, r, T(lang, "exit.demo_disabled"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	actor := actorName(adminFrom(r))
	if mode == "warp" {
		if ok, reason := s.warp.Supported(ctx); !ok {
			s.renderExitError(w, r, T(lang, "exit.unsupported")+": "+reason)
			return
		}
		profile, err := s.warpProfile()
		if err != nil {
			s.renderExitError(w, r, T(lang, "exit.profile_error")+": "+err.Error())
			return
		}
		if profile == nil {
			client := s.warp.API
			if client == nil {
				client = warp.NewClient()
			}
			profile, err = client.Register(ctx)
			if err != nil {
				s.renderExitError(w, r, T(lang, "exit.register_failed")+": "+err.Error())
				return
			}
			if err := s.saveWarpProfile(profile); err != nil {
				s.renderExitError(w, r, T(lang, "exit.profile_error")+": "+err.Error())
				return
			}
		}
		uid, _, err := s.warp.MitaUser()
		if err != nil {
			s.renderExitError(w, r, T(lang, "exit.no_mita_user")+": "+err.Error())
			return
		}
		if err := s.warp.Enable(ctx, profile, warp.RouteOptions{UID: uid}); err != nil {
			_ = s.st.SetSetting(exitModeSetting, "direct")
			s.renderExitError(w, r, T(lang, "exit.enable_failed")+": "+err.Error())
			return
		}
		probe := s.warp.Probe(ctx)
		if probe.Error != "" || !probe.Warp || probe.ExitIP == "" {
			_ = s.warp.Disable(ctx)
			_ = s.st.SetSetting(exitModeSetting, "direct")
			msg := T(lang, "exit.verify_failed")
			if probe.Error != "" {
				msg += ": " + probe.Error
			}
			s.renderExitError(w, r, msg)
			return
		}
		if err := s.st.SetSetting(exitModeSetting, "warp"); err != nil {
			_ = s.warp.Disable(ctx)
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		_ = s.st.Audit(actor, "exit_mode", "warp", s.clientIP(r))
		http.Redirect(w, r, "/exit?m=exit.enabled", http.StatusSeeOther)
		return
	}
	if err := s.warp.Disable(ctx); err != nil {
		s.renderExitError(w, r, T(lang, "exit.disable_failed")+": "+err.Error())
		return
	}
	if err := s.st.SetSetting(exitModeSetting, "direct"); err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.Audit(actor, "exit_mode", "direct", s.clientIP(r))
	http.Redirect(w, r, "/exit?m=exit.disabled", http.StatusSeeOther)
}
