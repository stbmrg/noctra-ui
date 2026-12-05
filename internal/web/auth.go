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
	s.render(w, r, "login", pageData{Title: T(s.lang(r), "login.title")})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	since := time.Now().Add(-15 * time.Minute).Unix()
	if n, err := s.st.CountLoginAttempts(ip, since); err == nil && n >= 10 {
		w.WriteHeader(http.StatusTooManyRequests)
		s.render(w, r, "login", pageData{Title: T(s.lang(r), "login.title"), Error: T(s.lang(r), "login.ratelimit")})
		return
	}
	_ = r.ParseForm()
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	admin, err := s.st.AdminByUsername(username)
	if err != nil || admin == nil || bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)) != nil {
		_ = s.st.AddLoginAttempt(ip)
		w.WriteHeader(http.StatusUnauthorized)
		s.render(w, r, "login", pageData{Title: T(s.lang(r), "login.title"), Error: T(s.lang(r), "login.invalid")})
		return
	}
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
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteLaxMode, Expires: now.Add(12 * time.Hour),
	})
	_ = s.st.TouchAdminLogin(admin.ID)
	_ = s.st.Audit(admin.Username, "login", "", ip)
	if admin.MustChange {
		http.Redirect(w, r, "/settings?force=1", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if sess := sessionFrom(r); sess != nil {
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
