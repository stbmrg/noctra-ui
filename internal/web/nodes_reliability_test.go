package web

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestDesiredNodeRevisionIsStableAndSensitive(t *testing.T) {
	a := []nodeapi.User{{Name: "b", Password: "p2"}, {Name: "a", Password: "p1"}}
	b := []nodeapi.User{{Name: "a", Password: "p1"}, {Name: "b", Password: "p2"}}
	if desiredNodeRevision(a, nil) != desiredNodeRevision(b, nil) {
		t.Fatal("revision must not depend on user order")
	}
	changed := []nodeapi.User{{Name: "a", Password: "p1"}, {Name: "b", Password: "CHANGED"}}
	if desiredNodeRevision(a, nil) == desiredNodeRevision(changed, nil) {
		t.Fatal("password change must bump the revision")
	}
	network := &nodeapi.Network{PortBindings: []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}, MTU: 1300}
	if desiredNodeRevision(a, nil) == desiredNodeRevision(a, network) {
		t.Fatal("network change must bump the revision")
	}
}

func TestNodeStatusFromHealth(t *testing.T) {
	if got := nodeStatusFromHealth(nodeapi.Health{}, errFake("boom")); got != "offline" {
		t.Fatalf("transport error must be offline, got %q", got)
	}
	if got := nodeStatusFromHealth(nodeapi.Health{OK: false}, nil); got != "degraded" {
		t.Fatalf("reachable but not serving must be degraded, got %q", got)
	}
	if got := nodeStatusFromHealth(nodeapi.Health{OK: true}, nil); got != "online" {
		t.Fatalf("serving must be online, got %q", got)
	}
}

type errFake string

func (e errFake) Error() string { return string(e) }

func TestMatchRuleEntry(t *testing.T) {
	cases := []struct {
		entry, domain string
		want          bool
	}{
		{"full:example.com", "example.com", true},
		{"full:example.com", "www.example.com", false},
		{"keyword:market", "supermarket.example", true},
		{"example.com", "example.com", true},
		{"example.com", "cdn.example.com", true},
		{"example.com", "badexample.com", false},
		{"203.0.113.0/24", "example.com", false},
	}
	for _, c := range cases {
		if got := matchRuleEntry(c.entry, c.domain); got != c.want {
			t.Errorf("matchRuleEntry(%q, %q) = %v, want %v", c.entry, c.domain, got, c.want)
		}
	}
}

func TestExplainHandlerClassifiesDomain(t *testing.T) {
	s, st := newNodesTestServer(t)
	_ = st.SetSetting("routing_block", "full:ads.example.com")
	_ = st.SetSetting("routing_direct", "keyword:local")

	cases := []struct {
		domain string
		want   string
	}{
		{"ads.example.com", "block"},
		{"my-local-service.test", "direct"},
		{"youtube.com", "proxy"},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/outbounds/explain?domain="+c.domain+"&format=clash", nil)
		rec := httptest.NewRecorder()
		s.handleOutboundsExplain(rec, req)
		if rec.Code != 200 {
			t.Fatalf("explain %q status = %d body=%s", c.domain, rec.Code, rec.Body.String())
		}
		var res explainResult
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if res.Conclusion != c.want {
			t.Errorf("explain %q conclusion = %q, want %q", c.domain, res.Conclusion, c.want)
		}
	}

	req := httptest.NewRequest("GET", "/outbounds/explain?domain=not%20a%20domain", nil)
	rec := httptest.NewRecorder()
	s.handleOutboundsExplain(rec, req)
	if rec.Code != 400 {
		t.Fatalf("invalid domain status = %d, want 400", rec.Code)
	}
}

func TestCompatReportFindsNodeDrift(t *testing.T) {
	s, st := newNodesTestServer(t)
	now := time.Now().UTC().Format(time.RFC3339)
	n := &store.Node{
		Name: "exit-2", AgentURL: "https://10.0.0.2:2097", PublicHost: "198.51.100.20",
		PortBindings: []mita.PortBinding{{Port: 42242, Protocol: "TCP"}},
		TokenEnc:     "enc", UserMode: "all", MTU: 1400, NetworkConfigured: true,
		Enabled: true, Status: "online", LastSync: now, LastCheck: now,
		DesiredRevision: "newer", AppliedRevision: "older",
	}
	if err := st.SaveNode(n); err != nil {
		t.Fatal(err)
	}
	rep := s.compatReport("ru")
	if len(rep.Rows) < 8 {
		t.Fatalf("compat matrix too small: %d rows", len(rep.Rows))
	}
	drift := false
	for _, f := range rep.Findings {
		if strings.Contains(f.Text, "неприменённые") {
			drift = true
		}
	}
	if !drift {
		t.Fatalf("expected a drift finding, got %#v", rep.Findings)
	}
	if !nodeRevisionDrift(n) {
		t.Fatal("nodeRevisionDrift must be true for different revisions")
	}
}

func TestOutboundsPageRendersExplainerAndCompat(t *testing.T) {
	s, _ := newNodesTestServer(t)
	req := httptest.NewRequest("GET", "/outbounds", nil)
	rec := httptest.NewRecorder()
	s.handleOutbounds(rec, req)
	if rec.Code != 200 {
		t.Fatalf("GET /outbounds status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"Объяснитель маршрута", "Совместимость с клиентами", "mihomo / Clash Meta", "explain-run", "Словарь простыми словами"} {
		if !strings.Contains(body, want) {
			t.Errorf("outbounds page misses %q", want)
		}
	}
}
