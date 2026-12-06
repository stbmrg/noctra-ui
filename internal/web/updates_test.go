package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		latest, installed string
		want              bool
	}{
		{"3.41.0", "3.40.0", true},
		{"v3.40.1", "3.40.0", true},
		{"3.40.0", "3.40.0", false},
		{"3.39.9", "3.40.0", false},
		{"4.0", "3.99.99", true},
	}
	for _, tc := range cases {
		if got := versionNewer(tc.latest, tc.installed); got != tc.want {
			t.Errorf("versionNewer(%q, %q) = %v, want %v", tc.latest, tc.installed, got, tc.want)
		}
	}
}

func TestGitHubRateLimitErrorFromResponse(t *testing.T) {
	rec := httptest.NewRecorder()
	rec.Code = http.StatusForbidden
	rec.Header().Set("X-RateLimit-Remaining", "0")
	rec.Header().Set("X-RateLimit-Reset", "1796592803")
	resp := rec.Result()
	err := githubRateLimitErrorFromResponse(resp)
	var rate *githubRateLimitError
	if !errors.As(err, &rate) {
		t.Fatalf("expected githubRateLimitError, got %v", err)
	}
	if got := rate.Reset.Unix(); got != 1796592803 {
		t.Fatalf("reset = %d, want 1796592803", got)
	}
	if msg := panelCheckErrorMessage("ru", err); !strings.Contains(msg, "GitHub") || strings.Contains(msg, "Не удалось проверить обновления") {
		t.Fatalf("rate-limit message = %q", msg)
	}
}

func TestPanelReleaseBuiltAt(t *testing.T) {
	release := &panelRelease{Body: "- Built: `2026-12-06T23:51:00+03:00`\n"}
	got := panelReleaseBuiltAt(release)
	if got.IsZero() || got.UTC().Format(time.RFC3339) != "2026-12-06T20:51:00Z" {
		t.Fatalf("built time = %v", got)
	}
	if got := panelReleaseBuiltAt(&panelRelease{UpdatedAt: "2026-12-06T20:52:00Z"}); got.IsZero() {
		t.Fatal("expected fallback to UpdatedAt")
	}
}

func TestBetaReleaseOlderThanInstalledBinaryHidden(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/state.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	_ = st.SetSetting("panel_latest_version", "beta")
	_ = st.SetSetting("panel_latest_channel", "beta")
	_ = st.SetSetting("panel_latest_body", "- Commit: `f65eb24ac5be62ae74d1eb5353f3b7c03efc22b8`\n- Built: `2026-12-06T23:51:00+03:00`\n")
	_ = st.SetSetting("panel_latest_fingerprint", "old")
	s := &Server{cfg: &config.Config{Version: "0.6.7-beta.360c88e"}, st: st}
	if _, available, _, _, _, _ := s.panelUpdateDetails(); available {
		t.Fatal("beta release built before the installed binary must not be advertised")
	}
}

func TestVerifyPanelSHA(t *testing.T) {
	data := []byte("release archive")
	sum := sha256.Sum256(data)
	good := []byte(hex.EncodeToString(sum[:]) + "  noctra-ui-linux-amd64.tar.gz\n")
	if err := verifyPanelSHA(data, good); err != nil {
		t.Fatalf("valid checksum rejected: %v", err)
	}
	if err := verifyPanelSHA([]byte("tampered"), good); err == nil {
		t.Fatal("invalid checksum accepted")
	}
	if err := verifyPanelSHA(data, []byte("not-a-hash")); err == nil {
		t.Fatal("malformed checksum accepted")
	}
}

func TestUpdateAvailableUsesPanelAndMitaState(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/state.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	s := New(&config.Config{Version: "0.6.5"}, st, mita.NewMock(), make([]byte, 32))
	if s.updateAvailable() {
		t.Fatal("clean state must not advertise an update")
	}
	_ = st.SetSetting("panel_latest_version", "0.6.6")
	_ = st.SetSetting("panel_latest_channel", "stable")
	if !s.updateAvailable() {
		t.Fatal("panel update must be visible")
	}
	_ = st.SetSetting("panel_latest_version", "")
	_ = st.SetSetting("mita_latest_version", "3.41.0")
	s.rememberMitaVersion("3.40.0")
	if !s.updateAvailable() {
		t.Fatal("mita update must be visible")
	}
}

func TestHandleMitaCheckReturnsJSON(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/state.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	s := New(&config.Config{Demo: true, Version: "0.4.2"}, st, mita.NewMock(), make([]byte, 32))
	req := httptest.NewRequest(http.MethodPost, "/updates/check/mieru", strings.NewReader(""))
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	s.handleMitaCheck(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body struct {
		OK        bool   `json:"ok"`
		Available bool   `json:"available"`
		Latest    string `json:"latest"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !body.OK {
		t.Fatal("check response must be ok")
	}
	if body.Available {
		t.Fatal("demo check must not report an update")
	}
}

func TestMitaVersionOptions(t *testing.T) {
	st, err := store.Open(t.TempDir() + "/state.db")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatalf("migrate store: %v", err)
	}
	if err := st.SetSetting("mita_versions", `["3.41.0","3.40.0","3.39.0"]`); err != nil {
		t.Fatalf("set versions: %v", err)
	}
	s := New(&config.Config{Demo: true, Version: "0.4.2"}, st, mita.NewMock(), make([]byte, 32))
	options := s.mitaVersionOptions("ru", "3.40.0", "3.41.0", true)
	if len(options) != 3 {
		t.Fatalf("options = %d, want 3 (latest + two older releases)", len(options))
	}
	if options[0].Value != "latest" || !options[0].Selected {
		t.Fatal("latest option must be selected when an update is available")
	}
	if options[1].Value != "3.40.0" || options[1].Selected {
		t.Fatal("installed version must be listed but not selected when updating")
	}
	options = s.mitaVersionOptions("ru", "3.40.0", "3.40.0", false)
	if options[0].Value != "latest" || !options[0].Selected {
		t.Fatal("current latest option must be selected when no update is available")
	}
}

func TestFindPanelAsset(t *testing.T) {
	release := &panelRelease{Assets: []panelReleaseAsset{
		{Name: "noctra-ui-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.test/a"},
	}}
	if asset, ok := findPanelAsset(release, "noctra-ui-linux-amd64.tar.gz"); !ok || asset.BrowserDownloadURL != "https://example.test/a" {
		t.Fatal("expected release asset was not found")
	}
	if _, ok := findPanelAsset(release, "missing"); ok {
		t.Fatal("unexpected asset found")
	}
}
