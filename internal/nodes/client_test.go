package nodes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestClientPinsCertificate(t *testing.T) {
	token := strings.Repeat("n", 40)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(nodeapi.Health{OK: true, Status: "RUNNING"})
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	fp := hex.EncodeToString(sum[:])
	node := &store.Node{AgentURL: srv.URL, TLSFingerprint: "sha256:" + fp}
	client, err := NewClient(node, token)
	if err != nil {
		t.Fatal(err)
	}
	health, err := client.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !health.OK || health.Status != "RUNNING" {
		t.Fatalf("unexpected health: %#v", health)
	}

	bad := *node
	bad.TLSFingerprint = strings.Repeat("0", 64)
	if _, err := NewClient(&bad, token); err != nil {
		t.Fatal(err)
	}
	badClient, _ := NewClient(&bad, token)
	if _, err := badClient.Health(context.Background()); err == nil {
		t.Fatal("expected certificate fingerprint mismatch")
	}
}

func TestClientRejectsBadURL(t *testing.T) {
	for _, raw := range []string{
		"http://127.0.0.1:2097",
		"https://127.0.0.1:2097/api",
		"https://127.0.0.1:2097?x=1",
	} {
		if _, err := NewClient(&store.Node{AgentURL: raw}, strings.Repeat("n", 40)); err == nil {
			t.Errorf("URL %q was accepted", raw)
		}
	}
}
