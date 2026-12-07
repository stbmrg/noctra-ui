package web

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func TestFilterBindings(t *testing.T) {
	bindings := []mita.PortBinding{
		{Port: 42242, Protocol: "TCP"},
		{PortRange: "20200-20210", Protocol: "UDP"},
	}
	out, errs := filterBindings(bindings, map[string]bool{"TCP": true, "UDP": true})
	if len(out) != 2 || len(errs) != 0 {
		t.Fatalf("both transports: out=%v errs=%v", out, errs)
	}
	out, errs = filterBindings(bindings, map[string]bool{"TCP": true})
	if len(out) != 1 || out[0].Protocol != "TCP" || len(errs) != 0 {
		t.Fatalf("tcp only: out=%v errs=%v", out, errs)
	}
	out, errs = filterBindings(bindings, map[string]bool{"UDP": true})
	if len(out) != 1 || out[0].Protocol != "UDP" || len(errs) != 0 {
		t.Fatalf("udp only: out=%v errs=%v", out, errs)
	}
	if _, errs = filterBindings(bindings, map[string]bool{}); len(errs) == 0 {
		t.Fatal("both transports disabled must be rejected")
	}
	if _, errs = filterBindings(nil, map[string]bool{"UDP": true}); len(errs) == 0 {
		t.Fatal("enabled transport without ports must be rejected")
	}
}

func TestParseTransports(t *testing.T) {
	form := url.Values{"transports": {"TCP", "UDP", "bogus"}}
	r := httptest.NewRequest("POST", "/server", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := r.ParseForm(); err != nil {
		t.Fatal(err)
	}
	got := parseTransports(r)
	if !got["TCP"] || !got["UDP"] || len(got) != 2 {
		t.Fatalf("parseTransports = %v", got)
	}
}

func TestParseEgressAllowsCascadeAction(t *testing.T) {
	e, errs := parseEgress(`{"rules":[{"domainNames":["youtube.com"],"action":"CASCADE"}]}`)
	if len(errs) != 0 || e == nil || len(e.Rules) != 1 || e.Rules[0].Action != "CASCADE" {
		t.Fatalf("CASCADE rule rejected: e=%+v errs=%v", e, errs)
	}
}

func TestParsePortBindings(t *testing.T) {
	form := url.Values{
		"pb_protocol": {"TCP", "UDP"},
		"pb_value":    {"42242", "20200-20210"},
	}
	r := httptest.NewRequest("POST", "/server", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if err := r.ParseForm(); err != nil {
		t.Fatal(err)
	}
	got, errs := parsePortBindings(r)
	if len(errs) != 0 || len(got) != 2 {
		t.Fatalf("valid bindings: got=%v errs=%v", got, errs)
	}
	if got[0].Port != 42242 || got[0].Protocol != "TCP" || got[1].PortRange != "20200-20210" {
		t.Fatalf("unexpected bindings: %v", got)
	}

	for _, bad := range []string{"80", "70000", "100-200", "abc"} {
		form := url.Values{"pb_protocol": {"TCP"}, "pb_value": {bad}}
		r := httptest.NewRequest("POST", "/server", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_ = r.ParseForm()
		if _, errs := parsePortBindings(r); len(errs) == 0 {
			t.Fatalf("port %q must be rejected", bad)
		}
	}
}
