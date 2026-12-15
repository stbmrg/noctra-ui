package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func newTestDataDir(t *testing.T) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	key := []byte("01234567890123456789012345678901")
	if err := os.WriteFile(filepath.Join(dir, "secret.key"), key, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(); err != nil {
		_ = st.Close()
		t.Fatal(err)
	}
	_ = st.SetSetting("public_host", "203.0.113.5")
	cfg := `{"portBindings":[{"port":42242,"protocol":"TCP"},{"portRange":"20200-20210","protocol":"UDP"}],"mtu":1400,"loggingLevel":"INFO"}`
	if err := st.SetServerConfig(cfg); err != nil {
		_ = st.Close()
		t.Fatal(err)
	}
	_ = st.Close()
	return dir, key
}

func seedUser(t *testing.T, dir string, key []byte, username, password string, enabled bool) {
	t.Helper()
	st, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	enc, err := cryptox.Encrypt(key, password)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateUser(&store.User{
		Username: username, PasswordEnc: enc, Enabled: enabled,
		SubToken: cryptox.RandomToken(16),
	}); err != nil {
		t.Fatal(err)
	}
}
