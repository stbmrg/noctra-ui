package web

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleAPIOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.loadOverview(ctx, s.lang(r)))
}

func (s *Server) handleAPISystem(w http.ResponseWriter, r *http.Request) {
	sampler := s.systemSampler()
	writeJSON(w, http.StatusOK, map[string]any{
		"current": sampler.Current(),
		"history": sampler.History(),
	})
}

func (s *Server) handleAPILinks(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	views, err := s.userViews(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	for _, v := range views {
		if v.User.ID == id {
			links, err := s.buildLinks(r, v)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, links)
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
}

func (s *Server) handleAPIJob(w http.ResponseWriter, r *http.Request) {
	job := s.jobs.get(r.PathValue("id"))
	if job == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

type trafficPoint struct {
	TS    int64 `json:"ts"`
	Bytes int64 `json:"bytes"`
}

func (s *Server) handleAPITraffic(w http.ResponseWriter, r *http.Request) {
	since := time.Now().Add(-30 * 24 * time.Hour).Unix()
	points, err := s.st.TrafficSeries(since)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	byTS := map[int64]int64{}
	for _, p := range points {
		byTS[p.TS] += p.Down + p.Up
	}
	keys := make([]int64, 0, len(byTS))
	for ts := range byTS {
		keys = append(keys, ts)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := make([]trafficPoint, 0, len(keys))
	for _, ts := range keys {
		out = append(out, trafficPoint{TS: ts, Bytes: byTS[ts]})
	}
	writeJSON(w, http.StatusOK, out)
}
