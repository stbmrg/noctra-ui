package cli

import (
	"strings"
	"testing"
)

func TestParseArgsInterspersed(t *testing.T) {
	p, err := parseArgs([]string{"alice", "--quota", "10GB", "--dry-run", "--note=hello world", "extra"},
		map[string]bool{"quota": true, "note": true},
		map[string]bool{"dry-run": true})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.pos) != 2 || p.pos[0] != "alice" || p.pos[1] != "extra" {
		t.Fatalf("pos = %v", p.pos)
	}
	if p.values["quota"] != "10GB" || p.values["note"] != "hello world" || !p.bools["dry-run"] {
		t.Fatalf("parsed = %+v", p)
	}
}

func TestParseArgsErrors(t *testing.T) {
	if _, err := parseArgs([]string{"--nope"}, nil, nil); err == nil || !strings.Contains(err.Error(), "unknown flag") {
		t.Fatalf("err = %v", err)
	}
	if _, err := parseArgs([]string{"--quota"}, map[string]bool{"quota": true}, nil); err == nil || !strings.Contains(err.Error(), "requires a value") {
		t.Fatalf("err = %v", err)
	}
	if _, err := parseArgs([]string{"-x"}, nil, nil); err == nil {
		t.Fatal("short unknown flag must be rejected")
	}
}

func TestParseQuotaMB(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"50GB", 50 * 1024, true},
		{"50G", 50 * 1024, true},
		{"500MB", 500, true},
		{"500M", 500, true},
		{"10", 10 * 1024, true},
		{"0", 0, true},
		{"off", 0, false},
		{"-1", 0, false},
		{"abc", 0, false},
	}
	for _, tc := range cases {
		got, err := parseQuotaMB(tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("parseQuotaMB(%q) err = %v, want ok=%v", tc.in, err, tc.ok)
			continue
		}
		if tc.ok && got != tc.want {
			t.Errorf("parseQuotaMB(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestFormatQuota(t *testing.T) {
	if got := formatQuota(30, 50*1024); got != "50 GB / 30d" {
		t.Fatalf("got %q", got)
	}
	if got := formatQuota(0, 0); got != "unlimited" {
		t.Fatalf("got %q", got)
	}
	if got := formatQuota(7, 500); got != "500 MB / 7d" {
		t.Fatalf("got %q", got)
	}
}

func TestOsc52Sequence(t *testing.T) {
	seq := osc52Sequence("hello")
	if !strings.HasPrefix(seq, "\x1b]52;c;") || !strings.HasSuffix(seq, "\x07") {
		t.Fatalf("sequence = %q", seq)
	}
	if seq != "\x1b]52;c;aGVsbG8=\x07" {
		t.Fatalf("sequence = %q", seq)
	}
}
