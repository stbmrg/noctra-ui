package web

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stbmrg/noctra-ui/internal/backup"
	"github.com/stbmrg/noctra-ui/internal/update"
)

const (
	mitaLatestReleaseURL = "https://api.github.com/repos/enfein/mieru/releases/latest"
	mitaReleasesURL      = "https://api.github.com/repos/enfein/mieru/releases?per_page=50"
)

var mitaTagRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// githubToken is optional. GitHub allows only 60 unauthenticated API requests
// per hour per IP; a token raises the limit and makes checks reliable behind
// shared/NAT addresses.
func githubToken() string {
	return strings.TrimSpace(os.Getenv("NOCTRA_GITHUB_TOKEN"))
}

func setGitHubHeaders(req *http.Request, userAgent string) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	if token := githubToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

type githubRateLimitError struct {
	Reset time.Time
}

func (e *githubRateLimitError) Error() string {
	if e == nil || e.Reset.IsZero() {
		return "GitHub API rate limit exceeded"
	}
	return "GitHub API rate limit exceeded until " + e.Reset.UTC().Format(time.RFC3339)
}

func githubRateLimitErrorFromResponse(resp *http.Response) error {
	if resp == nil || (resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusTooManyRequests) {
		return nil
	}
	if resp.Header.Get("X-RateLimit-Remaining") != "0" && resp.Header.Get("Retry-After") == "" {
		return nil
	}
	var reset time.Time
	if raw := resp.Header.Get("X-RateLimit-Reset"); raw != "" {
		if unix, err := strconv.ParseInt(raw, 10, 64); err == nil {
			reset = time.Unix(unix, 0)
		}
	}
	if reset.IsZero() {
		if raw := resp.Header.Get("Retry-After"); raw != "" {
			if seconds, err := strconv.Atoi(raw); err == nil && seconds > 0 {
				reset = time.Now().Add(time.Duration(seconds) * time.Second)
			}
		}
	}
	return &githubRateLimitError{Reset: reset}
}

type mitaRelease struct {
	TagName    string `json:"tag_name"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
}

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	fields := strings.Split(v, ".")
	out := make([]int, 0, len(fields))
	for _, f := range fields {
		n, _ := strconv.Atoi(f)
		out = append(out, n)
	}
	return out
}

func versionNewer(latest, installed string) bool {
	a, b := versionParts(latest), versionParts(installed)
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func (s *Server) fetchMitaReleases(ctx context.Context) ([]mitaRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mitaReleasesURL, nil)
	if err != nil {
		return nil, err
	}
	setGitHubHeaders(req, "noctra-ui-update-check")
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := githubRateLimitErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned %s", resp.Status)
	}
	var releases []mitaRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&releases); err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	stable := make([]mitaRelease, 0, len(releases))
	for _, release := range releases {
		if release.Draft || release.Prerelease {
			continue
		}
		version := strings.TrimPrefix(strings.TrimSpace(release.TagName), "v")
		if !mitaTagRE.MatchString(version) || seen[version] {
			continue
		}
		seen[version] = true
		release.TagName = "v" + version
		stable = append(stable, release)
	}
	if len(stable) == 0 {
		return nil, fmt.Errorf("no stable mieru releases found")
	}
	return stable, nil
}

func (s *Server) fetchLatestMitaVersion(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mitaLatestReleaseURL, nil)
	if err != nil {
		return "", err
	}
	setGitHubHeaders(req, "noctra-ui-update-check")
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if err := githubRateLimitErrorFromResponse(resp); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned %s", resp.Status)
	}
	var release mitaRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return "", err
	}
	return strings.TrimPrefix(release.TagName, "v"), nil
}

const (
	panelReleaseRepo         = "stbmrg/noctra-ui"
	panelLatestReleaseURL    = "https://api.github.com/repos/" + panelReleaseRepo + "/releases/latest"
	panelStableRepo          = "stbmrg/noctra-ui"
	panelBetaRepo            = "stbmrg/noctra-ui-dev"
	panelBetaReleaseURL      = "https://api.github.com/repos/" + panelBetaRepo + "/releases/tags/beta"
	panelUpdateMaxAssetSize  = 64 << 20
	panelUpdateMaxBinarySize = 96 << 20
	panelUpdateAutoInterval  = 15 * time.Minute
	mitaUpdateAutoInterval   = 15 * time.Minute
)

var panelTagRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

type panelReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type panelRelease struct {
	TagName         string              `json:"tag_name"`
	Name            string              `json:"name"`
	Body            string              `json:"body"`
	HTMLURL         string              `json:"html_url"`
	PublishedAt     string              `json:"published_at"`
	UpdatedAt       string              `json:"updated_at"`
	TargetCommitish string              `json:"target_commitish"`
	ID              int64               `json:"id"`
	Prerelease      bool                `json:"prerelease"`
	Assets          []panelReleaseAsset `json:"assets"`
}

func normalizePanelVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func shortPanelVersion(v string) string {
	v = normalizePanelVersion(strings.TrimSpace(v))
	for _, suffix := range []string{"-beta.", "-dev."} {
		if i := strings.Index(v, suffix); i >= 0 {
			return v[:i] + strings.TrimSuffix(suffix, ".")
		}
	}
	if i := strings.Index(v, "+"); i > 0 {
		return v[:i]
	}
	return v
}

func (s *Server) panelChannel() string {
	if strings.EqualFold(strings.TrimSpace(s.setting("panel_update_channel", "stable")), "beta") {
		return "beta"
	}
	return "stable"
}

func (s *Server) panelReleaseURL() string {
	if s.panelChannel() == "beta" {
		return panelBetaReleaseURL
	}
	return panelLatestReleaseURL
}

func (s *Server) fetchLatestPanelRelease(ctx context.Context) (*panelRelease, error) {
	channel := s.panelChannel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.panelReleaseURL(), nil)
	if err != nil {
		return nil, err
	}
	setGitHubHeaders(req, "noctra-ui/"+normalizePanelVersion(s.cfg.Version))
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := githubRateLimitErrorFromResponse(resp); err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound && channel == "beta" {
		return nil, fmt.Errorf("beta release is not published yet")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned %s", resp.Status)
	}
	var release panelRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, err
	}
	release.TagName = normalizePanelVersion(release.TagName)
	if channel == "beta" {
		if release.TagName != "beta" {
			return nil, fmt.Errorf("unexpected beta release tag %q", release.TagName)
		}
	} else if !panelTagRE.MatchString(release.TagName) {
		return nil, fmt.Errorf("unexpected release tag %q", release.TagName)
	}
	return &release, nil
}

func findPanelAsset(release *panelRelease, name string) (panelReleaseAsset, bool) {
	for _, asset := range release.Assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return panelReleaseAsset{}, false
}

func panelReleaseFingerprint(r *panelRelease) string {
	sum := sha256.Sum256([]byte(r.Body + "\n" + r.Name))
	return fmt.Sprintf("%d:%s:%x", r.ID, r.UpdatedAt, sum[:8])
}

func panelReleaseCommit(r *panelRelease) string {
	if r == nil {
		return ""
	}
	re := regexp.MustCompile(`(?i)commit[:\s]+` + "`?" + `([0-9a-f]{7,40})`)
	if m := re.FindStringSubmatch(r.Body); len(m) == 2 {
		return strings.ToLower(m[1])
	}
	if regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`).MatchString(r.TargetCommitish) {
		return strings.ToLower(r.TargetCommitish)
	}
	return ""
}

// extractChangelogSection returns the first markdown "## " block. When version
// is non-empty the block must mention it; otherwise the newest block is used.
func extractChangelogSection(md, version string) string {
	lines := strings.Split(md, "\n")
	start := -1
	for i, line := range lines {
		if !strings.HasPrefix(line, "## ") {
			continue
		}
		if start >= 0 {
			return strings.TrimSpace(strings.Join(lines[start:i], "\n"))
		}
		if version == "" || strings.Contains(line, version) {
			start = i
		}
	}
	if start >= 0 {
		return strings.TrimSpace(strings.Join(lines[start:], "\n"))
	}
	return ""
}

// fetchReleaseChangelog downloads CHANGELOG.md at the release ref and returns
// the matching section. Network failures are non-fatal: the caller falls back
// to the GitHub release body.
func (s *Server) fetchReleaseChangelog(ctx context.Context, repo, ref, version string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	url := "https://raw.githubusercontent.com/" + repo + "/" + ref + "/CHANGELOG.md"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	setGitHubHeaders(req, "noctra-ui/"+normalizePanelVersion(s.cfg.Version))
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return ""
	}
	return extractChangelogSection(string(body), version)
}

func panelVersionHasCommit(version, commit string) bool {
	if commit == "" {
		return false
	}
	if len(commit) > 7 {
		commit = commit[:7]
	}
	return strings.Contains(strings.ToLower(version), commit)
}

var panelBuiltRE = regexp.MustCompile("(?im)^\\s*-\\s*Built:\\s*`?([0-9]{4}-[0-9]{2}-[0-9]{2}T[^`\\s]+)")

// panelReleaseBuiltAt reads the build time that the beta workflow writes into
// the rolling release body. It falls back to GitHub's release timestamps for
// releases created before that field existed.
func panelReleaseBuiltAt(r *panelRelease) time.Time {
	if r == nil {
		return time.Time{}
	}
	// UpdatedAt changes when the rolling beta release uploads new assets and is
	// more reliable than the commit timestamp in the body.
	for _, raw := range []string{r.UpdatedAt, r.PublishedAt} {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw)); err == nil {
			return t
		}
	}
	if m := panelBuiltRE.FindStringSubmatch(r.Body); len(m) == 2 {
		if t, err := time.Parse(time.RFC3339, m[1]); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (s *Server) panelBinaryModTime() time.Time {
	exe, err := os.Executable()
	if err != nil {
		return time.Time{}
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	info, err := os.Stat(exe)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

func panelCommitURL(channel string, r *panelRelease) string {
	commit := panelReleaseCommit(r)
	if commit == "" {
		return ""
	}
	repo := panelReleaseRepo
	if channel == "beta" {
		repo = panelBetaRepo
	}
	return "https://github.com/" + repo + "/commit/" + commit
}

func (s *Server) checkPanelUpdates(ctx context.Context, force bool) error {
	if s.cfg.Demo {
		return fmt.Errorf("panel updates are unavailable in demo mode")
	}
	if !force {
		if last, ok, _ := s.st.GetSetting("panel_update_checked_at"); ok && last != "" {
			if t, err := time.Parse(time.RFC3339, last); err == nil && time.Since(t) < panelUpdateAutoInterval {
				return nil
			}
		}
	}
	release, err := s.fetchLatestPanelRelease(ctx)
	if err != nil {
		return err
	}
	_ = s.st.SetSetting("panel_latest_version", release.TagName)
	_ = s.st.SetSetting("panel_latest_name", release.Name)
	_ = s.st.SetSetting("panel_latest_body", release.Body)
	_ = s.st.SetSetting("panel_latest_url", release.HTMLURL)
	_ = s.st.SetSetting("panel_latest_commit_url", panelCommitURL(s.panelChannel(), release))
	_ = s.st.SetSetting("panel_latest_channel", s.panelChannel())
	_ = s.st.SetSetting("panel_latest_published_at", release.PublishedAt)
	_ = s.st.SetSetting("panel_latest_updated_at", release.UpdatedAt)
	_ = s.st.SetSetting("panel_latest_fingerprint", panelReleaseFingerprint(release))
	// Notes must describe the release being offered, not whatever was checked
	// last time: a stable release body may be empty and a rolling beta carries
	// no changelog, so the real section comes from CHANGELOG.md at the release
	// ref.
	channel := s.panelChannel()
	notes := strings.TrimSpace(release.Body)
	if channel == "beta" {
		if commit := panelReleaseCommit(release); commit != "" {
			if section := s.fetchReleaseChangelog(ctx, panelBetaRepo, commit, ""); section != "" {
				notes = section
			}
		}
	} else if notes == "" {
		notes = s.fetchReleaseChangelog(ctx, panelStableRepo, release.TagName, normalizePanelVersion(release.TagName))
	}
	_ = s.st.SetSetting("panel_latest_notes", notes)
	_ = s.st.SetSetting("panel_latest_notes_version", normalizePanelVersion(release.TagName))
	if latest, available, _, _, _, _ := s.panelUpdateDetails(); available {
		s.notifyPanelUpdate(latest, channel)
	}
	_ = s.st.SetSetting("panel_update_checked_at", time.Now().UTC().Format(time.RFC3339))
	return nil
}

func (s *Server) panelUpdateInfo() (latest string, available bool, checked string) {
	latest, available, checked, _, _, _ = s.panelUpdateDetails()
	return
}

func (s *Server) updateStatusPath() string {
	return update.FilePath(s.cfg.DataDir)
}

func (s *Server) readPanelUpdateStatus() update.Status {
	st, err := update.Read(s.updateStatusPath())
	if err != nil {
		return update.Status{}
	}
	return st
}

func (s *Server) beginPanelUpdate() (string, error) {
	runID := update.NewRunID()
	err := update.Write(s.updateStatusPath(), update.Status{
		RunID:     runID,
		State:     update.StatePending,
		StartedAt: time.Now().Unix(),
	})
	return runID, err
}

func (s *Server) finishPanelUpdate(runID, state, message string) {
	st := s.readPanelUpdateStatus()
	if runID != "" && st.RunID != "" && st.RunID != runID {
		return
	}
	if st.RunID == "" {
		st.RunID = runID
	}
	st.State = state
	st.Message = message
	st.FinishedAt = time.Now().Unix()
	_ = update.Write(s.updateStatusPath(), st)
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "application/json") ||
		strings.EqualFold(r.Header.Get("X-Requested-With"), "XMLHttpRequest")
}

func panelCheckErrorMessage(lang string, err error) string {
	var rate *githubRateLimitError
	if errors.As(err, &rate) {
		if rate != nil && !rate.Reset.IsZero() {
			return fmt.Sprintf(T(lang, "panel.check_rate_limited"), rate.Reset.UTC().Format("15:04 UTC"))
		}
		return T(lang, "panel.check_rate_limited_soon")
	}
	return T(lang, "panel.check_failed")
}

func (s *Server) handlePanelUpdateStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.readPanelUpdateStatus())
}

func (s *Server) panelUpdateError(w http.ResponseWriter, r *http.Request, message string) {
	if wantsJSON(r) {
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": message})
		return
	}
	_ = message
	http.Redirect(w, r, "/?e=panel.update_failed", http.StatusSeeOther)
}

func (s *Server) panelUpdateSuccess(w http.ResponseWriter, r *http.Request, runID, version string, warning bool) {
	if wantsJSON(r) {
		resp := map[string]any{"ok": true, "runId": runID, "version": version}
		if warning {
			resp["warning"] = T(s.lang(r), "backup.preupdate_warning")
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	target := "/?m=panel.update_started"
	if warning {
		target += "&w=backup.preupdate_warning"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) panelUpdateDetails() (latest string, available bool, checked, channel, body, name string) {
	channel = s.panelChannel()
	latest, _, _ = s.st.GetSetting("panel_latest_version")
	checked, _, _ = s.st.GetSetting("panel_update_checked_at")
	body, _, _ = s.st.GetSetting("panel_latest_body")
	name, _, _ = s.st.GetSetting("panel_latest_name")
	latestChannel, _, _ := s.st.GetSetting("panel_latest_channel")
	publishedAt, _, _ := s.st.GetSetting("panel_latest_published_at")
	updatedAt, _, _ := s.st.GetSetting("panel_latest_updated_at")
	latest = normalizePanelVersion(latest)
	if latest == "" || latestChannel != channel {
		return "", false, checked, channel, "", ""
	}
	if channel == "beta" {
		release := &panelRelease{Body: body, PublishedAt: publishedAt, UpdatedAt: updatedAt}
		// A beta release is a rolling tag. If the installed build already contains
		// the same commit, do not keep advertising an update just because GitHub
		// refreshed the release metadata/fingerprint.
		if panelVersionHasCommit(s.cfg.Version, panelReleaseCommit(release)) {
			return "beta", false, checked, channel, body, name
		}
		// A manually deployed dev build can be newer than the last published beta.
		// Do not offer that older release as an update based only on a fingerprint.
		builtAt := panelReleaseBuiltAt(release)
		if installedAt := s.panelBinaryModTime(); !builtAt.IsZero() && !installedAt.IsZero() && !builtAt.After(installedAt.Add(2*time.Minute)) {
			return "beta", false, checked, channel, body, name
		}
		fingerprint, _, _ := s.st.GetSetting("panel_latest_fingerprint")
		installed, _, _ := s.st.GetSetting("panel_beta_installed_fingerprint")
		return "beta", fingerprint != "" && fingerprint != installed, checked, channel, body, name
	}
	if !panelTagRE.MatchString(latest) {
		return "", false, checked, channel, "", ""
	}
	return latest, s.stableUpdateAvailable(latest), checked, channel, body, name
}

// panelNotesFor returns the changelog of the exact release being offered.
// Notes are hidden when they belong to a different version, so the panel never
// shows the already-installed version's notes as "what's new".
func (s *Server) panelNotesFor(latest string) string {
	notes, _, _ := s.st.GetSetting("panel_latest_notes")
	notesVersion, _, _ := s.st.GetSetting("panel_latest_notes_version")
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return ""
	}
	if latest != "" && notesVersion != "" && normalizePanelVersion(notesVersion) != normalizePanelVersion(latest) {
		return ""
	}
	return notes
}

func (s *Server) panelUpdateSupported() bool {
	if s.cfg.Demo || runtime.GOOS != "linux" {
		return false
	}
	_, err := panelAssetName()
	return err == nil
}

func panelAssetName() (string, error) {
	if runtime.GOOS != "linux" {
		return "", fmt.Errorf("panel self-update is supported on Linux only")
	}
	switch runtime.GOARCH {
	case "amd64", "arm64":
		return "noctra-ui-linux-" + runtime.GOARCH + ".tar.gz", nil
	default:
		return "", fmt.Errorf("unsupported architecture %s", runtime.GOARCH)
	}
}

func fetchPanelBytes(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("invalid download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "noctra-ui-updater")
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned %s", resp.Status)
	}
	if resp.ContentLength > limit {
		return nil, fmt.Errorf("download is too large")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download is too large")
	}
	return data, nil
}

func verifyPanelSHA(data, checksum []byte) error {
	fields := strings.Fields(string(checksum))
	if len(fields) == 0 {
		return fmt.Errorf("empty SHA256 file")
	}
	expected, err := hex.DecodeString(fields[0])
	if err != nil || len(expected) != sha256.Size {
		return fmt.Errorf("invalid SHA256 file")
	}
	got := sha256.Sum256(data)
	if subtle.ConstantTimeCompare(got[:], expected) != 1 {
		return fmt.Errorf("SHA256 mismatch")
	}
	return nil
}

func extractPanelBinary(archive []byte, dir string) (string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var tempName string
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if filepath.Base(filepath.Clean(hdr.Name)) != "noctra-ui" || (hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA) {
			continue
		}
		if hdr.Size <= 0 || hdr.Size > panelUpdateMaxBinarySize {
			return "", fmt.Errorf("invalid binary size")
		}
		if tempName != "" {
			return "", fmt.Errorf("archive contains multiple binaries")
		}
		f, err := os.CreateTemp(dir, ".noctra-ui-update-*")
		if err != nil {
			return "", err
		}
		tempName = f.Name()
		if _, err := io.CopyN(f, tr, hdr.Size); err != nil {
			_ = f.Close()
			_ = os.Remove(tempName)
			return "", err
		}
		if err := f.Chmod(0755); err != nil {
			_ = f.Close()
			_ = os.Remove(tempName)
			return "", err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(tempName)
			return "", err
		}
	}
	if tempName == "" {
		return "", fmt.Errorf("archive does not contain noctra-ui")
	}
	if err := validatePanelELF(tempName); err != nil {
		_ = os.Remove(tempName)
		return "", err
	}
	return tempName, nil
}

func validatePanelELF(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("downloaded binary is not ELF: %w", err)
	}
	defer f.Close()
	want := elf.EM_X86_64
	if runtime.GOARCH == "arm64" {
		want = elf.EM_AARCH64
	}
	if f.Machine != want {
		return fmt.Errorf("downloaded binary has wrong architecture: %s", f.Machine)
	}
	return nil
}

func copyPanelFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, 0755)
}

func schedulePanelRestart() error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("automatic restart is supported on Linux only")
	}
	systemdRun, err := exec.LookPath("systemd-run")
	if err != nil {
		return fmt.Errorf("systemd-run not found")
	}
	systemctl, err := exec.LookPath("systemctl")
	if err != nil {
		return fmt.Errorf("systemctl not found")
	}
	unit := fmt.Sprintf("noctra-ui-update-%d", time.Now().UnixNano())
	out, err := exec.Command(systemdRun, "--quiet", "--collect", "--unit", unit, "--on-active=3s", systemctl, "restart", "noctra-ui").CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemd-run: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (s *Server) panelHealthURL() string {
	scheme := "http"
	if s.cfg.TLSCert != "" && s.cfg.TLSKey != "" {
		scheme = "https"
	}
	addr := strings.TrimSpace(s.cfg.Addr)
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return scheme + "://127.0.0.1:2096/healthz"
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return scheme + "://" + net.JoinHostPort(host, port) + "/healthz"
}

func scheduleRollbackCheck(exe, backup, health, statusFile, runID string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("automatic rollback is supported on Linux only")
	}
	systemdRun, err := exec.LookPath("systemd-run")
	if err != nil {
		return fmt.Errorf("systemd-run not found")
	}
	unit := fmt.Sprintf("noctra-ui-rollback-%d", time.Now().UnixNano())
	args := []string{"--quiet", "--collect", "--unit", unit, "--on-active=25s",
		exe, "rollback-check", "--binary", exe, "--backup", backup, "--health", health}
	if statusFile != "" {
		args = append(args, "--status-file", statusFile)
	}
	if runID != "" {
		args = append(args, "--run-id", runID)
	}
	out, err := exec.Command(systemdRun, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemd-run rollback: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (s *Server) installPanelUpdate(ctx context.Context, release *panelRelease, runID string) (string, error) {
	channel := s.panelChannel()
	version := normalizePanelVersion(release.TagName)
	if channel == "beta" {
		if version != "beta" {
			return "", fmt.Errorf("no beta panel release")
		}
	} else if !s.stableUpdateAvailable(version) {
		return "", fmt.Errorf("no newer panel version")
	}
	assetName, err := panelAssetName()
	if err != nil {
		return "", err
	}
	asset, ok := findPanelAsset(release, assetName)
	if !ok {
		return "", fmt.Errorf("release %s has no asset %s", version, assetName)
	}
	shaAsset, ok := findPanelAsset(release, assetName+".sha256")
	if !ok {
		return "", fmt.Errorf("release %s has no SHA256 for %s", version, assetName)
	}
	archive, err := fetchPanelBytes(ctx, asset.BrowserDownloadURL, panelUpdateMaxAssetSize)
	if err != nil {
		return "", err
	}
	checksum, err := fetchPanelBytes(ctx, shaAsset.BrowserDownloadURL, 16<<10)
	if err != nil {
		return "", err
	}
	if err := verifyPanelSHA(archive, checksum); err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	if exe, err = filepath.Abs(exe); err != nil {
		return "", err
	}
	temp, err := extractPanelBinary(archive, filepath.Dir(exe))
	if err != nil {
		return "", err
	}
	defer os.Remove(temp)
	backup := exe + ".bak"
	if err := copyPanelFile(exe, backup); err != nil {
		return "", fmt.Errorf("backup current binary: %w", err)
	}
	if err := scheduleRollbackCheck(exe, backup, s.panelHealthURL(), s.updateStatusPath(), runID); err != nil {
		return "", fmt.Errorf("schedule health rollback: %w", err)
	}
	if err := os.Rename(temp, exe); err != nil {
		return "", fmt.Errorf("replace binary: %w", err)
	}
	if channel == "beta" {
		_ = s.st.SetSetting("panel_beta_installed_fingerprint", panelReleaseFingerprint(release))
	}
	if err := schedulePanelRestart(); err != nil {
		return "", fmt.Errorf("binary installed, restart failed: %w", err)
	}
	return version, nil
}

func (s *Server) checkMitaUpdates(ctx context.Context, force bool) error {
	if s.cfg.Demo || !s.mita.Available() {
		return nil
	}
	if !force {
		if last, ok, _ := s.st.GetSetting("mita_update_checked_at"); ok && last != "" {
			if t, err := time.Parse(time.RFC3339, last); err == nil && time.Since(t) < mitaUpdateAutoInterval {
				if versions, versionsOK, _ := s.st.GetSetting("mita_versions"); versionsOK && strings.TrimSpace(versions) != "" {
					return nil
				}
			}
		}
	}
	var latest string
	releases, err := s.fetchMitaReleases(ctx)
	if err == nil && len(releases) > 0 {
		versions := make([]string, 0, len(releases))
		for _, release := range releases {
			versions = append(versions, strings.TrimPrefix(release.TagName, "v"))
		}
		latest = versions[0]
		if encoded, marshalErr := json.Marshal(versions); marshalErr == nil {
			_ = s.st.SetSetting("mita_versions", string(encoded))
		}
	} else {
		latest, err = s.fetchLatestMitaVersion(ctx)
		if err != nil {
			return err
		}
	}
	_ = s.st.SetSetting("mita_latest_version", latest)
	if installed, _, _ := s.st.GetSetting(mitaInstalledVersionKey); latest != "" && installed != "" && versionNewer(latest, installed) {
		s.notifyMitaUpdate(latest)
	}
	_ = s.st.SetSetting("mita_update_checked_at", time.Now().UTC().Format(time.RFC3339))
	return nil
}

func (s *Server) mitaUpdateAvailable(installed string) bool {
	latest, _, _ := s.st.GetSetting("mita_latest_version")
	return latest != "" && installed != "" && versionNewer(latest, installed)
}

const mitaInstalledVersionKey = "mita_installed_version"

func (s *Server) rememberMitaVersion(version string) {
	if s.st == nil {
		return
	}
	version = strings.TrimSpace(version)
	current, _, _ := s.st.GetSetting(mitaInstalledVersionKey)
	if current != version {
		_ = s.st.SetSetting(mitaInstalledVersionKey, version)
	}
}

// updateAvailable is used by the shared top bar on every page. Panel state is
// kept in settings; the installed mita version is cached by loadOverview.
func (s *Server) updateAvailable() bool {
	if s.st == nil {
		return false
	}
	_, panel, _, _, _, _ := s.panelUpdateDetails()
	if panel {
		return true
	}
	latest, _, _ := s.st.GetSetting("mita_latest_version")
	installed, _, _ := s.st.GetSetting(mitaInstalledVersionKey)
	return latest != "" && installed != "" && versionNewer(latest, installed)
}

func (s *Server) checkAllUpdates(ctx context.Context, force bool) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = s.checkPanelUpdates(ctx, force)
	}()
	go func() {
		defer wg.Done()
		_ = s.checkMitaUpdates(ctx, force)
	}()
	wg.Wait()
}

func (s *Server) handleMitaCheck(w http.ResponseWriter, r *http.Request) {
	admin := adminFrom(r)
	actor := ""
	if admin != nil {
		actor = admin.Username
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := s.checkMitaUpdates(ctx, true); err != nil {
		_ = s.st.Audit(actor, "mita_check_update", err.Error(), s.clientIP(r))
		if wantsJSON(r) {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": panelCheckErrorMessage(s.lang(r), err)})
			return
		}
		http.Redirect(w, r, "/updates?e=panel.check_failed", http.StatusSeeOther)
		return
	}
	_ = s.st.Audit(actor, "mita_check_update", "", s.clientIP(r))
	installed, _ := s.mita.Version(ctx)
	latest, _, _ := s.st.GetSetting("mita_latest_version")
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"installed": installed,
			"latest":    latest,
			"available": s.mitaUpdateAvailable(installed),
		})
		return
	}
	http.Redirect(w, r, "/updates?m=panel.check_done", http.StatusSeeOther)
}

func (s *Server) handlePanelCheck(w http.ResponseWriter, r *http.Request) {
	admin := adminFrom(r)
	actor := ""
	if admin != nil {
		actor = admin.Username
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := s.checkPanelUpdates(ctx, true); err != nil {
		_ = s.st.Audit(actor, "panel_check_update", err.Error(), s.clientIP(r))
		if wantsJSON(r) {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": panelCheckErrorMessage(s.lang(r), err)})
			return
		}
		http.Redirect(w, r, "/?e=panel.check_failed", http.StatusSeeOther)
		return
	}
	_ = s.st.Audit(actor, "panel_check_update", "", s.clientIP(r))
	if wantsJSON(r) {
		latest, available, checked, channel, body, name := s.panelUpdateDetails()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"current":   normalizePanelVersion(s.cfg.Version),
			"latest":    latest,
			"available": available,
			"checked":   checked,
			"channel":   channel,
			"commit":    panelReleaseCommit(&panelRelease{Body: body}),
			"name":      name,
			"hasNotes":  strings.TrimSpace(body) != "",
		})
		return
	}
	http.Redirect(w, r, "/?m=panel.check_done", http.StatusSeeOther)
}

var (
	errPanelUpdateUnsupported = errors.New("panel update is not supported on this host")
	errPanelUpdateInProgress  = errors.New("panel update is already in progress")
	errPanelUpdateNone        = errors.New("no panel update available")
)

// performPanelUpdate runs the panel self-update flow outside an HTTP request.
// It is shared by the Telegram admin bot; the HTTP handler keeps its own
// request-oriented error rendering. Returns the installed version and whether
// the pre-update backup failed.
func (s *Server) performPanelUpdate(ctx context.Context, actor, ip string) (string, bool, error) {
	if !s.panelUpdateSupported() {
		return "", false, errPanelUpdateUnsupported
	}
	s.updateMu.Lock()
	if s.updating {
		s.updateMu.Unlock()
		return "", false, errPanelUpdateInProgress
	}
	s.updating = true
	s.updateMu.Unlock()
	defer func() {
		s.updateMu.Lock()
		s.updating = false
		s.updateMu.Unlock()
	}()
	release, err := s.fetchLatestPanelRelease(ctx)
	if err != nil {
		_ = s.st.Audit(actor, "panel_update", err.Error(), ip)
		return "", false, err
	}
	if _, available, _, _, _, _ := s.panelUpdateDetails(); !available {
		return "", false, errPanelUpdateNone
	}
	runID, err := s.beginPanelUpdate()
	if err != nil {
		_ = s.st.Audit(actor, "panel_update", "status file: "+err.Error(), ip)
		return "", false, err
	}
	backupWarning := false
	if s.setting("backup_preupdate", "on") == "on" {
		if file, backupErr := s.createDataBackup(backup.TypePreUpdate); backupErr != nil {
			backupWarning = true
			_ = s.st.Audit(actor, "backup_preupdate_failed", backupErr.Error(), ip)
			_ = s.st.SetSetting("backup_last_status", "pre-update error: "+backupErr.Error())
		} else {
			_ = s.st.Audit(actor, "backup_preupdate", file.Name, ip)
			_ = s.st.SetSetting("backup_last_status", "ok: "+file.Name)
		}
	}
	version, err := s.installPanelUpdate(ctx, release, runID)
	if err != nil {
		s.finishPanelUpdate(runID, update.StateFailed, err.Error())
		_ = s.st.Audit(actor, "panel_update", err.Error(), ip)
		return "", backupWarning, err
	}
	_ = s.st.Audit(actor, "panel_update", "v"+version, ip)
	return version, backupWarning, nil
}

func (s *Server) handlePanelInstall(w http.ResponseWriter, r *http.Request) {
	admin := adminFrom(r)
	actor := ""
	if admin != nil {
		actor = admin.Username
	}
	if !s.panelUpdateSupported() {
		s.panelUpdateError(w, r, T(s.lang(r), "panel.update_unavailable"))
		return
	}
	if s.cascadeUpdateNeedsConfirmation(r) {
		s.panelUpdateError(w, r, T(s.lang(r), "updates.cascade_confirm_required"))
		return
	}
	s.updateMu.Lock()
	if s.updating {
		s.updateMu.Unlock()
		s.panelUpdateError(w, r, T(s.lang(r), "panel.update_in_progress"))
		return
	}
	s.updating = true
	s.updateMu.Unlock()
	defer func() {
		s.updateMu.Lock()
		s.updating = false
		s.updateMu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	release, err := s.fetchLatestPanelRelease(ctx)
	if err != nil {
		_ = s.st.Audit(actor, "panel_update", err.Error(), s.clientIP(r))
		s.panelUpdateError(w, r, T(s.lang(r), "panel.update_failed"))
		return
	}
	if _, available, _, _, _, _ := s.panelUpdateDetails(); !available {
		s.panelUpdateError(w, r, T(s.lang(r), "panel.update_none"))
		return
	}
	runID, err := s.beginPanelUpdate()
	if err != nil {
		_ = s.st.Audit(actor, "panel_update", "status file: "+err.Error(), s.clientIP(r))
		s.panelUpdateError(w, r, T(s.lang(r), "panel.update_failed"))
		return
	}
	backupWarning := false
	if s.setting("backup_preupdate", "on") == "on" {
		if file, backupErr := s.createDataBackup(backup.TypePreUpdate); backupErr != nil {
			backupWarning = true
			_ = s.st.Audit(actor, "backup_preupdate_failed", backupErr.Error(), s.clientIP(r))
			_ = s.st.SetSetting("backup_last_status", "pre-update error: "+backupErr.Error())
		} else {
			_ = s.st.Audit(actor, "backup_preupdate", file.Name, s.clientIP(r))
			_ = s.st.SetSetting("backup_last_status", "ok: "+file.Name)
		}
	}
	version, err := s.installPanelUpdate(ctx, release, runID)
	if err != nil {
		s.finishPanelUpdate(runID, update.StateFailed, err.Error())
		_ = s.st.Audit(actor, "panel_update", err.Error(), s.clientIP(r))
		s.panelUpdateError(w, r, T(s.lang(r), "panel.update_failed"))
		return
	}
	_ = s.st.Audit(actor, "panel_update", "v"+version, s.clientIP(r))
	s.panelUpdateSuccess(w, r, runID, version, backupWarning)
}

func (s *Server) handleWhatsNew(w http.ResponseWriter, r *http.Request) {
	latest, available, checked, channel, body, name := s.panelUpdateDetails()
	notes := s.panelNotesFor(latest)
	if notes == "" {
		notes = strings.TrimSpace(body)
	}
	commit := panelReleaseCommit(&panelRelease{Body: body})
	s.render(w, r, "whatsnew", pageData{
		Title: T(s.lang(r), "updates.whats_new"), Active: "dashboard",
		Data: &whatsNewData{Title: whatsNewTitle(name, latest, channel, commit), Version: latest, Available: available, Checked: checked, Channel: channel, Body: notes, Name: name, URL: s.setting("panel_latest_url", ""), CommitURL: s.setting("panel_latest_commit_url", "")},
	})
}

type whatsNewData struct {
	Title     string
	Version   string
	Available bool
	Checked   string
	Channel   string
	Body      string
	Name      string
	URL       string
	CommitURL string
}

func whatsNewTitle(name, version, channel, commit string) string {
	name = strings.TrimSpace(name)
	version = strings.TrimSpace(version)
	if channel == "beta" {
		label := name
		if label == "" {
			label = "Noctra UI Beta"
		}
		if commit != "" {
			if len(commit) > 8 {
				commit = commit[:8]
			}
			return label + " · " + commit
		}
		return label
	}
	if version == "" {
		return name
	}
	label := "v" + version
	if name == "" {
		return label
	}
	if strings.Contains(strings.ToLower(name), strings.ToLower(version)) {
		return name
	}
	return name + " " + label
}
