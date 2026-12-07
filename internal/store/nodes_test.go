package store

import (
	"path/filepath"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func TestNodesAndNodeUsers(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	n := &Node{
		Name: "exit-2", AgentURL: "https://10.0.0.2:2097", PublicHost: "198.51.100.20",
		PortBindings: []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}, TokenEnc: "enc",
		TLSFingerprint: "abc", Enabled: true, Status: "unknown",
	}
	if err := st.SaveNode(n); err != nil {
		t.Fatal(err)
	}
	if n.ID == 0 {
		t.Fatal("node id was not assigned")
	}
	got, err := st.NodeByID(n.ID)
	if err != nil || got == nil {
		t.Fatalf("node lookup: %v %#v", err, got)
	}
	if got.Name != n.Name || got.AgentURL != n.AgentURL || !got.Enabled || len(got.PortBindings) != 1 {
		t.Fatalf("unexpected node: %#v", got)
	}
	if err := st.SetNodeStatus(n.ID, "online", "", "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	got, _ = st.NodeByID(n.ID)
	if got.Status != "online" || got.LastSync == "" {
		t.Fatalf("status not updated: %#v", got)
	}
	if err := st.SetNodeUser(n.ID, "alice", "enc-password-1"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeUser(n.ID, "alice", "enc-password-2"); err != nil {
		t.Fatal(err)
	}
	cred, err := st.NodeUserByUsername(n.ID, "alice")
	if err != nil || cred == nil || cred.PasswordEnc != "enc-password-2" {
		t.Fatalf("node credential: %v %#v", err, cred)
	}
	if err := st.DeleteNode(n.ID); err != nil {
		t.Fatal(err)
	}
	if cred, _ := st.NodeUserByUsername(n.ID, "alice"); cred != nil {
		t.Fatalf("node_users were not cascaded: %#v", cred)
	}
}

func TestNodeAccess(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	n := &Node{Name: "one", AgentURL: "https://10.0.0.1:2097", PublicHost: "198.51.100.1", TokenEnc: "e"}
	if err := st.SaveNode(n); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeAccess(n.ID, []string{"alice", "bob", "alice"}); err != nil {
		t.Fatal(err)
	}
	names, err := st.ListNodeAccess(n.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 2 || names[0] != "alice" || names[1] != "bob" {
		t.Fatalf("unexpected access list: %#v", names)
	}
	if err := st.DeleteNodeAccessByUsername("alice"); err != nil {
		t.Fatal(err)
	}
	names, _ = st.ListNodeAccess(n.ID)
	if len(names) != 1 || names[0] != "bob" {
		t.Fatalf("access was not deleted: %#v", names)
	}
	if err := st.SetNodeUser(n.ID, "alice", "a"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeUser(n.ID, "bob", "b"); err != nil {
		t.Fatal(err)
	}
	if err := st.PruneNodeUsers(n.ID, []string{"bob"}); err != nil {
		t.Fatal(err)
	}
	if cred, _ := st.NodeUserByUsername(n.ID, "alice"); cred != nil {
		t.Fatal("unselected user credential was not pruned")
	}
	if cred, _ := st.NodeUserByUsername(n.ID, "bob"); cred == nil {
		t.Fatal("selected user credential was pruned")
	}
}

func TestDeleteNodeUsersByUsername(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	first := &Node{Name: "one", AgentURL: "https://10.0.0.1:2097", PublicHost: "198.51.100.1", TokenEnc: "e"}
	second := &Node{Name: "two", AgentURL: "https://10.0.0.2:2097", PublicHost: "198.51.100.2", TokenEnc: "e"}
	if err := st.SaveNode(first); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNode(second); err != nil {
		t.Fatal(err)
	}
	_ = st.SetNodeUser(first.ID, "alice", "one")
	_ = st.SetNodeUser(second.ID, "alice", "two")
	if err := st.DeleteNodeUsersByUsername("alice"); err != nil {
		t.Fatal(err)
	}
	if cred, _ := st.NodeUserByUsername(first.ID, "alice"); cred != nil {
		t.Fatal("first node credential was not deleted")
	}
	if cred, _ := st.NodeUserByUsername(second.ID, "alice"); cred != nil {
		t.Fatal("second node credential was not deleted")
	}
}
