package web

import (
	"net/http"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
)

func (s *Server) handleTOTPStart(w http.ResponseWriter, r *http.Request) {
	admin := adminFrom(r)
	if admin == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if admin.TOTPEnabled {
		http.Redirect(w, r, "/settings?m=settings.totp_already", http.StatusSeeOther)
		return
	}
	secret, err := randomTOTPSecret()
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	enc, err := cryptox.Encrypt(s.key, secret)
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	if err := s.st.SetAdminTOTP(admin.ID, enc, false, admin.TOTPRecovery); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.Audit(admin.Username, "totp_setup_started", "", s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.totp_scan", http.StatusSeeOther)
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	admin := adminFrom(r)
	if admin == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	_ = r.ParseForm()
	lang := s.lang(r)
	if admin.TOTPEnabled || admin.TOTPSecretEnc == "" {
		http.Redirect(w, r, "/settings?m=settings.totp_invalid", http.StatusSeeOther)
		return
	}
	secret, err := cryptox.Decrypt(s.key, admin.TOTPSecretEnc)
	if err != nil || secret == "" {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	step, ok := validateTOTP(secret, r.FormValue("code"), 0, time.Now())
	if !ok {
		s.render(w, r, "settings", pageData{Title: T(lang, "settings.title"), Active: "settings", Error: T(lang, "settings.totp_invalid"), Data: s.settingsData(r)})
		return
	}
	codes := newRecoveryCodes(10)
	if err := s.st.SetAdminTOTP(admin.ID, admin.TOTPSecretEnc, true, recoveryHashes(codes)); err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.SetAdminTOTPStep(admin.ID, step)
	_ = s.st.Audit(admin.Username, "totp_enabled", "", s.clientIP(r))
	data := s.settingsData(r)
	data.RecoveryCodes = codes
	data.TOTPEnabled = true
	data.TOTPPending = false
	data.TOTPQR = ""
	s.render(w, r, "settings", pageData{Title: T(lang, "settings.title"), Active: "settings", Flash: T(lang, "settings.totp_enabled"), Data: data})
}

func (s *Server) handleTOTPPolicy(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	admin := adminFrom(r)
	if admin == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	enabled := r.FormValue("require_2fa") == "on"
	if err := s.st.SetSetting("require_2fa", map[bool]string{true: "on", false: "off"}[enabled]); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.Audit(admin.Username, "totp_policy", map[bool]string{true: "required", false: "optional"}[enabled], s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.saved", http.StatusSeeOther)
}
