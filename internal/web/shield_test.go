package web

import (
	"path/filepath"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/ipguard"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func shieldTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "shield.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "test", DataDir: t.TempDir(), Addr: "0.0.0.0:2096"}, st, mita.NewMock(), []byte("01234567890123456789012345678901"))
	return s, st
}

func TestShieldPortsGenerated(t *testing.T) {
	s, _ := shieldTestServer(t)
	ports := s.shieldTrapPorts()
	if len(ports) < 15 || len(ports) > 30 {
		t.Fatalf("generated %d ports, want 15..30", len(ports))
	}
	seen := map[int]bool{}
	for _, p := range ports {
		if seen[p] {
			t.Fatalf("duplicate trap port %d", p)
		}
		seen[p] = true
		if p == 42242 || (p >= 20200 && p <= 20210) || p == 2096 {
			t.Fatalf("trap port %d conflicts with mieru/panel", p)
		}
	}
	if reason := s.shieldConflict(ports, false); reason != "" {
		t.Fatalf("generated ports conflict: %s", reason)
	}
	if _, err := ipguard.BuildShieldScript(ipguard.ShieldTable, ports, []ipguard.PortRange{{Lo: 42242, Hi: 42242}, {Lo: 20200, Hi: 20210}}, s.shieldWindow(), s.shieldBanHoursDuration()); err != nil {
		t.Fatalf("script: %v", err)
	}
}

func TestShieldPortsAreInstallSpecific(t *testing.T) {
	s1, _ := shieldTestServer(t)
	s2, _ := shieldTestServer(t)
	if ipguard.FormatPortList(s1.shieldTrapPorts()) == ipguard.FormatPortList(s2.shieldTrapPorts()) {
		t.Fatalf("two installations received identical trap ports")
	}
}

func TestShieldConflictDetectsMieru(t *testing.T) {
	s, _ := shieldTestServer(t)
	if reason := s.shieldConflict([]int{42242}, false); reason == "" {
		t.Fatalf("mieru port was accepted as a trap")
	}
	if reason := s.shieldConflict([]int{2096}, false); reason == "" {
		t.Fatalf("panel port was accepted as a trap")
	}
}
