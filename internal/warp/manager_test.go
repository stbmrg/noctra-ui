package warp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeRunner struct {
	calls []string
	out   map[string]string
	errs  map[string]error
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, key)
	for prefix, err := range f.errs {
		if strings.HasPrefix(key, prefix) {
			return nil, err
		}
	}
	for prefix, out := range f.out {
		if strings.HasPrefix(key, prefix) {
			return []byte(out), nil
		}
	}
	return nil, errors.New("unexpected command: " + key)
}

func (f *fakeRunner) has(prefix string) bool {
	for _, call := range f.calls {
		if strings.HasPrefix(call, prefix) {
			return true
		}
	}
	return false
}

func testManager(dir string, r Runner) *Manager {
	return &Manager{
		NetworkDir:    dir,
		Runner:        r,
		LookupUser:    func(string) (int, int, error) { return 1001, 1001, nil },
		Sleep:         func(time.Duration) {},
		TraceEndpoint: TraceURL,
	}
}

func TestEnableWritesConfigsAndReloads(t *testing.T) {
	dir := t.TempDir()
	r := &fakeRunner{out: map[string]string{
		"ip rule show":                    "0:\tfrom all lookup local\n",
		"networkctl reload":               "",
		"ip route show table 51820":       "default dev noctra-warp scope link\n",
		"ip -o link show dev noctra-warp": "3: noctra-warp: <POINTOPOINT,NOARP,UP,LOWER_UP> mtu 1420\n",
	}}
	m := testManager(dir, r)
	if err := m.Enable(context.Background(), testProfile(), RouteOptions{}); err != nil {
		t.Fatal(err)
	}
	netdev, err := os.ReadFile(filepath.Join(dir, NetdevFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(netdev), "Name=noctra-warp") || !strings.Contains(string(netdev), "RouteTable=51820") {
		t.Fatalf("unexpected netdev:\n%s", netdev)
	}
	network, err := os.ReadFile(filepath.Join(dir, NetworkFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(network), "User=1001") || !strings.Contains(string(network), "Family=both") {
		t.Fatalf("unexpected network:\n%s", network)
	}
	info, _ := os.Stat(filepath.Join(dir, NetdevFileName))
	if info != nil {
		if perm := info.Mode().Perm(); perm != 0o600 && perm != 0o640 {
			t.Fatalf("netdev permissions = %o", perm)
		}
	}
	if !r.has("networkctl reload") {
		t.Fatalf("networkctl reload was not called: %v", r.calls)
	}
}

func TestEnableRollsBackOnReloadError(t *testing.T) {
	dir := t.TempDir()
	r := &fakeRunner{
		out:  map[string]string{"ip rule show": ""},
		errs: map[string]error{"networkctl reload": errors.New("reload failed")},
	}
	m := testManager(dir, r)
	if err := m.Enable(context.Background(), testProfile(), RouteOptions{}); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(filepath.Join(dir, NetdevFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("netdev was not removed after a failed enable: %v", err)
	}
}

func TestDisableRemovesConfigs(t *testing.T) {
	dir := t.TempDir()
	m := testManager(dir, nil)
	if err := m.writeConfigs(testProfile(), RouteOptions{UID: 1001}); err != nil {
		t.Fatal(err)
	}
	r := &fakeRunner{
		out:  map[string]string{"networkctl reload": ""},
		errs: map[string]error{"ip link show": errors.New("not found")},
	}
	m.Runner = r
	if err := m.Disable(context.Background()); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("config files were not removed: %v", entries)
	}
	if !r.has("networkctl reload") {
		t.Fatalf("networkctl reload was not called: %v", r.calls)
	}
}

func TestDisableNoopWithoutConfigs(t *testing.T) {
	r := &fakeRunner{errs: map[string]error{"ip link show": errors.New("not found")}}
	m := testManager(t.TempDir(), r)
	if err := m.Disable(context.Background()); err != nil {
		t.Fatalf("disable without configs: %v", err)
	}
	if len(r.calls) != 1 || !strings.HasPrefix(r.calls[0], "ip link show") {
		t.Fatalf("unexpected calls: %v", r.calls)
	}
}

func TestProbe(t *testing.T) {
	traceSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ip=203.0.113.10\nwarp=off\n"))
	}))
	defer traceSrv.Close()
	r := &fakeRunner{out: map[string]string{"setpriv --reuid=1001": "ip=104.28.1.2\nwarp=on\n"}}
	m := testManager(t.TempDir(), r)
	m.HTTP = traceSrv.Client()
	m.TraceEndpoint = traceSrv.URL
	got := m.Probe(context.Background())
	if got.DirectIP != "203.0.113.10" || got.ExitIP != "104.28.1.2" || !got.Warp || got.Error != "" {
		t.Fatalf("probe = %+v", got)
	}
	if !r.has("setpriv --reuid=1001 --regid=1001 --clear-groups curl") {
		t.Fatalf("unexpected calls: %v", r.calls)
	}
}
