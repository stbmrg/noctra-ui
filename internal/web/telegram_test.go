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
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/telegram"
)

type tgCapture struct {
	mu   sync.Mutex
	msgs []string
}

func (c *tgCapture) add(text string) {
	c.mu.Lock()
	c.msgs = append(c.msgs, text)
	c.mu.Unlock()
}

func (c *tgCapture) all() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.msgs...)
}

func newTelegramTestServer(t *testing.T) (*Server, *store.Store, *tgCapture) {
	t.Helper()
	s, st := newNodesTestServer(t)
	cap := &tgCapture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/sendMessage") {
			var payload struct {
				ChatID int64  `json:"chat_id"`
				Text   string `json:"text"`
			}
			_ = json.NewDecoder(r.Body).Decode(&payload)
			cap.add(payload.Text)
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	t.Cleanup(func() {
		srv.Close()
		telegramAPIBase = ""
	})
	telegramAPIBase = srv.URL
	enc, err := cryptox.Encrypt(s.key, "123456:ABCDEF")
	if err != nil {
		t.Fatal(err)
	}
	_ = st.SetSetting("telegram_token_enc", enc)
	_ = st.SetSetting("telegram_chat_ids", "42")
	_ = st.SetSetting("telegram_enabled", "on")
	_ = st.SetSetting("panel_base_url", "https://panel.example")
	return s, st, cap
}

func waitCapture(t *testing.T, cap *tgCapture, want int) []string {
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

func TestBotDeliversSubscriptionLinks(t *testing.T) {
	s, st, cap := newTelegramTestServer(t)
	enc, _ := cryptox.Encrypt(s.key, "user-password-1")
	if err := st.CreateUser(&store.User{
		Username: "alice", PasswordEnc: enc, Enabled: true, SubToken: "tok-alice-1",
	}); err != nil {
		t.Fatal(err)
	}
	s.handleTelegramUpdate(&telegram.Message{
		Text: "/start tok-alice-1",
		Chat: struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		}{ID: 42, Type: "private"},
	})
	msgs := waitCapture(t, cap, 1)
	if len(msgs) == 0 {
		t.Fatal("bot did not reply")
	}
	reply := msgs[0]
	for _, want := range []string{
		"https://panel.example/sub/tok-alice-1/hiddify",
		"https://panel.example/sub/tok-alice-1/clash",
		"alice",
	} {
		if !strings.Contains(reply, want) {
			t.Errorf("reply misses %q:\n%s", want, reply)
		}
	}
}

func TestBotRejectsUnknownToken(t *testing.T) {
	s, _, cap := newTelegramTestServer(t)
	s.handleTelegramUpdate(&telegram.Message{
		Text: "/start deadbeef",
		Chat: struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		}{ID: 43, Type: "private"},
	})
	msgs := waitCapture(t, cap, 1)
	if len(msgs) == 0 || !strings.Contains(msgs[0], "Код не найден") {
		t.Fatalf("unexpected reply: %#v", msgs)
	}
}

func TestTelegramNotifyCooldown(t *testing.T) {
	s, _, cap := newTelegramTestServer(t)
	s.telegramNotifyOnce("node:exit-2:offline", time.Hour, "first")
	s.telegramNotifyOnce("node:exit-2:offline", time.Hour, "second")
	if msgs := waitCapture(t, cap, 1); len(msgs) != 1 || msgs[0] != "first" {
		t.Fatalf("messages = %#v, want exactly the first one", msgs)
	}
	// Give the worker time to deliver a second message if the cooldown failed.
	time.Sleep(1200 * time.Millisecond)
	if msgs := cap.all(); len(msgs) != 1 {
		t.Fatalf("cooldown must suppress duplicates, got %#v", msgs)
	}
}

func TestTelegramReplyRateLimit(t *testing.T) {
	s, _, _ := newTelegramTestServer(t)
	for i := 0; i < tgReplyLimit; i++ {
		if !s.telegramReplyAllowed(100) {
			t.Fatalf("reply %d must be allowed", i+1)
		}
	}
	if s.telegramReplyAllowed(100) {
		t.Fatal("reply above the limit must be rejected")
	}
}

func TestTelegramSettingsEncryptsToken(t *testing.T) {
	s, st, _ := newTelegramTestServer(t)
	body := strings.NewReader("telegram_enabled=on&telegram_chat_ids=42&tg_event_nodes=on&telegram_token=999999%3ANEWTOKEN")
	req := httptest.NewRequest("POST", "/settings/telegram", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleTelegramSettings(rec, req)
	stored, _, _ := st.GetSetting("telegram_token_enc")
	if stored == "" || strings.Contains(stored, "NEWTOKEN") {
		t.Fatalf("token must be stored encrypted, got %q", stored)
	}
	if got := s.telegramToken(); got != "999999:NEWTOKEN" {
		t.Fatalf("decrypted token = %q", got)
	}
	events, _, _ := st.GetSetting("telegram_events")
	if events != "nodes" {
		t.Fatalf("events = %q", events)
	}
}
