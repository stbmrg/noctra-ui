package nodeagent

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
)

func testAgent(t *testing.T) (*Server, *mita.Mock) {
	t.Helper()
	mock := mita.NewMock()
	agent, err := NewWithRunner(Config{
		Listen: "127.0.0.1:0", Token: strings.Repeat("t", 40),
	}, true, mock)
	if err != nil {
		t.Fatal(err)
	}
	return agent, mock
}

func TestAgentRequiresToken(t *testing.T) {
	agent, _ := testAgent(t)
	srv := httptest.NewServer(agent.Handler())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/health", nil)
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var health nodeapi.Health
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if !health.OK || health.Status != "RUNNING" {
		t.Fatalf("unexpected health: %#v", health)
	}
}

func TestAgentAllowCIDR(t *testing.T) {
	mock := mita.NewMock()
	agent, err := NewWithRunner(Config{
		Listen: "127.0.0.1:0", Token: strings.Repeat("t", 40),
		AllowCIDRs: []string{"10.0.0.0/8"},
	}, true, mock)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	req.RemoteAddr = "192.0.2.10:12345"
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	rec := httptest.NewRecorder()
	agent.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestAgentSyncPreservesNetworkConfig(t *testing.T) {
	agent, mock := testAgent(t)
	srv := httptest.NewServer(agent.Handler())
	defer srv.Close()
	body, _ := json.Marshal(nodeapi.SyncRequest{Users: []nodeapi.User{{
		Name: "alice", Password: "node-only-password", Quotas: []mita.Quota{{Days: 30, Megabytes: 1024}},
	}}})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/sync", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var result nodeapi.SyncResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.UserCount != 1 {
		t.Fatalf("unexpected sync response: %#v", result)
	}
	raw, err := mock.DescribeConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := mita.ParseServerConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Users) != 1 || cfg.Users[0].Name != "alice" || cfg.Users[0].Password != "node-only-password" {
		t.Fatalf("unexpected users: %#v", cfg.Users)
	}
	if len(cfg.PortBindings) != 2 || cfg.MTU != 1400 {
		t.Fatalf("network config was not preserved: %#v", cfg)
	}
}

func TestAgentSyncAppliesNetwork(t *testing.T) {
	agent, mock := testAgent(t)
	srv := httptest.NewServer(agent.Handler())
	defer srv.Close()
	body, _ := json.Marshal(nodeapi.SyncRequest{
		Users: []nodeapi.User{{Name: "alice", Password: "node-password"}},
		Network: &nodeapi.Network{
			PortBindings:   []mita.PortBinding{{Port: 43333, Protocol: "TCP"}},
			MTU:            1300,
			TrafficPattern: &mita.TrafficPattern{Seed: 7},
		},
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/sync", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	raw, err := mock.DescribeConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := mita.ParseServerConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.PortBindings) != 1 || cfg.PortBindings[0].Port != 43333 {
		t.Fatalf("ports were not applied: %#v", cfg.PortBindings)
	}
	if cfg.MTU != 1300 {
		t.Fatalf("MTU was not applied: %d", cfg.MTU)
	}
	if cfg.TrafficPattern == nil || cfg.TrafficPattern.Seed != 7 {
		t.Fatalf("traffic pattern was not applied: %#v", cfg.TrafficPattern)
	}
}

func TestInitEnrollsWithPanel(t *testing.T) {
	var got nodeapi.EnrollRequest
	panel := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/node/enroll" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(nodeapi.EnrollResponse{Token: "permanent-panel-token"})
	}))
	defer panel.Close()
	caPath := filepath.Join(t.TempDir(), "panel-ca.pem")
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: panel.Certificate().Raw})
	if err := os.WriteFile(caPath, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	res, err := Init(InitOptions{
		Dir: dir, Listen: "127.0.0.1:2097", PanelURL: panel.URL,
		EnrollmentCode: "ABCD-EFGH-IJKL-MNOP", PanelCA: caPath, AgentVersion: "0.9.2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Enrolled || res.Token != "permanent-panel-token" {
		t.Fatalf("unexpected enrollment result: %#v", res)
	}
	if got.Code != "ABCD-EFGH-IJKL-MNOP" || got.Fingerprint != res.Fingerprint || got.Version != "0.9.2" {
		t.Fatalf("unexpected enrollment request: %#v", got)
	}
	cfg, err := LoadConfig(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "permanent-panel-token" || cfg.TLSCert == "" || cfg.TLSKey == "" {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestInitCreatesPrivateConfig(t *testing.T) {
	dir := t.TempDir()
	res, err := Init(InitOptions{Dir: dir, Listen: "127.0.0.1:2097", MitaBin: "/usr/bin/mita"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Token) < 32 || !strings.HasPrefix(res.Fingerprint, "sha256:") {
		t.Fatalf("unexpected init result: %#v", res)
	}
	cfg, err := LoadConfig(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != res.Token || cfg.TLSCert == "" || cfg.TLSKey == "" {
		t.Fatalf("unexpected config: %#v", cfg)
	}
	if info, err := os.Stat(filepath.Join(dir, "config.json")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("config permissions: %v %v", info, err)
	}
}

func TestAgentHealthDegradedWhenStopped(t *testing.T) {
	agent, mock := testAgent(t)
	_ = mock.Stop(context.Background())
	srv := httptest.NewServer(agent.Handler())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/health", nil)
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var health nodeapi.Health
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health.OK {
		t.Fatalf("stopped mita must not report OK: %#v", health)
	}
	if health.Status != "IDLE" {
		t.Fatalf("status = %q, want IDLE", health.Status)
	}
}

func TestAgentSyncEchoesRevision(t *testing.T) {
	agent, _ := testAgent(t)
	srv := httptest.NewServer(agent.Handler())
	defer srv.Close()

	body := `{"users":[{"name":"alice","password":"password-123"}],"revision":"rev-42"}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/sync", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sync status = %d", resp.StatusCode)
	}
	var result nodeapi.SyncResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Revision != "rev-42" || result.Status != "RUNNING" {
		t.Fatalf("unexpected sync response: %#v", result)
	}

	hreq, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/health", nil)
	hreq.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	hresp, err := http.DefaultClient.Do(hreq)
	if err != nil {
		t.Fatal(err)
	}
	defer hresp.Body.Close()
	var health nodeapi.Health
	if err := json.NewDecoder(hresp.Body).Decode(&health); err != nil {
		t.Fatal(err)
	}
	if health.AppliedRevision != "rev-42" {
		t.Fatalf("applied revision = %q", health.AppliedRevision)
	}
}

type idleOnlyRunner struct {
	mita.Runner
}

func (r idleOnlyRunner) Available() bool                                   { return true }
func (r idleOnlyRunner) Status(ctx context.Context) (string, error)        { return "IDLE", nil }
func (r idleOnlyRunner) SystemdActive(ctx context.Context) (string, error) { return "active", nil }
func (r idleOnlyRunner) Start(ctx context.Context) error                   { return nil }

func TestAgentSyncFailsWhenMitaDoesNotReachRunning(t *testing.T) {
	mock := mita.NewMock()
	agent, err := NewWithRunner(Config{
		Listen: "127.0.0.1:0", Token: strings.Repeat("t", 40),
	}, true, idleOnlyRunner{mock})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(agent.Handler())
	defer srv.Close()

	body := `{"users":[{"name":"alice","password":"password-123"}],"revision":"rev-x"}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/sync", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+strings.Repeat("t", 40))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("sync status = %d, want 502 (mita never RUNNING)", resp.StatusCode)
	}
}
