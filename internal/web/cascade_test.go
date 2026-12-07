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
	if !strings.Contains(body, "Через каскад") || !strings.Contains(body, `value="CASCADE"`) {
		t.Fatal("rule action must offer the cascade target")
	}
	if !strings.Contains(body, `value="manual"`) {
		t.Fatal("cascade route mode must offer rules-only mode")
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

func TestCascadeManualModeTargetsOnlyCascadeRules(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCascade(&store.Cascade{Name: "exit-b", Enabled: true, LinkEnc: "enc", LocalSocksPort: 1181, RPCPort: 8964, RouteMode: "manual"}); err != nil {
		t.Fatal(err)
	}
	s := &Server{st: st}
	cfg := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{
		{Name: "YouTube", DomainNames: []string{"youtube.com"}, Action: "CASCADE"},
		{Name: "Local", IPRanges: []string{"192.168.0.0/16"}, Action: "DIRECT"},
	}}}
	if err := s.applyCascadeEgress(cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Egress.Proxies) != 1 || cfg.Egress.Proxies[0].Name != "cascade-1" {
		t.Fatalf("cascade proxy missing: %+v", cfg.Egress.Proxies)
	}
	if len(cfg.Egress.Rules) != 2 {
		t.Fatalf("manual route must not add a managed rule: %+v", cfg.Egress.Rules)
	}
	first := cfg.Egress.Rules[0]
	if first.Action != "PROXY" || len(first.ProxyNames) != 1 || first.ProxyNames[0] != "cascade-1" {
		t.Fatalf("CASCADE rule was not mapped to the managed proxy: %+v", first)
	}
	if cfg.Egress.Rules[1].Action != "DIRECT" {
		t.Fatalf("ordinary rule changed: %+v", cfg.Egress.Rules[1])
	}
}

func TestCascadeRuleActionNeedsActiveCascade(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := &Server{st: st}
	cfg := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{
		{Name: "YouTube", DomainNames: []string{"youtube.com"}, Action: "CASCADE"},
	}}}
	err = s.applyCascadeEgress(cfg)
	if err == nil || !strings.Contains(err.Error(), "requires an active cascade") {
		t.Fatalf("want missing-cascade error, got %v", err)
	}
}

func TestCascadeRuleValidationKeepsRuleOnError(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "0.7.5", DataDir: t.TempDir()}, st, mita.NewCLI("/bin/true"), []byte("01234567890123456789012345678901"))
	form := url.Values{
		"rule_name":    {"YouTube"},
		"rule_domains": {"youtube.com"},
		"rule_ips":     {""},
		"rule_action":  {"CASCADE"},
		"rule_proxies": {""},
		"rule_enabled": {"1"},
	}
	req := httptest.NewRequest(http.MethodPost, "/outbounds", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleOutboundsSave(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Для действия «Через каскад» сначала включите каскад") {
		t.Fatal("missing cascade validation error")
	}
	if !strings.Contains(body, `value="YouTube"`) || !strings.Contains(body, `value="CASCADE" selected`) {
		t.Fatal("the submitted rule must remain editable after the error")
	}
}

func TestBuildConfigMapsCascadeRuleAction(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveCascade(&store.Cascade{Name: "exit-b", Enabled: true, LinkEnc: "enc", LocalSocksPort: 1181, RPCPort: 8964, RouteMode: "manual"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetServerConfig(`{"egress":{"rules":[{"name":"YouTube","domainNames":["youtube.com"],"action":"CASCADE"}]}}`); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "0.7.5", DataDir: t.TempDir()}, st, mita.NewCLI("/bin/true"), []byte("01234567890123456789012345678901"))
	raw, err := s.buildConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if !strings.Contains(body, `"name": "cascade-1"`) || !strings.Contains(body, `"action": "PROXY"`) || !strings.Contains(body, `"proxyNames": [`) {
		t.Fatalf("CASCADE rule was not rendered as a cascade proxy rule: %s", body)
	}
	if strings.Contains(body, `"action": "CASCADE"`) || strings.Contains(body, `"name": "YouTube"`) {
		t.Fatalf("panel metadata leaked into mita config: %s", body)
	}
}

func TestCascadeToggleBlockedWhenRulesNeedIt(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	c := &store.Cascade{Name: "exit-b", Enabled: true, LinkEnc: "enc", LocalSocksPort: 1181, RPCPort: 8964, RouteMode: "manual"}
	if err := st.SaveCascade(c); err != nil {
		t.Fatal(err)
	}
	if err := st.SetServerConfig(`{"egress":{"rules":[{"name":"YouTube","domainNames":["youtube.com"],"action":"CASCADE"}]}}`); err != nil {
		t.Fatal(err)
	}
	s := &Server{st: st}
	if !s.hasEnabledCascadeRules() {
		t.Fatal("enabled CASCADE rule was not detected")
	}
	form := url.Values{"id": {"1"}, "enabled": {""}}
	req := httptest.NewRequest(http.MethodPost, "/outbounds/cascade/toggle", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleCascadeToggle(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.Contains(loc, "cascade.err_rules_active") {
		t.Fatalf("unexpected redirect: %s", loc)
	}
	got, err := st.CascadeByID(1)
	if err != nil || got == nil || !got.Enabled {
		t.Fatalf("cascade should stay enabled: %+v, %v", got, err)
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
