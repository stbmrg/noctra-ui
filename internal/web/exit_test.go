package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/warp"
)

type exitRunner struct {
	calls     []string
	setprivOP string
}

func (f *exitRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, key)
	switch {
	case strings.HasPrefix(key, "networkctl --version"), strings.HasPrefix(key, "setpriv --version"):
		return []byte("ok"), nil
	case strings.HasPrefix(key, "systemctl is-active systemd-networkd"):
		return []byte("active\n"), nil
	case strings.HasPrefix(key, "ip rule show"):
		return []byte("0:\tfrom all lookup local\n"), nil
	case strings.HasPrefix(key, "networkctl reload"):
		return nil, nil
	case strings.HasPrefix(key, "ip route show table 51820"):
		return []byte("default dev noctra-warp scope link\n"), nil
	case strings.HasPrefix(key, "ip -o link show dev noctra-warp"):
		return []byte("3: noctra-warp: <POINTOPOINT,NOARP,UP,LOWER_UP> mtu 1420\n"), nil
	case strings.HasPrefix(key, "setpriv --reuid=1001"):
		if f.setprivOP != "" {
			return []byte(f.setprivOP), nil
		}
		return []byte("ip=104.28.1.2\nwarp=on\n"), nil
	case strings.HasPrefix(key, "ip link show dev noctra-warp"):
		return nil, errors.New("device not found")
	}
	return nil, fmt.Errorf("unexpected command: %s", key)
}

func newWarpAPIServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v0a5641/reg" {
			t.Errorf("unexpected warp API request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"id":"dev-test","token":"tok-test","config":{
			"client_id":"abc",
			"interface":{"addresses":{"v4":"172.16.0.2","v6":"2606:4700:110::1"}},
			"peers":[{"public_key":"bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
				"endpoint":{"host":"engage.cloudflareclient.com:2408","ports":[2408]}}]}}`))
	}))
}

func exitFormRequest(form string) *http.Request {
	req := httptest.NewRequest("POST", "/exit", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ctx := context.WithValue(req.Context(), ctxSession, &store.Session{CSRF: "test"})
	ctx = context.WithValue(ctx, ctxAdmin, &store.Admin{ID: 1, Username: "admin"})
	return req.WithContext(ctx)
}

func exitTestServer(t *testing.T, runner *exitRunner) (*Server, *store.Store) {
	t.Helper()
	s, st := shieldTestServer(t)
	apiSrv := newWarpAPIServer(t)
	traceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ip=203.0.113.10\nwarp=off\n"))
	}))
	t.Cleanup(apiSrv.Close)
	t.Cleanup(traceSrv.Close)
	s.warp = &warp.Manager{
		NetworkDir:    t.TempDir(),
		Runner:        runner,
		HTTP:          traceSrv.Client(),
		API:           &warp.Client{HTTP: apiSrv.Client(), BaseURL: apiSrv.URL, Version: warp.APIVersion},
		LookupUser:    func(string) (int, int, error) { return 1001, 1001, nil },
		Sleep:         func(time.Duration) {},
		TraceEndpoint: traceSrv.URL,
	}
	return s, st
}

func TestExitSaveWarpEnables(t *testing.T) {
	runner := &exitRunner{}
	s, st := exitTestServer(t, runner)
	rec := httptest.NewRecorder()
	s.handleExitSave(rec, exitFormRequest("mode=warp"))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/exit?m=exit.enabled" {
		t.Fatalf("redirect = %q", loc)
	}
	if mode, _, _ := st.GetSetting("exit_mode"); mode != "warp" {
		t.Fatalf("exit_mode = %q", mode)
	}
	if profile, _, _ := st.GetSetting("warp_profile"); profile == "" {
		t.Fatal("warp profile was not stored")
	}
	if _, err := os.Stat(filepath.Join(s.warp.NetworkDir, warp.NetdevFileName)); err != nil {
		t.Fatalf("netdev was not written: %v", err)
	}
	if !strings.Contains(strings.Join(runner.calls, "\n"), "networkctl reload") {
		t.Fatalf("calls = %v", runner.calls)
	}
}

func TestExitSaveRollsBackWhenVerificationFails(t *testing.T) {
	runner := &exitRunner{setprivOP: "ip=203.0.113.10\nwarp=off\n"}
	s, st := exitTestServer(t, runner)
	rec := httptest.NewRecorder()
	s.handleExitSave(rec, exitFormRequest("mode=warp"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if mode, _, _ := st.GetSetting("exit_mode"); mode == "warp" {
		t.Fatal("exit_mode must stay direct after a failed check")
	}
	if _, err := os.Stat(filepath.Join(s.warp.NetworkDir, warp.NetdevFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("netdev was not removed after rollback: %v", err)
	}
}

func TestExitSaveDirectDisables(t *testing.T) {
	runner := &exitRunner{}
	s, st := exitTestServer(t, runner)
	_ = st.SetSetting("exit_mode", "warp")
	profile := &warp.Profile{PrivateKey: "k", PeerPublicKey: "p", AddressV4: "172.16.0.2", Endpoint: "engage.cloudflareclient.com:2408"}
	if err := s.warp.Enable(context.Background(), profile, warp.RouteOptions{UID: 1001}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.handleExitSave(rec, exitFormRequest("mode=direct"))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/exit?m=exit.disabled" {
		t.Fatalf("status = %d, redirect = %q", rec.Code, rec.Header().Get("Location"))
	}
	if mode, _, _ := st.GetSetting("exit_mode"); mode != "direct" {
		t.Fatalf("exit_mode = %q", mode)
	}
	if _, err := os.Stat(filepath.Join(s.warp.NetworkDir, warp.NetdevFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("netdev was not removed: %v", err)
	}
}

func TestExitPageRendersInDemo(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "exit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{Version: "test", DataDir: t.TempDir(), Addr: "0.0.0.0:2096", Demo: true}, st, mita.NewMock(), []byte("01234567890123456789012345678901"))
	req := exitFormRequest("mode=direct")
	req.Method = http.MethodGet
	rec := httptest.NewRecorder()
	s.handleExitPage(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Выход в интернет") || !strings.Contains(body, "Cloudflare WARP") {
		t.Fatalf("exit page content is missing, body starts with: %.500s", body)
	}
}
