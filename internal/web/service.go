package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

var errNoActiveUsers = errors.New("no active users")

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
	raw, err := s.st.GetServerConfig()
	if err != nil {
		return nil, err
	}
	var cfg mita.ServerConfig
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, fmt.Errorf("stored server config: %w", err)
		}
	}
	if len(cfg.PortBindings) == 0 {
		cfg.PortBindings = []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}
	}
	views, err := s.userViews(ctx)
	if err != nil {
		return nil, err
	}
	cfg.Users = make([]mita.User, 0, len(views))
	for _, v := range views {
		if !v.Active() {
			continue
		}
		u := mita.User{
			Name:            v.User.Username,
			Password:        v.Password,
			AllowPrivateIP:  v.User.AllowPrivate,
			AllowLoopbackIP: v.User.AllowLoopback,
		}
		if v.User.QuotaDays > 0 && v.User.QuotaMB > 0 {
			u.Quotas = []mita.Quota{{Days: int32(v.User.QuotaDays), Megabytes: int32(v.User.QuotaMB)}}
		}
		cfg.Users = append(cfg.Users, u)
	}
	if cfg.AdvancedSettings == nil {
		cfg.AdvancedSettings = &mita.AdvancedSettings{}
	}
	// User hint is mandatory since mieru v3.41.0 and the toggle was removed
	// from the UI; keep the field enabled for older mita versions as well.
	cfg.AdvancedSettings.UserHintIsMandatory = true
	if err := s.applyCascadeEgress(&cfg); err != nil {
		return nil, err
	}
	prepareEgressRules(&cfg)
	return json.MarshalIndent(cfg, "", "  ")
}

// Rule names and the disabled flag are panel-only UX metadata; mita expects
// the protobuf JSON schema without them. Disabled rules are not sent at all.
func prepareEgressRules(cfg *mita.ServerConfig) {
	if cfg == nil || cfg.Egress == nil {
		return
	}
	rules := cfg.Egress.Rules[:0]
	for _, rule := range cfg.Egress.Rules {
		if rule.Disabled {
			continue
		}
		rule.Name = ""
		rule.Disabled = false
		rules = append(rules, rule)
	}
	cfg.Egress.Rules = rules
}

// stripUnsupportedTrafficPattern removes mieru 3.41.0 fragment fields that
// older mita versions reject as unknown JSON fields. It reports whether the
// config was changed.
func stripUnsupportedTrafficPattern(cfg *mita.ServerConfig, version string) bool {
	if cfg == nil || cfg.TrafficPattern == nil || cfg.TrafficPattern.TCPFragment == nil {
		return false
	}
	if mita.SupportsExtendedTCPFragment(version) || !cfg.TrafficPattern.TCPFragment.Extended() {
		return false
	}
	cfg.TrafficPattern.TCPFragment.StripExtended()
	return true
}

func networkFingerprint(c *mita.ServerConfig) string {
	clone := *c
	clone.Users = nil
	clone.LoggingLevel = ""
	if clone.DNS != nil && clone.DNS.DualStack == "" && len(clone.DNS.Hosts) == 0 {
		clone.DNS = nil
	}
	if clone.Egress != nil && len(clone.Egress.Proxies) == 0 && len(clone.Egress.Rules) == 0 {
		clone.Egress = nil
	}
	if clone.Egress != nil {
		e := *clone.Egress
		e.Rules = append([]mita.EgressRule(nil), e.Rules...)
		for i := range e.Rules {
			e.Rules[i].Name = ""
			e.Rules[i].Disabled = false
		}
		clone.Egress = &e
	}
	if adv := clone.AdvancedSettings; adv != nil {
		// User hint is mandatory since mieru v3.41.0 and is not a network
		// setting: exclude it from the fingerprint so it cannot trigger
		// restarts or spurious diffs against configs written by old mita.
		normalized := *adv
		normalized.UserHintIsMandatory = false
		if normalized.MetricsLoggingInterval == "" && normalized.TCPIdleTimeout == "" {
			clone.AdvancedSettings = nil
		} else {
			clone.AdvancedSettings = &normalized
		}
	}
	if tp := clone.TrafficPattern; tp != nil && tp.Seed == 0 && !tp.UnlockAll && tp.TCPFragment == nil && tp.Nonce == nil && tp.Padding == nil && tp.LowEntropy == nil {
		clone.TrafficPattern = nil
	}
	b, _ := json.Marshal(clone)
	return string(b)
}

func (s *Server) applyConfig(ctx context.Context) error {
	if !s.mita.Available() {
		return fmt.Errorf("%s", T("ru", "errors.mita_missing"))
	}
	desired, err := s.buildConfig(ctx)
	if err != nil {
		return err
	}
	var next mita.ServerConfig
	if err := json.Unmarshal(desired, &next); err != nil {
		return err
	}
	// mita before v3.41.0 rejects unknown JSON fields, so strip the extended
	// tcpFragment fields when the installed server is older.
	if next.TrafficPattern != nil && next.TrafficPattern.TCPFragment != nil && next.TrafficPattern.TCPFragment.Extended() {
		ver, verErr := s.mita.Version(ctx)
		if verErr != nil {
			ver = ""
		}
		if stripUnsupportedTrafficPattern(&next, ver) {
			if desired, err = json.MarshalIndent(&next, "", "  "); err != nil {
				return err
			}
		}
	}
	restart := true
	if prevBytes, err := s.mita.DescribeConfig(ctx); err == nil {
		if prev, err := mita.ParseServerConfig(prevBytes); err == nil {
			restart = networkFingerprint(prev) != networkFingerprint(&next)
		}
	}
	if active, _ := s.mita.SystemdActive(ctx); active != "active" {
		if err := s.mita.SystemctlStart(ctx); err != nil {
			return err
		}
		time.Sleep(1200 * time.Millisecond)
	}
	if err := s.mita.ReplaceConfig(ctx, desired); err != nil {
		return err
	}
	if len(next.Users) == 0 {
		// mita cannot serve without users. Stop a previously running proxy so
		// that disabling the last user actually revokes access, then let the
		// caller guide the admin to create a user.
		if st, err := s.mita.Status(ctx); err == nil && st == "RUNNING" {
			if err := s.mita.Stop(ctx); err != nil {
				return err
			}
		}
		return errNoActiveUsers
	}
	if restart {
		// mita returns an error when the proxy is already IDLE; only stop a running proxy.
		if st, err := s.mita.Status(ctx); err == nil && st == "RUNNING" {
			if err := s.mita.Stop(ctx); err != nil {
				return err
			}
		}
		if err := s.mita.Start(ctx); err != nil {
			return err
		}
	} else if st, err := s.mita.Status(ctx); err == nil && st == "RUNNING" {
		// Reload only works on a running proxy. If it is IDLE, start it below.
		if err := s.mita.Reload(ctx); err != nil {
			return err
		}
	}
	if st, err := s.mita.Status(ctx); err == nil && st != "RUNNING" {
		return s.mita.Start(ctx)
	}
	return nil
}
