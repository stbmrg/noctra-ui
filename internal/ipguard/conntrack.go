package ipguard

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// PortRange is one mieru port binding expressed as an inclusive interval.
type PortRange struct {
	Lo int
	Hi int
}

func (p PortRange) Contains(port int) bool {
	return port >= p.Lo && port <= p.Hi
}

func (p PortRange) String() string {
	if p.Lo == p.Hi {
		return strconv.Itoa(p.Lo)
	}
	return fmt.Sprintf("%d-%d", p.Lo, p.Hi)
}

// ParsePortRanges accepts mita port tokens ("42242", "20200-20210").
func ParsePortRanges(tokens []string) ([]PortRange, error) {
	var out []PortRange
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		lo, hi := tok, tok
		if a, b, ok := strings.Cut(tok, "-"); ok {
			lo, hi = strings.TrimSpace(a), strings.TrimSpace(b)
		}
		l, err1 := strconv.Atoi(lo)
		h, err2 := strconv.Atoi(hi)
		if err1 != nil || err2 != nil || l < 1 || h > 65535 || l > h {
			return nil, fmt.Errorf("invalid port %q", tok)
		}
		out = append(out, PortRange{Lo: l, Hi: h})
	}
	return out, nil
}

func portInRanges(port int, ranges []PortRange) bool {
	for _, r := range ranges {
		if r.Contains(port) {
			return true
		}
	}
	return false
}

// Snapshotter collects the source IPs currently talking to the mieru ports.
// It prefers the kernel conntrack table, falls back to `conntrack -L`, and
// finally to `ss` for established TCP sessions.
type Snapshotter struct {
	ProcPath string
}

func (c Snapshotter) Snapshot(ctx context.Context, ports []PortRange) ([]string, error) {
	if len(ports) == 0 {
		return nil, fmt.Errorf("no mieru ports configured")
	}
	path := c.ProcPath
	if path == "" {
		path = "/proc/net/nf_conntrack"
	}
	if data, err := os.ReadFile(path); err == nil {
		return ParseConntrack(string(data), ports), nil
	}
	if out, err := exec.CommandContext(ctx, "conntrack", "-L").Output(); err == nil {
		return ParseConntrack(string(out), ports), nil
	}
	out, err := exec.CommandContext(ctx, "ss", "-H", "-tn", "state", "established").Output()
	if err != nil {
		return nil, fmt.Errorf("no conntrack source available: %w", err)
	}
	return ParseSS(string(out), ports), nil
}

// ParseConntrack extracts the original direction source address from
// /proc/net/nf_conntrack (or `conntrack -L`). Reply tuples start with the
// server address and are ignored because the first dport belongs to mieru.
func ParseConntrack(text string, ports []PortRange) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		isTCP, isUDP := false, false
		for _, f := range fields {
			if f == "tcp" {
				isTCP = true
			}
			if f == "udp" {
				isUDP = true
			}
		}
		if !isTCP && !isUDP {
			continue
		}
		src := ""
		dport := -1
		for _, f := range fields {
			if src == "" && strings.HasPrefix(f, "src=") {
				src = strings.TrimPrefix(f, "src=")
				continue
			}
			if dport < 0 && strings.HasPrefix(f, "dport=") {
				if v, err := strconv.Atoi(strings.TrimPrefix(f, "dport=")); err == nil {
					dport = v
				}
			}
		}
		if src == "" || dport < 0 || !portInRanges(dport, ports) {
			continue
		}
		if _, ok := seen[src]; ok {
			continue
		}
		seen[src] = struct{}{}
		out = append(out, src)
	}
	return out
}

// ParseSS extracts peer IPs of established TCP sessions whose local port is a
// mieru port. Used only when conntrack is unavailable (UDP is then not seen).
func ParseSS(text string, ports []PortRange) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		localHost, localPort, err := net.SplitHostPort(fields[2])
		if err != nil {
			continue
		}
		_ = localHost
		port, err := strconv.Atoi(localPort)
		if err != nil || !portInRanges(port, ports) {
			continue
		}
		peerHost, _, err := net.SplitHostPort(fields[3])
		if err != nil || peerHost == "" {
			continue
		}
		if _, ok := seen[peerHost]; ok {
			continue
		}
		seen[peerHost] = struct{}{}
		out = append(out, peerHost)
	}
	return out
}
