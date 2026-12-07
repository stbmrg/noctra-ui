package web

import (
	"fmt"
	"log"
	"net"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/ipguard"
)

// ---------- scanner shield settings ----------

func (s *Server) shieldEnabled() bool {
	return s.setting("shield_enabled", "off") == "on"
}

func (s *Server) shieldMode() string {
	if s.setting("shield_mode", "monitor") == "enforce" {
		return "enforce"
	}
	return "monitor"
}

func (s *Server) shieldWindow() time.Duration {
	m := clampInt(parseIntDefault(s.setting("shield_window_min", "10"), 10), 1, 120)
	return time.Duration(m) * time.Minute
}

func (s *Server) shieldBanHours() int {
	return clampInt(parseIntDefault(s.setting("shield_ban_hours", "24"), 24), 1, 720)
}

func (s *Server) shieldTrapPorts() []int {
	ports, err := ipguard.ParsePortList(s.setting("shield_trap_ports", ""))
	if err != nil || len(ports) == 0 || len(ports) > 64 {
		return nil
	}
	return ports
}

func (s *Server) shieldWhitelist() []netip.Prefix {
	prefixes, err := ipguard.ParseCIDRs(s.setting("shield_whitelist", "127.0.0.1/32, ::1/128"))
	if err != nil {
		return nil
	}
	return prefixes
}

// panelPorts returns the panel and local-metrics listen ports.
func (s *Server) panelPorts() map[int]bool {
	out := map[int]bool{}
	for _, addr := range []string{s.cfg.Addr, s.cfg.LocalAddr} {
		if _, port, err := net.SplitHostPort(strings.TrimSpace(addr)); err == nil {
			if p, err := strconv.Atoi(port); err == nil && p > 0 {
				out[p] = true
			}
		}
	}
	return out
}

// listeningPorts parses `ss -H -lntu`; unavailable or non-Linux systems yield
// an empty set (generation still works, just without that extra check).
func shieldListeningPorts() map[int]bool {
	out := map[int]bool{}
	raw, err := exec.Command("ss", "-H", "-lntu").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		addr := fields[4]
		_, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			if i := strings.LastIndex(addr, ":"); i >= 0 {
				portStr = addr[i+1:]
			}
		}
		if p, err := strconv.Atoi(strings.TrimSpace(portStr)); err == nil && p > 0 {
			out[p] = true
		}
	}
	return out
}

func (s *Server) shieldExcludes(extra []int) map[int]bool {
	out := map[int]bool{22: true, 42242: true}
	for p := 20200; p <= 20210; p++ {
		out[p] = true
	}
	if ranges, err := s.mieruPortRanges(); err == nil {
		for _, r := range ranges {
			for p := r.Lo; p <= r.Hi; p++ {
				out[p] = true
			}
		}
	}
	for p := range s.panelPorts() {
		out[p] = true
	}
	for p := range shieldListeningPorts() {
		out[p] = true
	}
	for _, p := range extra {
		out[p] = true
	}
	return out
}

// shieldConflict explains why a trap port set cannot be used, or returns "".
func (s *Server) shieldConflict(ports []int, checkListen bool) string {
	ranges, _ := s.mieruPortRanges()
	panel := s.panelPorts()
	var listen map[int]bool
	if checkListen {
		listen = shieldListeningPorts()
	}
	for _, p := range ports {
		if p < 1024 || p > 65535 {
			return fmt.Sprintf("port %d is reserved", p)
		}
		for _, r := range ranges {
			if r.Contains(p) {
				return fmt.Sprintf("port %d is used by mieru", p)
			}
		}
		if panel[p] {
			return fmt.Sprintf("port %d is used by the panel", p)
		}
		if p == 22 {
			return "port 22 is used by SSH"
		}
		if listen != nil && listen[p] {
			return fmt.Sprintf("port %d is already in use", p)
		}
	}
	return ""
}

func (s *Server) generateShieldPorts(extra []int) ([]int, error) {
	count, err := ipguard.RandomTrapCount(nil)
	if err != nil {
		return nil, err
	}
	return ipguard.GenerateTrapPorts(count, s.shieldExcludes(extra), nil)
}

// ensureShieldPorts assigns a unique random trap-port set on the first run and
// regenerates it if the stored set conflicts with the current environment.
func (s *Server) ensureShieldPorts() {
	if ports := s.shieldTrapPorts(); len(ports) > 0 {
		if s.shieldConflict(ports, true) == "" {
			return
		}
	}
	ports, err := s.generateShieldPorts(nil)
	if err != nil {
		log.Printf("shield: cannot generate trap ports: %v", err)
		return
	}
	if err := s.st.SetSetting("shield_trap_ports", ipguard.FormatPortList(ports)); err != nil {
		log.Printf("shield: save trap ports: %v", err)
		return
	}
	_ = s.st.SetSetting("shield_ports_generated_at", time.Now().UTC().Format(time.RFC3339))
	_ = s.st.Audit("system", "shield_ports_generated", ipguard.FormatPortList(ports), "")
}

func humanSeconds(sec int64) string {
	if sec <= 0 {
		return "<1m"
	}
	d := time.Duration(sec) * time.Second
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}
