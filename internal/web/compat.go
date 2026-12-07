package web

import "fmt"

// compatRow is one row of the subscription compatibility matrix. Cell values
// are grounded in the actual generators in internal/share, not in vendor docs.
type compatRow struct {
	Feature  string
	Clash    string
	Hiddify  string
	Official string
	Links    string
}

type compatFinding struct {
	Status string
	Text   string
}

type compatReport struct {
	Rows     []compatRow
	Findings []compatFinding
}

// compatReport builds the client compatibility matrix plus findings about the
// current configuration that affect what clients can actually do with it.
func (s *Server) compatReport(lang string) *compatReport {
	rep := &compatReport{Rows: []compatRow{
		{"TCP + UDP", "✓", "✓ (отдельные outbound)", "✓", "✓"},
		{"multiple ports", "✓", "✓", "✓", "✓"},
		{"port-range", "✓", "✓", "✓", "—"},
		{"MTU", "— (не пишется)", "—", "✓ (профиль)", "✓ (mtu=)"},
		{"multiplexing", "✓", "✓", "✓", "✓"},
		{"handshake-mode", "✓", "✓", "✓", "✓"},
		{"traffic-pattern", "✓", "—", "—", "частично (mierus)"},
		{"auto failover", "✓ (fallback)", "✓ (urltest)", "— (ручное)", "—"},
		{"RU-direct rules", "✓", "—", "—", "—"},
		{"multi-server", "✓", "✓", "✓ (одинаковые пароли)", "◐ (mieru:// при одинаковых)"},
	}}
	if s.setting("routing_mode", "all") == "ru-direct" {
		rep.Findings = append(rep.Findings, compatFinding{"info", T(lang, "outbounds.compat_ru_only_clash")})
	}
	nodes, _ := s.st.ListNodes()
	enabledNodes := 0
	drift := 0
	for _, n := range nodes {
		if n == nil || !n.Enabled {
			continue
		}
		enabledNodes++
		if nodeRevisionDrift(n) {
			drift++
		}
	}
	if enabledNodes > 0 {
		rep.Findings = append(rep.Findings, compatFinding{"info", fmt.Sprintf(T(lang, "outbounds.compat_nodes_passwords"), enabledNodes)})
	}
	if drift > 0 {
		rep.Findings = append(rep.Findings, compatFinding{"warn", fmt.Sprintf(T(lang, "outbounds.compat_nodes_drift"), drift)})
	}
	if eps, err := s.st.ListEndpoints(); err == nil && len(eps) >= maxEndpoints-2 {
		rep.Findings = append(rep.Findings, compatFinding{"warn", fmt.Sprintf(T(lang, "outbounds.compat_endpoint_limit"), len(eps), maxEndpoints)})
	}
	return rep
}
