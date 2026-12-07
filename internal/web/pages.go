package web

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/sysmon"
)

type dashboardData struct {
	Overview             *overviewData
	System               *sysmon.Snapshot
	History              []sysmon.Point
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
	if !s.cfg.Demo {
		// Refresh the cached update information when entering the panel. The
		// non-forced checks are rate-limited by the per-component intervals.
		checkCtx, checkCancel := context.WithTimeout(ctx, 12*time.Second)
		s.checkAllUpdates(checkCtx, false)
		checkCancel()
	}
	overview := s.loadOverview(ctx, lang)
	sampler := s.systemSampler()
	system := sampler.Current()
	history := sampler.History()
	latestPanel, panelUpdate, panelChecked, panelChannel, panelBody, panelName := s.panelUpdateDetails()
	latestCommit := panelReleaseCommit(&panelRelease{Body: panelBody})
	mitaLatest, _, _ := s.st.GetSetting("mita_latest_version")
	mitaUpdate := s.mitaUpdateAvailable(overview.Version)
	s.render(w, r, "dashboard", pageData{
		Title: T(lang, "dash.title"), Active: "dashboard",
		Data: &dashboardData{
			Overview:             overview,
			System:               &system,
			History:              history,
			PanelVersion:         normalizePanelVersion(s.cfg.Version),
			PanelLatest:          latestPanel,
			PanelLatestCommit:    latestCommit,
			PanelUpdateAvailable: panelUpdate,
			PanelChecked:         panelChecked != "",
			PanelCanUpdate:       s.panelUpdateSupported(),
			PanelChannel:         panelChannel,
			PanelName:            panelName,
			PanelHasNotes:        s.panelNotesFor(latestPanel) != "",
			MitaLatest:           mitaLatest,
			MitaUpdateAvailable:  mitaUpdate,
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
	Guard *userGuardView
}

// userGuardView is the read-only guard summary shown on the user page. IPs
// are hashed at rest, so only counts and the suspension deadline are exposed.
type userGuardView struct {
	Summary   string
	Suspended string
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
	pd := &userPageData{View: view, Links: links}
	if s.subguardEnabled() {
		lang := s.lang(r)
		hours := int(s.subguardWindow().Hours())
		count, _ := s.st.CountSubAccessForUser(view.User.ID, time.Now().Add(-s.subguardWindow()))
		g := &userGuardView{Summary: fmt.Sprintf(T(lang, "guard.user_line"), hours, count, s.subguardLimit())}
		if st, _ := s.st.GuardStateByUser(view.User.ID); st != nil {
			if until, err := time.Parse(time.RFC3339, st.SuspendedUntil); err == nil {
				g.Suspended = fmt.Sprintf(T(lang, "guard.user_suspended"), until.Local().Format("02.01 15:04"))
			}
		}
		pd.Guard = g
	}
	s.render(w, r, "user", pageData{
		Title: view.User.Username, Active: "users",
		Data: pd,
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
