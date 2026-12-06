package cli

import "testing"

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
	if got := cliBetaCommit("0.5.5-beta.abcdef0"); got != "abcdef0" {
		t.Fatalf("beta commit = %q", got)
	}
	if !cliSameCommit("abcdef0", "abcdef0123456789") {
		t.Fatal("short and full commit must match")
	}
}
