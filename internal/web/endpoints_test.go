package web

import (
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestParseEndpointForm(t *testing.T) {
	form := url.Values{
		"endpoint_name":    {"exit-2", "exit-3"},
		"endpoint_host":    {"198.51.100.20", "2001:db8::20"},
		"endpoint_ports":   {"42242/tcp, 20200-20210/udp", "43333/tcp"},
		"endpoint_enabled": {"0", "1", "0"},
	}
	r := httptest.NewRequest("POST", "/outbounds/endpoints", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := r.ParseForm(); err != nil {
		t.Fatal(err)
	}
	got, errs := parseEndpointForm(r, "ru")
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(got) != 2 {
		t.Fatalf("got %d endpoints, want 2", len(got))
	}
	if got[0].Name != "exit-2" || got[0].Host != "198.51.100.20" || !got[0].Enabled {
		t.Fatalf("unexpected first endpoint: %#v", got[0])
	}
	if len(got[0].PortBindings) != 2 || got[0].PortBindings[1].PortRange != "20200-20210" {
		t.Fatalf("unexpected ports: %#v", got[0].PortBindings)
	}
	if got[1].Enabled {
		t.Fatalf("second endpoint must be disabled: %#v", got[1])
	}
}

func TestParseEndpointFormRejectsInvalidValues(t *testing.T) {
	cases := []url.Values{
		{
			"endpoint_name":  {"exit"},
			"endpoint_host":  {"https://198.51.100.20"},
			"endpoint_ports": {"42242/tcp"},
		},
		{
			"endpoint_name":  {"exit"},
			"endpoint_host":  {"198.51.100.20"},
			"endpoint_ports": {"not-a-port"},
		},
		{
			"endpoint_name":  {"exit", "EXIT"},
			"endpoint_host":  {"198.51.100.20", "198.51.100.21"},
			"endpoint_ports": {"42242/tcp", "42243/tcp"},
		},
		{
			"endpoint_name":  {"exit"},
			"endpoint_host":  {"198.51.100.20"},
			"endpoint_ports": {""},
		},
	}
	for i, form := range cases {
		r := httptest.NewRequest("POST", "/outbounds/endpoints", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if _, errs := parseEndpointForm(r, "en"); len(errs) == 0 {
			t.Errorf("case %d: expected validation errors", i)
		}
	}
}

func TestEndpointHandlerSavesList(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := &Server{st: st}
	form := url.Values{
		"endpoint_name":    {"exit-2"},
		"endpoint_host":    {"198.51.100.20"},
		"endpoint_ports":   {"42242/tcp"},
		"endpoint_enabled": {"0", "1"},
	}
	r := httptest.NewRequest("POST", "/outbounds/endpoints", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleEndpointsSave(rec, r)
	if rec.Code != 303 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	got, err := st.ListEndpoints()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "exit-2" || !got[0].Enabled {
		t.Fatalf("endpoint was not saved: %#v", got)
	}
}

func TestOutboundsRendersEndpointCard(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceEndpoints([]*store.Endpoint{{
		Name: "exit-2", Host: "198.51.100.20", Enabled: true,
		PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}},
	}}); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "0.8.6", DataDir: t.TempDir()}, st, mita.NewMock(), []byte("01234567890123456789012345678901"))
	r := httptest.NewRequest("GET", "/outbounds", nil)
	rec := httptest.NewRecorder()
	s.handleOutbounds(rec, r)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Дополнительные серверы",
		`id="endpoints-form"`,
		`name="endpoint_host"`,
		"198.51.100.20",
		"data-add-endpoint",
		"43333/tcp",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("endpoint card misses %q", want)
		}
	}
}

func TestSubscriptionIncludesAdditionalServers(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("public_host", "203.0.113.10"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetServerConfig(`{"portBindings":[{"port":42242,"protocol":"TCP"}]}`); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceEndpoints([]*store.Endpoint{
		{
			Name: "exit-2", Host: "198.51.100.20", Enabled: true,
			PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}},
		},
		{
			Name: "disabled", Host: "198.51.100.99", Enabled: false,
			PortBindings: []mita.PortBinding{{Port: 43334, Protocol: "TCP"}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	key := []byte("01234567890123456789012345678901")
	password, err := cryptox.Encrypt(key, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateUser(&store.User{
		Username: "alice", PasswordEnc: password, Enabled: true, SubToken: "token-1",
	}); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "0.8.6", DataDir: t.TempDir()}, st, mita.NewMock(), key)

	request := func(format string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/sub/token-1/"+format, nil)
		r.Host = "panel.example"
		r.SetPathValue("token", "token-1")
		r.SetPathValue("format", format)
		rec := httptest.NewRecorder()
		s.handleSubscription(rec, r)
		return rec
	}

	clash := request("clash")
	if clash.Code != 200 {
		t.Fatalf("clash status = %d, body = %s", clash.Code, clash.Body.String())
	}
	for _, want := range []string{"198.51.100.20", "name: AUTO", "type: fallback"} {
		if !strings.Contains(clash.Body.String(), want) {
			t.Errorf("clash subscription misses %q: %s", want, clash.Body.String())
		}
	}
	if strings.Contains(clash.Body.String(), "198.51.100.99") {
		t.Fatalf("disabled endpoint leaked into the clash subscription: %s", clash.Body.String())
	}

	hiddify := request("hiddify")
	if hiddify.Code != 200 {
		t.Fatalf("hiddify status = %d, body = %s", hiddify.Code, hiddify.Body.String())
	}
	if !strings.Contains(hiddify.Body.String(), `"type": "urltest"`) || strings.Contains(hiddify.Body.String(), "198.51.100.99") {
		t.Fatalf("hiddify multi-server payload is wrong: %s", hiddify.Body.String())
	}

	jsonBody := request("json")
	if jsonBody.Code != 200 {
		t.Fatalf("json status = %d, body = %s", jsonBody.Code, jsonBody.Body.String())
	}
	var clientCfg struct {
		Profiles []struct {
			Servers []struct {
				IPAddress string `json:"ipAddress"`
			} `json:"servers"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(jsonBody.Body.Bytes(), &clientCfg); err != nil {
		t.Fatal(err)
	}
	if len(clientCfg.Profiles) != 1 || len(clientCfg.Profiles[0].Servers) != 2 {
		t.Fatalf("client.json misses additional server: %s", jsonBody.Body.String())
	}

	links := request("links")
	if links.Code != 200 {
		t.Fatalf("links status = %d", links.Code)
	}
	lines := strings.Split(strings.TrimSpace(links.Body.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected two simple links and one multi-server standard link: %s", links.Body.String())
	}
	if strings.Contains(lines[0], "198.51.100.20") || strings.Contains(lines[1], "198.51.100.20") {
		t.Fatalf("simple links must contain only the primary server: %s", links.Body.String())
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(lines[2], "mieru://"))
	if err != nil {
		t.Fatalf("standard link is not base64: %v", err)
	}
	if !strings.Contains(string(decoded), "198.51.100.20") || !strings.Contains(string(decoded), "203.0.113.10") {
		t.Fatalf("standard link misses a server: %s", string(decoded))
	}
}
