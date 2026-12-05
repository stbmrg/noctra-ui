package web

import "testing"

func TestVersionNewer(t *testing.T) {
	cases := []struct {
		latest, installed string
		want              bool
	}{
		{"3.41.0", "3.40.0", true},
		{"v3.40.1", "3.40.0", true},
		{"3.40.0", "3.40.0", false},
		{"3.39.9", "3.40.0", false},
		{"4.0", "3.99.99", true},
	}
	for _, tc := range cases {
		if got := versionNewer(tc.latest, tc.installed); got != tc.want {
			t.Errorf("versionNewer(%q, %q) = %v, want %v", tc.latest, tc.installed, got, tc.want)
		}
	}
}
