package store

import (
	"path/filepath"
	"testing"
)

func TestPruneAuxiliaryTables(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO login_attempts(ip, ts) VALUES('a', 100), ('a', 300)`); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneLoginAttempts(200); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM login_attempts`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("login attempts left = %d, err = %v", n, err)
	}
	if _, err := st.db.Exec(`INSERT INTO audit(ts, actor, action) VALUES ('2020-01-01T00:00:00Z','x','a'), ('2030-01-01T00:00:00Z','x','a')`); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneAudit("2025-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM audit`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows left = %d, err = %v", n, err)
	}
}
