package cli

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func testOpenStore(dir string) (*store.Store, error) {
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		return nil, err
	}
	if err := st.Migrate(); err != nil {
		_ = st.Close()
		return nil, err
	}
	return st, nil
}

func TestBuildStatus(t *testing.T) {
	dir, key := newTestDataDir(t)
	seedUser(t, dir, key, "alice", "Password123", true)
	now := func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) }

	base := statusDeps{
		now: now,
		systemctl: func(ctx context.Context, args ...string) (string, error) {
			if len(args) >= 2 && args[0] == "is-active" {
				return "active\n", nil
			}
			return "", nil
		},
		access: func() accessInfo { return accessInfo{URL: "https://203.0.113.5:2096"} },
		openStore: func(dir string) (*store.Store, error) {
			return testOpenStore(dir)
		},
		makeRunner: func(string) mita.Runner { return mita.NewMock() },
		probeExit: func(ctx context.Context) exitInfo {
			return exitInfo{ExitIP: "203.0.113.5", Warp: false}
		},
	}

	rep := buildStatus(context.Background(), dir, "1.2.0", "/usr/bin/mita", base)
	if rep.Status != "ok" || rep.ExitCode != ExitOK {
		t.Fatalf("report = %+v", rep)
	}
	if rep.UsersActive != 1 || rep.UsersTotal != 1 || rep.MitaVersion == "" || rep.ExitIP != "203.0.113.5" {
		t.Fatalf("report fields = %+v", rep)
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("status JSON is invalid: %v", err)
	}
	if decoded["status"] != "ok" || decoded["exit_code"].(float64) != 0 {
		t.Fatalf("decoded status = %+v", decoded)
	}

	// mita service down -> failure
	failDeps := base
	failDeps.systemctl = func(ctx context.Context, args ...string) (string, error) { return "inactive\n", nil }
	rep = buildStatus(context.Background(), dir, "1.2.0", "/usr/bin/mita", failDeps)
	if rep.Status != "fail" || rep.ExitCode != ExitFail {
		t.Fatalf("fail report = %+v", rep)
	}

	// self-signed TLS + failed exit check -> warning
	warnDeps := base
	warnDeps.access = func() accessInfo { return accessInfo{URL: "https://203.0.113.5:2096", TLSSelfSigned: true} }
	warnDeps.probeExit = func(ctx context.Context) exitInfo { return exitInfo{Err: errors.New("no network")} }
	rep = buildStatus(context.Background(), dir, "1.2.0", "/usr/bin/mita", warnDeps)
	if rep.Status != "warn" || rep.ExitCode != ExitWarn {
		t.Fatalf("warn report = %+v", rep)
	}

	// WARP mode: interface up + warp=on -> ok; warp=off -> fail
	st, err := testOpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("exit_mode", "warp"); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	warpDeps := base
	warpDeps.probeExit = func(ctx context.Context) exitInfo {
		return exitInfo{ConfigPresent: true, InterfaceUp: true, ExitIP: "104.28.1.2", Warp: true}
	}
	rep = buildStatus(context.Background(), dir, "1.2.0", "/usr/bin/mita", warpDeps)
	if rep.Status != "ok" || rep.ExitMode != "warp" || !rep.WARP {
		t.Fatalf("warp report = %+v", rep)
	}
	badWarp := base
	badWarp.probeExit = func(ctx context.Context) exitInfo {
		return exitInfo{ConfigPresent: true, InterfaceUp: true, ExitIP: "203.0.113.5", Warp: false}
	}
	rep = buildStatus(context.Background(), dir, "1.2.0", "/usr/bin/mita", badWarp)
	if rep.Status != "fail" || rep.ExitCode != ExitFail {
		t.Fatalf("bad WARP report = %+v", rep)
	}
}
