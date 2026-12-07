package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/sysmon"
)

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
}

func (s *Server) loadOverview(ctx context.Context, lang string) *overviewData {
	o := &overviewData{Status: "unknown", Systemd: "unknown"}
	o.Installed = s.mita.Available()
	if o.Installed {
		if v, err := s.mita.Version(ctx); err == nil {
			o.Version = v
			s.rememberMitaVersion(v)
		}
		if st, err := s.mita.Status(ctx); err == nil {
			o.Status = st
		}
		o.Systemd, _ = s.mita.SystemdActive(ctx)
		o.Running = o.Status == "RUNNING"
	} else {
		s.rememberMitaVersion("")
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
	o.Load, o.MemUsed, o.MemTotal, o.DiskUsed, o.DiskTotal, o.Uptime = systemStats(s.systemSampler().Current())
	return o
}

func (s *Server) systemSampler() *sysmon.Sampler {
	s.sysOnce.Do(func() {
		s.sys = sysmon.New(5*time.Second, time.Hour)
		s.sys.Start()
	})
	return s.sys
}

func systemStats(snap sysmon.Snapshot) (load string, memUsed, memTotal, diskUsed, diskTotal uint64, uptime string) {
	if !snap.Available {
		return "", 0, 0, 0, 0, ""
	}
	load = fmt.Sprintf("%.2f / %.2f / %.2f", snap.CPU.Load1, snap.CPU.Load5, snap.CPU.Load15)
	return load, snap.Memory.Used, snap.Memory.Total, snap.Disk.Used, snap.Disk.Total, snap.Uptime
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

func (s *Server) startBackground() {
	s.systemSampler()
	s.startTelegramWorker()
	s.startTelegramBot()
	// IP guard: subscription source evaluation and the global nftables guard.
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		s.guardTick(ctx)
		cancel()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			s.guardTick(ctx)
			cancel()
		}
	}()
	if s.globalGuardEnabled() && s.globalGuardMode() == "enforce" {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_ = s.applyGlobalNFT(ctx)
		}()
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if s.shieldEnabled() {
			_ = s.shieldApply(ctx)
		} else {
			// Remove a stale table left by an out-of-band disable.
			s.shieldRemove(ctx)
		}
	}()
	// Commit-confirm watchdog: restores unconfirmed node network changes.
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			s.revertExpiredNodeChanges(ctx)
			cancel()
		}
	}()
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
	s.housekeeping()
	s.snapshotTraffic(ctx)
	s.syncNodesAsync()
	s.disableExpiredUsers(ctx)
	if s.routingMode() == "ru-direct" {
		s.rules.SyncIfDue(ctx)
	}
	_ = s.checkMitaUpdates(ctx, false)
	s.checkPanelUpdates(ctx, false)
	s.runScheduledBackup(ctx)
	s.runAutoUpdates(ctx)
	s.applyRestoreMarker(ctx)
}

// housekeeping bounds auxiliary tables and the in-memory job map: failed-login
// rows, expired 2FA challenges, old audit entries and finished jobs.
func (s *Server) housekeeping() {
	now := time.Now()
	_ = s.st.PruneLoginAttempts(now.Add(-24 * time.Hour).Unix())
	_ = s.st.DeleteExpiredLoginChallenges(now.Unix())
	_ = s.st.PruneAudit(now.Add(-180 * 24 * time.Hour).UTC().Format(time.RFC3339))
	_ = s.st.PruneSubAccess(now.AddDate(0, 0, -7))
	s.jobs.prune(time.Hour)
}

func (s *Server) disableExpiredUsers(ctx context.Context) {
	users, err := s.st.ListUsers()
	if err != nil {
		return
	}
	changed := 0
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
			changed++
			_ = s.st.Audit("system", "user_expired", u.Username, "")
		}
	}
	if changed > 0 {
		_ = s.applyConfig(ctx)
		s.syncNodesAsync()
		s.notifyUsersExpired(changed)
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
