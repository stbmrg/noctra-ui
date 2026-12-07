package web

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// LocalHandler is a deliberately small listener for localhost-only probes.
// It is not mounted on the public panel handler.
func (s *Server) LocalHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		s.writeMetrics(w, s.monitoringSnapshot(ctx))
	})
	mux.HandleFunc("GET /api/monitoring", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(s.monitoringSnapshot(ctx))
	})
	return mux
}
