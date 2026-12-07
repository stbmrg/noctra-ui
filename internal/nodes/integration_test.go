package nodes_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/nodeagent"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/nodes"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestPanelClientAndAgentIntegration(t *testing.T) {
	token := strings.Repeat("i", 40)
	mock := mita.NewMock()
	agent, err := nodeagent.NewWithRunner(nodeagent.Config{
		Token: token, Listen: "127.0.0.1:0",
	}, true, mock)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(agent.Handler())
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	client, err := nodes.NewClient(&store.Node{
		AgentURL: srv.URL, TLSFingerprint: "sha256:" + hex.EncodeToString(sum[:]),
	}, token)
	if err != nil {
		t.Fatal(err)
	}
	health, err := client.Health(context.Background())
	if err != nil || !health.OK {
		t.Fatalf("health: %v %#v", err, health)
	}
	result, err := client.Sync(context.Background(), []nodeapi.User{{
		Name: "alice", Password: "only-this-node-password",
	}}, &nodeapi.Network{
		PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}},
		MTU:          1300,
	}, "rev-test-1")
	if err != nil || !result.OK {
		t.Fatalf("sync: %v %#v", err, result)
	}
	if result.Revision != "rev-test-1" {
		t.Fatalf("revision echo: %#v", result)
	}
	raw, err := mock.DescribeConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := mita.ParseServerConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Users) != 1 || cfg.Users[0].Password != "only-this-node-password" {
		t.Fatalf("agent did not apply the user: %#v", cfg.Users)
	}
	if len(cfg.PortBindings) != 1 || cfg.PortBindings[0].Port != 43333 || cfg.MTU != 1300 {
		t.Fatalf("agent did not apply network settings: %#v", cfg)
	}
}
