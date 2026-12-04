package web

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type warningItem struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

type overviewData struct {
	Installed   bool               `json:"installed"`
	Running     bool               `json:"running"`
	Status      string             `json:"status"`
	Systemd     string             `json:"systemd"`
	Version     string             `json:"version"`
	Users       int                `json:"users"`
	UsersActive int                `json:"users_active"`
	Connections int                `json:"connections"`
	Traffic1d   int64              `json:"traffic_1d"`
	Traffic30d  int64              `json:"traffic_30d"`
	Load        string             `json:"load"`
	MemUsed     uint64             `json:"mem_used"`
	MemTotal    uint64             `json:"mem_total"`
	DiskUsed    uint64             `json:"disk_used"`
	DiskTotal   uint64             `json:"disk_total"`
	Uptime      string             `json:"uptime"`
	Ports       []mita.PortBinding `json:"ports"`
	Warnings    []warningItem      `json:"warnings"`
}

func (s *Server) loadOverview(ctx context.Context, lang string) *overviewData {
	o := &overviewData{Status: "unknown", Systemd: "unknown"}
	o.Installed = s.mita.Available()
	if o.Installed {
		if v, err := s.mita.Version(ctx); err == nil {
			o.Version = v
		}
		if st, err := s.mita.Status(ctx); err == nil {
			o.Status = st
		}
		o.Systemd, _ = s.mita.SystemdActive(ctx)
		o.Running = o.Status == "RUNNING"
	}
	if views, err := s.userViews(ctx); err == nil {
		o.Users = len(views)
		for _, v := range views {
			if v.Active() {
				o.UsersActive++
			}
			o.Traffic1d += v.Traffic1d
			o.Traffic30d += v.Traffic30d
		}
	}
	if o.Installed {
		if conns, err := s.mita.GetConnections(ctx); err == nil {
			o.Connections = len(conns)
		}
	}
	if raw, err := s.st.GetServerConfig(); err == nil && raw != "" {
		var cfg mita.ServerConfig
		if json.Unmarshal([]byte(raw), &cfg) == nil {
			o.Ports = cfg.PortBindings
		}
	}
	o.Load, o.MemUsed, o.MemTotal, o.DiskUsed, o.DiskTotal, o.Uptime = systemStats()
	o.Warnings = s.warnings(ctx, lang, o)
	return o
}

func (s *Server) warnings(ctx context.Context, lang string, o *overviewData) []warningItem {
	var out []warningItem
	add := func(level, key string) { out = append(out, warningItem{Level: level, Text: T(lang, key)}) }
	if !o.Installed {
		add("error", "warn.mita_missing")
	} else if o.Systemd != "active" {
		add("error", "warn.systemd")
	}
	if len(o.Ports) == 0 {
		add("error", "warn.no_ports")
	} else {
		hasUDP, hasTCP := false, false
		for _, p := range o.Ports {
			if strings.EqualFold(p.Protocol, "UDP") {
				hasUDP = true
			}
			if strings.EqualFold(p.Protocol, "TCP") {
				hasTCP = true
			}
		}
		if !hasUDP {
			add("warning", "warn.no_udp")
		}
		if !hasTCP {
			add("warning", "warn.no_tcp")
		}
	}
	if raw, err := s.st.GetServerConfig(); err == nil && raw != "" {
		var cfg mita.ServerConfig
		if json.Unmarshal([]byte(raw), &cfg) == nil {
			if cfg.AdvancedSettings == nil || !cfg.AdvancedSettings.UserHintIsMandatory {
				add("warning", "warn.user_hint")
			}
			if cfg.MTU != 0 && (cfg.MTU < 1280 || cfg.MTU > 1400) {
				add("warning", "warn.mtu")
			}
		}
	}
	if !isPublicHost(effectiveHost(s)) {
		add("warning", "warn.public_host")
	}
	if v := checkNTPSynced(ctx); v != "" && v != "yes" {
		add("warning", "warn.ntp")
	}
	if cc := checkBBR(ctx); cc != "" && !strings.Contains(cc, "bbr") {
		add("warning", "warn.bbr")
	}
	return out
}

func isPublicHost(host string) bool {
	if strings.TrimSpace(host) == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsLoopback() && !ip.IsPrivate()
	}
	return true
}

func effectiveHost(s *Server) string {
	if v := s.setting("public_host", ""); v != "" {
		return v
	}
	return detectPublicIP()
}

func systemStats() (load string, memUsed, memTotal, diskUsed, diskTotal uint64, uptime string) {
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(b))
		if len(f) >= 3 {
			load = f[0] + " / " + f[1] + " / " + f[2]
		}
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		var total, avail uint64
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			v, _ := strconv.ParseUint(f[1], 10, 64)
			switch f[0] {
			case "MemTotal:":
				total = v * 1024
			case "MemAvailable:":
				avail = v * 1024
			}
		}
		memTotal = total
		if total > avail {
			memUsed = total - avail
		}
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs("/", &stat); err == nil {
		diskTotal = stat.Blocks * uint64(stat.Bsize)
		free := stat.Bavail * uint64(stat.Bsize)
		if diskTotal > free {
			diskUsed = diskTotal - free
		}
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			if sec, err := strconv.ParseFloat(f[0], 64); err == nil {
				uptime = (time.Duration(sec) * time.Second).Round(time.Minute).String()
			}
		}
	}
	return
}

func (s *Server) startBackground() {
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		s.backgroundTick(ctx)
		cancel()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			s.backgroundTick(ctx)
			cancel()
		}
	}()
}

func (s *Server) backgroundTick(ctx context.Context) {
	s.snapshotTraffic(ctx)
	s.disableExpiredUsers(ctx)
	s.checkMitaUpdates(ctx)
}

func (s *Server) disableExpiredUsers(ctx context.Context) {
	users, err := s.st.ListUsers()
	if err != nil {
		return
	}
	changed := false
	for _, u := range users {
		if !u.Enabled || u.ExpiresAt == "" {
			continue
		}
		t, err := time.Parse("2006-01-02", u.ExpiresAt)
		if err != nil || !time.Now().After(t.Add(24*time.Hour)) {
			continue
		}
		u.Enabled = false
		if err := s.st.UpdateUser(u); err == nil {
			changed = true
			_ = s.st.Audit("system", "user_expired", u.Username, "")
		}
	}
	if changed {
		_ = s.applyConfig(ctx)
	}
}

func (s *Server) snapshotTraffic(ctx context.Context) {
	if !s.mita.Available() {
		return
	}
	list, err := s.mita.GetUsers(ctx)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	points := make([]store.TrafficPoint, 0, len(list))
	for _, u := range list {
		points = append(points, store.TrafficPoint{Username: u.Username, TS: now, Down: u.Down30d, Up: u.Up30d})
	}
	_ = s.st.AddTraffic(points)
	_ = s.st.PruneTraffic(time.Now().Add(-31 * 24 * time.Hour).Unix())
}
