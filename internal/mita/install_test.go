package mita

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func stubInstallHooks(t *testing.T) {
	t.Helper()
	origDistro, origRun, origDL, origCur, origVerify := installDistro, installRunStream, installDownload, currentInstalledVersion, installVerify
	t.Cleanup(func() {
		installDistro, installRunStream, installDownload, currentInstalledVersion, installVerify = origDistro, origRun, origDL, origCur, origVerify
	})
	installDistro = func() (distro, error) { return distro{Kind: "deb", Arch: "amd64"}, nil }
	installDownload = func(ctx context.Context, url, path string, log func(string, ...any)) error { return nil }
	installRunStream = func(ctx context.Context, log func(string, ...any), name string, args ...string) error {
		return nil
	}
}

func TestInstallMitaRollsBackOnFailedVerify(t *testing.T) {
	stubInstallHooks(t)
	var cmds, urls, logs []string
	installDownload = func(ctx context.Context, url, path string, log func(string, ...any)) error {
		urls = append(urls, url)
		return nil
	}
	installRunStream = func(ctx context.Context, log func(string, ...any), name string, args ...string) error {
		cmds = append(cmds, name+" "+strings.Join(args, " "))
		return nil
	}
	currentInstalledVersion = func(ctx context.Context, bin string) string { return "3.40.0" }
	installVerify = func(ctx context.Context, log func(string, ...any), bin, want string) error {
		if want == "3.41.0" {
			return errors.New("daemon crashed")
		}
		return nil
	}
	err := InstallMita(context.Background(), InstallOptions{
		Version: "3.41.0",
		Log:     func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) },
	})
	if err == nil || !strings.Contains(err.Error(), "rolled back to 3.40.0") {
		t.Fatalf("error = %v, want rollback message", err)
	}
	joined := strings.Join(cmds, "\n")
	if got := strings.Count(joined, "dpkg -i"); got != 2 {
		t.Fatalf("expected two dpkg runs (install + rollback), got %d:\n%s", got, joined)
	}
	if got := strings.Count(joined, "systemctl restart mita"); got != 2 {
		t.Fatalf("expected two mita restarts, got %d:\n%s", got, joined)
	}
	if len(urls) != 2 || !strings.Contains(urls[0], "3.41.0") || !strings.Contains(urls[1], "3.40.0") {
		t.Fatalf("download urls = %v", urls)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "Rolling back to mita 3.40.0") {
		t.Fatalf("logs = %v", logs)
	}
}

func TestInstallMitaNoRollbackWithoutPrevious(t *testing.T) {
	stubInstallHooks(t)
	currentInstalledVersion = func(ctx context.Context, bin string) string { return "" }
	installVerify = func(ctx context.Context, log func(string, ...any), bin, want string) error {
		return errors.New("cannot start")
	}
	err := InstallMita(context.Background(), InstallOptions{Version: "3.41.0"})
	if err == nil || !strings.Contains(err.Error(), "failed to start") {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("unexpected rollback without a previous version: %v", err)
	}
}

func TestInstallMitaSkipsSameVersion(t *testing.T) {
	stubInstallHooks(t)
	currentInstalledVersion = func(ctx context.Context, bin string) string { return "mita version 3.41.0" }
	called := false
	installDownload = func(ctx context.Context, url, path string, log func(string, ...any)) error {
		called = true
		return nil
	}
	if err := InstallMita(context.Background(), InstallOptions{Version: "3.41.0"}); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("same version must not be reinstalled")
	}
}
