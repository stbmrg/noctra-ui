package web

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
)

func TestValidCheckTarget(t *testing.T) {
	valid := []string{"1.1.1.1", "example.com", "localhost", "2001:db8::1", "[2001:db8::1]", "a-b.example"}
	for _, target := range valid {
		if !validCheckTarget(target) {
			t.Errorf("validCheckTarget(%q) = false, want true", target)
		}
	}
	invalid := []string{"", "-example.com", "example.com;id", "exa mple.com", "a..b", "example.com:443", "a-"}
	for _, target := range invalid {
		if validCheckTarget(target) {
			t.Errorf("validCheckTarget(%q) = true, want false", target)
		}
	}
}

func TestLimitNetstatOutput(t *testing.T) {
	long := strings.Repeat("x", 70<<10)
	got := limitNetstatOutput(long)
	if len(got) > 64<<10+4 || !strings.HasSuffix(got, "…") {
		t.Fatalf("limitNetstatOutput length = %d, suffix = %q", len(got), got[len(got)-1:])
	}
	if short := limitNetstatOutput("tcp 0 0.0.0.0:22"); short != "tcp 0 0.0.0.0:22" {
		t.Fatalf("short output changed: %q", short)
	}
}

func TestDiagCheckRejectsInvalidTarget(t *testing.T) {
	out, command, errText := diagCheck(context.Background(), "ru", "ping", "example.com;id", "")
	if out != "" || command != "ping" || errText == "" {
		t.Fatalf("unexpected result: out=%q command=%q err=%q", out, command, errText)
	}
}

func TestDiagCheckTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	out, command, errText := diagCheck(context.Background(), "ru", "tcp", "127.0.0.1", port)
	if errText != "" {
		t.Fatalf("unexpected error: %s", errText)
	}
	if command != "tcp" || !strings.Contains(out, "установлено") {
		t.Fatalf("unexpected result: out=%q command=%q", out, command)
	}
}
