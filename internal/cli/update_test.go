package cli

import (
	"bufio"
	"strings"
	"testing"
)

func TestCLIVersionNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"0.5.4", "0.5.3", true},
		{"v0.5.4", "0.5.3", true},
		{"0.5.3", "0.5.3", false},
		{"0.5.3", "0.5.4", false},
		{"0.5.3-beta.abc", "0.5.3", false},
		{"mita 3.41.0", "3.40.0", true},
		{"mita 3.40.0", "3.40.0", false},
	}
	for _, tc := range cases {
		if got := cliVersionNewer(tc.latest, tc.current); got != tc.want {
			t.Errorf("cliVersionNewer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}
func TestCLIStableUpdateAvailable(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"0.5.1", "0.5.0", true},
		{"0.5.0", "0.5.0", false},
		{"0.5.0", "0.5.0-beta.abcdef0", true},
		{"0.5.0", "0.5.0-dev.abcdef0", true},
		{"0.4.9", "0.5.0-beta.abcdef0", false},
	}
	for _, tc := range cases {
		if got := cliStableUpdateAvailable(tc.latest, tc.current); got != tc.want {
			t.Errorf("cliStableUpdateAvailable(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestCLIReleaseCommit(t *testing.T) {
	if got := cliReleaseCommit("Rolling beta\n\n- Commit: `abcdef0123456789`\n"); got != "abcdef0123456789" {
		t.Fatalf("commit = %q", got)
	}
	if got := cliBetaCommit("0.6.2-beta.abcdef0"); got != "abcdef0" {
		t.Fatalf("beta commit = %q", got)
	}
	if !cliSameCommit("abcdef0", "abcdef0123456789") {
		t.Fatal("short and full commit must match")
	}
}

func TestCLIChoosePanelChannel(t *testing.T) {
	cases := []struct {
		input   string
		channel string
		nav     menuNav
	}{
		{"1\n", "stable", menuNavNone},
		{"\n", "stable", menuNavNone},
		{"stable\n", "stable", menuNavNone},
		{"2\n", "beta", menuNavNone},
		{"beta\n", "beta", menuNavNone},
		{"3\n", "", menuNavBack},
		{"back\n", "", menuNavBack},
		{"0\n", "", menuNavExit},
		{"invalid\n2\n", "beta", menuNavNone},
	}
	for _, tc := range cases {
		r := bufio.NewReader(strings.NewReader(tc.input))
		channel, nav := choosePanelChannel(r)
		if channel != tc.channel || nav != tc.nav {
			t.Errorf("input %q: channel=%q nav=%v, want %q/%v", tc.input, channel, nav, tc.channel, tc.nav)
		}
	}
}

func TestCLIMenuNavigation(t *testing.T) {
	cases := []struct {
		name string
		run  func(*bufio.Reader) menuNav
		back string
		exit string
	}{
		{"update", updateMenu, "4\n", "0\n"},
		{"backup", backupMenu, "7\n", "0\n"},
		{"schedule", backupScheduleMenu, "6\n", "0\n"},
	}
	for _, tc := range cases {
		if got := tc.run(bufio.NewReader(strings.NewReader(tc.back))); got != menuNavBack {
			t.Errorf("%s back: got %v, want menuNavBack", tc.name, got)
		}
		if got := tc.run(bufio.NewReader(strings.NewReader(tc.exit))); got != menuNavExit {
			t.Errorf("%s exit: got %v, want menuNavExit", tc.name, got)
		}
	}
	if got := updateMenu(bufio.NewReader(strings.NewReader("1\n3\n4\n"))); got != menuNavBack {
		t.Errorf("channel back then update back: got %v, want menuNavBack", got)
	}
	if got := updateMenu(bufio.NewReader(strings.NewReader("1\n0\n"))); got != menuNavExit {
		t.Errorf("channel exit: got %v, want menuNavExit", got)
	}
}
