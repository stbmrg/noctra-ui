package web

import (
	"html/template"
	"log"
	"net/http"

	"github.com/stbmrg/noctra-ui/internal/store"
)

type pageData struct {
	Title           string
	Subtitle        string
	PanelTitle      string
	Active          string
	Path            string
	Lang            string
	Theme           string
	Translate       func(string) string
	Admin           *store.Admin
	CSRF            string
	Flash           string
	Error           string
	Warning         string
	Login           bool
	Demo            bool
	Version         string
	UpdateAvailable bool
	Data            any
}

// T is a method so templates can call it with an argument.
func (p pageData) T(key string) string {
	if p.Translate == nil {
		return key
	}
	return p.Translate(key)
}

// buildTemplates parses every page together with the shared layout.
func buildTemplates(funcs template.FuncMap, pages []string) map[string]*template.Template {
	out := make(map[string]*template.Template, len(pages))
	for _, p := range pages {
		out[p] = template.Must(template.New("layout").Funcs(funcs).ParseFS(
			templatesFS, "templates/layout.html", "templates/"+p+".html"))
	}
	return out
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, data pageData) {
	lang := s.lang(r)
	if data.Translate == nil {
		data.Translate = Translator(lang)
	}
	data.Lang = lang
	data.Theme = s.theme(r)
	data.Path = r.URL.RequestURI()
	if admin := adminFrom(r); admin != nil && data.Admin == nil {
		data.Admin = admin
	}
	if sess := sessionFrom(r); sess != nil {
		data.CSRF = sess.CSRF
	}
	if data.Flash == "" && data.Error == "" {
		data.Flash, data.Error = s.flash(r)
	}
	if w := r.URL.Query().Get("w"); w != "" {
		data.Warning = T(lang, w)
	}
	data.Demo = s.cfg.Demo
	data.Version = s.cfg.Version
	data.PanelTitle = s.setting("panel_title", "Noctra UI")
	data.UpdateAvailable = s.updateAvailable()
	if data.Title == "" {
		data.Title = data.T("app.title")
	}
	tpl, ok := s.pages[page]
	if !ok {
		log.Printf("render: unknown page %q", page)
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tpl.ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("render %s: %v", page, err)
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
	}
}
