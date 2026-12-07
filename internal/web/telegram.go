package web

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/telegram"
)

const (
	tgQueueSize  = 64
	tgReplyLimit = 10
)

type tgMessage struct {
	chatID int64
	text   string
}

func (s *Server) telegramEnabled() bool {
	return s.setting("telegram_enabled", "off") == "on"
}

func (s *Server) telegramToken() string {
	enc, _, _ := s.st.GetSetting("telegram_token_enc")
	if strings.TrimSpace(enc) == "" {
		return ""
	}
	plain, err := cryptox.Decrypt(s.key, enc)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(plain)
}

func parseTelegramChatIDs(raw string) []int64 {
	out := make([]int64, 0, 4)
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
	}) {
		if v, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && v != 0 {
			out = append(out, v)
		}
	}
	return out
}

// parseTelegramChatIDsStrict rejects the whole list when any token is not a
// numeric chat id, so a typo cannot silently drop a recipient.
func parseTelegramChatIDsStrict(raw string) ([]int64, bool) {
	out := make([]int64, 0, 4)
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t'
	}) {
		v, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
		if err != nil || v == 0 {
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}

func (s *Server) telegramChatIDs() []int64 {
	raw, _, _ := s.st.GetSetting("telegram_chat_ids")
	return parseTelegramChatIDs(raw)
}

func (s *Server) telegramAdminEnabled() bool {
	return s.setting("telegram_admin_enabled", "off") == "on"
}

func (s *Server) telegramAdminChats() []int64 {
	raw, _, _ := s.st.GetSetting("telegram_admin_chats")
	return parseTelegramChatIDs(raw)
}

func (s *Server) telegramProxy() string {
	v, _, _ := s.st.GetSetting("telegram_proxy")
	return strings.TrimSpace(v)
}

func (s *Server) telegramEventEnabled(name string) bool {
	raw, _, _ := s.st.GetSetting("telegram_events")
	if strings.TrimSpace(raw) == "" {
		return true
	}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n'
	}) {
		if strings.TrimSpace(part) == name {
			return true
		}
	}
	return false
}

// telegramAPIBase overrides the Bot API root in tests; empty means the real
// api.telegram.org endpoint.
var telegramAPIBase = ""

func (s *Server) telegramClient() (*telegram.Client, error) {
	token := s.telegramToken()
	if token == "" {
		return nil, fmt.Errorf("telegram token is not set")
	}
	proxy := s.telegramProxy()
	key := token + "\x00" + proxy
	s.tgMu.Lock()
	defer s.tgMu.Unlock()
	if s.tgClient != nil && s.tgKey == key {
		return s.tgClient, nil
	}
	var client *telegram.Client
	var err error
	if telegramAPIBase != "" {
		client, err = telegram.NewWithBase(token, proxy, telegramAPIBase)
	} else {
		client, err = telegram.New(token, proxy)
	}
	if err != nil {
		return nil, err
	}
	s.tgClient, s.tgKey = client, key
	return client, nil
}

// notifyTelegram queues a message to every configured chat. Delivery is
// best-effort: the queue is bounded and drops messages instead of blocking the
// panel when Telegram is unreachable.
func (s *Server) notifyTelegram(text string) {
	if !s.telegramEnabled() || strings.TrimSpace(text) == "" || s.tgQueue == nil {
		return
	}
	for _, id := range s.telegramChatIDs() {
		select {
		case s.tgQueue <- tgMessage{chatID: id, text: text}:
		default:
		}
	}
}

// telegramNotifyOnce suppresses duplicate notifications for the same key
// within the cooldown window (for example a node that stays offline).
func (s *Server) telegramNotifyOnce(key string, cooldown time.Duration, text string) {
	s.telegramNotifyOnceSent(key, cooldown, text)
}

// telegramNotifyOnceSent is telegramNotifyOnce that reports whether the
// message was actually queued (used to throttle audit rows as well).
func (s *Server) telegramNotifyOnceSent(key string, cooldown time.Duration, text string) bool {
	if !s.telegramEnabled() {
		return false
	}
	now := time.Now()
	s.tgMu.Lock()
	if s.tgCooldown == nil {
		s.tgCooldown = make(map[string]time.Time)
	}
	if last, ok := s.tgCooldown[key]; ok && now.Sub(last) < cooldown {
		s.tgMu.Unlock()
		return false
	}
	s.tgCooldown[key] = now
	if len(s.tgCooldown) > 512 {
		for k, t := range s.tgCooldown {
			if now.Sub(t) > 24*time.Hour {
				delete(s.tgCooldown, k)
			}
		}
	}
	s.tgMu.Unlock()
	s.notifyTelegram(text)
	return true
}

// startTelegramWorker drains the notification queue with a gentle pace so the
// Bot API rate limits are respected.
func (s *Server) startTelegramWorker() {
	s.tgQueue = make(chan tgMessage, tgQueueSize)
	go func() {
		for msg := range s.tgQueue {
			client, err := s.telegramClient()
			if err != nil || !s.telegramEnabled() {
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			_ = client.Send(ctx, msg.chatID, msg.text)
			cancel()
			time.Sleep(time.Second)
		}
	}()
}

// startTelegramBot runs the long-polling loop for the user self-service bot.
// It re-reads settings every iteration, so enabling/disabling the bot or
// changing the token takes effect without a restart.
func (s *Server) startTelegramBot() {
	go func() {
		for {
			if !s.telegramEnabled() {
				time.Sleep(20 * time.Second)
				continue
			}
			client, err := s.telegramClient()
			if err != nil {
				time.Sleep(20 * time.Second)
				continue
			}
			offset := int64(0)
			if raw, _, _ := s.st.GetSetting("telegram_bot_offset"); strings.TrimSpace(raw) != "" {
				offset, _ = strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			updates, err := client.GetUpdates(ctx, offset, 25)
			cancel()
			if err != nil {
				time.Sleep(5 * time.Second)
				continue
			}
			for _, u := range updates {
				if u.UpdateID >= offset {
					offset = u.UpdateID + 1
				}
				if u.Message != nil {
					s.handleTelegramUpdate(u.Message)
				}
				if u.CallbackQuery != nil {
					s.handleTelegramCallback(u.CallbackQuery)
				}
			}
			if len(updates) > 0 {
				_ = s.st.SetSetting("telegram_bot_offset", strconv.FormatInt(offset, 10))
			}
		}
	}()
}

func (s *Server) telegramReplyAllowed(chatID int64) bool {
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	s.tgMu.Lock()
	defer s.tgMu.Unlock()
	if s.tgRate == nil {
		s.tgRate = make(map[int64][]time.Time)
	}
	kept := s.tgRate[chatID][:0]
	for _, t := range s.tgRate[chatID] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= tgReplyLimit {
		s.tgRate[chatID] = kept
		return false
	}
	s.tgRate[chatID] = append(kept, now)
	return true
}

func (s *Server) telegramReply(chatID int64, text string) {
	if !s.telegramReplyAllowed(chatID) {
		return
	}
	client, err := s.telegramClient()
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		_ = client.Send(ctx, chatID, text)
	}()
}

// telegramFakeRequest lets link builders reuse the panel base URL without an
// incoming HTTP request.
func (s *Server) telegramFakeRequest() *http.Request {
	host := ""
	if v := s.setting("panel_base_url", ""); v != "" {
		if u, err := url.Parse(v); err == nil {
			host = u.Host
		}
	}
	if host == "" {
		host = s.setting("public_host", "")
	}
	req := &http.Request{Method: http.MethodGet, Host: host, Header: http.Header{}, URL: &url.URL{}, TLS: &tls.ConnectionState{}}
	return req
}

// handleTelegramUpdate processes one bot message. Only the subscription token
// unlocks data; the bot never lists users and never accepts admin commands.
func (s *Server) handleTelegramUpdate(msg *telegram.Message) {
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return
	}
	chatID := msg.Chat.ID
	lang := s.setting("panel_lang", "ru")
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return
	}
	cmd := strings.ToLower(fields[0])
	if i := strings.Index(cmd, "@"); i > 0 {
		cmd = cmd[:i]
	}
	if s.adminAllowed(chatID, msg.Chat.Type) {
		if cmd == "/help" {
			s.telegramReply(chatID, T(lang, "tg.adm_help"))
			return
		}
		if isTelegramAdminCommand(cmd) {
			s.handleTelegramAdminCommand(chatID, cmd, fields[1:], lang)
			return
		}
	}
	var token string
	switch {
	case cmd == "/start" || cmd == "/link":
		if len(fields) > 1 {
			token = fields[1]
		}
	case strings.HasPrefix(text, "/"):
		s.telegramReply(chatID, T(lang, "tg.help"))
		return
	default:
		token = fields[0]
	}
	token = strings.TrimSpace(token)
	if token == "" {
		s.telegramReply(chatID, T(lang, "tg.help"))
		return
	}
	u, err := s.st.UserByToken(token)
	if err != nil || u == nil {
		s.telegramReply(chatID, T(lang, "tg.invalid_code"))
		return
	}
	if !nodeUserActive(u) {
		s.telegramReply(chatID, T(lang, "tg.disabled"))
		return
	}
	pw, err := cryptox.Decrypt(s.key, u.PasswordEnc)
	if err != nil || pw == "" {
		s.telegramReply(chatID, T(lang, "tg.invalid_code"))
		return
	}
	v := &userView{User: u, Password: pw}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if list, err := s.mita.GetUsers(ctx); err == nil {
		for _, us := range list {
			if us.Username == u.Username {
				v.Traffic1d = us.Down1d + us.Up1d
				v.Traffic30d = us.Down30d + us.Up30d
				break
			}
		}
	}
	cancel()
	links, err := s.buildLinks(s.telegramFakeRequest(), v)
	if err != nil {
		s.telegramReply(chatID, T(lang, "tg.unavailable"))
		return
	}
	lines := []string{fmt.Sprintf(T(lang, "tg.title"), u.Username), ""}
	lines = append(lines, fmt.Sprintf(T(lang, "tg.sub_hiddify"), links.SubHiddify))
	lines = append(lines, fmt.Sprintf(T(lang, "tg.sub_clash"), links.SubClash))
	lines = append(lines, fmt.Sprintf(T(lang, "tg.sub_json"), links.ClientJSON))
	lines = append(lines, fmt.Sprintf(T(lang, "tg.sub_page"), links.Sub))
	lines = append(lines, "", fmt.Sprintf(T(lang, "tg.traffic"), mita.HumanBytes(v.Traffic1d), mita.HumanBytes(v.Traffic30d)))
	if u.QuotaMB > 0 {
		lines = append(lines, fmt.Sprintf(T(lang, "tg.quota"), mita.HumanBytes(int64(u.QuotaMB)*1024*1024)))
	}
	if u.ExpiresAt != "" {
		lines = append(lines, fmt.Sprintf(T(lang, "tg.expires"), u.ExpiresAt))
	}
	s.telegramReply(chatID, strings.Join(lines, "\n"))
}

func (s *Server) handleTelegramSettings(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	chatsRaw := strings.TrimSpace(r.FormValue("telegram_chat_ids"))
	chatIDs, ok := parseTelegramChatIDsStrict(chatsRaw)
	if !ok {
		http.Redirect(w, r, "/settings?e=settings.telegram_bad_chats", http.StatusSeeOther)
		return
	}
	ids := make([]string, 0, len(chatIDs))
	for _, v := range chatIDs {
		ids = append(ids, strconv.FormatInt(v, 10))
	}
	adminEnabled := r.FormValue("telegram_admin_enabled") == "on"
	adminChats, ok := parseTelegramChatIDsStrict(strings.TrimSpace(r.FormValue("telegram_admin_chats")))
	if !ok {
		http.Redirect(w, r, "/settings?e=settings.telegram_bad_chats", http.StatusSeeOther)
		return
	}
	if adminEnabled && len(adminChats) == 0 {
		http.Redirect(w, r, "/settings?e=settings.telegram_admin_no_chats", http.StatusSeeOther)
		return
	}
	adminIDs := make([]string, 0, len(adminChats))
	for _, v := range adminChats {
		adminIDs = append(adminIDs, strconv.FormatInt(v, 10))
	}
	proxy := strings.TrimSpace(r.FormValue("telegram_proxy"))
	if proxy != "" {
		pu, err := url.Parse(proxy)
		if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") {
			http.Redirect(w, r, "/settings?e=settings.telegram_bad_proxy", http.StatusSeeOther)
			return
		}
	}
	if token := strings.TrimSpace(r.FormValue("telegram_token")); token != "" {
		if !strings.Contains(token, ":") {
			http.Redirect(w, r, "/settings?e=settings.telegram_bad_token", http.StatusSeeOther)
			return
		}
		enc, err := cryptox.Encrypt(s.key, token)
		if err != nil {
			http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
			return
		}
		_ = s.st.SetSetting("telegram_token_enc", enc)
	}
	if r.FormValue("telegram_clear_token") == "on" {
		_ = s.st.SetSetting("telegram_token_enc", "")
		_ = s.st.SetSetting("telegram_enabled", "off")
	}
	enabled := r.FormValue("telegram_enabled") == "on"
	if enabled && s.telegramToken() == "" {
		http.Redirect(w, r, "/settings?e=settings.telegram_no_token", http.StatusSeeOther)
		return
	}
	events := make([]string, 0, 6)
	for _, e := range []string{"panel_update", "mita_update", "backup", "nodes", "rollback", "users", "guard", "shield"} {
		if r.FormValue("tg_event_"+e) == "on" {
			events = append(events, e)
		}
	}
	_ = s.st.SetSetting("telegram_chat_ids", strings.Join(ids, ","))
	_ = s.st.SetSetting("telegram_proxy", proxy)
	_ = s.st.SetSetting("telegram_events", strings.Join(events, ","))
	_ = s.st.SetSetting("telegram_admin_chats", strings.Join(adminIDs, ","))
	if adminEnabled {
		_ = s.st.SetSetting("telegram_admin_enabled", "on")
	} else {
		_ = s.st.SetSetting("telegram_admin_enabled", "off")
	}
	if enabled {
		_ = s.st.SetSetting("telegram_enabled", "on")
	} else {
		_ = s.st.SetSetting("telegram_enabled", "off")
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "telegram_settings", strconv.FormatBool(enabled), s.clientIP(r))
	http.Redirect(w, r, "/settings?m=settings.saved", http.StatusSeeOther)
}

func (s *Server) handleTelegramTest(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	client, err := s.telegramClient()
	chats := s.telegramChatIDs()
	if err != nil || len(chats) == 0 {
		http.Redirect(w, r, "/settings?e=settings.telegram_test_failed", http.StatusSeeOther)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	for _, id := range chats {
		if err := client.Send(ctx, id, T(lang, "tg.test_message")); err != nil {
			http.Redirect(w, r, "/settings?e=settings.telegram_test_failed", http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/settings?m=settings.telegram_test_sent", http.StatusSeeOther)
}

func (s *Server) notifyNodeStatus(name, oldStatus, newStatus, detail string) {
	if !s.telegramEnabled() || !s.telegramEventEnabled("nodes") {
		return
	}
	oldStatus = strings.ToLower(strings.TrimSpace(oldStatus))
	newStatus = strings.ToLower(strings.TrimSpace(newStatus))
	if oldStatus == newStatus {
		return
	}
	lang := s.setting("panel_lang", "ru")
	switch newStatus {
	case "degraded", "offline":
		msg := fmt.Sprintf(T(lang, "tg.node_down"), name, newStatus)
		if d := strings.TrimSpace(detail); d != "" {
			if len(d) > 300 {
				d = d[:300]
			}
			msg += "\n" + d
		}
		s.telegramNotifyOnce("node:"+name+":"+newStatus, 15*time.Minute, msg)
	case "online":
		if oldStatus != "" && oldStatus != "online" && oldStatus != "unknown" {
			s.telegramNotifyOnce("node:"+name+":online", 15*time.Minute, fmt.Sprintf(T(lang, "tg.node_up"), name))
		}
	}
}

func (s *Server) notifyRollback(name string) {
	if !s.telegramEnabled() || !s.telegramEventEnabled("rollback") {
		return
	}
	lang := s.setting("panel_lang", "ru")
	s.telegramNotifyOnce("rollback:"+name, 5*time.Minute, fmt.Sprintf(T(lang, "tg.rollback"), name))
}

func (s *Server) notifyUsersExpired(n int) {
	if n <= 0 || !s.telegramEnabled() || !s.telegramEventEnabled("users") {
		return
	}
	lang := s.setting("panel_lang", "ru")
	s.telegramNotifyOnce("users:expired", 6*time.Hour, fmt.Sprintf(T(lang, "tg.users_expired"), n))
}

func (s *Server) notifyBackupFailure(errText string) {
	if !s.telegramEnabled() || !s.telegramEventEnabled("backup") {
		return
	}
	if len(errText) > 300 {
		errText = errText[:300]
	}
	lang := s.setting("panel_lang", "ru")
	s.telegramNotifyOnce("backup:fail", time.Hour, fmt.Sprintf(T(lang, "tg.backup_failed"), errText))
}

func (s *Server) notifyPanelUpdate(latest, channel string) {
	if !s.telegramEnabled() || !s.telegramEventEnabled("panel_update") {
		return
	}
	lang := s.setting("panel_lang", "ru")
	s.telegramNotifyOnce("panel:"+latest, 12*time.Hour, fmt.Sprintf(T(lang, "tg.panel_update"), latest, channel))
}

func (s *Server) notifyMitaUpdate(latest string) {
	if !s.telegramEnabled() || !s.telegramEventEnabled("mita_update") {
		return
	}
	lang := s.setting("panel_lang", "ru")
	s.telegramNotifyOnce("mita:"+latest, 12*time.Hour, fmt.Sprintf(T(lang, "tg.mita_update"), latest))
}
