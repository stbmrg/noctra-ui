package web

import (
	"context"
	"net/http"
	"strings"
	"time"
)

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
	AutoPanel            string
	AutoMita             string
	AutoTime             string
	AutoLastPanel        string
	AutoLastMita         string
	JobID                string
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
			PanelHasNotes:        strings.TrimSpace(panelBody) != "",
			MitaInstalled:        overview.Version,
			MitaLatest:           mitaLatest,
			MitaUpdateAvailable:  s.mitaUpdateAvailable(overview.Version),
			MitaUpdateChecked:    mitaChecked,
			AutoPanel:            s.setting("auto_panel_update", "off"),
			AutoMita:             s.setting("auto_mita_update", "off"),
			AutoTime:             s.setting("auto_update_time", "04:00"),
			AutoLastPanel:        s.setting("auto_update_last_panel", ""),
			AutoLastMita:         s.setting("auto_update_last_mita", ""),
			JobID:                r.URL.Query().Get("job"),
		},
	})
}
