package share

import (
	"strings"
	"testing"
)

func TestClashRoutingAllKeepsLegacyProfile(t *testing.T) {
	p := testProfile()
	if got, want := p.ClashYAMLRouted(RoutingConfig{Mode: "all"}), p.ClashYAML(); got != want {
		t.Fatal("all mode must preserve the historical Clash profile")
	}
}

func TestClashRoutingRuDirect(t *testing.T) {
	p := testProfile()
	got := p.ClashYAMLRouted(RoutingConfig{
		Mode:           "ru-direct",
		RuDomainsURL:   "https://panel.example/abc/rules/ru-domains.mrs",
		RuWhitelistURL: "https://panel.example/abc/rules/ru-whitelist.mrs",
		RuIPURL:        "https://panel.example/abc/rules/ru-ip.mrs",
		CustomProxy:    "youtube.com, keyword:googlevideo",
		CustomDirect:   "full:example.ru, 192.0.2.0/24",
		CustomBlock:    "ads.example.com",
	})
	for _, want := range []string{
		"enhanced-mode: fake-ip",
		"rule-providers:",
		"RULE-SET,ru-domains,DIRECT",
		"RULE-SET,ru-whitelist,DIRECT",
		"RULE-SET,ru-ip,DIRECT,no-resolve",
		"DOMAIN-SUFFIX,youtube.com,PROXY",
		"DOMAIN-KEYWORD,googlevideo,PROXY",
		"DOMAIN,example.ru,DIRECT",
		"IP-CIDR,192.0.2.0/24,DIRECT,no-resolve",
		"DOMAIN-SUFFIX,ads.example.com,REJECT",
		"MATCH,PROXY",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ru-direct profile misses %q", want)
		}
	}
	// Custom proxy must be emitted before the Russian direct providers.
	if strings.Index(got, "DOMAIN-SUFFIX,youtube.com,PROXY") > strings.Index(got, "RULE-SET,ru-domains,DIRECT") {
		t.Fatal("custom proxy rule must precede the Russian direct list")
	}
}
