package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestPruneKeepsNewest(t *testing.T) {
	m := NewManager(t.TempDir(), t.TempDir(), "test")
	if err := m.ensureDirs(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		name := filepath.Join(m.dir(TypeScheduled), "noctra-scheduled-"+string(rune('a'+i))+".ncbak")
		if err := os.WriteFile(name, []byte("test"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Prune(TypeScheduled, 3); err != nil {
		t.Fatal(err)
	}
	files, err := m.List(TypeScheduled)
	if err != nil || len(files) != 3 {
		t.Fatalf("after prune: %d files, %v", len(files), err)
	}
}

func TestCreateAndRestore(t *testing.T) {
	root := t.TempDir()
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "secret.key"), make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dataDir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSetting("panel_lang", "ru"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateAdmin("admin", "hash", false); err != nil {
		t.Fatal(err)
	}
	if err := st.Audit("admin", "test", "", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddTraffic([]store.TrafficPoint{{Username: "alice", TS: time.Now().Unix(), Down: 10, Up: 20}}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddConfigVersion("admin", "server_update", `{"a":1}`, `{"a":2}`, "test"); err != nil {
		t.Fatal(err)
	}
	m := NewManager(root, dataDir, "test")
	file, err := m.Create(st, nil, "correct horse battery staple", TypeManual)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if file.Size == 0 {
		t.Fatal("empty backup")
	}
	if files, err := m.List(TypeManual); err != nil || len(files) != 1 {
		t.Fatalf("List = %v, %v", files, err)
	}
	restoreDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(restoreDir, "panel.db"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(restoreDir, "secret.key"), make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(restoreDir, "tls"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(restoreDir, "tls", "panel.crt"), []byte("current certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	rm := NewManager(root, restoreDir, "test")
	if _, err := rm.RestoreArchive(file.Path, "wrong password", "https://new.example", "new.example"); err == nil {
		t.Fatal("wrong password accepted")
	}
	if _, err := rm.RestoreArchive(file.Path, "correct horse battery staple", "https://new.example", "new.example"); err != nil {
		t.Fatalf("RestoreArchive: %v", err)
	}
	restored, err := store.Open(filepath.Join(restoreDir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if v, ok, err := restored.GetSetting("panel_lang"); err != nil || !ok || v != "ru" {
		t.Fatalf("restored setting = %q, %v, %v", v, ok, err)
	}
	if v, _, _ := restored.GetSetting("panel_base_url"); v != "https://new.example" {
		t.Fatalf("restored panel_base_url = %q", v)
	}
	if audit, _ := restored.RecentAudit(10); len(audit) != 0 {
		t.Fatalf("audit data leaked into backup: %+v", audit)
	}
	if traffic, _ := restored.TrafficSeries(0); len(traffic) != 0 {
		t.Fatalf("traffic data leaked into backup: %+v", traffic)
	}
	if versions, _ := restored.ListConfigVersions(10); len(versions) != 1 {
		t.Fatalf("configuration history was not backed up: %+v", versions)
	}
	if _, err := os.Stat(filepath.Join(restoreDir, "secret.key")); err != nil {
		t.Fatalf("secret key not restored: %v", err)
	}
	cert, err := os.ReadFile(filepath.Join(restoreDir, "tls", "panel.crt"))
	if err != nil || string(cert) != "current certificate" {
		t.Fatalf("restore changed TLS material: %q, %v", cert, err)
	}
}
