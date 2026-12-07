package share

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func testProfile() Profile {
	return Profile{
		Username:     "alice",
		Password:     "s3cretPass",
		Host:         "203.0.113.10",
		Ports:        []mita.PortBinding{{Port: 42242, Protocol: "TCP"}, {PortRange: "20200-20210", Protocol: "UDP"}},
		MTU:          1400,
		Multiplexing: "MULTIPLEXING_HIGH",
		Handshake:    "HANDSHAKE_NO_WAIT",
		Remark:       "alice phone",
	}
}

func TestHiddifyLink(t *testing.T) {
	got := testProfile().HiddifyLink()
	want := "mieru://alice:s3cretPass@203.0.113.10/?handshake-mode=HANDSHAKE_NO_WAIT&mtu=1400&multiplexing=MULTIPLEXING_HIGH&port=42242&protocol=TCP&port=20200-20210&protocol=UDP#"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("HiddifyLink = %q, want prefix %q", got, want)
	}
	if !strings.HasSuffix(got, "alice%20phone") {
		t.Fatalf("remark not appended: %q", got)
	}
}

func TestSimpleAndStandardLinks(t *testing.T) {
	p := testProfile()
	simple := p.SimpleLink()
	if !strings.HasPrefix(simple, "mierus://alice:s3cretPass@203.0.113.10?") {
		t.Fatalf("SimpleLink = %q", simple)
	}
	if !strings.Contains(simple, "port=20200-20210&protocol=UDP") {
		t.Fatalf("SimpleLink misses UDP binding: %q", simple)
	}
	standard, err := p.StandardLink()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(standard, "mieru://") || len(standard) < 40 {
		t.Fatalf("StandardLink = %q", standard)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(standard, "mieru://"))
	if err != nil {
		t.Fatalf("standard link is not base64: %v", err)
	}
	if !strings.Contains(string(raw), "alice") || !strings.Contains(string(raw), "203.0.113.10") {
		t.Fatalf("protobuf payload does not contain user/host")
	}
}

func TestClashYAML(t *testing.T) {
	got := testProfile().ClashYAML()
	for _, want := range []string{"type: mieru", "transport: TCP", "port-range: \"20200-20210\"", "transport: UDP", "username: \"alice\"", "proxy-groups:"} {
		if !strings.Contains(got, want) {
			t.Errorf("ClashYAML misses %q", want)
		}
	}
}

func TestClashYAMLProfilesFallback(t *testing.T) {
	second := testProfile()
	second.Host = "198.51.100.20"
	second.Ports = []mita.PortBinding{{Port: 43333, Protocol: "TCP"}}
	second.Remark = "exit-2 · mieru"
	got := ClashYAMLProfiles([]Profile{testProfile(), second})
	for _, want := range []string{
		"name: AUTO",
		"type: fallback",
		"server: \"198.51.100.20\"",
		"      - AUTO",
		"MATCH,PROXY",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("multi-server Clash profile misses %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "type: fallback") != 1 {
		t.Fatalf("expected exactly one AUTO fallback group:\n%s", got)
	}
	if single := testProfile().ClashYAML(); strings.Contains(single, "name: AUTO") {
		t.Fatalf("single-server profile must keep the legacy output:\n%s", single)
	}
}

func TestSingBoxJSONProfiles(t *testing.T) {
	second := testProfile()
	second.Host = "198.51.100.20"
	second.Ports = []mita.PortBinding{{Port: 43333, Protocol: "TCP"}}
	second.Remark = "exit-2 · mieru"
	b, err := SingBoxJSONProfiles([]Profile{testProfile(), second})
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Outbounds) != 4 {
		t.Fatalf("expected AUTO + three mieru outbounds, got %d: %s", len(cfg.Outbounds), string(b))
	}
	if cfg.Outbounds[0]["type"] != "urltest" || cfg.Outbounds[0]["tag"] != "AUTO" {
		t.Fatalf("missing AUTO urltest group: %#v", cfg.Outbounds[0])
	}
	tags := make(map[string]bool)
	for _, o := range cfg.Outbounds[1:] {
		tag, _ := o["tag"].(string)
		if tag == "" || tags[tag] {
			t.Fatalf("duplicate mieru outbound tag: %#v", cfg.Outbounds)
		}
		tags[tag] = true
		if o["server"] != "198.51.100.20" && o["server"] != "203.0.113.10" {
			t.Fatalf("unexpected server: %#v", o)
		}
	}
}

func TestClientJSONProfilesWithPerNodePasswords(t *testing.T) {
	second := testProfile()
	second.Host = "198.51.100.20"
	second.Ports = []mita.PortBinding{{Port: 43333, Protocol: "TCP"}}
	second.Password = "different-node-password"
	b, err := ClientJSONProfiles([]Profile{testProfile(), second})
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Profiles []struct {
			User struct {
				Password string `json:"password"`
			} `json:"user"`
			Servers []struct {
				IPAddress string `json:"ipAddress"`
			} `json:"servers"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 2 {
		t.Fatalf("expected two profiles for two passwords: %s", string(b))
	}
	if cfg.Profiles[0].User.Password == cfg.Profiles[1].User.Password {
		t.Fatalf("profiles share a password: %#v", cfg.Profiles)
	}
}

func TestClientJSONProfiles(t *testing.T) {
	second := testProfile()
	second.Host = "198.51.100.20"
	second.Ports = []mita.PortBinding{{Port: 43333, Protocol: "TCP"}}
	second.HostIsDomain = true
	b, err := ClientJSONProfiles([]Profile{testProfile(), second})
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Profiles []struct {
			Servers []struct {
				IPAddress  string `json:"ipAddress"`
				DomainName string `json:"domainName"`
			} `json:"servers"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 1 || len(cfg.Profiles[0].Servers) != 2 {
		t.Fatalf("expected one profile with two servers: %s", string(b))
	}
	if cfg.Profiles[0].Servers[0].IPAddress != "203.0.113.10" || cfg.Profiles[0].Servers[1].DomainName != "198.51.100.20" {
		t.Fatalf("unexpected servers: %#v", cfg.Profiles[0].Servers)
	}
}

func TestSingBoxJSON(t *testing.T) {
	b, err := testProfile().SingBoxJSON()
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Outbounds) != 2 {
		t.Fatalf("expected separate TCP and UDP outbounds, got %d: %s", len(cfg.Outbounds), string(b))
	}
	seen := map[string]bool{}
	for _, o := range cfg.Outbounds {
		if o["type"] != "mieru" || o["username"] != "alice" || o["handshake_mode"] != "HANDSHAKE_NO_WAIT" {
			t.Fatalf("bad mieru outbound: %#v", o)
		}
		tag, _ := o["tag"].(string)
		if tag == "" || seen[tag] {
			t.Fatalf("outbound tags must be unique: %#v", cfg.Outbounds)
		}
		seen[tag] = true
		bindings, ok := o["portBindings"].([]any)
		if !ok || len(bindings) != 1 {
			t.Fatalf("bad portBindings: %#v", o["portBindings"])
		}
		binding := bindings[0].(map[string]any)
		transport := binding["protocol"]
		if transport == "TCP" {
			if binding["port"] != float64(42242) || binding["portRange"] != "" {
				t.Fatalf("bad TCP binding: %#v", binding)
			}
		} else if transport == "UDP" {
			if binding["port"] != float64(0) || binding["portRange"] != "20200-20210" {
				t.Fatalf("bad UDP binding: %#v", binding)
			}
		} else {
			t.Fatalf("unexpected transport: %#v", binding)
		}
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(b, &root); err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"inbounds", "dns", "route", "experimental"} {
		if _, exists := root[forbidden]; exists {
			t.Fatalf("Hiddify payload must not contain %q: %s", forbidden, string(b))
		}
	}
}

func TestClientJSON(t *testing.T) {
	b, err := testProfile().ClientJSON()
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Profiles []struct {
			User struct {
				Name string `json:"name"`
			} `json:"user"`
			Servers []struct {
				IPAddress    string             `json:"ipAddress"`
				PortBindings []mita.PortBinding `json:"portBindings"`
			} `json:"servers"`
		} `json:"profiles"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Profiles) != 1 || cfg.Profiles[0].User.Name != "alice" {
		t.Fatalf("unexpected client.json: %s", string(b))
	}
	if cfg.Profiles[0].Servers[0].IPAddress != "203.0.113.10" || len(cfg.Profiles[0].Servers[0].PortBindings) != 2 {
		t.Fatalf("unexpected server: %s", string(b))
	}
}
