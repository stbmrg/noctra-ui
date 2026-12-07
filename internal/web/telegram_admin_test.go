package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/telegram"
)

type admPayload struct {
	ChatID     int64  `json:"chat_id"`
	Text       string `json:"text"`
	CallbackID string `json:"callback_query_id"`
	Markup     struct {
		Inline [][]struct {
			Text string `json:"text"`
			Data string `json:"callback_data"`
		} `json:"inline_keyboard"`
	} `json:"reply_markup"`
}

type admCapture struct {
	mu   sync.Mutex
	msgs []admPayload
}

func (c *admCapture) add(p admPayload) {
	c.mu.Lock()
	c.msgs = append(c.msgs, p)
	c.mu.Unlock()
}

func (c *admCapture) all() []admPayload {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]admPayload(nil), c.msgs...)
}

func newAdminTestServer(t *testing.T) (*Server, *store.Store, *admCapture) {
	t.Helper()
	s, st := newNodesTestServer(t)
	cap := &admCapture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The background long-poll loop also talks to the fake API; skip its
		// getUpdates requests so they cannot be mistaken for bot replies.
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			_, _ = io.WriteString(w, `{"ok":true,"result":[]}`)
			return
		}
		var p admPayload
		_ = json.NewDecoder(r.Body).Decode(&p)
		cap.add(p)
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	t.Cleanup(func() {
		srv.Close()
		telegramAPIBase = ""
	})
	telegramAPIBase = srv.URL
	enc, _ := cryptox.Encrypt(s.key, "123456:ABCDEF")
	_ = st.SetSetting("telegram_token_enc", enc)
	_ = st.SetSetting("telegram_enabled", "on")
	_ = st.SetSetting("telegram_admin_enabled", "on")
	_ = st.SetSetting("telegram_admin_chats", "42")
	_ = st.SetSetting("panel_base_url", "https://panel.example")
	return s, st, cap
}

func adminChat(id int64, typ string) struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
} {
	return struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	}{ID: id, Type: typ}
}

func adminMessage(chatID int64, chatType, text string) *telegram.Message {
	return &telegram.Message{Text: text, Chat: adminChat(chatID, chatType)}
}

func waitAdm(t *testing.T, cap *admCapture, want int) []admPayload {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if msgs := cap.all(); len(msgs) >= want {
			return msgs
		}
		time.Sleep(20 * time.Millisecond)
	}
	return cap.all()
}

func TestAdminStatusCommand(t *testing.T) {
	s, st, cap := newAdminTestServer(t)
	enc, _ := cryptox.Encrypt(s.key, "pw")
	_ = st.CreateUser(&store.User{Username: "alice", PasswordEnc: enc, Enabled: true, SubToken: "tok-adm-1"})

	s.handleTelegramUpdate(adminMessage(42, "private", "/status"))
	msgs := waitAdm(t, cap, 1)
	if len(msgs) == 0 {
		t.Fatal("no reply")
	}
	reply := msgs[0].Text
	for _, want := range []string{"0.9.2", "Пользователи", "Ноды"} {
		if !strings.Contains(reply, want) {
			t.Errorf("status reply misses %q:\n%s", want, reply)
		}
	}
}

func TestAdminCommandsRequireAllowlist(t *testing.T) {
	s, _, cap := newAdminTestServer(t)
	s.handleTelegramUpdate(adminMessage(43, "private", "/status"))
	msgs := waitAdm(t, cap, 1)
	if len(msgs) == 0 || strings.Contains(msgs[0].Text, "Пользователи") {
		t.Fatalf("non-allowlisted chat got admin data: %#v", msgs)
	}
}

func TestAdminCommandsRespectToggle(t *testing.T) {
	s, st, cap := newAdminTestServer(t)
	_ = st.SetSetting("telegram_admin_enabled", "off")
	s.handleTelegramUpdate(adminMessage(42, "private", "/status"))
	msgs := waitAdm(t, cap, 1)
	if len(msgs) == 0 || strings.Contains(msgs[0].Text, "Пользователи") {
		t.Fatalf("disabled admin commands still answered: %#v", msgs)
	}
}

func TestAdminCommandsPrivateChatOnly(t *testing.T) {
	s, _, cap := newAdminTestServer(t)
	s.handleTelegramUpdate(adminMessage(42, "group", "/status"))
	msgs := waitAdm(t, cap, 1)
	if len(msgs) == 0 || strings.Contains(msgs[0].Text, "Пользователи") {
		t.Fatalf("group chat got admin data: %#v", msgs)
	}
}

func TestRevokeOfferKeyboardAndCancel(t *testing.T) {
	s, st, cap := newAdminTestServer(t)
	if err := st.SaveNode(&store.Node{
		Name: "exit-2", AgentURL: "https://10.0.0.9:8443", PublicHost: "198.51.100.9",
		PortBindings: []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}, TokenEnc: "e",
		UserMode: "all", MTU: 1400, NetworkConfigured: true, Enabled: true, Status: "online",
	}); err != nil {
		t.Fatal(err)
	}
	s.handleTelegramUpdate(adminMessage(42, "private", "/revoke exit-2"))
	msgs := waitAdm(t, cap, 1)
	if len(msgs) == 0 {
		t.Fatal("no revoke offer")
	}
	var confirmData string
	for _, row := range msgs[0].Markup.Inline {
		for _, btn := range row {
			if strings.HasPrefix(btn.Data, "adm:ok:") {
				confirmData = btn.Data
			}
		}
	}
	if confirmData == "" {
		t.Fatalf("no confirm button in %#v", msgs[0].Markup)
	}
	id := strings.TrimPrefix(confirmData, "adm:ok:")
	cq := &telegram.CallbackQuery{ID: "cb1", Data: "adm:no:" + id, Message: &telegram.Message{MessageID: 9, Chat: adminChat(42, "private")}}
	s.handleTelegramCallback(cq)
	waitAdm(t, cap, 3)
	cancelled := false
	for _, m := range cap.all() {
		if m.Text == T("ru", "tg.adm_cancelled") {
			cancelled = true
		}
	}
	if !cancelled {
		t.Fatal("cancel was not acknowledged")
	}
	s.tgPendingMu.Lock()
	left := len(s.tgPending)
	s.tgPendingMu.Unlock()
	if left != 0 {
		t.Fatalf("pending actions left: %d", left)
	}
}

func TestCallbackWrongChatKeepsPending(t *testing.T) {
	s, _, _ := newAdminTestServer(t)
	id := s.newPending("revoke", "exit-2", 42)
	cq := &telegram.CallbackQuery{ID: "cb2", Data: "adm:ok:" + id, Message: &telegram.Message{MessageID: 1, Chat: adminChat(43, "private")}}
	s.handleTelegramCallback(cq)
	s.tgPendingMu.Lock()
	left := len(s.tgPending)
	s.tgPendingMu.Unlock()
	if left != 1 {
		t.Fatalf("foreign chat consumed the pending action: %d left", left)
	}
}

func TestCallbackExpiredAction(t *testing.T) {
	s, _, cap := newAdminTestServer(t)
	id := s.newPending("revoke", "exit-2", 42)
	s.tgPendingMu.Lock()
	action := s.tgPending[id]
	action.Expires = time.Now().Add(-time.Minute)
	s.tgPending[id] = action
	s.tgPendingMu.Unlock()
	cq := &telegram.CallbackQuery{ID: "cb3", Data: "adm:ok:" + id, Message: &telegram.Message{MessageID: 1, Chat: adminChat(42, "private")}}
	s.handleTelegramCallback(cq)
	waitAdm(t, cap, 1)
	if len(cap.all()) == 0 || !strings.Contains(cap.all()[0].Text, "устарело") {
		t.Fatalf("expired action reply = %#v", cap.all())
	}
}

func TestAdminHelpListsCommands(t *testing.T) {
	s, _, cap := newAdminTestServer(t)
	s.handleTelegramUpdate(adminMessage(42, "private", "/help"))
	msgs := waitAdm(t, cap, 1)
	if len(msgs) == 0 || !strings.Contains(msgs[0].Text, "/status") || !strings.Contains(msgs[0].Text, "/update") {
		t.Fatalf("admin help = %#v", msgs)
	}
}
