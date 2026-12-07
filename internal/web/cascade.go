package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cascade"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type cascadeView struct {
	Cascades []*store.Cascade
	Edit     *store.Cascade
	Errors   []string
}

func (s *Server) cascadeViewData(ctx context.Context, editID int64) *cascadeView {
	v := &cascadeView{}
	list, err := s.st.ListCascades()
	if err != nil {
		v.Errors = append(v.Errors, err.Error())
		return v
	}
	v.Cascades = list
	if s.cascades != nil {
		for _, c := range list {
			s.cascades.RefreshStatus(ctx, c, s.st)
		}
	}
	if editID != 0 {
		if c, err := s.st.CascadeByID(editID); err == nil {
			v.Edit = c
		}
	}
	return v
}

func (s *Server) activeCascades() []*store.Cascade {
	if s.st == nil {
		return nil
	}
	list, err := s.st.ListCascades()
	if err != nil {
		return nil
	}
	var out []*store.Cascade
	for _, c := range list {
		if c.Enabled {
			out = append(out, c)
		}
	}
	return out
}

func cascadeNames(list []*store.Cascade) string {
	names := make([]string, 0, len(list))
	for _, c := range list {
		names = append(names, c.Name)
	}
	return strings.Join(names, ", ")
}

// hasEnabledCascadeRules reports whether the stored panel rules still point at
// an active cascade. Disabling or deleting that cascade would make the config
// impossible to apply, so those actions are rejected until the rules change.
func (s *Server) hasEnabledCascadeRules() bool {
	raw, err := s.st.GetServerConfig()
	if err != nil || strings.TrimSpace(raw) == "" {
		return false
	}
	var cfg mita.ServerConfig
	if json.Unmarshal([]byte(raw), &cfg) != nil || cfg.Egress == nil {
		return false
	}
	for _, rule := range cfg.Egress.Rules {
		if !rule.Disabled && rule.Action == "CASCADE" {
			return true
		}
	}
	return false
}

// cascadeUpdateNeedsConfirmation is enforced server-side, not only in the
// confirmation dialog: an active cascade means an update can interrupt real
// traffic, and the admin must acknowledge that explicitly.
func (s *Server) cascadeUpdateNeedsConfirmation(r *http.Request) bool {
	return len(s.activeCascades()) > 0 && r.FormValue("confirm_cascade") != "on"
}

func parseCascadePort(raw string, fallback int) int {
	n := parseIntDefault(strings.TrimSpace(raw), fallback)
	if n < 1025 || n > 65535 {
		return 0
	}
	return n
}

func (s *Server) renderCascadeError(w http.ResponseWriter, r *http.Request, lang string, editID int64, msg string) {
	d := s.outboundsData()
	d.Cascade = s.cascadeViewData(r.Context(), editID)
	if d.Cascade == nil {
		d.Cascade = &cascadeView{}
	}
	d.Cascade.Errors = append(d.Cascade.Errors, msg)
	s.render(w, r, "outbounds", pageData{
		Title: T(lang, "outbounds.title"), Active: "outbounds",
		Error: T(lang, "outbounds.validation"), Data: d,
	})
}

func (s *Server) stopOtherCascades(ctx context.Context, keepID int64) {
	if s.cascades == nil {
		return
	}
	list, err := s.st.ListCascades()
	if err != nil {
		return
	}
	for _, c := range list {
		if c.ID == keepID || c.Enabled {
			continue
		}
		_ = s.cascades.Stop(ctx, c)
	}
}

func (s *Server) handleCascadeSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	id := int64(parseIntDefault(r.FormValue("id"), 0))
	name := strings.TrimSpace(r.FormValue("name"))
	link := strings.TrimSpace(r.FormValue("link"))
	routeMode := strings.TrimSpace(r.FormValue("route_mode"))
	switch routeMode {
	case "all", "rules", "manual":
	default:
		routeMode = "all"
	}
	socksPort := parseCascadePort(r.FormValue("local_socks_port"), 1181)
	rpcPort := parseCascadePort(r.FormValue("rpc_port"), 8964)
	enabled := r.FormValue("enabled") == "on"

	var existing *store.Cascade
	if id != 0 {
		existing, _ = s.st.CascadeByID(id)
		if existing == nil {
			s.renderCascadeError(w, r, lang, 0, T(lang, "cascade.not_found"))
			return
		}
	}
	if existing != nil && link == "" {
		link, _ = cryptox.Decrypt(s.key, existing.LinkEnc)
	}
	if link == "" {
		s.renderCascadeError(w, r, lang, id, T(lang, "cascade.err_link_required"))
		return
	}
	if name == "" {
		name = T(lang, "cascade.default_name")
	}
	if socksPort == 0 || rpcPort == 0 || socksPort == rpcPort {
		s.renderCascadeError(w, r, lang, id, T(lang, "cascade.err_ports"))
		return
	}
	if routeMode == "rules" && strings.TrimSpace(r.FormValue("route_domains")) == "" && strings.TrimSpace(r.FormValue("route_ips")) == "" {
		s.renderCascadeError(w, r, lang, id, T(lang, "cascade.err_routes"))
		return
	}
	if existing != nil && existing.Enabled && !enabled && s.hasEnabledCascadeRules() {
		s.renderCascadeError(w, r, lang, id, T(lang, "cascade.err_rules_active"))
		return
	}
	if _, err := cascade.BuildClientConfig(ctx, s.cfg.MieruBin, link, socksPort, rpcPort); err != nil {
		s.renderCascadeError(w, r, lang, id, err.Error())
		return
	}
	linkEnc, err := cryptox.Encrypt(s.key, link)
	if err != nil {
		s.renderCascadeError(w, r, lang, id, err.Error())
		return
	}
	c := &store.Cascade{
		ID:             id,
		Name:           name,
		Enabled:        enabled,
		LinkEnc:        linkEnc,
		LocalSocksPort: socksPort,
		RPCPort:        rpcPort,
		RouteMode:      routeMode,
		RouteDomains:   strings.TrimSpace(r.FormValue("route_domains")),
		RouteIPs:       strings.TrimSpace(r.FormValue("route_ips")),
	}
	if err := s.st.SaveCascade(c); err != nil {
		s.renderCascadeError(w, r, lang, id, err.Error())
		return
	}
	if enabled {
		_ = s.st.DisableOtherCascades(c.ID)
		s.stopOtherCascades(ctx, c.ID)
	}
	if err := s.cascades.Sync(ctx, c, link); err != nil {
		_ = s.st.SetCascadeStatus(c.ID, "error", err.Error())
		s.renderCascadeError(w, r, lang, c.ID, err.Error())
		return
	}
	if c.Enabled {
		if err := cascade.WaitForSocks(ctx, c); err != nil {
			_ = s.st.SetCascadeStatus(c.ID, "error", err.Error())
			s.renderCascadeError(w, r, lang, c.ID, err.Error())
			return
		}
	}
	status, _ := s.cascades.Status(ctx, c)
	_ = s.st.SetCascadeStatus(c.ID, status, "")
	if err := s.applyConfig(ctx); err != nil {
		_ = s.st.SetCascadeStatus(c.ID, status, err.Error())
		s.renderCascadeError(w, r, lang, c.ID, err.Error())
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "cascade_save", c.Name, s.clientIP(r))
	http.Redirect(w, r, "/outbounds?m=cascade.saved", http.StatusSeeOther)
}

func (s *Server) handleCascadeToggle(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	id := int64(parseIntDefault(r.FormValue("id"), 0))
	c, err := s.st.CascadeByID(id)
	if err != nil || c == nil {
		http.Redirect(w, r, "/outbounds?e=cascade.not_found", http.StatusSeeOther)
		return
	}
	enable := r.FormValue("enabled") == "on"
	if c.Enabled && !enable && s.hasEnabledCascadeRules() {
		http.Redirect(w, r, "/outbounds?e=cascade.err_rules_active", http.StatusSeeOther)
		return
	}
	c.Enabled = enable
	if c.Enabled {
		_ = s.st.DisableOtherCascades(c.ID)
		s.stopOtherCascades(ctx, c.ID)
	}
	if err := s.st.SaveCascade(c); err != nil {
		http.Redirect(w, r, "/outbounds?e=cascade.save_failed", http.StatusSeeOther)
		return
	}
	link, _ := cryptox.Decrypt(s.key, c.LinkEnc)
	if err := s.cascades.Sync(ctx, c, link); err != nil {
		_ = s.st.SetCascadeStatus(c.ID, "error", err.Error())
		http.Redirect(w, r, "/outbounds?e=cascade.connector_failed", http.StatusSeeOther)
		return
	}
	if c.Enabled {
		if err := cascade.WaitForSocks(ctx, c); err != nil {
			_ = s.st.SetCascadeStatus(c.ID, "error", err.Error())
			http.Redirect(w, r, "/outbounds?e=cascade.connector_failed", http.StatusSeeOther)
			return
		}
	}
	status, _ := s.cascades.Status(ctx, c)
	_ = s.st.SetCascadeStatus(c.ID, status, "")
	if err := s.applyConfig(ctx); err != nil {
		http.Redirect(w, r, "/outbounds?e=cascade.apply_failed", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/outbounds?m=cascade.updated", http.StatusSeeOther)
}

func (s *Server) handleCascadeDelete(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	id := int64(parseIntDefault(r.FormValue("id"), 0))
	c, _ := s.st.CascadeByID(id)
	if c != nil {
		if c.Enabled && s.hasEnabledCascadeRules() {
			http.Redirect(w, r, "/outbounds?e=cascade.err_rules_active", http.StatusSeeOther)
			return
		}
		_ = s.cascades.Remove(ctx, c)
		_ = s.st.DeleteCascade(id)
		_ = s.applyConfig(ctx)
	}
	http.Redirect(w, r, "/outbounds?m=cascade.deleted", http.StatusSeeOther)
}

func (s *Server) handleCascadeTest(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	id := int64(parseIntDefault(r.FormValue("id"), 0))
	c, _ := s.st.CascadeByID(id)
	if c == nil {
		http.Redirect(w, r, "/outbounds?e=cascade.not_found", http.StatusSeeOther)
		return
	}
	if err := cascade.CheckLocalSocks(c); err != nil {
		_ = s.st.SetCascadeStatus(c.ID, "error", err.Error())
		http.Redirect(w, r, "/outbounds?e=cascade.test_failed", http.StatusSeeOther)
		return
	}
	_ = s.st.SetCascadeStatus(c.ID, "running", "")
	http.Redirect(w, r, "/outbounds?m=cascade.test_ok", http.StatusSeeOther)
}

func (s *Server) applyCascadeEgress(cfg *mita.ServerConfig) error {
	list, err := s.st.ListCascades()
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
