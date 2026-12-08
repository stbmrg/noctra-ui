package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/share"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type subPageData struct {
	User        *store.User
	Links       linkSet
	Traffic1d   int64
	Traffic30d  int64
	QuotaUsed   int64
	QuotaLimit  int64
	ServerCount int
	Disabled    bool
	Expired     bool
}

func (s *Server) subscriptionUser(r *http.Request) (*store.User, *userView) {
	token := r.PathValue("token")
	if token == "" {
		return nil, nil
	}
	u, err := s.st.UserByToken(token)
	if err != nil || u == nil {
		return nil, nil
	}
	pw, _ := cryptox.Decrypt(s.key, u.PasswordEnc)
	v := &userView{User: u, Password: pw}
	if u.ExpiresAt != "" {
		if t, err := time.Parse("2006-01-02", u.ExpiresAt); err == nil && time.Now().After(t.Add(24*time.Hour)) {
			v.Expired = true
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if list, err := s.mita.GetUsers(ctx); err == nil {
		for _, us := range list {
			if us.Username == u.Username {
				v.Traffic1d = us.Down1d + us.Up1d
				v.Traffic30d = us.Down30d + us.Up30d
				break
			}
		}
	}
	if u.QuotaDays > 0 && u.QuotaMB > 0 {
		v.QuotaLimit = int64(u.QuotaMB) * 1024 * 1024
	}
	s.recordSubAccess(r, u.ID)
	return u, v
}

func subscriptionHeaders(w http.ResponseWriter, v *userView) {
	upload := int64(0)
	download := v.Traffic30d
	total := v.QuotaLimit
	expire := int64(0)
	if v.User.ExpiresAt != "" {
		if t, err := time.Parse("2006-01-02", v.User.ExpiresAt); err == nil {
			expire = t.Add(24 * time.Hour).Unix()
		}
	}
	w.Header().Set("Subscription-Userinfo", fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d", upload, download, total, expire))
	w.Header().Set("Profile-Update-Interval", "6")
	w.Header().Set("Profile-Title", v.User.Username+" · mieru")
}

func (s *Server) handleSubscription(w http.ResponseWriter, r *http.Request) {
	if !s.subscriptionAllowed(r) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	u, v := s.subscriptionUser(r)
	lang := s.lang(r)
	if u == nil {
		http.Error(w, T(lang, "sub.not_found"), http.StatusNotFound)
		return
	}
	if !u.Enabled || v.Expired {
		key := "sub.disabled"
		if v.Expired {
			key = "sub.expired"
		}
		http.Error(w, T(lang, key), http.StatusForbidden)
		return
	}
	if tr := requestedTransport(r); tr != "" && !s.hasLocalTransport(tr) {
		http.Error(w, T(lang, "sub.transport_missing"), http.StatusBadRequest)
		return
	}
	subscriptionHeaders(w, v)
	format := strings.ToLower(r.PathValue("format"))
	profiles := s.subscriptionProfiles(r, v)
	switch format {
	case "hiddify":
		b, err := share.SingBoxJSONProfiles(profiles)
		if err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="hiddify.json"`)
		w.Write(b)
	case "clash":
		w.Header().Set("Content-Type", "text/yaml; charset=utf-8")
		w.Header().Set("Content-Disposition", `inline; filename="mieru.yaml"`)
		w.Write([]byte(share.ClashYAMLRoutedProfiles(profiles, s.routingConfig(r))))
	case "json":
		b, err := share.ClientJSONProfiles(profiles)
		if err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="client.json"`)
		w.Write(b)
	case "links":
		p := profiles[0]
		body := p.HiddifyLink() + "\n" + p.SimpleLink() + "\n"
		if len(profiles) > 1 && sameCredentials(profiles) {
			if standard, err := share.StandardLinkProfiles(profiles); err == nil {
				body += standard + "\n"
			}
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(body))
	default:
		http.NotFound(w, r)
	}
}

func subscriptionFormatForUA(ua string) string {
	ua = strings.ToLower(ua)
	switch {
	case strings.Contains(ua, "hiddify"),
		strings.Contains(ua, "sing-box"),
		strings.Contains(ua, "sfa/"),
		strings.Contains(ua, "sfi/"),
		strings.Contains(ua, "sfm/"),
		strings.Contains(ua, "sft/"):
		return "hiddify"
	case strings.Contains(ua, "clash"),
		strings.Contains(ua, "mihomo"),
		strings.Contains(ua, "karing"),
		strings.Contains(ua, "stash"),
		strings.Contains(ua, "shadowrocket"),
		strings.Contains(ua, "husi"):
		return "clash"
	}
	return ""
}

func (s *Server) handleSubscriptionPage(w http.ResponseWriter, r *http.Request) {
	if !s.subscriptionAllowed(r) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	u, v := s.subscriptionUser(r)
	lang := s.lang(r)
	if u == nil {
		http.Error(w, T(lang, "sub.not_found"), http.StatusNotFound)
		return
	}
	if tr := requestedTransport(r); tr != "" && !s.hasLocalTransport(tr) {
		http.Error(w, T(lang, "sub.transport_missing"), http.StatusBadRequest)
		return
	}
	if format := subscriptionFormatForUA(r.UserAgent()); format != "" {
		target := "/" + s.subBasePath() + "/" + r.PathValue("token") + "/" + format
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusTemporaryRedirect)
		return
	}
	links, err := s.buildLinks(r, v)
	if err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	data := &subPageData{
		User: u, Links: links, Traffic1d: v.Traffic1d, Traffic30d: v.Traffic30d,
		QuotaUsed: v.QuotaUsed, QuotaLimit: v.QuotaLimit,
		ServerCount: len(s.subscriptionProfiles(r, v)),
		Disabled:    !u.Enabled, Expired: v.Expired,
	}
	s.render(w, r, "sub", pageData{Title: u.Username + " · mieru", Data: data})
}
