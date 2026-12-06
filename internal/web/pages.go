package web

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type dashboardData struct {
	Overview             *overviewData
	Users                []*userView
	Recent               []store.AuditEntry
	PanelVersion         string
	PanelLatest          string
	PanelLatestCommit    string
	PanelUpdateAvailable bool
	PanelChecked         bool
	PanelCanUpdate       bool
	PanelChannel         string
	PanelName            string
	PanelHasNotes        bool
	MitaLatest           string
	MitaUpdateAvailable  bool
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	lang := s.lang(r)
	views, _ := s.userViews(ctx)
	sort.Slice(views, func(i, j int) bool { return views[i].Traffic1d > views[j].Traffic1d })
	if len(views) > 5 {
		views = views[:5]
	}
	audit, _ := s.st.RecentAudit(8)
	if !s.cfg.Demo {
		// Refresh the cached update information when entering the panel. The
		// non-forced checks are rate-limited by the per-component intervals.
		checkCtx, checkCancel := context.WithTimeout(ctx, 12*time.Second)
		s.checkAllUpdates(checkCtx, false)
		checkCancel()
	}
	overview := s.loadOverview(ctx, lang)
	latestPanel, panelUpdate, panelChecked, panelChannel, panelBody, panelName := s.panelUpdateDetails()
	latestCommit := panelReleaseCommit(&panelRelease{Body: panelBody})
	mitaLatest, _, _ := s.st.GetSetting("mita_latest_version")
	s.render(w, r, "dashboard", pageData{
		Title: T(lang, "dash.title"), Active: "dashboard",
		Data: &dashboardData{
			Overview:             overview,
			Users:                views,
			Recent:               audit,
			PanelVersion:         normalizePanelVersion(s.cfg.Version),
			PanelLatest:          latestPanel,
			PanelLatestCommit:    latestCommit,
			PanelUpdateAvailable: panelUpdate,
			PanelChecked:         panelChecked != "",
			PanelCanUpdate:       s.panelUpdateSupported(),
			PanelChannel:         panelChannel,
			PanelName:            panelName,
			PanelHasNotes:        strings.TrimSpace(panelBody) != "",
			MitaLatest:           mitaLatest,
			MitaUpdateAvailable:  s.mitaUpdateAvailable(overview.Version),
		},
	})
}

type usersPageData struct {
	Users    []*userView
	Query    string
	Tag      string
	AllTags  []string
	Page     int
	Pages    int
	Total    int
	PageSize int
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	lang := s.lang(r)
	views, err := s.userViews(ctx)
	if err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	tag := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tag")))
	tagSet := make(map[string]bool)
	filtered := make([]*userView, 0, len(views))
	for _, v := range views {
		tags := splitTags(v.User.Tags)
		for _, t := range tags {
			tagSet[strings.ToLower(t)] = true
		}
		if q != "" && !strings.Contains(strings.ToLower(v.User.Username), q) &&
			!strings.Contains(strings.ToLower(v.User.Note), q) &&
			!strings.Contains(strings.ToLower(v.User.Tags), q) {
			continue
		}
		if tag != "" {
			found := false
			for _, t := range tags {
				if strings.EqualFold(t, tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		filtered = append(filtered, v)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].User.Username < filtered[j].User.Username })
	total := len(filtered)
	pageSize := 50
	pages := (total + pageSize - 1) / pageSize
	if pages < 1 {
		pages = 1
	}
	page := parseIntDefault(r.URL.Query().Get("page"), 1)
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	start := (page - 1) * pageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	filtered = filtered[start:end]
	allTags := make([]string, 0, len(tagSet))
	for t := range tagSet {
		allTags = append(allTags, t)
	}
	sort.Strings(allTags)
	s.render(w, r, "users", pageData{
		Title: T(lang, "users.title"), Active: "users",
		Data: &usersPageData{
			Users: filtered, Query: r.URL.Query().Get("q"), Tag: tag, AllTags: allTags,
			Page: page, Pages: pages, Total: total, PageSize: pageSize,
		},
	})
}

type userPageData struct {
	View  *userView
	Links linkSet
}

func (s *Server) handleUserPage(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	views, err := s.userViews(ctx)
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	var view *userView
	for _, v := range views {
		if v.User.ID == id {
			view = v
			break
		}
	}
	if view == nil {
		http.NotFound(w, r)
		return
	}
	links, err := s.buildLinks(r, view)
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	s.render(w, r, "user", pageData{
		Title: view.User.Username, Active: "users",
		Data: &userPageData{View: view, Links: links},
	})
}

type connectionsPageData struct {
	Connections []mita.Connection
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	lang := s.lang(r)
	conns, err := s.mita.GetConnections(ctx)
	if err != nil {
		conns = nil
	}
	s.render(w, r, "connections", pageData{
		Title: T(lang, "conn.title"), Active: "connections",
		Data: &connectionsPageData{Connections: conns},
	})
}
