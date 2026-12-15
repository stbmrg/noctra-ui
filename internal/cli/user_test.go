package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/lockfile"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestUserCLILifecycle(t *testing.T) {
	dir, key := newTestDataDir(t)
	var out, errb bytes.Buffer

	// dry-run does not create the user
	if code := RunUser([]string{"add", "alice", "--quota", "10GB", "--days", "7", "--dry-run", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("dry-run code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "[dry-run]") || !strings.Contains(out.String(), "10 GB / 7d") {
		t.Fatalf("dry-run output = %q", out.String())
	}

	out.Reset()
	errb.Reset()
	code := RunUser([]string{"add", "alice", "--password", "Password123", "--quota", "10GB", "--days", "7", "--note", "test user", "--data-dir", dir}, &out, &errb)
	if code != 0 {
		t.Fatalf("add code=%d out=%s err=%s", code, out.String(), errb.String())
	}
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	u, _ := st.UserByUsername("alice")
	if u == nil || !u.Enabled || u.QuotaDays != 7 || u.QuotaMB != 10*1024 || u.Note != "test user" {
		t.Fatalf("user = %+v", u)
	}
	if pw, _ := cryptox.Decrypt(key, u.PasswordEnc); pw != "Password123" {
		t.Fatalf("password = %q", pw)
	}

	out.Reset()
	errb.Reset()
	if code := RunUser([]string{"list", "--json", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("list code=%d err=%s", code, errb.String())
	}
	var items []userListItem
	if err := json.Unmarshal(out.Bytes(), &items); err != nil {
		t.Fatalf("list json: %v\n%s", err, out.String())
	}
	if len(items) != 1 || items[0].Username != "alice" || items[0].QuotaDays != 7 {
		t.Fatalf("items = %+v", items)
	}

	out.Reset()
	errb.Reset()
	if code := RunUser([]string{"add", "alice", "--data-dir", dir}, &out, &errb); code != 1 {
		t.Fatalf("duplicate add code = %d", code)
	}

	out.Reset()
	errb.Reset()
	if code := RunUser([]string{"passwd", "alice", "--password", "NewPassword123", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("passwd code=%d err=%s", code, errb.String())
	}
	u, _ = st.UserByUsername("alice")
	if pw, _ := cryptox.Decrypt(key, u.PasswordEnc); pw != "NewPassword123" {
		t.Fatalf("password after passwd = %q", pw)
	}

	out.Reset()
	errb.Reset()
	if code := RunUser([]string{"quota", "alice", "5GB", "--days", "14", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("quota code=%d err=%s", code, errb.String())
	}
	u, _ = st.UserByUsername("alice")
	if u.QuotaDays != 14 || u.QuotaMB != 5*1024 {
		t.Fatalf("quota = %d MB / %d days", u.QuotaMB, u.QuotaDays)
	}
	if code := RunUser([]string{"quota", "alice", "off", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("quota off code=%d err=%s", code, errb.String())
	}
	u, _ = st.UserByUsername("alice")
	if u.QuotaDays != 0 || u.QuotaMB != 0 {
		t.Fatalf("quota off = %d MB / %d days", u.QuotaMB, u.QuotaDays)
	}

	out.Reset()
	errb.Reset()
	if code := RunUser([]string{"del", "alice", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("del code=%d err=%s", code, errb.String())
	}
	if u, _ = st.UserByUsername("alice"); u != nil {
		t.Fatalf("user still exists: %+v", u)
	}
}

func TestUserCLILock(t *testing.T) {
	dir, _ := newTestDataDir(t)
	lock, err := lockfile.Acquire(filepath.Join(dir, "operation.lock"))
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := RunUser([]string{"add", "bob", "--data-dir", dir}, &out, &errb); code != 1 {
		t.Fatalf("locked add code = %d", code)
	}
	if !strings.Contains(errb.String(), "already running") {
		t.Fatalf("stderr = %q", errb.String())
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if code := RunUser([]string{"add", "bob", "--data-dir", dir}, &out, &errb); code != 0 {
		t.Fatalf("unlocked add code=%d err=%s", code, errb.String())
	}
}

func TestUserCLIValidation(t *testing.T) {
	dir, _ := newTestDataDir(t)
	var out, errb bytes.Buffer
	cases := [][]string{
		{"add", "bad name", "--data-dir", dir},
		{"add", "alice", "--password", "short", "--data-dir", dir},
		{"add", "alice", "--days", "7", "--data-dir", dir},
		{"add", "alice", "--expires", "15.12.2026", "--data-dir", dir},
		{"quota", "alice", "many", "--data-dir", dir},
		{"unknown"},
	}
	for _, args := range cases {
		out.Reset()
		errb.Reset()
		if code := RunUser(args, &out, &errb); code != ExitUsage && code != 1 {
			t.Errorf("RunUser(%v) = %d, want usage/error", args, code)
		}
	}
}
