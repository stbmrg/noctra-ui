package web

import (
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func TestStripEgressRuleNames(t *testing.T) {
	cfg := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{
		{Name: "YouTube", DomainNames: []string{"youtube.com"}, Action: "PROXY", ProxyNames: []string{"germany"}},
	}}}
	stripEgressRuleNames(cfg)
	if cfg.Egress.Rules[0].Name != "" {
		t.Fatal("rule name must be stripped before sending to mita")
	}
	if cfg.Egress.Rules[0].DomainNames[0] != "youtube.com" || cfg.Egress.Rules[0].Action != "PROXY" {
		t.Fatal("rule payload must be preserved")
	}
}

func TestNetworkFingerprintIgnoresRuleNames(t *testing.T) {
	a := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{{Name: "YouTube", DomainNames: []string{"youtube.com"}, Action: "DIRECT"}}}}
	b := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{{Name: "Video", DomainNames: []string{"youtube.com"}, Action: "DIRECT"}}}}
	if networkFingerprint(a) != networkFingerprint(b) {
		t.Fatal("renaming a rule must not trigger a network restart")
	}
}
