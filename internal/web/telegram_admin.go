package web

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/backup"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/telegram"
)

// Telegram admin commands are disabled by default and only work from the
// explicit admin allowlist in private chats. The Telegram account therefore
// becomes a second key to the panel: every command is confirmed for sensitive
// actions (update, revoke) and written to the audit log.
const tgPendingTTL = 2 * time.Minute

type tgPendingAction struct {
	Kind    string
	Arg     string
	Chat    int64
	Expires time.Time
}

func (s *Server) adminAllowed(chatID int64, chatType string) bool {
	if !s.telegramEnabled() || !s.telegramAdminEnabled() {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(chatType), "private") {
		return false
	}
	for _, id := range s.telegramAdminChats() {
		if id == chatID {
			return true
		}
	}
	return false
}

func (s *Server) newPending(kind, arg string, chatID int64) string {
	id := cryptox.RandomToken(6)
	s.tgPendingMu.Lock()
	if s.tgPending == nil {
		s.tgPending = make(map[string]tgPendingAction)
	}
	now := time.Now()
	for k, v := range s.tgPending {
		if now.After(v.Expires) {
			delete(s.tgPending, k)
		}
	}
	s.tgPending[id] = tgPendingAction{Kind: kind, Arg: arg, Chat: chatID, Expires: now.Add(tgPendingTTL)}
	s.tgPendingMu.Unlock()
	return id
}

func (s *Server) takePending(id string, chatID int64) (tgPendingAction, bool) {
	s.tgPendingMu.Lock()
	defer s.tgPendingMu.Unlock()
	action, ok := s.tgPending[id]
	if !ok {
		return tgPendingAction{}, false
	}
	delete(s.tgPending, id)
	if action.Chat != chatID || time.Now().After(action.Expires) {
		return tgPendingAction{}, false
	}
	return action, true
}

func (s *Server) telegramAnswer(callbackID, text string) {
	client, err := s.telegramClient()
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.AnswerCallback(ctx, callbackID, text)
	}()
}

func (s *Server) telegramEdit(chatID, messageID int64, text string) {
	client, err := s.telegramClient()
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = client.EditMessage(ctx, chatID, messageID, text)
	}()
}

func (s *Server) telegramSendKeyboard(chatID int64, text string, rows [][]telegram.Button) {
	if !s.telegramReplyAllowed(chatID) {
		return
	}
	client, err := s.telegramClient()
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = client.SendKeyboard(ctx, chatID, text, rows)
	}()
}

func humanAge(seconds float64, lang string) string {
	if seconds <= 0 {
		return "—"
	}
	switch {
	case seconds < 3600:
		return fmt.Sprintf(T(lang, "tg.adm_age_min"), int(seconds/60))
	case seconds < 86400:
		return fmt.Sprintf(T(lang, "tg.adm_age_hour"), int(seconds/3600))
	default:
		return fmt.Sprintf(T(lang, "tg.adm_age_day"), int(seconds/86400))
	}
}

func (s *Server) adminStatusText(lang string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	snap := s.monitoringSnapshot(ctx)
	mitaStatus := "UNKNOWN"
	systemd := "unknown"
	if st, err := s.mita.Status(ctx); err == nil {
		mitaStatus = st
	}
	if sd, err := s.mita.SystemdActive(ctx); err == nil {
		systemd = sd
	}
	backup := "—"
	if snap.BackupLastRun != "" {
		backup = humanAge(snap.BackupAgeSeconds, lang)
		if !snap.BackupLastOK {
			backup += " · " + T(lang, "tg.adm_backup_failed_short")
		}
	}
	cert := "—"
	if snap.CertExpirySeconds > 0 {
		cert = fmt.Sprintf(T(lang, "tg.adm_days"), int(snap.CertExpirySeconds/86400))
	}
	updates := T(lang, "tg.adm_updates_none")
	if snap.PanelUpdateAvailable {
		updates = fmt.Sprintf(T(lang, "tg.adm_updates_panel"), snap.PanelLatestVersion)
	}
	if snap.MitaUpdateAvailable {
		line := fmt.Sprintf(T(lang, "tg.adm_updates_mita"), snap.MitaLatestVersion)
		if snap.PanelUpdateAvailable {
			updates += ", " + line
		} else {
			updates = line
		}
	}
	return fmt.Sprintf(T(lang, "tg.adm_status"),
		normalizePanelVersion(s.cfg.Version), mitaStatus+" / "+systemd,
		snap.UsersEnabled, snap.UsersTotal,
		snap.NodesOnline, snap.NodesDegraded, snap.NodesOffline, snap.NodesDrift,
		backup, cert, updates)
}

func (s *Server) adminNodesText(lang string) string {
	nodes, err := s.st.ListNodes()
	if err != nil || len(nodes) == 0 {
		return T(lang, "tg.adm_no_nodes")
	}
	lines := []string{fmt.Sprintf(T(lang, "tg.adm_nodes_header"), len(nodes))}
	for i, n := range nodes {
		if i >= 25 {
			lines = append(lines, "…")
			break
		}
		mark := ""
		if n.Enabled && nodeRevisionDrift(n) {
			mark = T(lang, "tg.adm_drift_mark")
		}
		status := strings.ToLower(strings.TrimSpace(n.Status))
		if status == "" {
			status = "unknown"
		}
		lines = append(lines, fmt.Sprintf(T(lang, "tg.adm_node_line"), n.Name, status, shortTime(n.LastSync), mark))
	}
	return strings.Join(lines, "\n")
}

func (s *Server) adminDiagText(lang string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	status := "UNKNOWN"
	if st, err := s.mita.Status(ctx); err == nil {
		status = st
	}
	systemd := "unknown"
	if sd, err := s.mita.SystemdActive(ctx); err == nil {
		systemd = sd
	}
	version := "—"
	if v, err := s.mita.Version(ctx); err == nil && strings.TrimSpace(v) != "" {
		version = v
	}
	return fmt.Sprintf(T(lang, "tg.adm_diag"), status, systemd, version)
}

func (s *Server) findNodeByName(name string) *store.Node {
	nodes, err := s.st.ListNodes()
	if err != nil {
		return nil
	}
	for _, n := range nodes {
		if n != nil && strings.EqualFold(strings.TrimSpace(n.Name), strings.TrimSpace(name)) {
			return n
		}
	}
	return nil
}

func isTelegramAdminCommand(cmd string) bool {
	switch cmd {
	case "/status", "/nodes", "/diag", "/sync", "/backup", "/update", "/revoke":
		return true
	}
	return false
}

func (s *Server) handleTelegramAdminCommand(chatID int64, cmd string, args []string, lang string) {
	actor := fmt.Sprintf("telegram:%d", chatID)
	switch cmd {
	case "/status":
		_ = s.st.Audit(actor, "tg_admin_status", "", "")
		s.telegramReply(chatID, s.adminStatusText(lang))
	case "/nodes":
		_ = s.st.Audit(actor, "tg_admin_nodes", "", "")
		s.telegramReply(chatID, s.adminNodesText(lang))
	case "/diag":
		_ = s.st.Audit(actor, "tg_admin_diag", "", "")
		s.telegramReply(chatID, s.adminDiagText(lang))
	case "/sync":
		s.adminSync(chatID, args, lang, actor)
	case "/backup":
		s.adminBackup(chatID, lang, actor)
	case "/update":
		s.adminUpdateOffer(chatID, lang, actor)
	case "/revoke":
		s.adminRevokeOffer(chatID, args, lang, actor)
	default:
		s.telegramReply(chatID, T(lang, "tg.adm_help"))
	}
}

func (s *Server) adminSync(chatID int64, args []string, lang, actor string) {
	if len(args) == 0 {
		s.syncNodesAsync()
		_ = s.st.Audit(actor, "tg_admin_sync", "all", "")
		s.telegramReply(chatID, T(lang, "tg.adm_sync_started"))
		return
	}
	name := strings.TrimSpace(args[0])
	n := s.findNodeByName(name)
	if n == nil {
		s.telegramReply(chatID, fmt.Sprintf(T(lang, "tg.adm_node_missing"), name))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	err := s.syncNode(ctx, n)
	_ = s.st.Audit(actor, "tg_admin_sync", name, "")
	if err != nil {
		s.telegramReply(chatID, fmt.Sprintf(T(lang, "tg.adm_sync_node_fail"), name, err.Error()))
		return
	}
	s.telegramReply(chatID, fmt.Sprintf(T(lang, "tg.adm_sync_node_ok"), name))
}

func (s *Server) adminBackup(chatID int64, lang, actor string) {
	password := s.backupPassword()
	if password == "" {
		s.telegramReply(chatID, T(lang, "tg.adm_backup_password"))
		return
	}
	s.backupMu.Lock()
	file, err := s.backups.Create(s.st, s.key, password, backup.TypeManual)
	s.backupMu.Unlock()
	_ = s.st.Audit(actor, "tg_admin_backup", file.Name, "")
	if err != nil {
		s.telegramReply(chatID, fmt.Sprintf(T(lang, "tg.adm_backup_fail"), err.Error()))
		return
	}
	s.telegramReply(chatID, fmt.Sprintf(T(lang, "tg.adm_backup_ok"), file.Name))
}

func (s *Server) adminUpdateOffer(chatID int64, lang, actor string) {
	latest, available, _, channel, body, _ := s.panelUpdateDetails()
	if !available {
		s.telegramReply(chatID, T(lang, "tg.adm_update_none"))
		return
	}
	target := "v" + latest
	if channel == "beta" {
		if commit := panelReleaseCommit(&panelRelease{Body: body}); commit != "" {
			if len(commit) > 8 {
				commit = commit[:8]
			}
			target = "beta · " + commit
		}
	}
	text := fmt.Sprintf(T(lang, "tg.adm_update_offer"), normalizePanelVersion(s.cfg.Version), target)
	if cascades := s.activeCascades(); len(cascades) > 0 {
		text += "\n" + fmt.Sprintf(T(lang, "tg.adm_update_cascade"), cascadeNames(cascades))
	}
	id := s.newPending("update", "", chatID)
	_ = s.st.Audit(actor, "tg_admin_update_offer", target, "")
	s.telegramSendKeyboard(chatID, text, [][]telegram.Button{{
		{Text: T(lang, "tg.btn_confirm"), Data: "adm:ok:" + id},
		{Text: T(lang, "tg.btn_cancel"), Data: "adm:no:" + id},
	}})
}

func (s *Server) adminRevokeOffer(chatID int64, args []string, lang, actor string) {
	if len(args) == 0 {
		s.telegramReply(chatID, T(lang, "tg.adm_revoke_need_name"))
		return
	}
	name := strings.TrimSpace(args[0])
	n := s.findNodeByName(name)
	if n == nil {
		s.telegramReply(chatID, fmt.Sprintf(T(lang, "tg.adm_node_missing"), name))
		return
	}
	id := s.newPending("revoke", n.Name, chatID)
	_ = s.st.Audit(actor, "tg_admin_revoke_offer", n.Name, "")
	s.telegramSendKeyboard(chatID, fmt.Sprintf(T(lang, "tg.adm_revoke_offer"), n.Name), [][]telegram.Button{{
		{Text: T(lang, "tg.btn_confirm"), Data: "adm:ok:" + id},
		{Text: T(lang, "tg.btn_cancel"), Data: "adm:no:" + id},
	}})
}

func (s *Server) performBotRevoke(chatID, messageID int64, name, lang, actor string) {
	n := s.findNodeByName(name)
	if n == nil {
		s.telegramEdit(chatID, messageID, fmt.Sprintf(T(lang, "tg.adm_node_missing"), name))
		return
	}
	n.Enabled = false
	if err := s.st.SaveNode(n); err != nil {
		s.telegramEdit(chatID, messageID, fmt.Sprintf(T(lang, "tg.adm_revoke_fail"), err.Error()))
		return
	}
	_ = s.st.DeleteNodeEnrollments(n.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	err := s.revokeNode(ctx, n)
	_ = s.st.Audit(actor, "tg_admin_revoke", name, "")
	if err != nil {
		s.telegramEdit(chatID, messageID, fmt.Sprintf(T(lang, "tg.adm_revoke_fail"), err.Error()))
		return
	}
	s.telegramEdit(chatID, messageID, fmt.Sprintf(T(lang, "tg.adm_revoke_ok"), name))
}

func (s *Server) handleTelegramCallback(cq *telegram.CallbackQuery) {
	if cq == nil || cq.Message == nil {
		return
	}
	chatID := cq.Message.Chat.ID
	lang := s.setting("panel_lang", "ru")
	if !s.adminAllowed(chatID, cq.Message.Chat.Type) {
		s.telegramAnswer(cq.ID, T(lang, "tg.adm_forbidden_cb"))
		return
	}
	parts := strings.Split(cq.Data, ":")
	if len(parts) != 3 || parts[0] != "adm" {
		s.telegramAnswer(cq.ID, T(lang, "tg.adm_forbidden_cb"))
		return
	}
	action, ok := s.takePending(parts[2], chatID)
	if !ok {
		s.telegramAnswer(cq.ID, T(lang, "tg.adm_expired"))
		return
	}
	actor := fmt.Sprintf("telegram:%d", chatID)
	if parts[1] == "no" {
		_ = s.st.Audit(actor, "tg_admin_cancel", action.Kind, "")
		s.telegramAnswer(cq.ID, T(lang, "tg.adm_cancelled"))
		s.telegramEdit(chatID, cq.Message.MessageID, T(lang, "tg.adm_cancelled"))
		return
	}
	switch action.Kind {
	case "update":
		s.telegramAnswer(cq.ID, T(lang, "tg.adm_update_started"))
		s.telegramEdit(chatID, cq.Message.MessageID, T(lang, "tg.adm_update_started"))
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			_, _, _ = s.performPanelUpdate(ctx, actor, "telegram")
		}()
	case "revoke":
		s.telegramAnswer(cq.ID, T(lang, "tg.adm_running"))
		s.telegramEdit(chatID, cq.Message.MessageID, T(lang, "tg.adm_revoke_running"))
		go s.performBotRevoke(chatID, cq.Message.MessageID, action.Arg, lang, actor)
	default:
		s.telegramAnswer(cq.ID, T(lang, "tg.adm_forbidden_cb"))
	}
}
