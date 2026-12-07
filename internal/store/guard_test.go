package store

import (
	"path/filepath"
	"testing"
	"time"
)

func openGuardStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "guard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestSubAccessCountsAndPrune(t *testing.T) {
	st := openGuardStore(t)
	u := &User{Username: "alice", PasswordEnc: "x", Enabled: true, SubToken: "tok-alice"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, h := range []string{"h1", "h2", "h1"} {
		if err := st.RecordSubAccess(u.ID, h, now); err != nil {
			t.Fatal(err)
		}
	}
	counts, err := st.CountSubAccessByUser(now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if counts[u.ID] != 2 {
		t.Fatalf("distinct hashes = %d, want 2", counts[u.ID])
	}
	n, err := st.CountSubAccessForUser(u.ID, now.Add(-time.Hour))
	if err != nil || n != 2 {
		t.Fatalf("CountSubAccessForUser = %d, %v", n, err)
	}
	if err := st.PruneSubAccess(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	n, _ = st.CountSubAccessForUser(u.ID, now.Add(-time.Hour))
	if n != 0 {
		t.Fatalf("rows were not pruned: %d", n)
	}
}

func TestGuardStateLifecycle(t *testing.T) {
	st := openGuardStore(t)
	u := &User{Username: "bob", PasswordEnc: "x", Enabled: true, SubToken: "tok-bob"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	stt := GuardState{
		UserID: u.ID, SuspendedUntil: until, BaselineEnabled: true,
		Reason: "test", CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := st.SaveGuardState(stt); err != nil {
		t.Fatal(err)
	}
	got, err := st.GuardStateByUser(u.ID)
	if err != nil || got == nil || got.SuspendedUntil != until || !got.BaselineEnabled {
		t.Fatalf("GuardStateByUser = %+v, %v", got, err)
	}
	list, err := st.ListGuardStates()
	if err != nil || len(list) != 1 || list[0].UserID != u.ID {
		t.Fatalf("ListGuardStates = %+v, %v", list, err)
	}
	// A second save updates the deadline instead of creating a duplicate.
	stt.SuspendedUntil = time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	if err := st.SaveGuardState(stt); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListGuardStates()
	if len(list) != 1 || list[0].SuspendedUntil != stt.SuspendedUntil {
		t.Fatalf("upsert failed: %+v", list)
	}
	if err := st.DeleteGuardState(u.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.GuardStateByUser(u.ID); got != nil {
		t.Fatalf("state was not deleted")
	}
}
