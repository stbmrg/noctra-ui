package web

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
)

func (s *Server) monitoringEnabled() bool {
	return s.setting("monitoring_enabled", "off") == "on"
}

func (s *Server) monitoringToken() string {
	v, _, _ := s.st.GetSetting("monitoring_token")
	return strings.TrimSpace(v)
}

func (s *Server) handleMonitoringSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	enabled := r.FormValue("monitoring_enabled") == "on"
	if enabled {
		if s.monitoringToken() == "" {
			_ = s.st.SetSetting("monitoring_token", cryptox.RandomToken(24))
		}
		_ = s.st.SetSetting("monitoring_enabled", "on")
	} else {
		_ = s.st.SetSetting("monitoring_enabled", "off")
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "monitoring_settings", strconv.FormatBool(enabled), s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.saved", http.StatusSeeOther)
}

func (s *Server) handleMonitoringToken(w http.ResponseWriter, r *http.Request) {
	_ = s.st.SetSetting("monitoring_token", cryptox.RandomToken(24))
	_ = s.st.Audit(actorName(adminFrom(r)), "monitoring_token_rotate", "", s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.saved", http.StatusSeeOther)
}

func (s *Server) monitoringAuthorized(r *http.Request) bool {
	token := s.monitoringToken()
	if token == "" {
		return false
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(auth, "Bearer ") && strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")) == token {
		return true
	}
	return strings.TrimSpace(r.Header.Get("X-Noctra-Token")) == token
}

type monitoringSnapshot struct {
	Up                   bool    `json:"up"`
	Version              string  `json:"version"`
	MitaInstalled        bool    `json:"mita_installed"`
	MitaUp               bool    `json:"mita_up"`
	MitaVersion          string  `json:"mita_version"`
	UsersTotal           int     `json:"users_total"`
	UsersEnabled         int     `json:"users_enabled"`
	Traffic1d            int64   `json:"traffic_1d_bytes"`
	Traffic30d           int64   `json:"traffic_30d_bytes"`
	CertExpirySeconds    float64 `json:"cert_expiry_seconds,omitempty"`
	BackupLastRun        string  `json:"backup_last_run,omitempty"`
	BackupLastOK         bool    `json:"backup_last_ok"`
	PanelUpdateAvailable bool    `json:"panel_update_available"`
	PanelUpdateChannel   string  `json:"panel_update_channel"`
	PanelLatestVersion   string  `json:"panel_latest_version,omitempty"`
	MetricsGeneratedUnix int64   `json:"metrics_generated_unix"`
}

func (s *Server) monitoringSnapshot(ctx context.Context) monitoringSnapshot {
	out := monitoringSnapshot{Up: true, Version: s.cfg.Version, PanelUpdateChannel: s.setting("panel_update_channel", "stable")}
	users, _ := s.st.ListUsers()
	out.UsersTotal = len(users)
	for _, u := range users {
		if u.Enabled {
			out.UsersEnabled++
		}
	}
	if s.mita.Available() {
		out.MitaInstalled = true
		if status, err := s.mita.Status(ctx); err == nil {
			out.MitaUp = strings.EqualFold(status, "RUNNING")
		}
		if v, err := s.mita.Version(ctx); err == nil {
			out.MitaVersion = v
		}
		if usage, err := s.mita.GetUsers(ctx); err == nil {
			for _, u := range usage {
				out.Traffic1d += u.Down1d + u.Up1d
				out.Traffic30d += u.Down30d + u.Up30d
			}
		}
	}
	if s.cfg.TLSCert != "" {
		if b, err := os.ReadFile(s.cfg.TLSCert); err == nil {
			if block, _ := pem.Decode(b); block != nil {
				if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
					out.CertExpirySeconds = time.Until(cert.NotAfter).Seconds()
				}
			}
		}
	}
	out.BackupLastRun, _, _ = s.st.GetSetting("backup_last_run")
	status, _, _ := s.st.GetSetting("backup_last_status")
	out.BackupLastOK = strings.HasPrefix(status, "ok:")
	latest, available, _ := s.panelUpdateInfo()
	out.PanelLatestVersion = latest
	out.PanelUpdateAvailable = available
	out.MetricsGeneratedUnix = time.Now().Unix()
	return out
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.monitoringEnabled() || !s.monitoringAuthorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	s.writeMetrics(w, s.monitoringSnapshot(ctx))
}

func (s *Server) writeMetrics(w http.ResponseWriter, m monitoringSnapshot) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	var b strings.Builder
	fmt.Fprintf(&b, "# HELP noctra_up Noctra UI process is up.\n# TYPE noctra_up gauge\nnoctra_up 1\n")
	fmt.Fprintf(&b, "noctra_build_info{version=%q} 1\n", m.Version)
	fmt.Fprintf(&b, "noctra_mita_installed %d\n", boolMetric(m.MitaInstalled))
	fmt.Fprintf(&b, "noctra_mita_up %d\n", boolMetric(m.MitaUp))
	fmt.Fprintf(&b, "noctra_users_total %d\n", m.UsersTotal)
	fmt.Fprintf(&b, "noctra_users_enabled %d\n", m.UsersEnabled)
	fmt.Fprintf(&b, "noctra_traffic_1d_bytes %d\n", m.Traffic1d)
	fmt.Fprintf(&b, "noctra_traffic_30d_bytes %d\n", m.Traffic30d)
	if m.CertExpirySeconds != 0 {
		fmt.Fprintf(&b, "noctra_cert_expiry_seconds %.0f\n", m.CertExpirySeconds)
	}
	fmt.Fprintf(&b, "noctra_backup_last_ok %d\n", boolMetric(m.BackupLastOK))
	if t, err := time.Parse(time.RFC3339, m.BackupLastRun); err == nil {
		fmt.Fprintf(&b, "noctra_backup_last_run_timestamp_seconds %d\n", t.Unix())
	}
	fmt.Fprintf(&b, "noctra_panel_update_available{channel=%q} %d\n", m.PanelUpdateChannel, boolMetric(m.PanelUpdateAvailable))
	fmt.Fprintf(&b, "noctra_metrics_generated_timestamp_seconds %d\n", m.MetricsGeneratedUnix)
	_, _ = w.Write([]byte(b.String()))
}

func (s *Server) handleMonitoringJSON(w http.ResponseWriter, r *http.Request) {
	if !s.monitoringEnabled() || !s.monitoringAuthorized(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(s.monitoringSnapshot(ctx))
}

func boolMetric(v bool) int {
	if v {
		return 1
	}
	return 0
}
