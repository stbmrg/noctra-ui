package web

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/ops"
	"github.com/stbmrg/noctra-ui/internal/store"
)

var errNoActiveUsers = ops.ErrNoActiveUsers

type userView struct {
	User       *store.User
	Password   string
	Expired    bool
	Online     bool
	Traffic1d  int64
	Traffic30d int64
	LastActive string
	QuotaUsed  int64
	QuotaLimit int64
}

func (v *userView) Active() bool { return v.User.Enabled && !v.Expired }

func onlineFromLastActive(v string) bool {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return time.Since(t) < 3*time.Minute
		}
	}
	return false
}

func (s *Server) userViews(ctx context.Context) ([]*userView, error) {
	users, err := s.st.ListUsers()
	if err != nil {
		return nil, err
	}
	usage := map[string]mita.UserUsage{}
	quotas := map[string]mita.QuotaUsage{}
	if s.mita.Available() {
		if list, err := s.mita.GetUsers(ctx); err == nil {
			for _, u := range list {
				usage[u.Username] = u
			}
		}
		if list, err := s.mita.GetQuotas(ctx); err == nil {
			for _, q := range list {
				quotas[q.Username+"|"+strconv.Itoa(q.Days)] = q
			}
		}
	}
	out := make([]*userView, 0, len(users))
	for _, u := range users {
		pw, _ := cryptox.Decrypt(s.key, u.PasswordEnc)
		v := &userView{User: u, Password: pw}
		if us, ok := usage[u.Username]; ok {
			v.Traffic1d = us.Down1d + us.Up1d
			v.Traffic30d = us.Down30d + us.Up30d
			v.LastActive = us.LastActive
			v.Online = v.Active() && onlineFromLastActive(us.LastActive)
		}
		if u.QuotaDays > 0 && u.QuotaMB > 0 {
			v.QuotaLimit = int64(u.QuotaMB) * 1024 * 1024
			if q, ok := quotas[u.Username+"|"+strconv.Itoa(u.QuotaDays)]; ok {
				v.QuotaUsed = q.Usage
			}
		}
		if u.ExpiresAt != "" {
			if t, err := time.Parse("2006-01-02", u.ExpiresAt); err == nil && time.Now().After(t.Add(24*time.Hour)) {
				v.Expired = true
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Server) buildConfig(ctx context.Context) ([]byte, error) {
	_ = ctx
	return ops.BuildConfig(s.st, s.key)
}

func prepareEgressRules(cfg *mita.ServerConfig) {
	ops.PrepareEgressRules(cfg)
}

func stripUnsupportedTrafficPattern(cfg *mita.ServerConfig, version string) bool {
	return ops.StripUnsupportedTrafficPattern(cfg, version)
}

func networkFingerprint(c *mita.ServerConfig) string {
	return ops.NetworkFingerprint(c)
}

func (s *Server) applyConfig(ctx context.Context) error {
	if !s.mita.Available() {
		return fmt.Errorf("%s", T("ru", "errors.mita_missing"))
	}
	return ops.ApplyConfig(ctx, s.st, s.key, s.mita)
}
