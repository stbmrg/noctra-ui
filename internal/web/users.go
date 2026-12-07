package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/store"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$`)

func validExpiry(v string) bool {
	if strings.TrimSpace(v) == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", v)
	return err == nil
}

type userFormValues struct {
	Username  string
	Password  string
	Note      string
	Tags      string
	QuotaDays int
	QuotaMB   int
	AllowPriv bool
	AllowLoop bool
	Expires   string
}

func (s *Server) userForm(r *http.Request) userFormValues {
	_ = r.ParseForm()
	gb := parseIntDefault(r.FormValue("quota_gb"), 0)
	if gb < 0 {
		gb = 0
	}
	return userFormValues{
		Username:  strings.TrimSpace(r.FormValue("username")),
		Password:  strings.TrimSpace(r.FormValue("password")),
		Note:      strings.TrimSpace(r.FormValue("note")),
		Tags:      strings.TrimSpace(r.FormValue("tags")),
		QuotaDays: parseIntDefault(r.FormValue("quota_days"), 0),
		QuotaMB:   gb * 1024,
		AllowPriv: r.FormValue("allow_private") == "on",
		AllowLoop: r.FormValue("allow_loopback") == "on",
		Expires:   strings.TrimSpace(r.FormValue("expires_at")),
	}
}

func (f userFormValues) valid() bool {
	if !usernameRe.MatchString(f.Username) || !validExpiry(f.Expires) {
		return false
	}
	if f.QuotaDays < 0 || f.QuotaDays > 3650 || f.QuotaMB < 0 || f.QuotaMB > 100*1024*1024 {
		return false
	}
	if len(f.Tags) > 200 {
		return false
	}
	if f.Password != "" && len(f.Password) < 8 {
		return false
	}
	return true
}

func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	f := s.userForm(r)
	if !f.valid() {
		http.Redirect(w, r, "/users?e=errors.validation", http.StatusSeeOther)
		return
	}
	password := f.Password
	if password == "" {
		password = cryptox.RandomPassword(18)
	}
	enc, err := cryptox.Encrypt(s.key, password)
	if err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	u := &store.User{
		Username: f.Username, PasswordEnc: enc, Enabled: true, Note: f.Note, Tags: f.Tags,
		QuotaDays: f.QuotaDays, QuotaMB: f.QuotaMB, AllowPrivate: f.AllowPriv, AllowLoopback: f.AllowLoop,
		ExpiresAt: f.Expires, SubToken: cryptox.RandomToken(16),
	}
	if err := s.st.CreateUser(u); err != nil {
		if strings.Contains(strings.ToUpper(err.Error()), "UNIQUE") {
			http.Redirect(w, r, "/users?e=users.exists", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/users?e=errors.validation", http.StatusSeeOther)
		return
	}
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "user_create", f.Username, s.clientIP(r))
	key := s.applyAfterChange(r.Context(), actor, r)
	http.Redirect(w, r, fmt.Sprintf("/users/%d?m=users.created%s", u.ID, errQuery(key)), http.StatusSeeOther)
}

func (s *Server) handleUserUpdate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, err := s.st.UserByID(id)
	if err != nil || u == nil {
		http.NotFound(w, r)
		return
	}
	f := s.userForm(r)
	if !f.valid() {
		http.Redirect(w, r, fmt.Sprintf("/users/%d?e=errors.validation", id), http.StatusSeeOther)
		return
	}
	oldUsername := u.Username
	u.Username = f.Username
	u.Note = f.Note
	u.Tags = f.Tags
	u.QuotaDays = f.QuotaDays
	u.QuotaMB = f.QuotaMB
	u.AllowPrivate = f.AllowPriv
	u.AllowLoopback = f.AllowLoop
	u.ExpiresAt = f.Expires
	u.Enabled = r.FormValue("enabled") == "on"
	if f.Password != "" {
		enc, err := cryptox.Encrypt(s.key, f.Password)
		if err != nil {
			http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
			return
		}
		u.PasswordEnc = enc
	}
	if err := s.st.UpdateUser(u); err != nil {
		http.Redirect(w, r, fmt.Sprintf("/users/%d?e=errors.validation", id), http.StatusSeeOther)
		return
	}
	_ = s.st.DeleteGuardState(u.ID)
	if oldUsername != u.Username || f.Password != "" {
		s.rotateNodeCredentials(oldUsername)
		if oldUsername != u.Username {
			s.rotateNodeCredentials(u.Username)
			_ = s.st.DeleteNodeAccessByUsername(oldUsername)
		}
	}
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "user_update", f.Username, s.clientIP(r))
	key := s.applyAfterChange(r.Context(), actor, r)
	http.Redirect(w, r, fmt.Sprintf("/users/%d?m=users.updated%s", id, errQuery(key)), http.StatusSeeOther)
}

func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, _ := s.st.UserByID(id)
	if u == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteUser(id); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.DeleteGuardState(id)
	s.rotateNodeCredentials(u.Username)
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "user_delete", u.Username, s.clientIP(r))
	key := s.applyAfterChange(r.Context(), actor, r)
	http.Redirect(w, r, "/users?m=users.deleted"+errQuery(key), http.StatusSeeOther)
}

func (s *Server) handleUserToggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, err := s.st.UserByID(id)
	if err != nil || u == nil {
		http.NotFound(w, r)
		return
	}
	u.Enabled = !u.Enabled
	if err := s.st.UpdateUser(u); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.DeleteGuardState(u.ID)
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "user_toggle", fmt.Sprintf("%s=%v", u.Username, u.Enabled), s.clientIP(r))
	key := s.applyAfterChange(r.Context(), actor, r)
	http.Redirect(w, r, fmt.Sprintf("/users/%d?m=users.updated%s", id, errQuery(key)), http.StatusSeeOther)
}

func (s *Server) handleUserRotate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, err := s.st.UserByID(id)
	if err != nil || u == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.st.RotateSubToken(id, cryptox.RandomToken(16)); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "user_rotate_token", u.Username, s.clientIP(r))
	http.Redirect(w, r, fmt.Sprintf("/users/%d?m=users.updated", id), http.StatusSeeOther)
}

func (s *Server) handleUserPassword(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	u, err := s.st.UserByID(id)
	if err != nil || u == nil {
		http.NotFound(w, r)
		return
	}
	password := cryptox.RandomPassword(18)
	enc, err := cryptox.Encrypt(s.key, password)
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	u.PasswordEnc = enc
	if err := s.st.UpdateUser(u); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	s.rotateNodeCredentials(u.Username)
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "user_new_password", u.Username, s.clientIP(r))
	key := s.applyAfterChange(r.Context(), actor, r)
	http.Redirect(w, r, fmt.Sprintf("/users/%d?m=users.updated%s", id, errQuery(key)), http.StatusSeeOther)
}
func (s *Server) applyAfterChange(ctx context.Context, actor string, r *http.Request) string {
	if !s.mita.Available() {
		return "errors.mita_missing"
	}
	cctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	if err := s.applyConfig(cctx); err != nil {
		_ = s.st.Audit(actor, "apply_config_failed", err.Error(), s.clientIP(r))
		if errors.Is(err, errNoActiveUsers) {
			return "errors.no_active_users"
		}
		return "errors.internal"
	}
	s.syncNodesAsync()
	return ""
}

func errQuery(key string) string {
	if key == "" {
		return ""
	}
	return "&e=" + key
}

func actorName(a *store.Admin) string {
	if a == nil {
		return ""
	}
	return a.Username
}
