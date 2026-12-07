package web

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func newFeatureServer(t *testing.T) *Server {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	return &Server{st: st, cfg: &config.Config{Version: "0.4.0"}}
}

func TestAutoUpdateDue(t *testing.T) {
	now := time.Date(2026, 12, 6, 5, 0, 0, 0, time.Local)
	if autoUpdateDue("off", "", now) {
		t.Fatal("off schedule must not run")
	}
	if !autoUpdateDue("daily", "", now) {
		t.Fatal("first daily run must be due")
	}
	if autoUpdateDue("daily", now.UTC().Format(time.RFC3339), now) {
		t.Fatal("daily run must not repeat on the same day")
	}
	if !autoUpdateDue("weekly", now.Add(-8*24*time.Hour).UTC().Format(time.RFC3339), now) {
		t.Fatal("weekly run must be due after 7 days")
	}
}

func TestStableUpdateAfterBeta(t *testing.T) {
	s := newFeatureServer(t)
	s.cfg.Version = "0.4.0-beta.123"
	if !s.stableUpdateAvailable("0.4.0") {
		t.Fatal("stable 0.4.0 must replace a 0.4.0 beta build")
	}
	if s.stableUpdateAvailable("0.3.7") {
		t.Fatal("older stable release must not replace a beta build")
	}
}

func TestWhatsNewTitle(t *testing.T) {
	cases := map[string]string{
		"v0.4.0|0.4.0|stable|":                      "v0.4.0",
		"Noctra UI|0.4.0|stable|":                   "Noctra UI v0.4.0",
		"Noctra UI Beta|beta|beta|":                 "Noctra UI Beta",
		"|0.4.0|stable|":                            "v0.4.0",
		"Noctra UI Beta|beta|beta|442b166b635a59d4": "Noctra UI Beta · 442b166b",
	}
	for input, want := range cases {
		parts := strings.SplitN(input, "|", 4)
		if got := whatsNewTitle(parts[0], parts[1], parts[2], parts[3]); got != want {
			t.Errorf("whatsNewTitle(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPanelVersionHasCommit(t *testing.T) {
	if !panelVersionHasCommit("0.4.1-beta.c5ae44d", "c5ae44d45f152f5050a8fc8d2763ad4c4920818c") {
		t.Fatal("installed beta build must match its commit")
	}
	if panelVersionHasCommit("0.4.1-beta.c5ae44d", "fb143e6af148cf72713637da1e186eaa6b8a9f2f") {
		t.Fatal("different beta commits must not match")
	}
}

func TestShortPanelVersion(t *testing.T) {
	cases := map[string]string{
		"0.4.2-beta.d6104a3":  "0.4.2-beta",
		"0.4.2-dev.abc":       "0.4.2-dev",
		"0.4.2":               "0.4.2",
		"v0.4.2-beta.d6104a3": "0.4.2-beta",
	}
	for input, want := range cases {
		if got := shortPanelVersion(input); got != want {
			t.Errorf("shortPanelVersion(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBetaUpdateClearsForInstalledCommit(t *testing.T) {
	s := newFeatureServer(t)
	s.cfg.Version = "0.4.1-beta.c5ae44d"
	_ = s.st.SetSetting("panel_update_channel", "beta")
	_ = s.st.SetSetting("panel_latest_version", "beta")
	_ = s.st.SetSetting("panel_latest_channel", "beta")
	_ = s.st.SetSetting("panel_latest_body", "- Commit: `c5ae44d45f152f5050a8fc8d2763ad4c4920818c`")
	_ = s.st.SetSetting("panel_latest_fingerprint", "new-metadata")
	_ = s.st.SetSetting("panel_beta_installed_fingerprint", "old-metadata")
	if _, available, _, _, _, _ := s.panelUpdateDetails(); available {
		t.Fatal("the same beta commit must not be offered as an update")
	}
	_ = s.st.SetSetting("panel_latest_body", "- Commit: `fb143e6af148cf72713637da1e186eaa6b8a9f2f`")
	if _, available, _, _, _, _ := s.panelUpdateDetails(); !available {
		t.Fatal("a newer beta commit must be offered as an update")
	}
}

func TestPanelCommitURL(t *testing.T) {
	got := panelCommitURL("beta", &panelRelease{Body: "- Commit: `e5a878c5060043f440353614da9b7afc12aaa587`"})
	if got != "https://github.com/stbmrg/noctra-ui-dev/commit/e5a878c5060043f440353614da9b7afc12aaa587" {
		t.Fatalf("commit URL = %q", got)
	}
	if got := panelCommitURL("stable", &panelRelease{Body: "**Full Changelog**"}); got != "" {
		t.Fatalf("unexpected commit URL: %q", got)
	}
}

func TestConfigDiff(t *testing.T) {
	diff := buildConfigDiff("a\nb", "a\nc")
	if len(diff) != 3 || diff[0].Kind != "same" || diff[1].Kind != "del" || diff[2].Kind != "add" {
		t.Fatalf("unexpected diff: %+v", diff)
	}
}

func TestMonitoringAuthorization(t *testing.T) {
	s := newFeatureServer(t)
	if err := s.st.SetSetting("monitoring_enabled", "on"); err != nil {
		t.Fatal(err)
	}
	if err := s.st.SetSetting("monitoring_token", "secret-token"); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", "/metrics", nil)
	if s.monitoringAuthorized(req) {
		t.Fatal("request without token must be rejected")
	}
	req.Header.Set("Authorization", "Bearer secret-token")
	if !s.monitoringAuthorized(req) {
		t.Fatal("valid token must be accepted")
	}
}
