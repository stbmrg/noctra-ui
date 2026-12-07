package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSendPlainText(t *testing.T) {
	var gotPath string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	defer srv.Close()

	c, err := NewWithBase("123456:ABC", "", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Send(context.Background(), -100500, "hello"); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/bot123456:ABC/sendMessage" {
		t.Fatalf("path = %q", gotPath)
	}
	if got["chat_id"].(float64) != -100500 || got["text"] != "hello" {
		t.Fatalf("payload = %#v", got)
	}
	if got["disable_web_page_preview"] != true {
		t.Fatalf("preview flag = %#v", got["disable_web_page_preview"])
	}
}

func TestSendRetriesOnRateLimit(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"ok":false,"error_code":429,"parameters":{"retry_after":1}}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	}))
	defer srv.Close()
	c, err := NewWithBase("123456:ABC", "", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Send(context.Background(), 1, "x"); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestGetUpdatesParsesMessages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,"result":[{"update_id":7,"message":{"message_id":1,"text":"/start abc","chat":{"id":42,"type":"private"},"from":{"id":42,"username":"alice"}}}]}`)
	}))
	defer srv.Close()
	c, err := NewWithBase("123456:ABC", "", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ups, err := c.GetUpdates(context.Background(), 6, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ups) != 1 || ups[0].UpdateID != 7 || ups[0].Message == nil {
		t.Fatalf("updates = %#v", ups)
	}
	if ups[0].Message.Text != "/start abc" || ups[0].Message.Chat.ID != 42 {
		t.Fatalf("message = %#v", ups[0].Message)
	}
}
