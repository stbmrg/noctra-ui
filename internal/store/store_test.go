package store

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestSettingsAndAdmin(t *testing.T) {
	st := newTestStore(t)
	if err := st.SetSetting("panel_lang", "ru"); err != nil {
		t.Fatal(err)
	}
	if v, ok, err := st.GetSetting("panel_lang"); err != nil || !ok || v != "ru" {
		t.Fatalf("GetSetting = %q, %v, %v", v, ok, err)
	}
	if n, err := st.CountAdmins(); err != nil || n != 0 {
		t.Fatalf("CountAdmins = %d, %v", n, err)
	}
	a, err := st.CreateAdmin("admin", "hash", true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.AdminByUsername("admin")
	if err != nil || got == nil || got.ID != a.ID || !got.MustChange {
		t.Fatalf("AdminByUsername = %+v, %v", got, err)
	}
	if err := st.UpdateAdminPassword(a.ID, "hash2", false); err != nil {
		t.Fatal(err)
	}
	got, _ = st.AdminByID(a.ID)
	if got.PasswordHash != "hash2" || got.MustChange {
		t.Fatalf("password not updated: %+v", got)
	}
}

func TestUserTagsAndConfigHistory(t *testing.T) {
	st := newTestStore(t)
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	u := &User{Username: "tagged", PasswordEnc: "enc", Enabled: true, Tags: "family, test", SubToken: "tag-token"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	got, err := st.UserByID(u.ID)
	if err != nil || got == nil || got.Tags != "family, test" {
		t.Fatalf("tags = %+v, %v", got, err)
	}
	if err := st.AddConfigVersion("admin", "test", `{"a":1}`, `{"a":2}`, "changed"); err != nil {
		t.Fatal(err)
	}
	versions, err := st.ListConfigVersions(10)
	if err != nil || len(versions) != 1 || versions[0].ConfigJSON != `{"a":2}` {
		t.Fatalf("versions = %+v, %v", versions, err)
	}
	if err := st.PruneConfigVersions(1); err != nil {
		t.Fatal(err)
	}
}

func TestCascadeCRUD(t *testing.T) {
	st := newTestStore(t)
	c := &Cascade{Name: "exit-b", Enabled: true, LinkEnc: "enc", LocalSocksPort: 1181, RPCPort: 8964, RouteMode: "all"}
	if err := st.SaveCascade(c); err != nil {
		t.Fatal(err)
	}
	if c.ID == 0 {
		t.Fatal("cascade id was not assigned")
	}
	got, err := st.CascadeByID(c.ID)
	if err != nil || got == nil || got.Name != "exit-b" || !got.Enabled {
		t.Fatalf("CascadeByID = %+v, %v", got, err)
	}
	got.Enabled = false
	got.RouteMode = "rules"
	got.RouteDomains = "example.com"
	if err := st.SaveCascade(got); err != nil {
		t.Fatal(err)
	}
	c2 := &Cascade{Name: "exit-c", Enabled: true, LinkEnc: "enc2", LocalSocksPort: 1182, RPCPort: 8965}
	if err := st.SaveCascade(c2); err != nil {
		t.Fatal(err)
	}
	if err := st.DisableOtherCascades(c2.ID); err != nil {
		t.Fatal(err)
	}
	old, _ := st.CascadeByID(c.ID)
	if old.Enabled {
		t.Fatal("old cascade should be disabled")
	}
	if err := st.SetCascadeStatus(c2.ID, "active", ""); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListCascades()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListCascades = %+v, %v", list, err)
	}
	if err := st.DeleteCascade(c.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.CascadeByID(c.ID); got != nil {
		t.Fatal("cascade was not deleted")
	}
}

func TestSnapshot(t *testing.T) {
	st := newTestStore(t)
	if err := st.SetSetting("panel_lang", "ru"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "snapshot.db")
	if err := st.Snapshot(path); err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	snapshot, err := Open(path)
	if err != nil {
		t.Fatalf("open snapshot: %v", err)
	}
	defer snapshot.Close()
	if v, ok, err := snapshot.GetSetting("panel_lang"); err != nil || !ok || v != "ru" {
		t.Fatalf("snapshot setting = %q, %v, %v", v, ok, err)
	}
	if err := snapshot.ClearRuntimeData(); err != nil {
		t.Fatalf("ClearRuntimeData: %v", err)
	}
}

func TestUserCRUD(t *testing.T) {
	st := newTestStore(t)
	u := &User{
		Username: "alice", PasswordEnc: "enc", Enabled: true, Note: "phone",
		QuotaDays: 30, QuotaMB: 10240, SubToken: "token1",
	}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 || u.CreatedAt == "" {
		t.Fatalf("user not populated: %+v", u)
	}
	got, err := st.UserByUsername("alice")
	if err != nil || got == nil || got.QuotaDays != 30 || !got.Enabled {
		t.Fatalf("UserByUsername = %+v, %v", got, err)
	}
	if byToken, err := st.UserByToken("token1"); err != nil || byToken == nil || byToken.ID != u.ID {
		t.Fatalf("UserByToken = %+v, %v", byToken, err)
	}
	u.Note = "tablet"
	u.Enabled = false
	if err := st.UpdateUser(u); err != nil {
		t.Fatal(err)
	}
	got, _ = st.UserByID(u.ID)
	if got.Note != "tablet" || got.Enabled {
		t.Fatalf("update failed: %+v", got)
	}
	list, err := st.ListUsers()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListUsers = %d, %v", len(list), err)
	}
	if err := st.DeleteUser(u.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.UserByID(u.ID); got != nil {
		t.Fatal("user not deleted")
	}
}

func TestSessionsAndAudit(t *testing.T) {
	st := newTestStore(t)
	sess := &Session{TokenHash: "h", AdminID: 1, CSRF: "c", CreatedAt: 1, ExpiresAt: 9999999999, IP: "127.0.0.1"}
	if err := st.CreateSession(sess); err != nil {
		t.Fatal(err)
	}
	got, err := st.SessionByHash("h")
	if err != nil || got == nil || got.CSRF != "c" {
		t.Fatalf("SessionByHash = %+v, %v", got, err)
	}
	if err := st.Audit("admin", "login", "", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if list, err := st.RecentAudit(10); err != nil || len(list) != 1 {
		t.Fatalf("RecentAudit = %d, %v", len(list), err)
	}
	if err := st.AddLoginAttempt("1.2.3.4"); err != nil {
		t.Fatal(err)
	}
	if n, err := st.CountLoginAttempts("1.2.3.4", 0); err != nil || n != 1 {
		t.Fatalf("CountLoginAttempts = %d, %v", n, err)
	}
	if err := st.DeleteSession("h"); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.SessionByHash("h"); got != nil {
		t.Fatal("session not deleted")
	}
}

func TestServerConfigAndTraffic(t *testing.T) {
	st := newTestStore(t)
	if err := st.SetServerConfig(`{"portBindings":[]}`); err != nil {
		t.Fatal(err)
	}
	if v, err := st.GetServerConfig(); err != nil || v == "" {
		t.Fatalf("GetServerConfig = %q, %v", v, err)
	}
	if err := st.AddTraffic([]TrafficPoint{{Username: "a", TS: 1, Down: 10, Up: 5}}); err != nil {
		t.Fatal(err)
	}
	points, err := st.TrafficSeries(0)
	if err != nil || len(points) != 1 || points[0].Down != 10 {
		t.Fatalf("TrafficSeries = %+v, %v", points, err)
	}
	if err := st.PruneTraffic(2); err != nil {
		t.Fatal(err)
	}
	points, _ = st.TrafficSeries(0)
	if len(points) != 0 {
		t.Fatalf("traffic not pruned: %+v", points)
	}
}
