package web

import (
	"context"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/backup"
	"github.com/stbmrg/noctra-ui/internal/mita"
)

func autoUpdateDue(mode, last string, now time.Time) bool {
	if mode != "daily" && mode != "weekly" {
		return false
	}
	if t, err := time.Parse(time.RFC3339, last); err == nil {
		if mode == "daily" && t.In(now.Location()).Format("2006-01-02") == now.Format("2006-01-02") {
			return false
		}
		if mode == "weekly" && now.Sub(t) < 7*24*time.Hour {
			return false
		}
	}
	return true
}

func (s *Server) autoUpdateTimeReached(now time.Time) bool {
	raw := s.setting("auto_update_time", "04:00")
	t, err := time.Parse("15:04", raw)
	if err != nil {
		return now.Hour() >= 4
	}
	return now.Hour() > t.Hour() || (now.Hour() == t.Hour() && now.Minute() >= t.Minute())
}

func (s *Server) stableUpdateAvailable(latest string) bool {
	if !panelTagRE.MatchString(latest) {
		return false
	}
	installed := normalizePanelVersion(s.cfg.Version)
	base := strings.SplitN(installed, "-", 2)[0]
	if versionNewer(latest, base) {
		return true
	}
	return (strings.Contains(installed, "-beta") || strings.Contains(installed, "-dev")) && latest == base
}

func (s *Server) releaseAvailable(release *panelRelease) bool {
	if s.panelChannel() == "beta" {
		if panelVersionHasCommit(s.cfg.Version, panelReleaseCommit(release)) {
			return false
		}
		fingerprint, _, _ := s.st.GetSetting("panel_beta_installed_fingerprint")
		return panelReleaseFingerprint(release) != fingerprint
	}
	return s.stableUpdateAvailable(normalizePanelVersion(release.TagName))
}

func (s *Server) runAutoUpdates(ctx context.Context) {
	if s.cfg.Demo {
		return
	}
	now := time.Now()
	if !s.autoUpdateTimeReached(now) {
		return
	}
	active := s.activeCascades()
	if len(active) > 0 {
		panelMode := s.setting("auto_panel_update", "off")
		lastPanel, _, _ := s.st.GetSetting("auto_update_last_panel")
		mitaMode := s.setting("auto_mita_update", "off")
		lastMita, _, _ := s.st.GetSetting("auto_update_last_mita")
		panelDue := autoUpdateDue(panelMode, lastPanel, now)
		mitaDue := autoUpdateDue(mitaMode, lastMita, now)
		if panelDue || mitaDue {
			nowStr := now.UTC().Format(time.RFC3339)
			if panelDue {
				_ = s.st.SetSetting("auto_update_last_panel", nowStr)
			}
			if mitaDue {
				_ = s.st.SetSetting("auto_update_last_mita", nowStr)
			}
			_ = s.st.SetSetting("auto_update_cascade_skipped_at", nowStr)
			_ = s.st.Audit("system", "auto_update_skipped_cascade", cascadeNames(active), "")
		}
		return
	}
	panelMode := s.setting("auto_panel_update", "off")
	lastPanel, _, _ := s.st.GetSetting("auto_update_last_panel")
	if autoUpdateDue(panelMode, lastPanel, now) && s.panelUpdateSupported() {
		s.updateMu.Lock()
		if s.updating {
			s.updateMu.Unlock()
		} else {
			s.updating = true
			s.updateMu.Unlock()
			go s.autoPanelUpdate()
		}
	}
	mitaMode := s.setting("auto_mita_update", "off")
	lastMita, _, _ := s.st.GetSetting("auto_update_last_mita")
	if autoUpdateDue(mitaMode, lastMita, now) && s.mita.Available() {
		_ = s.st.SetSetting("auto_update_last_mita", now.UTC().Format(time.RFC3339))
		go s.autoMitaUpdate()
	}
}

func (s *Server) autoPanelUpdate() {
	defer func() {
		s.updateMu.Lock()
		s.updating = false
		s.updateMu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	release, err := s.fetchLatestPanelRelease(ctx)
	if err != nil {
		_ = s.st.SetSetting("auto_update_last_panel", time.Now().UTC().Format(time.RFC3339))
		_ = s.st.Audit("system", "panel_auto_update_failed", err.Error(), "")
		return
	}
	if !s.releaseAvailable(release) {
		_ = s.st.SetSetting("auto_update_last_panel", time.Now().UTC().Format(time.RFC3339))
		return
	}
	runID, err := s.beginPanelUpdate()
	if err != nil {
		_ = s.st.SetSetting("auto_update_last_panel", time.Now().UTC().Format(time.RFC3339))
		_ = s.st.Audit("system", "panel_auto_update_failed", "status file: "+err.Error(), "")
		return
	}
	if _, err := s.createDataBackup(backup.TypePreUpdate); err != nil {
		s.finishPanelUpdate(runID, "failed", "pre-update backup: "+err.Error())
		_ = s.st.SetSetting("auto_update_last_panel", time.Now().UTC().Format(time.RFC3339))
		_ = s.st.Audit("system", "panel_auto_update_failed", "pre-update backup: "+err.Error(), "")
		return
	}
	version, err := s.installPanelUpdate(ctx, release, runID)
	if err != nil {
		s.finishPanelUpdate(runID, "failed", err.Error())
		_ = s.st.SetSetting("auto_update_last_panel", time.Now().UTC().Format(time.RFC3339))
		_ = s.st.Audit("system", "panel_auto_update_failed", err.Error(), "")
		return
	}
	_ = s.st.SetSetting("auto_update_last_panel", time.Now().UTC().Format(time.RFC3339))
	_ = s.st.Audit("system", "panel_auto_update", version, "")
}

func (s *Server) autoMitaUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	if err := mita.InstallMita(ctx, mita.InstallOptions{Version: s.setting("mita_latest_version", ""), Log: func(string, ...any) {}}); err != nil {
		_ = s.st.SetSetting("auto_update_last_mita", time.Now().UTC().Format(time.RFC3339))
		_ = s.st.Audit("system", "mita_auto_update_failed", err.Error(), "")
		return
	}
	_ = s.applyConfig(ctx)
	_ = s.st.SetSetting("auto_update_last_mita", time.Now().UTC().Format(time.RFC3339))
	_ = s.st.Audit("system", "mita_auto_update", "", "")
}
