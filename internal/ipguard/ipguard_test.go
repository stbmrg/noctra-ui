package ipguard

import (
	"strings"
	"testing"
	"time"
)

func TestNormalize(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"203.0.113.44", "203.0.113.44", true},
		{"203.0.113.44:51234", "203.0.113.44", true},
		{"::ffff:203.0.113.44", "203.0.113.44", true},
		{"2001:db8:1:2:3:4:5:6", "2001:db8:1:2::", true},
		{"2001:db8:1:2::9", "2001:db8:1:2::", true},
		{"", "", false},
		{"not-an-ip", "", false},
	}
	for _, c := range cases {
		got, ok := Normalize(c.in, IPv6Prefix)
		if ok != c.ok || got != c.want {
			t.Fatalf("Normalize(%q) = (%q,%v), want (%q,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestHashIsStableAndKeyed(t *testing.T) {
	a := Hash([]byte("secret-1"), "203.0.113.44")
	b := Hash([]byte("secret-1"), "203.0.113.44")
	c := Hash([]byte("secret-2"), "203.0.113.44")
	if a != b {
		t.Fatalf("hash is not stable")
	}
	if a == c {
		t.Fatalf("hash does not depend on the key")
	}
	if strings.Contains(a, "203.0.113.44") || len(a) != 32 {
		t.Fatalf("unexpected hash %q", a)
	}
}

func TestParseCIDRsAndWhitelist(t *testing.T) {
	prefixes, err := ParseCIDRs("10.0.0.0/8, 2001:db8::/32\n192.0.2.5/32")
	if err != nil {
		t.Fatalf("ParseCIDRs: %v", err)
	}
	if !Whitelisted("10.1.2.3", prefixes) {
		t.Fatalf("10.1.2.3 should be whitelisted")
	}
	if !Whitelisted("2001:db8:1:2::5", prefixes) {
		t.Fatalf("IPv6 prefix should match")
	}
	if !Whitelisted("192.0.2.5:443", prefixes) {
		t.Fatalf("host:port should match")
	}
	if Whitelisted("203.0.113.44", prefixes) {
		t.Fatalf("203.0.113.44 must not match")
	}
	if _, err := ParseCIDRs("10.0.0.0/33"); err == nil {
		t.Fatalf("invalid CIDR accepted")
	}
}

func TestWindowSliding(t *testing.T) {
	w := NewWindow()
	now := time.Now()
	w.Add([]string{"a", "b"}, now.Add(-9*time.Minute))
	w.Add([]string{"c"}, now)
	if got := w.Count(now, 10*time.Minute); got != 3 {
		t.Fatalf("Count = %d, want 3", got)
	}
	if got := w.Count(now, 5*time.Minute); got != 1 {
		t.Fatalf("Count short window = %d, want 1", got)
	}
	w.Add([]string{"a"}, now)
	if got := w.Count(now, 5*time.Minute); got != 2 {
		t.Fatalf("Count after refresh = %d, want 2", got)
	}
	w.Prune(now, 8*time.Minute)
	if _, ok := w.seen["b"]; ok {
		t.Fatalf("stale key was not pruned")
	}
}

func TestParsePortRanges(t *testing.T) {
	ranges, err := ParsePortRanges([]string{"42242", "20200-20210"})
	if err != nil {
		t.Fatalf("ParsePortRanges: %v", err)
	}
	if len(ranges) != 2 || !ranges[1].Contains(20205) || ranges[1].Contains(20211) {
		t.Fatalf("unexpected ranges %+v", ranges)
	}
	if _, err := ParsePortRanges([]string{"70000"}); err == nil {
		t.Fatalf("invalid port accepted")
	}
}

func TestParseConntrack(t *testing.T) {
	text := strings.Join([]string{
		"ipv4 2 tcp 6 431999 ESTABLISHED src=203.0.113.44 dst=192.0.2.1 sport=51234 dport=42242 src=192.0.2.1 dst=203.0.113.44 sport=42242 dport=51234 [ASSURED] mark=0 use=1",
		"ipv6 2 udp 17 29 src=2001:db8::1 dst=2001:db8::2 sport=5000 dport=20200 src=2001:db8::2 dst=2001:db8::1 sport=20200 dport=5000 mark=0 use=1",
		"ipv4 2 tcp 6 99 ESTABLISHED src=198.51.100.7 dst=192.0.2.1 sport=40000 dport=22 src=192.0.2.1 dst=198.51.100.7 sport=22 dport=40000 mark=0 use=1",
		"ipv4 2 icmp 1 29 src=198.51.100.9 dst=192.0.2.1 type=8 code=0 id=1 src=192.0.2.1 dst=198.51.100.9 type=0 code=0 id=1 mark=0 use=1",
	}, "\n")
	ports := []PortRange{{42242, 42242}, {20200, 20210}}
	got := ParseConntrack(text, ports)
	if len(got) != 2 || got[0] != "203.0.113.44" || got[1] != "2001:db8::1" {
		t.Fatalf("ParseConntrack = %v", got)
	}
}

func TestParseSS(t *testing.T) {
	text := strings.Join([]string{
		"0 0 192.0.2.1:42242 203.0.113.44:51234",
		"0 0 192.0.2.1:22 198.51.100.7:40000",
		"0 0 [2001:db8::2]:20200 [2001:db8::1]:5000",
	}, "\n")
	ports := []PortRange{{42242, 42242}, {20200, 20210}}
	got := ParseSS(text, ports)
	if len(got) != 2 || got[0] != "203.0.113.44" || got[1] != "2001:db8::1" {
		t.Fatalf("ParseSS = %v", got)
	}
}

func TestBuildTableScript(t *testing.T) {
	script, err := BuildTableScript(Table, []PortRange{{42242, 42242}, {20200, 20210}}, 500, 15*time.Minute)
	if err != nil {
		t.Fatalf("BuildTableScript: %v", err)
	}
	for _, want := range []string{
		"table inet noctra_guard",
		"size 500",
		"timeout 15m",
		"tcp dport { 42242, 20200-20210 }",
		"udp dport { 42242, 20200-20210 }",
		"update @sources4 { ip saddr }",
		"ip saddr @sources4 accept",
		"update @sources6 { ip6 saddr }",
		"ip6 saddr @sources6 accept",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script misses %q:\n%s", want, script)
		}
	}
	if _, err := BuildTableScript(Table, nil, 500, time.Minute); err == nil {
		t.Fatalf("empty ports accepted")
	}
	if _, err := BuildTableScript(Table, []PortRange{{1, 1}}, 0, time.Minute); err == nil {
		t.Fatalf("zero set size accepted")
	}
}

func TestPortTokens(t *testing.T) {
	got := PortTokens([]int{42242, 0}, []string{"20200-20210", " "})
	if len(got) != 2 || got[0] != "42242" || got[1] != "20200-20210" {
		t.Fatalf("PortTokens = %v", got)
	}
}
