package web

import (
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if sessionFrom(r) != nil {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, "login", pageData{Title: T(s.lang(r), "login.title"), Login: true})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	since := time.Now().Add(-15 * time.Minute).Unix()
	if n, err := s.st.CountLoginAttempts(ip, since); err == nil && n >= 10 {
		w.WriteHeader(http.StatusTooManyRequests)
		s.render(w, r, "login", pageData{Title: T(s.lang(r), "login.title"), Login: true, Error: T(s.lang(r), "login.ratelimit")})
		return
	}
	_ = r.ParseForm()
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	admin, err := s.st.AdminByUsername(username)
	if err != nil || admin == nil || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)) != nil {
		_ = s.st.AddLoginAttempt(ip)
		w.WriteHeader(http.StatusUnauthorized)
		s.render(w, r, "login", pageData{Title: T(s.lang(r), "login.title"), Login: true, Error: T(s.lang(r), "login.invalid")})
		return
	}
	if admin.TOTPEnabled {
		token := cryptox.RandomToken(32)
		now := time.Now()
		_ = s.st.DeleteExpiredLoginChallenges(now.Unix())
		if err := s.st.CreateLoginChallenge(&store.LoginChallenge{
			TokenHash: sessionHash(token), AdminID: admin.ID,
			ExpiresAt: now.Add(5 * time.Minute).Unix(), CreatedAt: now.Unix(),
		}); err != nil {
			http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: "noctra_login", Value: token, Path: "/", HttpOnly: true,
			Secure: s.requestSecure(r), SameSite: http.SameSiteLaxMode, Expires: now.Add(5 * time.Minute),
		})
		http.Redirect(w, r, "/login/2fa", http.StatusSeeOther)
		return
	}
	target := "/"
	if admin.MustChange {
		target = "/settings?force=1"
	} else if s.require2FA() {
		target = "/settings?force=2fa"
	}
	s.issueAdminSession(w, r, admin, ip, target)
}

func (s *Server) issueAdminSession(w http.ResponseWriter, r *http.Request, admin *store.Admin, ip, target string) {
	_ = s.st.ClearLoginAttempts(ip)
	token := cryptox.RandomToken(32)
	csrf := cryptox.RandomToken(32)
	now := time.Now()
	sess := &store.Session{
		TokenHash: sessionHash(token),
		AdminID:   admin.ID,
		CSRF:      csrf,
		CreatedAt: now.Unix(),
		ExpiresAt: now.Add(12 * time.Hour).Unix(),
		IP:        ip,
		UA:        truncateUA(r.UserAgent()),
	}
	if err := s.st.CreateSession(sess); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.DeleteExpiredSessions(now.Unix())
	http.SetCookie(w, &http.Cookie{
		Name: "noctra_session", Value: token, Path: "/", HttpOnly: true,
		Secure:   s.requestSecure(r),
		SameSite: http.SameSiteLaxMode, Expires: now.Add(12 * time.Hour),
	})
	_ = s.st.TouchAdminLogin(admin.ID)
	_ = s.st.Audit(admin.Username, "login", "", ip)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) require2FA() bool {
	return s.setting("require_2fa", "off") == "on"
}

func (s *Server) loginChallenge(r *http.Request) (*store.LoginChallenge, *store.Admin, string) {
	cookie, err := r.Cookie("noctra_login")
	if err != nil || cookie.Value == "" {
		return nil, nil, ""
	}
	ch, err := s.st.LoginChallengeByHash(sessionHash(cookie.Value))
	if err != nil || ch == nil || ch.ExpiresAt < time.Now().Unix() {
		return nil, nil, ""
	}
	admin, err := s.st.AdminByID(ch.AdminID)
	if err != nil || admin == nil || !admin.TOTPEnabled {
		return nil, nil, ""
	}
	return ch, admin, cookie.Value
}

func (s *Server) handleLogin2FA(w http.ResponseWriter, r *http.Request) {
	ch, admin, _ := s.loginChallenge(r)
	if ch == nil || admin == nil {
		s.clearLoginCookie(w, r)
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if r.Method == http.MethodGet {
		s.render(w, r, "login2fa", pageData{Title: T(s.lang(r), "login.2fa_title"), Login: true})
		return
	}
	_ = r.ParseForm()
	ip := s.clientIP(r)
	since := time.Now().Add(-15 * time.Minute).Unix()
	if n, err := s.st.CountLoginAttempts(ip, since); err == nil && n >= 10 {
		w.WriteHeader(http.StatusTooManyRequests)
		s.render(w, r, "login2fa", pageData{Title: T(s.lang(r), "login.2fa_title"), Login: true, Error: T(s.lang(r), "login.ratelimit")})
		return
	}
	code := strings.TrimSpace(r.FormValue("code"))
	valid := false
	secret := ""
	if admin.TOTPSecretEnc != "" {
		secret, _ = cryptox.Decrypt(s.key, admin.TOTPSecretEnc)
	}
	if secret != "" {
		if step, ok := validateTOTP(secret, code, admin.TOTPLastStep, time.Now()); ok {
			_ = s.st.SetAdminTOTPStep(admin.ID, step)
			valid = true
		}
	}
	if !valid && admin.TOTPRecovery != "" {
		if remaining, ok := consumeRecoveryCode(code, admin.TOTPRecovery); ok {
			_ = s.st.SetAdminTOTP(admin.ID, admin.TOTPSecretEnc, true, remaining)
			valid = true
		}
	}
	if !valid {
		_ = s.st.AddLoginAttempt(ip)
		_ = s.st.IncrementLoginChallengeAttempts(ch.TokenHash)
		ch, _ = s.st.LoginChallengeByHash(ch.TokenHash)
		if ch == nil || ch.Attempts >= 5 {
			if ch != nil {
				_ = s.st.DeleteLoginChallenge(ch.TokenHash)
			}
			s.clearLoginCookie(w, r)
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		s.render(w, r, "login2fa", pageData{Title: T(s.lang(r), "login.2fa_title"), Login: true, Error: T(s.lang(r), "login.2fa_invalid")})
		return
	}
	_ = s.st.DeleteLoginChallenge(ch.TokenHash)
	s.clearLoginCookie(w, r)
	target := "/"
	if admin.MustChange {
		target = "/settings?force=1"
	}
	s.issueAdminSession(w, r, admin, ip, target)
}

func (s *Server) clearLoginCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "noctra_login", Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.requestSecure(r)})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if sess := sessionFrom(r); sess != nil {
		// The logout form always carries a CSRF token; reject forged requests
		// so a third-party page cannot sign the admin out.
		if err := s.checkCSRF(r); err != nil {
			http.Error(w, T(s.lang(r), "errors.csrf"), http.StatusForbidden)
			return
		}
		_ = s.st.DeleteSession(sess.TokenHash)
	}
	if admin := adminFrom(r); admin != nil {
		_ = s.st.Audit(admin.Username, "logout", "", s.clientIP(r))
	}
	http.SetCookie(w, &http.Cookie{Name: "noctra_session", Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) handlePasswordChange(w http.ResponseWriter, r *http.Request) {
	admin := adminFrom(r)
	if admin == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	_ = r.ParseForm()
	current := r.FormValue("current_password")
	next := r.FormValue("new_password")
	confirm := r.FormValue("confirm_password")
	lang := s.lang(r)
	switch {
	case bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(current)) != nil:
		s.render(w, r, "settings", pageData{Title: T(lang, "settings.title"), Active: "settings", Error: T(lang, "settings.wrong_password"), Data: s.settingsData(r)})
		return
	case len(next) < 10:
		s.render(w, r, "settings", pageData{Title: T(lang, "settings.title"), Active: "settings", Error: T(lang, "settings.validation"), Data: s.settingsData(r)})
		return
	case next != confirm:
		s.render(w, r, "settings", pageData{Title: T(lang, "settings.title"), Active: "settings", Error: T(lang, "settings.mismatch"), Data: s.settingsData(r)})
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), 12)
	if err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	enc, err := cryptox.Encrypt(s.key, next)
	if err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	if err := s.st.UpdateAdminPassword(admin.ID, string(hash), false); err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	if err := s.st.SetSetting(store.AdminPasswordEncKey, enc); err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	if sess := sessionFrom(r); sess != nil {
		_ = s.st.DeleteAdminSessions(admin.ID, sess.TokenHash)
	}
	_ = s.st.Audit(admin.Username, "password_change", "", s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.password_changed", http.StatusSeeOther)
}

// storeSession is a small adapter to keep cookie code readable.
type storeSession struct {
	tokenHash string
	adminID   int64
	csrf      string
	createdAt int64
	expiresAt int64
	ip        string
	ua        string
}

func truncateUA(ua string) string {
	if len(ua) > 200 {
		return ua[:200]
	}
	return ua
}
