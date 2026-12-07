package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/backup"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
)

const backupPasswordKey = "backup_password_enc"

type backupPageData struct {
	Manual      []backup.FileInfo
	Scheduled   []backup.FileInfo
	PreUpdate   []backup.FileInfo
	Schedule    string
	PreUpdateOn bool
	PasswordSet bool
	LastRun     string
	LastStatus  string
}

func (s *Server) backupPassword() string {
	enc, ok, err := s.st.GetSetting(backupPasswordKey)
	if err != nil || !ok || enc == "" {
		return ""
	}
	plain, err := cryptox.Decrypt(s.key, enc)
	if err != nil {
		return ""
	}
	return plain
}

func (s *Server) backupPageData() *backupPageData {
	manual, _ := s.backups.List(backup.TypeManual)
	scheduled, _ := s.backups.List(backup.TypeScheduled)
	pre, _ := s.backups.List(backup.TypePreUpdate)
	schedule, _, _ := s.st.GetSetting("backup_schedule")
	if schedule == "" {
		schedule = backup.ScheduleOff
	}
	lastRun, _, _ := s.st.GetSetting("backup_last_run")
	lastStatus, _, _ := s.st.GetSetting("backup_last_status")
	return &backupPageData{
		Manual: manual, Scheduled: scheduled, PreUpdate: pre,
		Schedule: schedule, PreUpdateOn: s.setting("backup_preupdate", "on") == "on",
		PasswordSet: s.backupPassword() != "", LastRun: lastRun, LastStatus: lastStatus,
	}
}

func (s *Server) renderBackups(w http.ResponseWriter, r *http.Request, errMsg string) {
	s.render(w, r, "backups", pageData{
		Title: T(s.lang(r), "backups.title"), Active: "backups",
		Error: errMsg, Data: s.backupPageData(),
	})
}

func (s *Server) handleBackups(w http.ResponseWriter, r *http.Request) {
	s.renderBackups(w, r, "")
}

func (s *Server) handleBackupCreate(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Demo {
		s.renderBackups(w, r, T(s.lang(r), "backups.demo_disabled"))
		return
	}
	_ = r.ParseForm()
	destination := r.FormValue("destination")
	if destination != "download" {
		destination = "server"
	}
	password := s.backupPassword()
	if password == "" {
		s.renderBackups(w, r, T(s.lang(r), "backups.password_required"))
		return
	}
	s.backupMu.Lock()
	file, err := s.backups.Create(s.st, s.key, password, backup.TypeManual)
	s.backupMu.Unlock()
	if err != nil {
		s.notifyBackupFailure(err.Error())
		s.renderBackups(w, r, T(s.lang(r), "backups.create_failed")+": "+err.Error())
		return
	}
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "backup_create", file.Name, s.clientIP(r))
	if destination == "download" {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="`+file.Name+`"`)
		http.ServeFile(w, r, file.Path)
		_ = os.Remove(file.Path)
		return
	}
	http.Redirect(w, r, "/backups?m=backups.created", http.StatusSeeOther)
}

func (s *Server) handleBackupDownload(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	name := r.PathValue("name")
	path, err := s.backups.Path(kind, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeFile(w, r, path)
}

func (s *Server) handleBackupSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	schedule := strings.TrimSpace(r.FormValue("backup_schedule"))
	switch schedule {
	case backup.ScheduleOff, backup.ScheduleDaily, backup.Schedule3Days, backup.ScheduleWeekly, backup.ScheduleMonthly:
	default:
		schedule = backup.ScheduleOff
	}
	preupdate := "off"
	if r.FormValue("backup_preupdate") == "on" {
		preupdate = "on"
	}
	if err := s.st.SetSetting("backup_schedule", schedule); err != nil {
		s.renderBackups(w, r, T(s.lang(r), "backups.save_failed")+": "+err.Error())
		return
	}
	if err := s.st.SetSetting("backup_preupdate", preupdate); err != nil {
		s.renderBackups(w, r, T(s.lang(r), "backups.save_failed")+": "+err.Error())
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "backup_settings", schedule+"/"+preupdate, s.clientIP(r))
	http.Redirect(w, r, "/backups?m=backups.saved", http.StatusSeeOther)
}

func (s *Server) handleBackupPassword(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	password := r.FormValue("backup_password")
	confirm := r.FormValue("backup_password_confirm")
	lang := s.lang(r)
	if len(password) < 8 {
		s.renderBackups(w, r, T(lang, "backups.password_short"))
		return
	}
	if password != confirm {
		s.renderBackups(w, r, T(lang, "backups.password_mismatch"))
		return
	}
	enc, err := cryptox.Encrypt(s.key, password)
	if err != nil {
		s.renderBackups(w, r, T(lang, "backups.save_failed")+": "+err.Error())
		return
	}
	if err := s.st.SetSetting(backupPasswordKey, enc); err != nil {
		s.renderBackups(w, r, T(lang, "backups.save_failed")+": "+err.Error())
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "backup_password", "", s.clientIP(r))
	http.Redirect(w, r, "/backups?m=backups.password_saved", http.StatusSeeOther)
}

func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	if s.cfg.Demo {
		s.renderBackups(w, r, T(lang, "backups.demo_disabled"))
		return
	}
	if err := r.ParseMultipartForm(128 << 20); err != nil {
		s.renderBackups(w, r, T(lang, "backups.upload_failed")+": "+err.Error())
		return
	}
	file, _, err := r.FormFile("archive")
	if err != nil {
		s.renderBackups(w, r, T(lang, "backups.upload_required"))
		return
	}
	defer file.Close()
	password := r.FormValue("backup_password")
	if password == "" {
		s.renderBackups(w, r, T(lang, "backups.restore_password_required"))
		return
	}
	uploadDir := filepath.Join(s.backups.Root, "upload")
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		s.renderBackups(w, r, T(lang, "backups.upload_failed")+": "+err.Error())
		return
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		s.renderBackups(w, r, T(lang, "backups.upload_failed")+": "+err.Error())
		return
	}
	archivePath := filepath.Join(uploadDir, "upload-"+hex.EncodeToString(random)+".ncbak")
	out, err := os.OpenFile(archivePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		s.renderBackups(w, r, T(lang, "backups.upload_failed")+": "+err.Error())
		return
	}
	_, copyErr := io.Copy(out, io.LimitReader(file, 128<<20))
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(archivePath)
		s.renderBackups(w, r, T(lang, "backups.upload_failed"))
		return
	}
	if _, err := s.backups.InspectArchive(archivePath, password); err != nil {
		_ = os.Remove(archivePath)
		s.renderBackups(w, r, T(lang, "backups.invalid_archive")+": "+err.Error())
		return
	}
	pw, err := os.CreateTemp(uploadDir, ".restore-password-*")
	if err != nil {
		_ = os.Remove(archivePath)
		s.renderBackups(w, r, T(lang, "backups.restore_failed")+": "+err.Error())
		return
	}
	pwPath := pw.Name()
	_ = pw.Chmod(0o600)
	_, werr := pw.WriteString(password)
	_ = pw.Close()
	if werr != nil {
		_ = os.Remove(archivePath)
		_ = os.Remove(pwPath)
		s.renderBackups(w, r, T(lang, "backups.restore_failed")+": "+werr.Error())
		return
	}
	exe, err := os.Executable()
	if err != nil {
		_ = os.Remove(archivePath)
		_ = os.Remove(pwPath)
		s.renderBackups(w, r, T(lang, "backups.restore_failed")+": "+err.Error())
		return
	}
	args := []string{"--quiet", "--collect", "--unit", fmt.Sprintf("noctra-ui-restore-%d", time.Now().UnixNano()), "--on-active=1s", exe, "restore", "--file", archivePath, "--password-file", pwPath, "--delete-archive"}
	if r.FormValue("use_current_url") == "on" {
		args = append(args, "--base-url", s.baseURL(r))
	}
	systemdRun, err := exec.LookPath("systemd-run")
	if err != nil {
		_ = os.Remove(archivePath)
		_ = os.Remove(pwPath)
		s.renderBackups(w, r, T(lang, "backups.restore_failed")+": systemd-run not found")
		return
	}
	if out, err := exec.Command(systemdRun, args...).CombinedOutput(); err != nil {
		_ = os.Remove(archivePath)
		_ = os.Remove(pwPath)
		s.renderBackups(w, r, T(lang, "backups.restore_failed")+": "+strings.TrimSpace(string(out)))
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "backup_restore", archivePath, s.clientIP(r))
	http.Redirect(w, r, "/backups?m=backups.restore_started", http.StatusSeeOther)
}

func backupDue(schedule string, last, now time.Time) bool {
	if now.Hour() < 4 {
		return false
	}
	if last.IsZero() {
		return true
	}
	last = last.In(now.Location())
	switch schedule {
	case backup.ScheduleDaily:
		return last.Format("2006-01-02") != now.Format("2006-01-02")
	case backup.Schedule3Days:
		return now.Sub(last) >= 72*time.Hour
	case backup.ScheduleWeekly:
		return now.Sub(last) >= 7*24*time.Hour
	case backup.ScheduleMonthly:
		return now.Sub(last) >= 30*24*time.Hour
	default:
		return false
	}
}

func (s *Server) createDataBackup(kind string) (backup.FileInfo, error) {
	password := s.backupPassword()
	if password == "" {
		return backup.FileInfo{}, fmt.Errorf("backup password is not set")
	}
	file, err := s.backups.Create(s.st, s.key, password, kind)
	if err != nil {
		return backup.FileInfo{}, err
	}
	if kind == backup.TypeScheduled || kind == backup.TypePreUpdate {
		_ = s.backups.Prune(kind, 3)
	}
	return file, nil
}

func (s *Server) runScheduledBackup(ctx context.Context) {
	if s.cfg.Demo {
		return
	}
	schedule, _, _ := s.st.GetSetting("backup_schedule")
	if schedule == "" || schedule == backup.ScheduleOff {
		return
	}
	lastRaw, _, _ := s.st.GetSetting("backup_last_run")
	var last time.Time
	if lastRaw != "" {
		last, _ = time.Parse(time.RFC3339, lastRaw)
	}
	now := time.Now()
	if !backupDue(schedule, last, now) {
		return
	}
	s.backupMu.Lock()
	defer s.backupMu.Unlock()
	// Re-check after taking the lock: another tick may have completed it.
	lastRaw, _, _ = s.st.GetSetting("backup_last_run")
	last = time.Time{}
	if lastRaw != "" {
		last, _ = time.Parse(time.RFC3339, lastRaw)
	}
	if !backupDue(schedule, last, time.Now()) {
		return
	}
	file, err := s.createDataBackup(backup.TypeScheduled)
	if err != nil {
		_ = s.st.SetSetting("backup_last_status", "error: "+err.Error())
		_ = s.st.Audit("system", "backup_scheduled_failed", err.Error(), "")
		s.notifyBackupFailure(err.Error())
		return
	}
	stamp := time.Now().UTC().Format(time.RFC3339)
	_ = s.st.SetSetting("backup_last_run", stamp)
	_ = s.st.SetSetting("backup_last_status", "ok: "+file.Name)
	_ = s.st.Audit("system", "backup_scheduled", file.Name, "")
}

func (s *Server) applyRestoreMarker(ctx context.Context) {
	v, ok, _ := s.st.GetSetting("restore_needs_apply")
	if !ok || v != "1" {
		return
	}
	if err := s.applyConfig(ctx); err == nil || errors.Is(err, errNoActiveUsers) {
		_ = s.st.SetSetting("restore_needs_apply", "")
	}
}

func (s *Server) handleBackupDelete(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	kind := r.FormValue("kind")
	name := r.FormValue("name")
	if err := s.backups.Remove(kind, name); err != nil {
		s.renderBackups(w, r, T(s.lang(r), "backups.delete_failed")+": "+err.Error())
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "backup_delete", name, s.clientIP(r))
	http.Redirect(w, r, "/backups?m=backups.deleted", http.StatusSeeOther)
}
