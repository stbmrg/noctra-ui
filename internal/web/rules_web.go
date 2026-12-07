package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/rules"
)

func (s *Server) rulesBaseURL(r *http.Request) string {
	return strings.TrimRight(s.baseURL(r), "/") + "/" + s.subBasePath() + "/rules"
}

func (s *Server) handleRuleAsset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" || strings.Contains(name, "/") || strings.Contains(name, "\\") {
		http.NotFound(w, r)
		return
	}
	key, ext, ok := strings.Cut(name, ".")
	if !ok || (ext != "mrs" && ext != "srs") {
		http.NotFound(w, r)
		return
	}
	source, ok := rules.SourceByKey(key)
	if !ok || !source.Mirror || !s.rules.Has(key, ext) {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.rules.Root(), filepath.Base(name))
	b, err := os.ReadFile(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("ETag", `"`+key+"-"+ext+`"`)
	_, _ = w.Write(b)
}
