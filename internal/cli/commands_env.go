package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/lockfile"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/ops"
	"github.com/stbmrg/noctra-ui/internal/store"
)

const defaultMitaBin = "/usr/bin/mita"

type commandEnv struct {
	DataDir string
	MitaBin string
	Key     []byte
	Store   *store.Store
	Runner  mita.Runner
}

func resolveDataDir(v string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return config.EnvOr("NOCTRA_DATA_DIR", config.DefaultDataDir())
}

func resolveMitaBin(v string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return config.EnvOr("NOCTRA_MITA_BIN", defaultMitaBin)
}

func openCommandEnv(dataDir, mitaBin string, needKey bool) (*commandEnv, error) {
	dataDir = resolveDataDir(dataDir)
	mitaBin = resolveMitaBin(mitaBin)
	dbPath := filepath.Join(dataDir, "panel.db")
	if _, err := os.Stat(dbPath); err != nil {
		return nil, fmt.Errorf("database not found at %s (is Noctra UI installed?)", dbPath)
	}
	var key []byte
	if needKey {
		raw, err := os.ReadFile(filepath.Join(dataDir, "secret.key"))
		if err != nil {
			return nil, fmt.Errorf("secret key: %w", err)
		}
		if len(raw) != 32 {
			return nil, fmt.Errorf("secret key must be 32 bytes, got %d", len(raw))
		}
		key = raw
	}
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	if err := st.Migrate(); err != nil {
		_ = st.Close()
		return nil, err
	}
	return &commandEnv{DataDir: dataDir, MitaBin: mitaBin, Key: key, Store: st, Runner: mita.NewCLI(mitaBin)}, nil
}

func (e *commandEnv) Close() {
	if e != nil && e.Store != nil {
		_ = e.Store.Close()
	}
}

func (e *commandEnv) setting(key, def string) string {
	if v, ok, err := e.Store.GetSetting(key); err == nil && ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func (e *commandEnv) lock() (*lockfile.Lock, error) {
	return lockfile.Acquire(filepath.Join(e.DataDir, "operation.lock"))
}

func applyCLI(ctx context.Context, e *commandEnv, stderr io.Writer) error {
	if e.Runner == nil || !e.Runner.Available() {
		fmt.Fprintln(stderr, "warning: mita not found; the configuration was not applied")
		return nil
	}
	if err := ops.ApplyConfig(ctx, e.Store, e.Key, e.Runner); err != nil {
		if errors.Is(err, ops.ErrNoActiveUsers) {
			fmt.Fprintln(stderr, "note: no active users — mita proxy stopped")
			return nil
		}
		return fmt.Errorf("apply mita configuration: %w", err)
	}
	return nil
}
