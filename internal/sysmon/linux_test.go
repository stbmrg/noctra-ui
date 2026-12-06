//go:build linux

package sysmon

import "testing"

func TestPercentDelta(t *testing.T) {
	cases := []struct {
		prevTotal, prevIdle, total, idle uint64
		want                             float64
	}{
		{0, 0, 100, 40, 0},
		{100, 40, 200, 80, 60},
		{100, 40, 200, 140, 0},
		{200, 140, 100, 90, 0},
	}
	for _, tc := range cases {
		if got := percentDelta(tc.prevTotal, tc.prevIdle, tc.total, tc.idle); got != tc.want {
			t.Errorf("percentDelta(%d,%d,%d,%d) = %v, want %v", tc.prevTotal, tc.prevIdle, tc.total, tc.idle, got, tc.want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	if got := formatDuration(3661); got != "1h1m0s" {
		t.Fatalf("formatDuration = %q", got)
	}
	if got := formatDuration(0); got != "—" {
		t.Fatalf("formatDuration(0) = %q", got)
	}
}
