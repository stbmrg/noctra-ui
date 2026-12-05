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
	PanelUpdateAvailable bool
	PanelChecked         bool
	PanelCanUpdate       bool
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
	latestPanel, panelUpdate, panelChecked := s.panelUpdateInfo()
	s.render(w, r, "dashboard", pageData{
		Title: T(lang, "dash.title"), Active: "dashboard",
		Data: &dashboardData{
			Overview:             s.loadOverview(ctx, lang),
			Users:                views,
			Recent:               audit,
			PanelVersion:         normalizePanelVersion(s.cfg.Version),
			PanelLatest:          latestPanel,
			PanelUpdateAvailable: panelUpdate,
			PanelChecked:         panelChecked != "",
			PanelCanUpdate:       s.panelUpdateSupported(),
		},
	})
}

type usersPageData struct {
	Users []*userView
	Query string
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
	if q != "" {
		filtered := make([]*userView, 0, len(views))
		for _, v := range views {
			if strings.Contains(strings.ToLower(v.User.Username), q) || strings.Contains(strings.ToLower(v.User.Note), q) {
				filtered = append(filtered, v)
			}
		}
		views = filtered
	}
	sort.Slice(views, func(i, j int) bool { return views[i].User.Username < views[j].User.Username })
	s.render(w, r, "users", pageData{
		Title: T(lang, "users.title"), Active: "users",
		Data: &usersPageData{Users: views, Query: r.URL.Query().Get("q")},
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
