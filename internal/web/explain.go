package web

import (
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strings"
)

type explainStep struct {
	Key    string `json:"key"`
	Status string `json:"status"` // ok | info | warn
	Detail string `json:"detail"`
}

type explainResult struct {
	Domain     string        `json:"domain"`
	Format     string        `json:"format"`
	Steps      []explainStep `json:"steps"`
	Conclusion string        `json:"conclusion"` // direct | block | proxy | cascade | client-decides
}

var explainHostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

func normalizeExplainDomain(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	v = strings.TrimPrefix(v, "https://")
	v = strings.TrimPrefix(v, "http://")
	if i := strings.IndexAny(v, "/?#"); i >= 0 {
		v = v[:i]
	}
	if h, _, err := net.SplitHostPort(v); err == nil {
		v = h
	}
	v = strings.TrimSuffix(strings.Trim(v, "."), ".")
	return v
}

func validExplainDomain(v string) bool {
	return len(v) > 0 && len(v) <= 253 && explainHostRe.MatchString(v)
}

// matchRuleEntry applies the same semantics the Clash generator uses:
// full: exact, keyword: substring, bare value = domain or any subdomain,
// IP/CIDR entries never match a domain question.
func matchRuleEntry(entry, domain string) bool {
	entry = strings.ToLower(strings.TrimSpace(entry))
	switch {
	case strings.HasPrefix(entry, "full:"):
		return domain == strings.TrimSpace(entry[5:])
	case strings.HasPrefix(entry, "keyword:"):
		kw := strings.TrimSpace(entry[8:])
		return kw != "" && strings.Contains(domain, kw)
	case entry == "":
		return false
	case strings.Contains(entry, "/"), net.ParseIP(entry) != nil:
		return false
	default:
		return domain == entry || strings.HasSuffix(domain, "."+entry)
	}
}

func matchRuleList(raw, domain string) (string, bool) {
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		if matchRuleEntry(item, domain) {
			return item, true
		}
	}
	return "", false
}

// handleOutboundsExplain statically explains how the generated subscription
// would route a domain. It is an honest approximation: client-side rule sets
// in binary .mrs format and DNS/geo decisions cannot be evaluated here.
func (s *Server) handleOutboundsExplain(w http.ResponseWriter, r *http.Request) {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format != "clash" && format != "hiddify" && format != "json" {
		format = "clash"
	}
	domain := normalizeExplainDomain(r.URL.Query().Get("domain"))
	if !validExplainDomain(domain) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid domain"})
		return
	}
	lang := s.lang(r)
	res := explainResult{Domain: domain, Format: format}
	add := func(key, status, detail string) {
		res.Steps = append(res.Steps, explainStep{key, status, detail})
	}

	customBlock := s.setting("routing_block", "")
	customProxy := s.setting("routing_proxy", "")
	customDirect := s.setting("routing_direct", "")

	action := "proxy"
	if format == "clash" {
		matched := false
		for _, rc := range []struct{ raw, action, label string }{
			{customBlock, "block", "block"},
			{customProxy, "proxy", "proxy"},
			{customDirect, "direct", "direct"},
		} {
			if v, ok := matchRuleList(rc.raw, domain); ok {
				action = rc.action
				add("client_rule", "ok", fmt.Sprintf(T(lang, "explain.d_custom_rule"), T(lang, "explain.act_"+rc.action), v))
				matched = true
				break
			}
		}
		if !matched {
			add("client_rule", "info", T(lang, "explain.d_no_custom"))
		}
		if s.setting("routing_mode", "all") == "ru-direct" {
			add("ru_lists", "info", T(lang, "explain.d_ru_lists"))
		}
	} else {
		add("client_rule", "info", T(lang, "explain.d_outbounds_only"))
	}

	if action != "direct" && action != "block" {
		if cascades := s.activeCascades(); len(cascades) > 0 {
			c := cascades[0]
			hit := c.RouteMode == "all"
			detail := ""
			if !hit {
				if v, ok := matchRuleList(c.RouteDomains, domain); ok {
					hit = true
					detail = v
				}
			}
			if hit {
				action = "cascade"
				if detail != "" {
					add("cascade", "ok", fmt.Sprintf(T(lang, "explain.d_cascade_rule"), c.Name, detail))
				} else {
					add("cascade", "ok", fmt.Sprintf(T(lang, "explain.d_cascade_all"), c.Name))
				}
			} else {
				add("cascade", "info", fmt.Sprintf(T(lang, "explain.d_cascade_nomatch"), c.Name))
			}
		} else {
			add("cascade", "info", T(lang, "explain.d_no_cascade"))
		}
	}

	servers := make([]string, 0, 4)
	seen := make(map[string]bool)
	push := func(host string) {
		host = strings.TrimSpace(host)
		if host == "" || seen[host] {
			return
		}
		seen[host] = true
		servers = append(servers, host)
	}
	push(s.publicHost(r))
	if nodes, err := s.st.ListNodes(); err == nil {
		for _, n := range nodes {
			if n != nil && n.Enabled && n.LastSync != "" && nodeHealthy(n) && len(n.PortBindings) > 0 {
				push(n.PublicHost)
			}
		}
	}
	if eps, err := s.st.ListEndpoints(); err == nil {
		for _, e := range eps {
			if e != nil && e.Enabled && len(e.PortBindings) > 0 {
				push(e.Host)
			}
		}
	}
	if len(servers) > 0 {
		add("servers", "info", fmt.Sprintf(T(lang, "explain.d_servers"), strings.Join(servers, ", ")))
	}
	switch {
	case action != "proxy":
		// DIRECT/REJECT/CASCADE decisions bypass the AUTO group.
	case len(servers) > 1 && (format == "clash" || format == "hiddify"):
		group := T(lang, "explain.d_group_fallback")
		if format == "hiddify" {
			group = T(lang, "explain.d_group_urltest")
		}
		add("group", "ok", group)
	case len(servers) > 1:
		add("group", "warn", T(lang, "explain.d_group_manual"))
	default:
		add("group", "info", T(lang, "explain.d_single"))
	}
	res.Conclusion = action
	writeJSON(w, http.StatusOK, res)
}
