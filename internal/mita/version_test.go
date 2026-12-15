package mita

import "testing"

func TestSupportsExtendedTCPFragment(t *testing.T) {
	cases := map[string]bool{
		"3.40.0":             false,
		"mita 3.40.0 (demo)": false,
		"3.41.0":             true,
		"mita 3.41.0":        true,
		"v3.42.1":            true,
		"4.0.0":              true,
		"":                   false,
		"unknown":            false,
	}
	for version, want := range cases {
		if got := SupportsExtendedTCPFragment(version); got != want {
			t.Errorf("SupportsExtendedTCPFragment(%q) = %v, want %v", version, got, want)
		}
	}
}
