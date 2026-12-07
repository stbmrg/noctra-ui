package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestNodeEnrollmentEndpoint(t *testing.T) {
	s, st := newNodesTestServer(t)
	s.nodeMu.Lock()
	defer s.nodeMu.Unlock()
	node := &store.Node{
		Name: "enroll", AgentURL: "https://10.0.0.7:2097", PublicHost: "198.51.100.7",
		PortBindings: []mita.PortBinding{{Port: 43333, Protocol: "TCP"}}, Enabled: true,
	}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	code := "ABCD-EFGH-IJKL-MNOP"
	if err := st.CreateNodeEnrollment(node.ID, enrollmentCodeHash(code), time.Now().Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	fingerprint := "sha256:" + strings.Repeat("a", 64)
	body, _ := json.Marshal(nodeapi.EnrollRequest{
		Code: code, Fingerprint: fingerprint, Version: "0.9.2",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/node/enroll", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response nodeapi.EnrollResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Token) < 32 {
		t.Fatalf("short token: %q", response.Token)
	}
	loaded, err := st.NodeByID(node.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.TLSFingerprint != strings.TrimPrefix(fingerprint, "sha256:") {
		t.Fatalf("fingerprint = %q", loaded.TLSFingerprint)
	}
	token, err := cryptox.Decrypt(s.key, loaded.TokenEnc)
	if err != nil || token != response.Token {
		t.Fatalf("stored token mismatch: %v", err)
	}

	second := httptest.NewRequest(http.MethodPost, "/api/node/enroll", bytes.NewReader(body))
	second.Header.Set("Content-Type", "application/json")
	secondRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(secondRec, second)
	if secondRec.Code == http.StatusOK {
		t.Fatal("one-time code was accepted twice")
	}
}

func TestNodeEnrollmentRateLimit(t *testing.T) {
	s, _ := newNodesTestServer(t)
	body := []byte(`{"code":"BAD","fingerprint":"sha256:bad"}`)
	for i := 0; i < nodeEnrollmentRateLimit; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/node/enroll", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.handleNodeEnroll(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("rate limit hit on attempt %d", i+1)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/node/enroll", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleNodeEnroll(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit status = %d, want 429", rec.Code)
	}
}

func TestEnrollmentCodeHelpers(t *testing.T) {
	code := newEnrollmentCode()
	if len(normalizeEnrollmentCode(code)) != 16 {
		t.Fatalf("bad code %q", code)
	}
	if normalizeEnrollmentCode(" abcd-efgh ijkl mnop ") != "ABCDEFGHIJKLMNOP" {
		t.Fatal("code normalization is wrong")
	}
	if !validNodeFingerprint("sha256:" + strings.Repeat("f", 64)) {
		t.Fatal("valid fingerprint rejected")
	}
	if validNodeFingerprint("sha256:xyz") {
		t.Fatal("invalid fingerprint accepted")
	}
}
