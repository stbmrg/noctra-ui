package cascade

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

func fakeMieru(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "mieru")
	script := `#!/bin/sh
cat <<'EOF'
{
  "profiles": [{
    "profileName": "default",
    "user": {"name": "cascade-a", "password": "secret"},
    "servers": [{"ipAddress": "203.0.113.10", "portBindings": [{"port": 443, "protocol": "TCP"}]}],
    "mtu": 1400
  }]
}
EOF
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestBuildClientConfig(t *testing.T) {
	bin := fakeMieru(t)
	out, err := BuildClientConfig(context.Background(), bin, "mierus://cascade-a:secret@203.0.113.10?port=443&protocol=TCP", 1181, 8964)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got["socks5Port"] != float64(1181) || got["rpcPort"] != float64(8964) {
		t.Fatalf("unexpected ports: %v", got)
	}
	if got["socks5ListenLAN"] != false {
		t.Fatalf("SOCKS5 must not listen on LAN: %v", got)
	}
	profiles, ok := got["profiles"].([]any)
	if !ok || len(profiles) != 1 {
		t.Fatalf("profiles missing: %v", got)
	}
}

func TestBuildClientConfigRejectsBadLink(t *testing.T) {
	if _, err := BuildClientConfig(context.Background(), "/bin/true", "https://example.com", 1181, 8964); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := BuildClientConfig(context.Background(), "/bin/true", "mierus://x", 1181, 1181); err == nil {
		t.Fatal("expected port error")
	}
}

func TestEgressRules(t *testing.T) {
	all := &store.Cascade{ID: 7, LocalSocksPort: 1181, RouteMode: "all"}
	proxy := EgressProxyFor(all)
	if proxy.Name != "cascade-7" || proxy.Host != "127.0.0.1" || proxy.Port != 1181 {
		t.Fatalf("unexpected proxy: %+v", proxy)
	}
	rule := EgressRuleFor(all)
	if len(rule.IPRanges) != 1 || rule.IPRanges[0] != "*" || rule.Action != "PROXY" {
		t.Fatalf("unexpected catch-all rule: %+v", rule)
	}
	selected := &store.Cascade{ID: 8, RouteMode: "rules", RouteDomains: "example.com, chatgpt.com", RouteIPs: "8.8.8.8/32\n1.1.1.1"}
	rule = EgressRuleFor(selected)
	if len(rule.DomainNames) != 2 || len(rule.IPRanges) != 2 {
		t.Fatalf("unexpected selected rule: %+v", rule)
	}
	manual := &store.Cascade{ID: 9, RouteMode: "manual", RouteDomains: "ignored.example", RouteIPs: "8.8.8.8/32"}
	rule = EgressRuleFor(manual)
	if len(rule.DomainNames) != 0 || len(rule.IPRanges) != 0 || len(rule.ProxyNames) != 0 {
		t.Fatalf("manual cascade must not add a managed rule: %+v", rule)
	}
}

func TestWaitForSocks(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	c := &store.Cascade{LocalSocksPort: port}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := WaitForSocks(ctx, c); err != nil {
		t.Fatal(err)
	}
}

func TestManagerSyncWritesConfigAndUnit(t *testing.T) {
	dir := t.TempDir()
	bin := fakeMieru(t)
	systemctl := filepath.Join(dir, "systemctl")
	script := "#!/bin/sh\nexit 0\n"
	if err := os.WriteFile(systemctl, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	m := NewManager(filepath.Join(dir, "data"), bin)
	m.SystemdDir = filepath.Join(dir, "units")
	m.SystemctlBin = systemctl
	c := &store.Cascade{ID: 3, Name: "B", Enabled: true, LocalSocksPort: 1181, RPCPort: 8964}
	if err := m.Sync(context.Background(), c, "mierus://u:p@203.0.113.10?port=443&protocol=TCP"); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(filepath.Join(dir, "data", "cascade", "3", "client.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cfg), `"socks5Port": 1181`) {
		t.Fatalf("config does not contain local port: %s", cfg)
	}
	unit, err := os.ReadFile(filepath.Join(dir, "units", "noctra-cascade@.service"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), "MIERU_CONFIG_JSON_FILE="+filepath.Join(dir, "data", "cascade")+"/%i/client.json") {
		t.Fatalf("unit has wrong config path: %s", unit)
	}
}
