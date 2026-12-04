package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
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

// checkMitaUpdates runs at most once a week and stores the latest known release.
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
