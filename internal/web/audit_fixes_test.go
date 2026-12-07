package web

import (
	"context"
	"io/fs"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestCSVSafeNeutralisesFormulas(t *testing.T) {
	cases := map[string]string{
		"plain":            "plain",
		"=SUM(A1)":         "'=SUM(A1)",
		"+79990000000":     "'+79990000000",
		"-5":               "'-5",
		"@cmd":             "'@cmd",
		"\tindent":         "'\tindent",
		"regular note 1-2": "regular note 1-2",
	}
	for in, want := range cases {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedirectBackStrictSameOrigin(t *testing.T) {
	s, _ := newNodesTestServer(t)

	req := httptest.NewRequest("GET", "/theme/dark?next=https://evil.example/x", nil)
	req.Host = "panel.example"
	rec := httptest.NewRecorder()
	s.handleTheme(rec, req)
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Fatalf("foreign next target allowed: %q", loc)
	}

	req = httptest.NewRequest("GET", "/theme/dark", nil)
	req.Host = "panel.example"
	req.Header.Set("Referer", "https://evil.example/?x=://panel.example")
	rec = httptest.NewRecorder()
	s.handleTheme(rec, req)
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Fatalf("referer substring bypass allowed: %q", loc)
	}

	req = httptest.NewRequest("GET", "/theme/dark?next=%2Fusers%3Fq%3Da", nil)
	req.Host = "panel.example"
	rec = httptest.NewRecorder()
	s.handleTheme(rec, req)
	if loc := rec.Header().Get("Location"); loc != "/users?q=a" {
		t.Fatalf("same-origin next rejected: %q", loc)
	}
}

func TestServiceWorkerCacheIsVersioned(t *testing.T) {
	s, _ := newNodesTestServer(t)
	req := httptest.NewRequest("GET", "/sw.js", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	body := rec.Body.String()
	if strings.Contains(body, "__VERSION__") {
		t.Fatal("sw.js still contains the version placeholder")
	}
	if !strings.Contains(body, "noctra-static-"+s.cfg.Version) {
		t.Fatalf("sw.js cache is not versioned for %s", s.cfg.Version)
	}
}

func TestLogoutRequiresCSRF(t *testing.T) {
	s, _ := newNodesTestServer(t)
	sess := &store.Session{TokenHash: "t", AdminID: 1, CSRF: "c1", ExpiresAt: time.Now().Add(time.Hour).Unix()}

	forged := httptest.NewRequest("POST", "/logout", nil)
	forged.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	forged = forged.WithContext(context.WithValue(forged.Context(), ctxSession, sess))
	rec := httptest.NewRecorder()
	s.handleLogout(rec, forged)
	if rec.Code != 403 {
		t.Fatalf("forged logout status = %d, want 403", rec.Code)
	}

	valid := httptest.NewRequest("POST", "/logout", strings.NewReader("csrf=c1"))
	valid.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	valid = valid.WithContext(context.WithValue(valid.Context(), ctxSession, sess))
	rec = httptest.NewRecorder()
	s.handleLogout(rec, valid)
	if rec.Code != 303 {
		t.Fatalf("valid logout status = %d, want 303", rec.Code)
	}
}

func TestTemplatesHaveNoInlineScripts(t *testing.T) {
	names, err := fs.Glob(templatesFS, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	tagRe := regexp.MustCompile(`(?is)<script[^>]*>`)
	for _, name := range names {
		body, err := templatesFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, tag := range tagRe.FindAll(body, -1) {
			if !strings.Contains(strings.ToLower(string(tag)), "src=") {
				t.Errorf("%s contains an inline <script>; the CSP script-src 'self' blocks it", name)
			}
		}
	}
}
