// Package ops contains panel operations shared by the web UI and the CLI:
// building and applying the mita server configuration.
package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cascade"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

// ErrNoActiveUsers is returned when the desired configuration has no active users.
var ErrNoActiveUsers = errors.New("no active users")

// UserActive reports whether a user is enabled and not expired.
func UserActive(u *store.User, now time.Time) bool {
	if u == nil || !u.Enabled {
		return false
	}
	if u.ExpiresAt == "" {
		return true
	}
	if t, err := time.Parse("2006-01-02", u.ExpiresAt); err == nil && now.After(t.Add(24*time.Hour)) {
		return false
	}
	return true
}

// BuildConfig renders the desired mita configuration from the stored server
// config, active users and the active cascade.
func BuildConfig(st *store.Store, key []byte) ([]byte, error) {
	raw, err := st.GetServerConfig()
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
	users, err := st.ListUsers()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	cfg.Users = make([]mita.User, 0, len(users))
	for _, u := range users {
		if !UserActive(u, now) {
			continue
		}
		password, _ := cryptox.Decrypt(key, u.PasswordEnc)
		entry := mita.User{
			Name:            u.Username,
			Password:        password,
			AllowPrivateIP:  u.AllowPrivate,
			AllowLoopbackIP: u.AllowLoopback,
		}
		if u.QuotaDays > 0 && u.QuotaMB > 0 {
			entry.Quotas = []mita.Quota{{Days: int32(u.QuotaDays), Megabytes: int32(u.QuotaMB)}}
		}
		cfg.Users = append(cfg.Users, entry)
	}
	if cfg.AdvancedSettings == nil {
		cfg.AdvancedSettings = &mita.AdvancedSettings{}
	}
	// User hint is mandatory since mieru v3.41.0 and the toggle was removed
	// from the UI; keep the field enabled for older mita versions as well.
	cfg.AdvancedSettings.UserHintIsMandatory = true
	if err := ApplyCascadeEgress(st, &cfg); err != nil {
		return nil, err
	}
	PrepareEgressRules(&cfg)
	return json.MarshalIndent(cfg, "", "  ")
}

// ApplyCascadeEgress injects the active cascade proxy and rules into cfg.
func ApplyCascadeEgress(st *store.Store, cfg *mita.ServerConfig) error {
	list, err := st.ListCascades()
	if err != nil {
		return err
	}
	var active *store.Cascade
	for _, c := range list {
		if c.Enabled {
			active = c
			break
		}
	}
	if active == nil {
		if cfg.Egress != nil {
			for _, rule := range cfg.Egress.Rules {
				if !rule.Disabled && rule.Action == "CASCADE" {
					return fmt.Errorf("rule %q: the Via cascade action requires an active cascade", rule.Name)
				}
			}
		}
		return nil
	}
	managedRule := cascade.EgressRuleFor(active)
	needsProxy := len(managedRule.IPRanges) > 0 || len(managedRule.DomainNames) > 0
	if !needsProxy && cfg.Egress != nil {
		for _, rule := range cfg.Egress.Rules {
			if !rule.Disabled && rule.Action == "CASCADE" {
				needsProxy = true
				break
			}
		}
	}
	if !needsProxy {
		return nil
	}
	if cfg.Egress == nil {
		cfg.Egress = &mita.Egress{}
	}
	proxy := cascade.EgressProxyFor(active)
	cfg.Egress.Proxies = append(cfg.Egress.Proxies, proxy)
	if len(managedRule.IPRanges) > 0 || len(managedRule.DomainNames) > 0 {
		cfg.Egress.Rules = append(cfg.Egress.Rules, managedRule)
	}
	for i := range cfg.Egress.Rules {
		r := &cfg.Egress.Rules[i]
		if r.Disabled || r.Action != "CASCADE" {
			continue
		}
		r.Action = "PROXY"
		r.ProxyNames = []string{proxy.Name}
	}
	return nil
}

// PrepareEgressRules drops panel-only UX metadata (rule names and the disabled
// flag): mita expects the protobuf JSON schema without them and disabled rules
// are not sent at all.
func PrepareEgressRules(cfg *mita.ServerConfig) {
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

// StripUnsupportedTrafficPattern removes mieru 3.41.0 fragment fields that
// older mita versions reject as unknown JSON fields. It reports whether the
// config was changed.
func StripUnsupportedTrafficPattern(cfg *mita.ServerConfig, version string) bool {
	if cfg == nil || cfg.TrafficPattern == nil || cfg.TrafficPattern.TCPFragment == nil {
		return false
	}
	if mita.SupportsExtendedTCPFragment(version) || !cfg.TrafficPattern.TCPFragment.Extended() {
		return false
	}
	cfg.TrafficPattern.TCPFragment.StripExtended()
	return true
}

// NetworkFingerprint returns a canonical form of the network-affecting config
// (users, logging level, user-hint flag and empty sections excluded).
func NetworkFingerprint(c *mita.ServerConfig) string {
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

// ApplyConfig builds the desired configuration and applies it to mita,
// restarting or reloading the proxy when needed.
func ApplyConfig(ctx context.Context, st *store.Store, key []byte, runner mita.Runner) error {
	if runner == nil || !runner.Available() {
		return fmt.Errorf("mita is not installed")
	}
	desired, err := BuildConfig(st, key)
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
		ver, verErr := runner.Version(ctx)
		if verErr != nil {
			ver = ""
		}
		if StripUnsupportedTrafficPattern(&next, ver) {
			if desired, err = json.MarshalIndent(&next, "", "  "); err != nil {
				return err
			}
		}
	}
	restart := true
	if prevBytes, err := runner.DescribeConfig(ctx); err == nil {
		if prev, err := mita.ParseServerConfig(prevBytes); err == nil {
			restart = NetworkFingerprint(prev) != NetworkFingerprint(&next)
		}
	}
	if active, _ := runner.SystemdActive(ctx); active != "active" {
		if err := runner.SystemctlStart(ctx); err != nil {
			return err
		}
		time.Sleep(1200 * time.Millisecond)
	}
	if err := runner.ReplaceConfig(ctx, desired); err != nil {
		return err
	}
	if len(next.Users) == 0 {
		// mita cannot serve without users. Stop a previously running proxy so
		// that disabling the last user actually revokes access.
		if status, err := runner.Status(ctx); err == nil && status == "RUNNING" {
			if err := runner.Stop(ctx); err != nil {
				return err
			}
		}
		return ErrNoActiveUsers
	}
	if restart {
		// mita returns an error when the proxy is already IDLE; only stop a running proxy.
		if status, err := runner.Status(ctx); err == nil && status == "RUNNING" {
			if err := runner.Stop(ctx); err != nil {
				return err
			}
		}
		if err := runner.Start(ctx); err != nil {
			return err
		}
	} else if status, err := runner.Status(ctx); err == nil && status == "RUNNING" {
		// Reload only works on a running proxy. If it is IDLE, start it below.
		if err := runner.Reload(ctx); err != nil {
			return err
		}
	}
	if status, err := runner.Status(ctx); err == nil && status != "RUNNING" {
		return runner.Start(ctx)
	}
	return nil
}
