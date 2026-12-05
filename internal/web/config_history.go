package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

const configHistoryKeep = 30

type configHistoryPageData struct {
	Versions []store.ConfigVersion
}

type configVersionPageData struct {
	Version *store.ConfigVersion
	Current string
	Diff    []configDiffLine
}

type configDiffLine struct {
	Kind string
	Text string
}

func (s *Server) recordConfigVersion(actor, action, previous, current, summary string) {
	if strings.TrimSpace(previous) == strings.TrimSpace(current) {
		return
	}
	if err := s.st.AddConfigVersion(actor, action, previous, current, summary); err == nil {
		_ = s.st.PruneConfigVersions(configHistoryKeep)
	}
}

func (s *Server) handleConfigHistory(w http.ResponseWriter, r *http.Request) {
	versions, err := s.st.ListConfigVersions(configHistoryKeep)
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	s.render(w, r, "config_history", pageData{
		Title: T(s.lang(r), "history.title"), Active: "server",
		Data: &configHistoryPageData{Versions: versions},
	})
}

func (s *Server) handleConfigVersionPage(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	v, err := s.st.ConfigVersionByID(id)
	if err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	if v == nil {
		http.NotFound(w, r)
		return
	}
	current, _ := s.st.GetServerConfig()
	s.render(w, r, "config_version", pageData{
		Title: T(s.lang(r), "history.title"), Active: "server",
		Data: &configVersionPageData{Version: v, Current: current, Diff: buildConfigDiff(v.PreviousJSON, v.ConfigJSON)},
	})
}

func (s *Server) handleConfigRollback(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	v, err := s.st.ConfigVersionByID(id)
	if err != nil || v == nil {
		http.NotFound(w, r)
		return
	}
	current, _ := s.st.GetServerConfig()
	if err := s.st.SetServerConfig(v.ConfigJSON); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	actor := actorName(adminFrom(r))
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	applyErr := s.applyConfig(ctx)
	s.recordConfigVersion(actor, "rollback", current, v.ConfigJSON, fmt.Sprintf("rollback to #%d", v.ID))
	_ = s.st.Audit(actor, "server_config_rollback", fmt.Sprintf("#%d", v.ID), s.clientIP(r))
	if applyErr != nil {
		http.Redirect(w, r, "/server/history?e=history.rollback_apply_failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/server/history?m=history.rolled_back", http.StatusSeeOther)
}

func buildConfigDiff(before, after string) []configDiffLine {
	a := strings.Split(strings.TrimSpace(before), "\n")
	b := strings.Split(strings.TrimSpace(after), "\n")
	if len(a) == 1 && a[0] == "" {
		a = nil
	}
	if len(b) == 1 && b[0] == "" {
		b = nil
	}
	// Simple LCS line diff, good enough for the relatively small mita config.
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	out := make([]configDiffLine, 0)
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			out = append(out, configDiffLine{Kind: "same", Text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			out = append(out, configDiffLine{Kind: "del", Text: a[i]})
			i++
		default:
			out = append(out, configDiffLine{Kind: "add", Text: b[j]})
			j++
		}
	}
	for ; i < len(a); i++ {
		out = append(out, configDiffLine{Kind: "del", Text: a[i]})
	}
	for ; j < len(b); j++ {
		out = append(out, configDiffLine{Kind: "add", Text: b[j]})
	}
	return out
}
