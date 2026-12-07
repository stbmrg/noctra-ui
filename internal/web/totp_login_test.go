package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestTOTPEnableHandler(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	key := []byte("01234567890123456789012345678901")
	hash, _ := bcrypt.GenerateFromPassword([]byte("Password123!"), 12)
	admin, err := st.CreateAdmin("admin", string(hash), false)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := randomTOTPSecret()
	enc, _ := cryptox.Encrypt(key, secret)
	if err := st.SetAdminTOTP(admin.ID, enc, false, ""); err != nil {
		t.Fatal(err)
	}
	token := "test-session-token"
	csrf := "test-csrf"
	if err := st.CreateSession(&store.Session{
		TokenHash: sessionHash(token), AdminID: admin.ID, CSRF: csrf,
		CreatedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Hour).Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "0.8.1", Demo: true, DataDir: t.TempDir()}, st, mita.NewMock(), key)
	code := totpCode(secret, time.Now().Unix()/totpStepSeconds)
	form := url.Values{"csrf": {csrf}, "code": {code}}
	req := httptest.NewRequest(http.MethodPost, "/settings/2fa/enable", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "noctra_session", Value: token})
	rec := httptest.NewRecorder()
	s.loadSession(s.auth(http.HandlerFunc(s.handleTOTPEnable))).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "2FA включена") {
		t.Fatalf("TOTP enable: status=%d body=%s", rec.Code, rec.Body.String()[:min(len(rec.Body.String()), 500)])
	}
	got, err := st.AdminByID(admin.ID)
	if err != nil || got == nil || !got.TOTPEnabled || got.TOTPRecovery == "" {
		t.Fatalf("admin TOTP not enabled: %+v, %v", got, err)
	}
}

func TestTOTPLoginFlow(t *testing.T) {

	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	key := []byte("01234567890123456789012345678901")
	hash, _ := bcrypt.GenerateFromPassword([]byte("Password123!"), 12)
	admin, err := st.CreateAdmin("admin", string(hash), false)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := randomTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	enc, err := cryptox.Encrypt(key, secret)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetAdminTOTP(admin.ID, enc, true, ""); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "0.8.1", Demo: true, DataDir: t.TempDir()}, st, mita.NewMock(), key)

	form := url.Values{"username": {"admin"}, "password": {"Password123!"}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleLogin(rec, req)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login/2fa") {
		t.Fatalf("password step: status=%d location=%q", rec.Code, rec.Header().Get("Location"))
	}
	resp := &http.Response{Header: rec.Header()}
	cookies := resp.Cookies()
	var challenge *http.Cookie
	for _, c := range cookies {
		if c.Name == "noctra_login" {
			challenge = c
		}
	}
	if challenge == nil || challenge.Value == "" {
		t.Fatal("challenge cookie missing")
	}
	code := totpCode(secret, time.Now().Unix()/totpStepSeconds)
	form = url.Values{"code": {code}}
	req = httptest.NewRequest(http.MethodPost, "/login/2fa", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(challenge)
	rec = httptest.NewRecorder()
	s.handleLogin2FA(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("TOTP step: status=%d location=%q body=%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	resp = &http.Response{Header: rec.Header()}
	hasSession := false
	for _, c := range resp.Cookies() {
		if c.Name == "noctra_session" && c.Value != "" {
			hasSession = true
		}
	}
	if !hasSession {
		t.Fatal("session cookie missing after TOTP")
	}
}
