package ipguard

import (
	"math/rand"
	"strings"
	"testing"
	"time"
)

func TestRandomTrapCount(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 200; i++ {
		n, err := RandomTrapCount(rng)
		if err != nil {
			t.Fatal(err)
		}
		if n < 15 || n > 30 {
			t.Fatalf("count %d out of range", n)
		}
	}
}

func TestGenerateTrapPorts(t *testing.T) {
	exclude := map[int]bool{42242: true, 20200: true, 20201: true}
	rng := rand.New(rand.NewSource(42))
	ports, err := GenerateTrapPorts(25, exclude, rng)
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) != 25 {
		t.Fatalf("got %d ports", len(ports))
	}
	seen := map[int]bool{}
	for i, p := range ports {
		if p < trapPortMin || p > trapPortMax {
			t.Fatalf("port %d out of range", p)
		}
		if exclude[p] {
			t.Fatalf("excluded port %d was picked", p)
		}
		if seen[p] {
			t.Fatalf("duplicate port %d", p)
		}
		seen[p] = true
		if i > 0 && ports[i-1] > p {
			t.Fatalf("ports are not sorted")
		}
	}
	if _, err := GenerateTrapPorts(0, nil, rng); err == nil {
		t.Fatalf("zero count accepted")
	}
}

func TestPortListRoundTrip(t *testing.T) {
	ports, err := ParsePortList("30000-30002, 31000")
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) != 4 || ports[0] != 30000 || ports[3] != 31000 {
		t.Fatalf("unexpected ports %v", ports)
	}
	if got := FormatPortList(ports); got != "30000-30002, 31000" {
		t.Fatalf("FormatPortList = %q", got)
	}
	if _, err := ParsePortList("30000-29999"); err == nil {
		t.Fatalf("reversed range accepted")
	}
}

func TestBuildShieldScript(t *testing.T) {
	script, err := BuildShieldScript(ShieldTable, []int{30000, 30001}, []PortRange{{42242, 42242}, {20200, 20210}}, 10*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"table inet noctra_shield",
		"set scanners4",
		"set banned4",
		"timeout 10m",
		"timeout 1440m",
		"tcp dport 30000-30001 ct state new update @scanners4 { ip saddr }",
		"udp dport 30000-30001 ct state new update @scanners6 { ip6 saddr }",
		"ip saddr @banned4 tcp dport { 42242, 20200-20210, 30000-30001 } drop",
		"ip6 saddr @banned6 udp dport { 42242, 20200-20210, 30000-30001 } drop",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("script misses %q:\n%s", want, script)
		}
	}
	if _, err := BuildShieldScript(ShieldTable, []int{42242}, []PortRange{{42242, 42242}}, time.Minute, time.Hour); err == nil {
		t.Fatalf("overlap with mieru ports accepted")
	}
	if _, err := BuildShieldScript(ShieldTable, nil, nil, time.Minute, time.Hour); err == nil {
		t.Fatalf("empty trap list accepted")
	}
}

func TestParseShieldTable(t *testing.T) {
	raw := []byte(`{"nftables":[{"metainfo":{"version":"1.0.9","release_name":"Old Doc Yak #3","json_schema_version":1}},{"set":{"family":"inet","name":"scanners4","table":"noctra_shield","type":"ipv4_addr","handle":1,"flags":["timeout","dynamic"],"timeout":600,"elem":[{"elem":{"val":"94.102.126.88","timeout":600,"expires":597}},{"elem":{"val":"203.0.113.9","timeout":600,"expires":12}}]}},{"set":{"family":"inet","name":"banned4","table":"noctra_shield","type":"ipv4_addr","handle":2,"flags":["timeout","dynamic"],"timeout":86400,"elem":[{"elem":{"val":"198.51.100.7","timeout":86400,"expires":86000}}]}}]}`)
	sets, err := ParseShieldTable(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(sets["scanners4"]) != 2 || sets["scanners4"][0].Value != "94.102.126.88" || sets["scanners4"][0].Expires != 597 {
		t.Fatalf("scanners4 = %+v", sets["scanners4"])
	}
	if len(sets["banned4"]) != 1 || sets["banned4"][0].Value != "198.51.100.7" {
		t.Fatalf("banned4 = %+v", sets["banned4"])
	}
}
