// Package sysmon samples host metrics for the dashboard.
package sysmon

import (
	"sync"
	"time"
)

// CPUStats contains processor usage and load information.
type CPUStats struct {
	Percent float64   `json:"percent"`
	PerCore []float64 `json:"per_core,omitempty"`
	Cores   int       `json:"cores"`
	Model   string    `json:"model,omitempty"`
	Load1   float64   `json:"load1"`
	Load5   float64   `json:"load5"`
	Load15  float64   `json:"load15"`
}

// MemoryStats contains RAM or swap usage.
type MemoryStats struct {
	Used      uint64  `json:"used"`
	Total     uint64  `json:"total"`
	Available uint64  `json:"available,omitempty"`
	Cached    uint64  `json:"cached,omitempty"`
	Percent   float64 `json:"percent"`
}

// DiskStats contains root filesystem and I/O counters.
type DiskStats struct {
	Used       uint64  `json:"used"`
	Total      uint64  `json:"total"`
	Free       uint64  `json:"free"`
	Percent    float64 `json:"percent"`
	ReadBytes  uint64  `json:"read_bytes"`
	WriteBytes uint64  `json:"write_bytes"`
	ReadRate   float64 `json:"read_rate"`
	WriteRate  float64 `json:"write_rate"`
}

// NetworkStats contains interface counters and socket counts.
type NetworkStats struct {
	Interface string  `json:"interface,omitempty"`
	Up        float64 `json:"up"`
	Down      float64 `json:"down"`
	Sent      uint64  `json:"sent"`
	Recv      uint64  `json:"recv"`
	TCP       int     `json:"tcp"`
	UDP       int     `json:"udp"`
}

// Process is one entry of the dashboard process list.
type Process struct {
	PID    int     `json:"pid"`
	Name   string  `json:"name"`
	CPU    float64 `json:"cpu"`
	Memory uint64  `json:"memory"`
}

// Snapshot is one point-in-time view of the host.
type Snapshot struct {
	Available     bool         `json:"available"`
	At            time.Time    `json:"at"`
	Hostname      string       `json:"hostname,omitempty"`
	OS            string       `json:"os,omitempty"`
	Kernel        string       `json:"kernel,omitempty"`
	Arch          string       `json:"arch,omitempty"`
	Uptime        string       `json:"uptime,omitempty"`
	UptimeSeconds int64        `json:"uptime_seconds"`
	CPU           CPUStats     `json:"cpu"`
	Memory        MemoryStats  `json:"memory"`
	Swap          MemoryStats  `json:"swap"`
	Disk          DiskStats    `json:"disk"`
	Network       NetworkStats `json:"network"`
	Processes     []Process    `json:"processes,omitempty"`

	cpuTotal  uint64
	cpuIdle   uint64
	coreTotal []uint64
	coreIdle  []uint64
	procTicks map[int]uint64
}

// Point is one sample in the rolling history used by sparklines.
type Point struct {
	At      int64   `json:"at"`
	CPU     float64 `json:"cpu"`
	Memory  float64 `json:"memory"`
	Swap    float64 `json:"swap"`
	Disk    float64 `json:"disk"`
	NetUp   float64 `json:"net_up"`
	NetDown float64 `json:"net_down"`
	TCP     int     `json:"tcp"`
	UDP     int     `json:"udp"`
}

// Sampler keeps a live snapshot and a bounded in-memory history.
type Sampler struct {
	interval  time.Duration
	retention time.Duration

	mu      sync.RWMutex
	current Snapshot
	history []Point

	startOnce sync.Once
}

// New creates a sampler. interval is the sampling cadence; retention is the
// length of the sparkline history (one hour on the dashboard).
func New(interval, retention time.Duration) *Sampler {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if retention <= 0 {
		retention = time.Hour
	}
	return &Sampler{interval: interval, retention: retention}
}

// Start begins sampling in the background. It is safe to call more than once.
func (s *Sampler) Start() {
	s.startOnce.Do(func() {
		s.sample()
		go func() {
			ticker := time.NewTicker(s.interval)
			defer ticker.Stop()
			for range ticker.C {
				s.sample()
			}
		}()
	})
}

func (s *Sampler) sample() {
	s.mu.Lock()
	prev := s.current
	s.mu.Unlock()

	next := collect(prev)
	if next.At.IsZero() {
		next.At = time.Now()
	}

	s.mu.Lock()
	s.current = next
	if next.Available {
		s.history = append(s.history, pointFromSnapshot(next))
		cutoff := next.At.Add(-s.retention).Unix()
		first := 0
		for first < len(s.history) && s.history[first].At < cutoff {
			first++
		}
		if first > 0 {
			s.history = append([]Point(nil), s.history[first:]...)
		}
	}
	s.mu.Unlock()
}

func pointFromSnapshot(s Snapshot) Point {
	return Point{
		At:      s.At.Unix(),
		CPU:     s.CPU.Percent,
		Memory:  s.Memory.Percent,
		Swap:    s.Swap.Percent,
		Disk:    s.Disk.Percent,
		NetUp:   s.Network.Up,
		NetDown: s.Network.Down,
		TCP:     s.Network.TCP,
		UDP:     s.Network.UDP,
	}
}

// Current returns the latest snapshot.
func (s *Sampler) Current() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// History returns a copy of the rolling history.
func (s *Sampler) History() []Point {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Point, len(s.history))
	copy(out, s.history)
	return out
}
