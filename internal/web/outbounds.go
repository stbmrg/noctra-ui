package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type outboundsPageData struct {
	Proxies        []mita.EgressProxy
	Rules          []mita.EgressRule
	Endpoints      []*store.Endpoint
	EndpointLimit  int
	Errors         []string
	Cascade        *cascadeView
	CascadeActive  bool
	HasCascadeRule bool
	Compat         *compatReport
}

func (s *Server) outboundsData() *outboundsPageData {
	d := &outboundsPageData{}
	if raw, err := s.st.GetServerConfig(); err == nil && raw != "" {
		var cfg mita.ServerConfig
		if json.Unmarshal([]byte(raw), &cfg) == nil && cfg.Egress != nil {
			d.Proxies = cfg.Egress.Proxies
			d.Rules = cfg.Egress.Rules
		}
	}
	d.Endpoints, _ = s.st.ListEndpoints()
	d.EndpointLimit = maxEndpoints
	d.CascadeActive = len(s.activeCascades()) > 0
	for _, rule := range d.Rules {
		if rule.Action == "CASCADE" && !rule.Disabled {
			d.HasCascadeRule = true
			break
		}
	}
	return d
}

func splitValues(v string) []string {
	var out []string
	for _, line := range strings.Split(v, "\n") {
		for _, item := range strings.Split(line, ",") {
			item = strings.TrimSpace(item)
			if item != "" {
				out = append(out, item)
			}
		}
	}
	return out
}

func (s *Server) handleOutbounds(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	data := s.outboundsData()
	data.Compat = s.compatReport(lang)
	editID := int64(parseIntDefault(r.URL.Query().Get("cascade"), 0))
	data.Cascade = s.cascadeViewData(r.Context(), editID)
	s.render(w, r, "outbounds", pageData{
		Title: T(lang, "outbounds.title"), Active: "outbounds",
		Data: data,
	})
}

const (
	maxRuleEntries        = 10000
	maxTotalEgressEntries = 30000
)

func (s *Server) handleOutboundsSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()

	var errs []string
	proxies := make([]mita.EgressProxy, 0)
	names := make(map[string]bool)
	pNames := r.Form["proxy_name"]
	pHosts := r.Form["proxy_host"]
	pPorts := r.Form["proxy_port"]
	pUsers := r.Form["proxy_user"]
	pPasswords := r.Form["proxy_password"]
	for i, name := range pNames {
		name = strings.TrimSpace(name)
		host := ""
		port := 0
		user := ""
		password := ""
		if i < len(pHosts) {
			host = strings.TrimSpace(pHosts[i])
		}
		if i < len(pPorts) {
			port = parseIntDefault(pPorts[i], 0)
		}
		if i < len(pUsers) {
			user = strings.TrimSpace(pUsers[i])
		}
		if i < len(pPasswords) {
			password = strings.TrimSpace(pPasswords[i])
		}
		if name == "" && host == "" && port == 0 {
			continue
		}
		if name == "" || host == "" || port < 1 || port > 65535 {
			errs = append(errs, T(lang, "outbounds.err_proxy_fields"))
			continue
		}
		if names[name] {
			errs = append(errs, T(lang, "outbounds.err_duplicate")+": "+name)
			continue
		}
		if (user == "") != (password == "") {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_auth_pair"), name))
			continue
		}
		p := mita.EgressProxy{Name: name, Protocol: "SOCKS5_PROXY_PROTOCOL", Host: host, Port: int32(port)}
		if user != "" {
			p.Socks5Authentication = &struct {
				User     string `json:"user"`
				Password string `json:"password"`
			}{User: user, Password: password}
		}
		names[name] = true
		proxies = append(proxies, p)
	}

	rules := make([]mita.EgressRule, 0)
	rDomains := r.Form["rule_domains"]
	rIPs := r.Form["rule_ips"]
	rActions := r.Form["rule_action"]
	rProxies := r.Form["rule_proxies"]
	rNames := r.Form["rule_name"]
	rEnabled := r.Form["rule_enabled"]
	ruleNames := make(map[string]bool)
	totalEntries := 0
	hasActiveCascade := len(s.activeCascades()) > 0
	for i := range rDomains {
		enabled := true
		if i < len(rEnabled) {
			enabled = rEnabled[i] != "0" && !strings.EqualFold(rEnabled[i], "off")
		}
		ruleName := ""
		if i < len(rNames) {
			ruleName = strings.TrimSpace(rNames[i])
		}
		domains := splitValues(rDomains[i])
		ips := splitValues("")
		if i < len(rIPs) {
			ips = splitValues(rIPs[i])
		}
		if len(domains) == 0 && len(ips) == 0 {
			continue
		}
		if ruleName == "" {
			errs = append(errs, T(lang, "outbounds.err_rule_name_required"))
			continue
		}
		if len(ruleName) > 80 {
			errs = append(errs, T(lang, "outbounds.err_rule_name_long"))
			continue
		}
		key := strings.ToLower(ruleName)
		if ruleNames[key] {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_duplicate_rule"), ruleName))
			continue
		}
		ruleNames[key] = true
		action := "DIRECT"
		if i < len(rActions) && strings.TrimSpace(rActions[i]) != "" {
			action = strings.ToUpper(strings.TrimSpace(rActions[i]))
		}
		proxyNames := []string{}
		if i < len(rProxies) {
			proxyNames = splitValues(rProxies[i])
		}
		if len(domains) == 0 && len(ips) == 0 {
			continue
		}
		if len(domains)+len(ips) > maxRuleEntries {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_rule_too_large"), maxRuleEntries))
			continue
		}
		totalEntries += len(domains) + len(ips)
		if totalEntries > maxTotalEgressEntries {
			errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_total_too_large"), maxTotalEgressEntries))
			break
		}
		switch action {
		case "DIRECT", "REJECT", "CASCADE":
			proxyNames = nil
		case "PROXY":
			if len(proxyNames) == 0 {
				errs = append(errs, T(lang, "outbounds.err_proxy_required"))
				continue
			}
			for _, pn := range proxyNames {
				if !names[pn] {
					errs = append(errs, fmt.Sprintf(T(lang, "outbounds.err_unknown_proxy"), pn))
				}
			}
		default:
			errs = append(errs, T(lang, "outbounds.err_action"))
			continue
		}
		if action == "CASCADE" && enabled && !hasActiveCascade {
			errs = append(errs, T(lang, "outbounds.err_cascade_required"))
			rules = append(rules, mita.EgressRule{Name: ruleName, IPRanges: ips, DomainNames: domains, Action: action})
			continue
		}
		rules = append(rules, mita.EgressRule{Name: ruleName, Disabled: !enabled, IPRanges: ips, DomainNames: domains, Action: action, ProxyNames: proxyNames})
	}

	var egress *mita.Egress
	if len(proxies) > 0 || len(rules) > 0 {
		egress = &mita.Egress{Proxies: proxies, Rules: rules}
	}
	if len(errs) == 0 {
		raw, err := s.st.GetServerConfig()
		if err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		var cfg mita.ServerConfig
		if strings.TrimSpace(raw) != "" {
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
				http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
				return
			}
		}
		cfg.Egress = egress
		out, err := json.MarshalIndent(cfg, "", "  ")
		if err == nil {
			err = s.st.SetServerConfig(string(out))
		}
		if err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		actor := actorName(adminFrom(r))
		s.recordConfigVersion(actor, "outbounds_update", raw, string(out), "egress/proxies")
		key := s.applyAfterChange(ctx, actor, r)
		_ = s.st.Audit(actor, "outbounds_update", "", s.clientIP(r))
		if key != "" {
			http.Redirect(w, r, "/outbounds?e="+key, http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/outbounds?m=outbounds.saved", http.StatusSeeOther)
		return
	}
	d := s.outboundsData()
	d.Proxies = proxies
	d.Rules = rules
	d.Errors = errs
	d.HasCascadeRule = false
	for _, rule := range rules {
		if rule.Action == "CASCADE" && !rule.Disabled {
			d.HasCascadeRule = true
			break
		}
	}
	d.Cascade = s.cascadeViewData(r.Context(), 0)
	s.render(w, r, "outbounds", pageData{
		Title: T(lang, "outbounds.title"), Active: "outbounds",
		Error: T(lang, "outbounds.validation"),
		Data:  d,
	})
}
