package web

import (
	"bytes"
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/ipguard"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func guardTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := &Server{cfg: &config.Config{Version: "test", DataDir: t.TempDir()}, st: st, mita: mita.NewMock(), key: []byte("guard-test-key"), guardWindow: ipguard.NewWindow()}
	return s, st
}

func setGuardSettings(t *testing.T, st *store.Store, values map[string]string) {
	t.Helper()
	for k, v := range values {
		if err := st.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSubguardSuspendsAndRestores(t *testing.T) {
	s, st := guardTestServer(t)
	u := &store.User{Username: "alice", PasswordEnc: "x", Enabled: true, SubToken: "tok-alice"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	setGuardSettings(t, st, map[string]string{
		"subguard_enabled":     "on",
		"subguard_limit":       "1",
		"subguard_window_h":    "24",
		"subguard_action":      "suspend",
		"subguard_suspend_min": "60",
		"subguard_auto_unban":  "on",
	})
	now := time.Now()
	for _, h := range []string{"hash-a", "hash-b"} {
		if err := st.RecordSubAccess(u.ID, h, now); err != nil {
			t.Fatal(err)
		}
	}
	s.guardSubEvaluate(context.Background())
	reloaded, err := st.UserByID(u.ID)
	if err != nil || reloaded == nil {
		t.Fatal(err)
	}
	if reloaded.Enabled {
		t.Fatalf("user was not suspended")
	}
	stt, err := st.GuardStateByUser(u.ID)
	if err != nil || stt == nil || !stt.BaselineEnabled {
		t.Fatalf("guard state = %+v, %v", stt, err)
	}

	// Force the deadline into the past and drop the sources: the user should
	// be restored and the state removed.
	stt.SuspendedUntil = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if err := st.SaveGuardState(*stt); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneSubAccess(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	s.guardSubUnban(context.Background())
	reloaded, _ = st.UserByID(u.ID)
	if reloaded == nil || !reloaded.Enabled {
		t.Fatalf("user was not restored")
	}
	if stt, _ := st.GuardStateByUser(u.ID); stt != nil {
		t.Fatalf("guard state was not cleared")
	}
}

func TestSubguardExtendsWhileOverLimit(t *testing.T) {
	s, st := guardTestServer(t)
	u := &store.User{Username: "bob", PasswordEnc: "x", Enabled: true, SubToken: "tok-bob"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	setGuardSettings(t, st, map[string]string{
		"subguard_enabled":     "on",
		"subguard_limit":       "1",
		"subguard_action":      "suspend",
		"subguard_suspend_min": "60",
		"subguard_auto_unban":  "on",
	})
	now := time.Now()
	for _, h := range []string{"hash-a", "hash-b"} {
		_ = st.RecordSubAccess(u.ID, h, now)
	}
	s.guardSubEvaluate(context.Background())
	stt, _ := st.GuardStateByUser(u.ID)
	if stt == nil {
		t.Fatalf("user was not suspended")
	}
	stt.SuspendedUntil = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	_ = st.SaveGuardState(*stt)
	s.guardSubUnban(context.Background())
	stt, _ = st.GuardStateByUser(u.ID)
	if stt == nil {
		t.Fatalf("suspension was not extended")
	}
	if until, err := time.Parse(time.RFC3339, stt.SuspendedUntil); err != nil || until.Before(time.Now().Add(30*time.Minute)) {
		t.Fatalf("deadline was not extended: %q", stt.SuspendedUntil)
	}
}

func TestSubguardDisabledCollectsNothing(t *testing.T) {
	s, st := guardTestServer(t)
	u := &store.User{Username: "carol", PasswordEnc: "x", Enabled: true, SubToken: "tok-carol"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/sub/tok-carol", nil)
	req.RemoteAddr = "203.0.113.9:4567"
	s.recordSubAccess(req, u.ID)
	counts, err := st.CountSubAccessByUser(time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 0 {
		t.Fatalf("guard disabled but %d source(s) stored", len(counts))
	}
}

func TestGuardPagesRender(t *testing.T) {
	_, st := guardTestServer(t)
	if err := st.SetSetting("subguard_enabled", "on"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("globalguard_enabled", "on"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("shield_enabled", "on"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("shield_trap_ports", "30001,30002,30003"); err != nil {
		t.Fatal(err)
	}
	full := New(&config.Config{Version: "0.12.0", DataDir: t.TempDir()}, st, mita.NewMock(), []byte("01234567890123456789012345678901"))
	req := httptest.NewRequest("GET", "/settings", nil)
	settings := pageData{Title: "settings", Active: "settings", CSRF: "csrf", Admin: &store.Admin{Username: "admin"}, Data: full.settingsData(req), Translate: func(k string) string { return k }}
	var buf bytes.Buffer
	if err := full.pages["settings"].ExecuteTemplate(&buf, "layout", settings); err != nil {
		t.Fatalf("settings template: %v", err)
	}

	u := &store.User{Username: "dave", PasswordEnc: "x", Enabled: true, SubToken: "tok-dave"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	user := pageData{
		Title: u.Username, Active: "users", CSRF: "csrf", Admin: &store.Admin{Username: "admin"},
		Data:      &userPageData{View: &userView{User: u}, Guard: &userGuardView{Summary: "IP 2 of 5"}},
		Translate: func(k string) string { return k },
	}
	buf.Reset()
	if err := full.pages["user"].ExecuteTemplate(&buf, "layout", user); err != nil {
		t.Fatalf("user template: %v", err)
	}
}
