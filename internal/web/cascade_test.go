package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestOutboundsRendersCascadeCard(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCascade(&store.Cascade{Name: "exit-b", Enabled: true, LinkEnc: "enc", LocalSocksPort: 1181, RPCPort: 8964, RouteMode: "all"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetServerConfig(`{"egress":{"rules":[{"name":"YouTube","domainNames":["youtube.com"],"action":"DIRECT"}]}}`); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "0.7.1", DataDir: t.TempDir()}, st, mita.NewCLI("/bin/true"), []byte("01234567890123456789012345678901"))
	s.cascades.CommandRunner = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte("inactive\n"), nil
	}
	req := httptest.NewRequest("GET", "/outbounds", nil)
	rec := httptest.NewRecorder()
	s.handleOutbounds(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Каскад серверов") || !strings.Contains(body, "exit-b") {
		t.Fatalf("cascade card missing: %s", body[:min(len(body), 1000)])
	}
	if !strings.Contains(body, "YouTube") || !strings.Contains(body, `name="rule_name"`) {
		t.Fatal("named rule is missing from the outbounds form")
	}
	if !strings.Contains(body, "data-rule-import") || !strings.Contains(body, `id="rule-import-dialog"`) {
		t.Fatal("rule import UI is missing")
	}
	if !strings.Contains(body, `name="rule_name"`) || !strings.Contains(body, `required`) {
		t.Fatal("rule name must be required in the form")
	}
	if !strings.Contains(body, "youtube.com, youtu.be") {
		t.Fatal("rule examples must use YouTube domains")
	}

	cfg := &mita.ServerConfig{}
	if err := s.applyCascadeEgress(cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Egress == nil || len(cfg.Egress.Proxies) != 1 || cfg.Egress.Proxies[0].Host != "127.0.0.1" {
		t.Fatalf("managed cascade egress missing: %+v", cfg.Egress)
	}
	if len(cfg.Egress.Rules) != 1 || cfg.Egress.Rules[0].Action != "PROXY" {
		t.Fatalf("managed cascade rule missing: %+v", cfg.Egress)
	}
}

func TestCascadeUpdateNeedsConfirmation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := &Server{st: st}
	req := httptest.NewRequest(http.MethodPost, "/updates/install", nil)
	if s.cascadeUpdateNeedsConfirmation(req) {
		t.Fatal("no cascade must not require confirmation")
	}
	if err := st.SaveCascade(&store.Cascade{Name: "exit-b", Enabled: true, LinkEnc: "enc", LocalSocksPort: 1181, RPCPort: 8964}); err != nil {
		t.Fatal(err)
	}
	if !s.cascadeUpdateNeedsConfirmation(req) {
		t.Fatal("active cascade must require confirmation")
	}
	req.Form = url.Values{"confirm_cascade": {"on"}}
	if s.cascadeUpdateNeedsConfirmation(req) {
		t.Fatal("confirmed cascade update must be allowed")
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
