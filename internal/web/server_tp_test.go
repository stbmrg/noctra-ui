package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func tpForm(values map[string]string) *http.Request {
	v := url.Values{}
	for k, val := range values {
		v.Set(k, val)
	}
	req := httptest.NewRequest("POST", "/server", strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestBuildTrafficPatternExtendedFragment(t *testing.T) {
	req := tpForm(map[string]string{
		"tp_enable":             "on",
		"tp_frag_enable":        "on",
		"tp_frag_ms":            "20",
		"tp_frag_target":        mita.TCPFragmentTargetFirstWrite,
		"tp_frag_min":           "8",
		"tp_frag_max":           "16",
		"tp_frag_max_fragments": "2",
	})
	tp, errs := buildTrafficPattern(req)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if tp == nil || tp.TCPFragment == nil {
		t.Fatal("fragment pattern missing")
	}
	f := tp.TCPFragment
	if f.Target != mita.TCPFragmentTargetFirstWrite || f.MinLen != 8 || f.MaxLen != 16 || f.MaxFragments != 2 {
		t.Fatalf("fragment = %+v", f)
	}
	if !f.Extended() {
		t.Fatal("expected extended fragment pattern")
	}
}

func TestBuildTrafficPatternRejectsBadFragment(t *testing.T) {
	cases := []map[string]string{
		{"tp_frag_target": "BROKEN"},
		{"tp_frag_min": "2048"},
		{"tp_frag_max": "2048"},
		{"tp_frag_min": "32", "tp_frag_max": "16"},
		{"tp_frag_max_fragments": "1"},
		{"tp_frag_max_fragments": "17"},
	}
	for _, extra := range cases {
		values := map[string]string{"tp_enable": "on", "tp_frag_enable": "on", "tp_frag_ms": "10"}
		for k, v := range extra {
			values[k] = v
		}
		if _, errs := buildTrafficPattern(tpForm(values)); len(errs) == 0 {
			t.Errorf("expected validation error for %v", extra)
		}
	}
}

func TestStripUnsupportedTrafficPattern(t *testing.T) {
	cfg := func() *mita.ServerConfig {
		return &mita.ServerConfig{TrafficPattern: &mita.TrafficPattern{
			TCPFragment: &mita.TCPFragment{
				Enable: true, MaxSleepMs: 20,
				Target: mita.TCPFragmentTargetFirstWrite, MinLen: 8, MaxLen: 16, MaxFragments: 2,
			},
		}}
	}
	old := cfg()
	if !stripUnsupportedTrafficPattern(old, "mita 3.40.0") {
		t.Fatal("expected extended fields to be stripped for mita 3.40.0")
	}
	f := old.TrafficPattern.TCPFragment
	if f.Target != "" || f.MinLen != 0 || f.MaxLen != 0 || f.MaxFragments != 0 {
		t.Fatalf("extended fields were not stripped: %+v", f)
	}
	if !f.Enable || f.MaxSleepMs != 20 {
		t.Fatalf("base fragment fields must be preserved: %+v", f)
	}
	newer := cfg()
	if stripUnsupportedTrafficPattern(newer, "mita 3.41.0") {
		t.Fatal("mita 3.41.0 must keep the extended fields")
	}
	if newer.TrafficPattern.TCPFragment.Target != mita.TCPFragmentTargetFirstWrite {
		t.Fatalf("extended fields were stripped for a supported version: %+v", newer.TrafficPattern.TCPFragment)
	}
}

func TestNetworkFingerprintIgnoresUserHint(t *testing.T) {
	withHint := &mita.ServerConfig{AdvancedSettings: &mita.AdvancedSettings{UserHintIsMandatory: true}}
	without := &mita.ServerConfig{}
	if networkFingerprint(withHint) != networkFingerprint(without) {
		t.Fatalf("user hint must not affect the network fingerprint: %q vs %q",
			networkFingerprint(withHint), networkFingerprint(without))
	}
	withMetrics := &mita.ServerConfig{AdvancedSettings: &mita.AdvancedSettings{UserHintIsMandatory: true, MetricsLoggingInterval: "10m"}}
	if networkFingerprint(withMetrics) == networkFingerprint(without) {
		t.Fatal("metrics interval must still affect the network fingerprint")
	}
}
