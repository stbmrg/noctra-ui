package sysmon

import (
	"testing"
	"time"
)

func TestPointFromSnapshot(t *testing.T) {
	at := time.Unix(1700000000, 0)
	s := Snapshot{
		Available: true,
		At:        at,
		CPU:       CPUStats{Percent: 12.5},
		Memory:    MemoryStats{Percent: 50},
		Swap:      MemoryStats{Percent: 2},
		Disk:      DiskStats{Percent: 60},
		Network:   NetworkStats{Up: 100, Down: 200, TCP: 3, UDP: 1},
	}
	p := pointFromSnapshot(s)
	if p.At != at.Unix() || p.CPU != 12.5 || p.Memory != 50 || p.Swap != 2 || p.Disk != 60 || p.NetUp != 100 || p.NetDown != 200 || p.TCP != 3 || p.UDP != 1 {
		t.Fatalf("unexpected point: %+v", p)
	}
}

func TestSamplerCurrentAndHistoryAreSafeWithoutSamples(t *testing.T) {
	s := New(time.Second, time.Minute)
	if got := s.History(); len(got) != 0 {
		t.Fatalf("empty sampler history = %d points", len(got))
	}
	_ = s.Current()
}
