package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type mitaVersionOption struct {
	Value    string
	Label    string
	Selected bool
}

type updatesPageData struct {
	Overview             *overviewData
	PanelVersion         string
	PanelLatest          string
	PanelLatestCommit    string
	PanelUpdateAvailable bool
	PanelChecked         bool
	PanelCanUpdate       bool
	PanelChannel         string
	PanelHasNotes        bool
	MitaInstalled        string
	MitaLatest           string
	MitaUpdateAvailable  bool
	MitaUpdateChecked    string
	MitaVersions         []mitaVersionOption
	MitaCanInstall       bool
	AutoPanel            string
	AutoMita             string
	AutoTime             string
	AutoLastPanel        string
	AutoLastMita         string
	CascadeActive        bool
	CascadeNames         string
	CascadeCount         int
	AutoCascadeSkippedAt string
	JobID                string
}

func (s *Server) mitaVersionOptions(lang, installed, latest string, updateAvailable bool) []mitaVersionOption {
	installed = strings.TrimPrefix(strings.TrimSpace(installed), "v")
	latest = strings.TrimPrefix(strings.TrimSpace(latest), "v")
	var listed []string
	if raw, ok, _ := s.st.GetSetting("mita_versions"); ok && strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &listed)
	}
	selected := "latest"
	if !updateAvailable && installed != "" {
		selected = installed
		if installed == latest {
			selected = "latest"
		}
	}
	latestLabel := T(lang, "updates.latest_version")
	if latest != "" {
		latestLabel += " · " + latest
	}
	if installed != "" && installed == latest {
		latestLabel += " " + T(lang, "updates.installed_marker")
	}
	options := []mitaVersionOption{{Value: "latest", Label: latestLabel, Selected: selected == "latest"}}
	seen := map[string]bool{"latest": true}
	if latest != "" {
		seen[latest] = true
	}
	for _, raw := range listed {
		version := strings.TrimPrefix(strings.TrimSpace(raw), "v")
		if version == "" || seen[version] {
			continue
		}
		seen[version] = true
		label := version
		if version == installed {
			label += " " + T(lang, "updates.installed_marker")
		}
		options = append(options, mitaVersionOption{Value: version, Label: label, Selected: selected == version})
	}
	if installed != "" && !seen[installed] {
		options = append(options, mitaVersionOption{
			Value: installed, Label: installed + " " + T(lang, "updates.installed_marker"), Selected: selected == installed,
		})
	}
	return options
}

func (s *Server) handleUpdatesPage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	lang := s.lang(r)
	force := r.URL.Query().Get("check") == "1"
	if !s.cfg.Demo {
		s.checkAllUpdates(ctx, force)
	}
	overview := s.loadOverview(ctx, lang)
	latestPanel, panelUpdate, panelChecked, panelChannel, panelBody, _ := s.panelUpdateDetails()
	latestCommit := panelReleaseCommit(&panelRelease{Body: panelBody})
	mitaLatest, _, _ := s.st.GetSetting("mita_latest_version")
	mitaChecked, _, _ := s.st.GetSetting("mita_update_checked_at")
	mitaUpdate := s.mitaUpdateAvailable(overview.Version)
	activeCascades := s.activeCascades()
	s.render(w, r, "updates", pageData{
		Title: T(lang, "updates.title"), Subtitle: T(lang, "updates.subtitle"), Active: "updates",
		Data: &updatesPageData{
			Overview:             overview,
			PanelVersion:         normalizePanelVersion(s.cfg.Version),
			PanelLatest:          latestPanel,
			PanelLatestCommit:    latestCommit,
			PanelUpdateAvailable: panelUpdate,
			PanelChecked:         panelChecked != "",
			PanelCanUpdate:       s.panelUpdateSupported(),
			PanelChannel:         panelChannel,
			PanelHasNotes:        s.panelNotesFor(latestPanel) != "",
			MitaInstalled:        overview.Version,
			MitaLatest:           mitaLatest,
			MitaUpdateAvailable:  mitaUpdate,
			MitaUpdateChecked:    mitaChecked,
			MitaVersions:         s.mitaVersionOptions(lang, overview.Version, mitaLatest, mitaUpdate),
			MitaCanInstall:       mitaUpdate,
			AutoPanel:            s.setting("auto_panel_update", "off"),
			AutoMita:             s.setting("auto_mita_update", "off"),
			AutoTime:             s.setting("auto_update_time", "04:00"),
			AutoLastPanel:        s.setting("auto_update_last_panel", ""),
			AutoLastMita:         s.setting("auto_update_last_mita", ""),
			CascadeActive:        len(activeCascades) > 0,
			CascadeNames:         cascadeNames(activeCascades),
			CascadeCount:         len(activeCascades),
			AutoCascadeSkippedAt: s.setting("auto_update_cascade_skipped_at", ""),
			JobID:                s.visibleJobID(r.URL.Query().Get("job")),
		},
	})
}
