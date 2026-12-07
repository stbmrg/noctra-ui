package web

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestMonitoringSnapshotCoversNodesAndUpdates(t *testing.T) {
	s, st := newNodesTestServer(t)
	// Freeze the background node-sync wave so statuses stay exactly as seeded.
	s.nodeMu.Lock()
	defer s.nodeMu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	mk := func(name, status string, enabled, drift bool) {
		n := &store.Node{
			Name: name, AgentURL: "https://10.0.0.9:8443", PublicHost: "198.51.100.9",
			PortBindings: []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}, TokenEnc: "enc",
			UserMode: "all", MTU: 1400, NetworkConfigured: true, Enabled: enabled,
			Status: status, LastSync: now, LastCheck: now,
		}
		if drift {
			n.DesiredRevision = "new"
			n.AppliedRevision = "old"
		}
		if err := st.SaveNode(n); err != nil {
			t.Fatal(err)
		}
	}
	mk("a", "online", true, true)
	mk("b", "degraded", true, false)
	mk("c", "offline", true, false)
	mk("d", "online", false, false)
	_ = st.SetSetting("mita_latest_version", "9.9.9")
	_ = st.SetSetting("mita_installed_version", "1.0.0")
	_ = st.SetSetting("backup_last_run", time.Now().Add(-2*time.Hour).UTC().Format(time.RFC3339))
	_ = st.SetSetting("backup_last_status", "ok: test.ncbak")

	snap := s.monitoringSnapshot(context.Background())
	if snap.NodesTotal != 4 || snap.NodesOnline != 1 || snap.NodesDegraded != 1 || snap.NodesOffline != 1 || snap.NodesDrift != 1 {
		t.Fatalf("node counters = %#v", snap)
	}
	if !snap.MitaUpdateAvailable || snap.BackupAgeSeconds < 3600 {
		t.Fatalf("update/backup fields = %#v", snap)
	}
	rec := httptest.NewRecorder()
	s.writeMetrics(rec, snap)
	body := rec.Body.String()
	for _, want := range []string{
		"# TYPE noctra_nodes_online gauge", "noctra_nodes_online 1",
		"noctra_nodes_degraded 1", "noctra_nodes_offline 1", "noctra_nodes_drift 1",
		"noctra_mita_update_available 1", "noctra_backup_age_seconds",
		"# TYPE noctra_up gauge",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics miss %q", want)
		}
	}
}

func TestMonitoringAuthAndLocalListener(t *testing.T) {
	s, st := newNodesTestServer(t)
	_ = st.SetSetting("monitoring_enabled", "on")
	_ = st.SetSetting("monitoring_token", "mon-token")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/metrics", nil)
	s.handleMetrics(rec, req)
	if rec.Code != 403 {
		t.Fatalf("request without token: status %d, want 403", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/metrics", nil)
	req.Header.Set("Authorization", "Bearer mon-token")
	s.handleMetrics(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "noctra_up 1") {
		t.Fatalf("authorized request: %d %s", rec.Code, rec.Body.String())
	}

	// The local listener serves metrics without a token by design; it is bound
	// to loopback/firewall and must stay documented as such.
	lrec := httptest.NewRecorder()
	lreq := httptest.NewRequest("GET", "/metrics", nil)
	s.LocalHandler().ServeHTTP(lrec, lreq)
	if lrec.Code != 200 || !strings.Contains(lrec.Body.String(), "noctra_metrics_generated_timestamp_seconds") {
		t.Fatalf("local metrics: %d", lrec.Code)
	}
}
