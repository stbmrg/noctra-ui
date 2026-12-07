package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/store"
)

func testServerWithStore(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	return &Server{st: st}, st
}

func TestSubPathRouterKeepsLegacyAndNewPaths(t *testing.T) {
	s, st := testServerWithStore(t)
	if err := st.SetSetting("sub_base_path", "s7K2mQ"); err != nil {
		t.Fatal(err)
	}
	var seen string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	router := s.subPathRouter(next)
	req := httptest.NewRequest("GET", "/s7K2mQ/token/clash", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || seen != "/sub/token/clash" {
		t.Fatalf("new sub path was not rewritten: status=%d path=%q", rec.Code, seen)
	}
	req = httptest.NewRequest("GET", "/sub/token/clash", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || seen != "/sub/token/clash" {
		t.Fatalf("legacy sub path changed: status=%d path=%q", rec.Code, seen)
	}
}

func TestTrustedProxyClientIP(t *testing.T) {

	s, _ := testServerWithStore(t)
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.20")
	if got := s.clientIP(req); got != "203.0.113.20" {
		t.Fatalf("trusted proxy client IP = %q", got)
	}
	req.RemoteAddr = "198.51.100.7:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.20")
	if got := s.clientIP(req); got != "198.51.100.7" {
		t.Fatalf("untrusted forwarded IP was trusted: %q", got)
	}
}

func TestRequestSecureUsesTrustedProxy(t *testing.T) {
	s, _ := testServerWithStore(t)
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-Forwarded-Proto", "https")
	if !s.requestSecure(req) {
		t.Fatal("trusted proxy HTTPS must be accepted")
	}
	req.RemoteAddr = "198.51.100.7:12345"
	if s.requestSecure(req) {
		t.Fatal("untrusted forwarded proto must be ignored")
	}
}
