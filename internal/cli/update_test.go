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
