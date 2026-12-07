// Package telegram is a small Telegram Bot API client. It only implements the
// two calls the panel needs: sendMessage (notifications and replies) and
// getUpdates (long polling for the user self-service bot).
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.telegram.org"

// Client talks to the Bot API with an optional HTTP proxy.
type Client struct {
	token string
	base  string
	http  *http.Client
}

// New validates the bot token and builds a client. proxy may be an
// http:// or https:// URL; an empty value connects directly.
func New(token, proxy string) (*Client, error) {
	return NewWithBase(token, proxy, defaultBaseURL)
}

// NewWithBase is New with an overridable API root (used by tests).
func NewWithBase(token, proxy, base string) (*Client, error) {
	token = strings.TrimSpace(token)
	if token == "" || !strings.Contains(token, ":") {
		return nil, errors.New("telegram bot token looks invalid")
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 45 * time.Second,
		IdleConnTimeout:       60 * time.Second,
	}
	if strings.TrimSpace(proxy) != "" {
		pu, err := url.Parse(strings.TrimSpace(proxy))
		if err != nil || (pu.Scheme != "http" && pu.Scheme != "https") {
			return nil, errors.New("telegram proxy must be an http:// or https:// URL")
		}
		transport.Proxy = http.ProxyURL(pu)
	}
	return &Client{
		token: token,
		base:  strings.TrimRight(base, "/"),
		http:  &http.Client{Transport: transport, Timeout: 60 * time.Second},
	}, nil
}

func (c *Client) url(method string) string {
	return c.base + "/bot" + c.token + "/" + method
}

// APIError is a Telegram error body.
type APIError struct {
	Code        int    `json:"error_code"`
	Description string `json:"description"`
	RetryAfter  int    `json:"parameters"`
}

func (e *APIError) Error() string {
	if e.Description == "" {
		return fmt.Sprintf("telegram error %d", e.Code)
	}
	return fmt.Sprintf("telegram error %d: %s", e.Code, e.Description)
}

func (c *Client) do(ctx context.Context, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * time.Second):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url(method), bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			var apiErr struct {
				Description string `json:"description"`
				Parameters  struct {
					RetryAfter int `json:"retry_after"`
				} `json:"parameters"`
			}
			_ = json.Unmarshal(data, &apiErr)
			wait := time.Duration(apiErr.Parameters.RetryAfter) * time.Second
			if wait <= 0 || wait > 30*time.Second {
				wait = 2 * time.Second
			}
			lastErr = fmt.Errorf("telegram rate limited: %s", apiErr.Description)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			var apiErr APIError
			if json.Unmarshal(data, &apiErr) == nil && apiErr.Description != "" {
				return &apiErr
			}
			return fmt.Errorf("telegram HTTP %d", resp.StatusCode)
		}
		if out == nil {
			return nil
		}
		var wrapper struct {
			OK     bool            `json:"ok"`
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal(data, &wrapper); err != nil {
			return fmt.Errorf("decode telegram response: %w", err)
		}
		if !wrapper.OK {
			return errors.New("telegram request was not ok")
		}
		if err := json.Unmarshal(wrapper.Result, out); err != nil {
			return fmt.Errorf("decode telegram result: %w", err)
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("telegram request failed")
	}
	return lastErr
}

// Send posts a plain-text message. Plain text is deliberate: it cannot fail on
// Markdown escaping and never renders attacker-controlled markup.
func (c *Client) Send(ctx context.Context, chatID int64, text string) error {
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	return c.do(ctx, "sendMessage", payload, nil)
}

// Update is a single getUpdates item.
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message,omitempty"`
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

// CallbackQuery is an inline-keyboard button press.
type CallbackQuery struct {
	ID      string   `json:"id"`
	Data    string   `json:"data"`
	Message *Message `json:"message,omitempty"`
	From    *struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	} `json:"from,omitempty"`
}

// Button is one inline-keyboard button. Data is delivered back through a
// callback query, so it must stay short (64 bytes).
type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}

type Message struct {
	MessageID int64  `json:"message_id"`
	Text      string `json:"text"`
	Chat      struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
	From *struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	} `json:"from,omitempty"`
}

// SendKeyboard posts a message with inline callback buttons.
func (c *Client) SendKeyboard(ctx context.Context, chatID int64, text string, rows [][]Button) error {
	markup := map[string]any{"inline_keyboard": rows}
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
		"reply_markup":             markup,
	}
	return c.do(ctx, "sendMessage", payload, nil)
}

// AnswerCallback confirms a callback query so the client stops the spinner.
func (c *Client) AnswerCallback(ctx context.Context, id, text string) error {
	payload := map[string]any{"callback_query_id": id}
	if strings.TrimSpace(text) != "" {
		payload["text"] = text
	}
	return c.do(ctx, "answerCallbackQuery", payload, nil)
}

// EditMessage replaces the text of a previously sent message (used to drop
// stale inline keyboards after a decision).
func (c *Client) EditMessage(ctx context.Context, chatID, messageID int64, text string) error {
	payload := map[string]any{
		"chat_id":                  chatID,
		"message_id":               messageID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	return c.do(ctx, "editMessageText", payload, nil)
}

// GetUpdates long-polls for new updates. timeoutSec is the Telegram-side
// long-poll timeout (0 for a short poll).
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	payload := map[string]any{"timeout": timeoutSec, "allowed_updates": []string{"message", "callback_query"}}
	if offset > 0 {
		payload["offset"] = offset
	}
	var out []Update
	if err := c.do(ctx, "getUpdates", payload, &out); err != nil {
		return nil, err
	}
	return out, nil
}
