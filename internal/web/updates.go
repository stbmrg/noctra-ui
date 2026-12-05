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
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/backup"
)

const mitaLatestReleaseURL = "https://api.github.com/repos/enfein/mieru/releases/latest"

type mitaRelease struct {
	TagName string `json:"tag_name"`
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

func (s *Server) fetchLatestMitaVersion(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, mitaLatestReleaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "noctra-ui-update-check")
	resp, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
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
	panelUpdateMaxAssetSize  = 64 << 20
	panelUpdateMaxBinarySize = 96 << 20
)

var panelTagRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

type panelReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type panelRelease struct {
	TagName string              `json:"tag_name"`
	Assets  []panelReleaseAsset `json:"assets"`
}

func normalizePanelVersion(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func (s *Server) fetchLatestPanelRelease(ctx context.Context) (*panelRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, panelLatestReleaseURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "noctra-ui/"+normalizePanelVersion(s.cfg.Version))
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned %s", resp.Status)
	}
	var release panelRelease
	if err := json.NewDecoder(resp.Body).Decode(&release); err != nil {
		return nil, err
	}
	release.TagName = normalizePanelVersion(release.TagName)
	if !panelTagRE.MatchString(release.TagName) {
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

func (s *Server) checkPanelUpdates(ctx context.Context, force bool) error {
	if s.cfg.Demo {
		return fmt.Errorf("panel updates are unavailable in demo mode")
	}
	if !force {
		if last, ok, _ := s.st.GetSetting("panel_update_checked_at"); ok && last != "" {
			if t, err := time.Parse(time.RFC3339, last); err == nil && time.Since(t) < 6*time.Hour {
				return nil
			}
		}
	}
	release, err := s.fetchLatestPanelRelease(ctx)
	if err != nil {
		return err
	}
	_ = s.st.SetSetting("panel_latest_version", release.TagName)
	_ = s.st.SetSetting("panel_update_checked_at", time.Now().UTC().Format(time.RFC3339))
	return nil
}

func (s *Server) panelUpdateInfo() (latest string, available bool, checked string) {
	latest, _, _ = s.st.GetSetting("panel_latest_version")
	checked, _, _ = s.st.GetSetting("panel_update_checked_at")
	latest = normalizePanelVersion(latest)
	if latest == "" || !panelTagRE.MatchString(latest) {
		return "", false, checked
	}
	return latest, versionNewer(latest, s.cfg.Version), checked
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

func (s *Server) installPanelUpdate(ctx context.Context, release *panelRelease) (string, error) {
	version := normalizePanelVersion(release.TagName)
	if !panelTagRE.MatchString(version) || !versionNewer(version, s.cfg.Version) {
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
	if err := os.Rename(temp, exe); err != nil {
		return "", fmt.Errorf("replace binary: %w", err)
	}
	if err := schedulePanelRestart(); err != nil {
		return "", fmt.Errorf("binary installed, restart failed: %w", err)
	}
	return version, nil
}

func (s *Server) checkMitaUpdates(ctx context.Context) {
	if s.cfg.Demo || !s.mita.Available() {
		return
	}
	if last, ok, _ := s.st.GetSetting("mita_update_checked_at"); ok && last != "" {
		if t, err := time.Parse(time.RFC3339, last); err == nil && time.Since(t) < 7*24*time.Hour {
			return
		}
	}
	latest, err := s.fetchLatestMitaVersion(ctx)
	if err != nil {
		return
	}
	_ = s.st.SetSetting("mita_latest_version", latest)
	_ = s.st.SetSetting("mita_update_checked_at", time.Now().UTC().Format(time.RFC3339))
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
		http.Redirect(w, r, "/?e=panel.check_failed", http.StatusSeeOther)
		return
	}
	_ = s.st.Audit(actor, "panel_check_update", "", s.clientIP(r))
	http.Redirect(w, r, "/?m=panel.check_done", http.StatusSeeOther)
}

func (s *Server) handlePanelInstall(w http.ResponseWriter, r *http.Request) {
	admin := adminFrom(r)
	actor := ""
	if admin != nil {
		actor = admin.Username
	}
	if !s.panelUpdateSupported() {
		http.Redirect(w, r, "/?e=panel.update_unavailable", http.StatusSeeOther)
		return
	}
	s.updateMu.Lock()
	if s.updating {
		s.updateMu.Unlock()
		http.Redirect(w, r, "/?e=panel.update_in_progress", http.StatusSeeOther)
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
		http.Redirect(w, r, "/?e=panel.update_failed", http.StatusSeeOther)
		return
	}
	if !versionNewer(normalizePanelVersion(release.TagName), s.cfg.Version) {
		http.Redirect(w, r, "/?m=panel.update_done", http.StatusSeeOther)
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
	version, err := s.installPanelUpdate(ctx, release)
	if err != nil {
		_ = s.st.Audit(actor, "panel_update", err.Error(), s.clientIP(r))
		http.Redirect(w, r, "/?e=panel.update_failed", http.StatusSeeOther)
		return
	}
	_ = s.st.Audit(actor, "panel_update", "v"+version, s.clientIP(r))
	target := "/?m=panel.update_started"
	if backupWarning {
		target += "&w=backup.preupdate_warning"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) mitaUpdateInfo() (latest string, available bool, checked string) {
	latest, _, _ = s.st.GetSetting("mita_latest_version")
	checked, _, _ = s.st.GetSetting("mita_update_checked_at")
	if latest == "" {
		return "", false, checked
	}
	installed := ""
	if s.mita.Available() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		installed, _ = s.mita.Version(ctx)
		cancel()
	}
	return latest, installed != "" && versionNewer(latest, installed), checked
}
