package web

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func newNodesTestServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	key := []byte("01234567890123456789012345678901")
	return New(&config.Config{Version: "0.9.2", DataDir: t.TempDir()}, st, mita.NewMock(), key), st
}

func TestNodesPageRendersAndSavesNode(t *testing.T) {
	s, st := newNodesTestServer(t)
	r := httptest.NewRequest("GET", "/nodes", nil)
	rec := httptest.NewRecorder()
	s.handleNodes(rec, r)
	if rec.Code != 200 {
		t.Fatalf("GET /nodes status = %d", rec.Code)
	}
	for _, want := range []string{"Управляемые серверы", "noctra-node init", "https://10.0.0.2:8443", "Одноразовый код", "Способ подключения", "Словарь простыми словами"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("nodes page misses %q", want)
		}
	}
	if strings.Contains(rec.Body.String(), "1. 1.") {
		t.Error("setup list numbering is duplicated")
	}

	enc, _ := cryptox.Encrypt(s.key, "local-password")
	if err := st.CreateUser(&store.User{Username: "alice", PasswordEnc: enc, Enabled: true, SubToken: "tok-page"}); err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"name":            {"exit-2"},
		"agent_url":       {"https://10.0.0.2:2097"},
		"public_host":     {"198.51.100.20"},
		"ports":           {"42242/tcp, 20200-20210/udp"},
		"mtu":             {"1300"},
		"user_mode":       {"selected"},
		"node_user":       {"alice"},
		"tp_enable":       {"on"},
		"tp_seed":         {"7"},
		"token":           {strings.Repeat("x", 40)},
		"tls_fingerprint": {"sha256:" + strings.Repeat("a", 64)},
	}
	req := httptest.NewRequest("POST", "/nodes", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	s.handleNodeSave(rec, req)
	if rec.Code != 303 {
		t.Fatalf("POST /nodes status = %d, body = %s", rec.Code, rec.Body.String())
	}
	nodes, err := st.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].Name != "exit-2" || nodes[0].TokenEnc == strings.Repeat("x", 40) {
		t.Fatalf("node was not saved/encrypted: %#v", nodes)
	}
	if len(nodes[0].PortBindings) != 2 {
		t.Fatalf("ports were not preserved: %#v", nodes[0].PortBindings)
	}
	if nodes[0].MTU != 1300 || nodes[0].TrafficPattern == nil || nodes[0].TrafficPattern.Seed != 7 {
		t.Fatalf("network settings were not saved: %#v", nodes[0])
	}
	access, err := st.ListNodeAccess(nodes[0].ID)
	if err != nil || len(access) != 1 || access[0] != "alice" {
		t.Fatalf("node access was not saved: %v %#v", err, access)
	}

	edit := httptest.NewRequest("GET", "/nodes?edit="+strconv.FormatInt(nodes[0].ID, 10), nil)
	rec = httptest.NewRecorder()
	s.handleNodes(rec, edit)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "exit-2") {
		t.Fatalf("edit page failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestNodeEnrollFormCreatesCode(t *testing.T) {
	s, st := newNodesTestServer(t)
	form := url.Values{
		"name":        {"exit-enroll"},
		"agent_url":   {"https://10.0.0.9:2097"},
		"public_host": {"198.51.100.9"},
		"ports":       {"42242/tcp"},
		"auth_mode":   {"enroll"},
		"user_mode":   {"all"},
	}
	req := httptest.NewRequest("POST", "/nodes", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleNodeSave(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "noctra-node init --panel") || !regexp.MustCompile(`[A-F0-9]{4}-[A-F0-9]{4}-[A-F0-9]{4}-[A-F0-9]{4}`).MatchString(body) {
		t.Fatalf("enrollment page does not contain a code/command: %s", body)
	}
	nodes, err := st.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].TokenEnc != "" {
		t.Fatalf("enrollment node must have no token yet: %#v", nodes)
	}
}

func TestNodeUsersUsePerNodePasswords(t *testing.T) {
	s, st := newNodesTestServer(t)
	key := s.key
	enc, _ := cryptox.Encrypt(key, "local-password")
	u := &store.User{Username: "alice", PasswordEnc: enc, Enabled: true, SubToken: "t1"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	first := &store.Node{Name: "one", AgentURL: "https://10.0.0.1:2097", PublicHost: "198.51.100.1", Enabled: true}
	second := &store.Node{Name: "two", AgentURL: "https://10.0.0.2:2097", PublicHost: "198.51.100.2", Enabled: true}
	if err := st.SaveNode(first); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNode(second); err != nil {
		t.Fatal(err)
	}
	one, err := s.nodeUsers(first)
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.nodeUsers(second)
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || len(two) != 1 {
		t.Fatalf("unexpected users: %#v %#v", one, two)
	}
	if one[0].Password == two[0].Password || one[0].Password == "local-password" {
		t.Fatalf("per-node passwords were not isolated: %q %q", one[0].Password, two[0].Password)
	}
	stored, err := st.NodeUserByUsername(first.ID, "alice")
	if err != nil || stored == nil {
		t.Fatalf("credential was not stored: %v %#v", err, stored)
	}
	if stored.PasswordEnc == one[0].Password {
		t.Fatal("node credential was stored in plaintext")
	}
}

func TestNodeSelectedUsersOnly(t *testing.T) {
	s, st := newNodesTestServer(t)
	s.nodeMu.Lock()
	defer s.nodeMu.Unlock()
	key := s.key
	for _, name := range []string{"alice", "bob"} {
		enc, _ := cryptox.Encrypt(key, "local-password")
		if err := st.CreateUser(&store.User{Username: name, PasswordEnc: enc, Enabled: true, SubToken: "tok-" + name}); err != nil {
			t.Fatal(err)
		}
	}
	node := &store.Node{
		Name: "selected", AgentURL: "https://10.0.0.9:2097", PublicHost: "198.51.100.9",
		PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}},
		MTU:          1300,
		Enabled:      true, UserMode: "selected", LastSync: "2026-01-01T00:00:00Z",
		LastCheck: time.Now().UTC().Format(time.RFC3339), Status: "online",
	}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	if err := st.SetNodeAccess(node.ID, []string{"alice"}); err != nil {
		t.Fatal(err)
	}
	alice, err := st.UserByUsername("alice")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.UserByUsername("bob")
	if err != nil {
		t.Fatal(err)
	}
	aliceNode, err := s.st.NodeByID(node.ID)
	if err != nil {
		t.Fatal(err)
	}
	users, err := s.nodeUsers(aliceNode)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Name != "alice" {
		t.Fatalf("unexpected selected users: %#v", users)
	}
	if !s.nodeAllowsUser(aliceNode, alice.Username) || s.nodeAllowsUser(aliceNode, bob.Username) {
		t.Fatal("node access predicate is wrong")
	}
	req := httptest.NewRequest("GET", "/", nil)
	aliceProfiles := s.subscriptionProfiles(req, &userView{User: alice, Password: "local-password"})
	if len(aliceProfiles) != 2 || aliceProfiles[1].Host != "198.51.100.9" || aliceProfiles[1].MTU != 1300 {
		t.Fatalf("selected user must receive the node: %#v", aliceProfiles)
	}
	bobProfiles := s.subscriptionProfiles(req, &userView{User: bob, Password: "local-password"})
	if len(bobProfiles) != 1 {
		t.Fatalf("unselected user must not receive the node: %#v", bobProfiles)
	}
}

func TestNodeNetworkOnlyWhenConfigured(t *testing.T) {
	node := &store.Node{PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}}, MTU: 1400}
	if nodeNetwork(node) != nil {
		t.Fatal("legacy node must not push network settings")
	}
	node.NetworkConfigured = true
	network := nodeNetwork(node)
	if network == nil || network.MTU != 1400 || len(network.PortBindings) != 1 {
		t.Fatalf("configured node network was not built: %#v", network)
	}
}

func TestNodeHealthExcludesStaleNode(t *testing.T) {
	_, st := newNodesTestServer(t)
	node := &store.Node{
		Name: "stale", AgentURL: "https://10.0.0.8:2097", PublicHost: "198.51.100.8",
		PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}},
		Enabled:      true, LastSync: "2026-01-01T00:00:00Z", Status: "online",
		LastCheck: time.Now().Add(-30 * time.Minute).UTC().Format(time.RFC3339),
	}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	loaded, _ := st.NodeByID(node.ID)
	if nodeHealthy(loaded) {
		t.Fatal("stale node must not be healthy")
	}
	loaded.LastCheck = time.Now().UTC().Format(time.RFC3339)
	if !nodeHealthy(loaded) {
		t.Fatal("fresh node must be healthy")
	}
	loaded.Status = "offline"
	if nodeHealthy(loaded) {
		t.Fatal("offline node must not be healthy")
	}
}

func TestManagedNodeAppearsInSubscription(t *testing.T) {
	s, st := newNodesTestServer(t)
	// Prevent the initial best-effort node sync from racing with the seeded
	// node state in this unit test.
	s.nodeMu.Lock()
	defer s.nodeMu.Unlock()
	if err := st.SetSetting("public_host", "203.0.113.10"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetServerConfig(`{"portBindings":[{"port":42242,"protocol":"TCP"}]}`); err != nil {
		t.Fatal(err)
	}
	enc, _ := cryptox.Encrypt(s.key, "local-password")
	u := &store.User{Username: "alice", PasswordEnc: enc, Enabled: true, SubToken: "tok-node"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	node := &store.Node{
		Name: "exit-2", AgentURL: "https://10.0.0.2:2097", PublicHost: "198.51.100.20",
		PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}},
		Enabled:      true, LastSync: "2026-01-01T00:00:00Z",
		LastCheck: time.Now().UTC().Format(time.RFC3339), Status: "online",
	}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	nodePass, _ := cryptox.Encrypt(s.key, "node-specific-password")
	if err := st.SetNodeUser(node.ID, "alice", nodePass); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/sub/tok-node/clash", nil)
	r.Host = "panel.example"
	r.SetPathValue("token", "tok-node")
	r.SetPathValue("format", "clash")
	rec := httptest.NewRecorder()
	s.handleSubscription(rec, r)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "198.51.100.20") || !strings.Contains(body, "node-specific-password") {
		t.Fatalf("managed node is missing from subscription: %s", body)
	}
	if !strings.Contains(body, "AUTO") {
		t.Fatalf("managed node should enable AUTO failover: %s", body)
	}

	node.LastCheck = time.Now().Add(-30 * time.Minute).UTC().Format(time.RFC3339)
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	stale := httptest.NewRequest("GET", "/sub/tok-node/clash", nil)
	stale.Host = "panel.example"
	stale.SetPathValue("token", "tok-node")
	stale.SetPathValue("format", "clash")
	staleRec := httptest.NewRecorder()
	s.handleSubscription(staleRec, stale)
	if strings.Contains(staleRec.Body.String(), "198.51.100.20") {
		t.Fatalf("stale node must be excluded from new subscriptions: %s", staleRec.Body.String())
	}
}
