package web

import (
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func TestPrepareEgressRules(t *testing.T) {
	cfg := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{
		{Name: "YouTube", DomainNames: []string{"youtube.com"}, Action: "PROXY", ProxyNames: []string{"germany"}},
		{Name: "Off", Disabled: true, DomainNames: []string{"example.com"}, Action: "DIRECT"},
	}}}
	prepareEgressRules(cfg)
	if len(cfg.Egress.Rules) != 1 {
		t.Fatalf("disabled rule was not removed: %+v", cfg.Egress.Rules)
	}
	if cfg.Egress.Rules[0].Name != "" || cfg.Egress.Rules[0].Disabled {
		t.Fatal("panel-only rule metadata must be stripped before sending to mita")
	}
	if cfg.Egress.Rules[0].DomainNames[0] != "youtube.com" || cfg.Egress.Rules[0].Action != "PROXY" {
		t.Fatal("rule payload must be preserved")
	}
}

func TestNetworkFingerprintIgnoresRuleMetadata(t *testing.T) {
	a := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{{Name: "YouTube", DomainNames: []string{"youtube.com"}, Action: "DIRECT"}}}}
	b := &mita.ServerConfig{Egress: &mita.Egress{Rules: []mita.EgressRule{{Name: "Video", Disabled: true, DomainNames: []string{"youtube.com"}, Action: "DIRECT"}}}}
	if networkFingerprint(a) != networkFingerprint(b) {
		t.Fatal("renaming or disabling a rule must not affect the network fingerprint")
	}
}
