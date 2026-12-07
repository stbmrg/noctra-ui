package share

import (
	"fmt"
	"net"
	"strings"
)

// RoutingConfig contains only the routing parts of a Clash profile. The
// default ("all") mode intentionally uses the historical ClashYAML output.
type RoutingConfig struct {
	Mode           string
	RuDomainsURL   string
	RuWhitelistURL string
	RuIPURL        string
	CustomDirect   string
	CustomProxy    string
	CustomBlock    string
}

func clashRuleLines(raw, action string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		lower := strings.ToLower(item)
		switch {
		case strings.HasPrefix(lower, "full:"):
			if v := strings.TrimSpace(item[5:]); v != "" {
				out = append(out, "DOMAIN,"+v+","+action)
			}
		case strings.HasPrefix(lower, "keyword:"):
			if v := strings.TrimSpace(item[8:]); v != "" {
				out = append(out, "DOMAIN-KEYWORD,"+v+","+action)
			}
		case strings.Contains(item, "/"):
			if _, _, err := net.ParseCIDR(item); err == nil {
				out = append(out, "IP-CIDR,"+item+","+action+",no-resolve")
			}
		default:
			if ip := net.ParseIP(item); ip != nil {
				out = append(out, "IP-CIDR,"+ip.String()+"/32,"+action+",no-resolve")
				continue
			}
			out = append(out, "DOMAIN-SUFFIX,"+item+","+action)
		}
	}
	return out
}

func clashRuleProviders(b *strings.Builder, cfg RoutingConfig) {
	providers := []struct {
		name, behavior, format, url string
	}{
		{"ru-domains", "domain", "mrs", cfg.RuDomainsURL},
		{"ru-whitelist", "domain", "mrs", cfg.RuWhitelistURL},
		{"ru-ip", "ipcidr", "mrs", cfg.RuIPURL},
	}
	b.WriteString("rule-providers:\n")
	for _, p := range providers {
		if strings.TrimSpace(p.url) == "" {
			continue
		}
		fmt.Fprintf(b, "  %s:\n", p.name)
		b.WriteString("    type: http\n")
		fmt.Fprintf(b, "    behavior: %s\n", p.behavior)
		fmt.Fprintf(b, "    format: %s\n", p.format)
		fmt.Fprintf(b, "    url: %s\n", yamlQuote(p.url))
		fmt.Fprintf(b, "    path: ./rules/%s.%s\n", p.name, p.format)
		b.WriteString("    interval: 86400\n")
	}
}

// ClashYAMLRouted returns the historical all-through-proxy profile unless
// Mode is ru-direct. Custom rules are emitted before the Russian rule sets so
// a user's direct/proxy/block choice always wins.
func (p Profile) ClashYAMLRouted(cfg RoutingConfig) string {
	if cfg.Mode != "ru-direct" {
		return p.ClashYAML()
	}
	var b strings.Builder
	b.WriteString("# Noctra UI — mihomo / Clash Meta profile (Russia direct)\n")
	b.WriteString("mixed-port: 7890\nallow-lan: false\nmode: rule\nlog-level: info\nipv6: true\n")
	b.WriteString("dns:\n  enable: true\n  enhanced-mode: fake-ip\n")
	b.WriteString("  nameserver: [https://1.1.1.1/dns-query]\n")
	b.WriteString("  proxy-server-nameserver: [77.88.8.8]\n")
	b.WriteString("  nameserver-policy:\n")
	if cfg.RuDomainsURL != "" {
		b.WriteString("    \"rule-set:ru-domains\": [77.88.8.8]\n")
	}
	if cfg.RuWhitelistURL != "" {
		b.WriteString("    \"rule-set:ru-whitelist\": [77.88.8.8]\n")
	}
	clashRuleProviders(&b, cfg)
	b.WriteString("proxies:\n")
	names := make([]string, 0, len(p.Ports))
	for _, pb := range p.Ports {
		name := fmt.Sprintf("%s · mieru %s %s", p.Username, strings.ToUpper(pb.Protocol), bindingPort(pb))
		if p.Remark != "" {
			name = p.Remark + " · " + strings.ToUpper(pb.Protocol) + " " + bindingPort(pb)
		}
		names = append(names, name)
		b.WriteString("  - name: " + yamlQuote(name) + "\n")
		b.WriteString("    type: mieru\n")
		b.WriteString("    server: " + yamlQuote(p.Host) + "\n")
		if pb.PortRange != "" {
			b.WriteString("    port-range: " + yamlQuote(pb.PortRange) + "\n")
		} else {
			fmt.Fprintf(&b, "    port: %d\n", pb.Port)
		}
		b.WriteString("    transport: " + strings.ToUpper(pb.Protocol) + "\n")
		b.WriteString("    udp: true\n")
		b.WriteString("    username: " + yamlQuote(p.Username) + "\n")
		b.WriteString("    password: " + yamlQuote(p.Password) + "\n")
		b.WriteString("    multiplexing: " + p.multiplexing() + "\n")
		b.WriteString("    handshake-mode: " + p.handshake() + "\n")
		if p.TrafficPattern != "" {
			b.WriteString("    traffic-pattern: " + yamlQuote(p.TrafficPattern) + "\n")
		}
	}
	b.WriteString("proxy-groups:\n")
	b.WriteString("  - name: PROXY\n    type: select\n    proxies:\n")
	for _, n := range names {
		b.WriteString("      - " + yamlQuote(n) + "\n")
	}
	b.WriteString("      - DIRECT\n")
	b.WriteString("rules:\n")
	for _, line := range []string{
		"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
		"IP-CIDR,172.16.0.0/12,DIRECT,no-resolve",
		"IP-CIDR,192.168.0.0/16,DIRECT,no-resolve",
		"IP-CIDR,127.0.0.0/8,DIRECT,no-resolve",
	} {
		b.WriteString("  - " + line + "\n")
	}
	for _, line := range clashRuleLines(cfg.CustomBlock, "REJECT") {
		b.WriteString("  - " + line + "\n")
	}
	for _, line := range clashRuleLines(cfg.CustomProxy, "PROXY") {
		b.WriteString("  - " + line + "\n")
	}
	for _, line := range clashRuleLines(cfg.CustomDirect, "DIRECT") {
		b.WriteString("  - " + line + "\n")
	}
	if cfg.RuWhitelistURL != "" {
		b.WriteString("  - RULE-SET,ru-whitelist,DIRECT\n")
	}
	if cfg.RuDomainsURL != "" {
		b.WriteString("  - RULE-SET,ru-domains,DIRECT\n")
	}
	if cfg.RuIPURL != "" {
		b.WriteString("  - RULE-SET,ru-ip,DIRECT,no-resolve\n")
	}
	b.WriteString("  - MATCH,PROXY\n")
	return b.String()
}
