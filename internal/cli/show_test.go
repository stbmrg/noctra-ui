package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestShowFormats(t *testing.T) {
	dir, key := newTestDataDir(t)
	seedUser(t, dir, key, "alice", "Password123", true)
	var out, errb bytes.Buffer

	if code := RunShow([]string{"alice", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("show code=%d err=%s", code, errb.String())
	}
	link := strings.TrimSpace(out.String())
	if !strings.HasPrefix(link, "mierus://alice:Password123@203.0.113.5") || !strings.Contains(link, "port=42242") || !strings.Contains(link, "protocol=TCP") {
		t.Fatalf("link = %q", link)
	}

	out.Reset()
	errb.Reset()
	if code := RunShow([]string{"--format", "json", "alice", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("json code=%d err=%s", code, errb.String())
	}
	if !json.Valid(out.Bytes()) {
		t.Fatalf("show --format json is not valid JSON:\n%s", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := RunShow([]string{"alice", "--format", "mihomo", "--host", "vpn.example.com", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("mihomo code=%d err=%s", code, errb.String())
	}
	if !strings.Contains(out.String(), "vpn.example.com") || !strings.Contains(out.String(), "proxies:") {
		t.Fatalf("mihomo output = %q", out.String())
	}

	out.Reset()
	errb.Reset()
	if code := RunShow([]string{"alice", "--format", "link", "--copy", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("copy code=%d err=%s", code, errb.String())
	}
	seq := out.String()
	if !strings.HasPrefix(seq, "\x1b]52;c;") || !strings.HasSuffix(seq, "\x07") {
		t.Fatalf("OSC52 sequence = %q", seq)
	}
	payload, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b]52;c;"), "\x07"))
	if err != nil || !strings.HasPrefix(string(payload), "mierus://alice:Password123@203.0.113.5") {
		t.Fatalf("OSC52 payload = %q (err %v)", payload, err)
	}

	out.Reset()
	errb.Reset()
	if code := RunShow([]string{"nobody", "--data-dir", dir}, &out, &errb); code != 1 {
		t.Fatalf("missing user code = %d", code)
	}
	if code := RunShow([]string{"alice", "--format", "nope", "--data-dir", dir}, &out, &errb); code != ExitUsage {
		t.Fatalf("bad format code = %d", code)
	}
}
