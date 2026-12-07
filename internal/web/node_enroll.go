package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/store"
)

const (
	nodeEnrollmentTTL        = 15 * time.Minute
	nodeEnrollmentRateWindow = 10 * time.Minute
	nodeEnrollmentRateLimit  = 20
)

type nodeEnrollmentView struct {
	Code       string
	Command    string
	PanelURL   string
	PanelHTTPS bool
	ExpiresAt  string
}

// enrollmentAllowed is a small in-memory brute-force guard for the public
// enrollment endpoint. The code itself has 64 bits of entropy and a short TTL;
// this limit prevents an unauthenticated client from hammering the database.
func (s *Server) enrollmentAllowed(ip string) bool {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		ip = "unknown"
	}
	now := time.Now()
	s.enrollMu.Lock()
	defer s.enrollMu.Unlock()
	if s.enrollAttempts == nil {
		s.enrollAttempts = make(map[string][]time.Time)
	}
	list := s.enrollAttempts[ip]
	cutoff := now.Add(-nodeEnrollmentRateWindow)
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= nodeEnrollmentRateLimit {
		s.enrollAttempts[ip] = kept
		return false
	}
	s.enrollAttempts[ip] = append(kept, now)
	// Bound memory under a distributed spray: drop stale per-IP buckets when
	// the map grows beyond a sane size.
	if len(s.enrollAttempts) > 4096 {
		for k, v := range s.enrollAttempts {
			if len(v) == 0 || !v[len(v)-1].After(cutoff) {
				delete(s.enrollAttempts, k)
			}
		}
	}
	return true
}

func normalizeEnrollmentCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func newEnrollmentCode() string {
	raw := strings.ToUpper(cryptox.RandomHex(8))
	return raw[0:4] + "-" + raw[4:8] + "-" + raw[8:12] + "-" + raw[12:16]
}

func enrollmentCodeHash(code string) string {
	sum := sha256.Sum256([]byte(normalizeEnrollmentCode(code)))
	return hex.EncodeToString(sum[:])
}

func validNodeFingerprint(fingerprint string) bool {
	fingerprint = strings.TrimSpace(strings.ToLower(fingerprint))
	if !strings.HasPrefix(fingerprint, "sha256:") {
		return false
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(fingerprint, "sha256:"))
	return err == nil && len(raw) == sha256.Size
}

func agentListenFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "10.0.0.2:2097"
	}
	if u.Port() != "" {
		return u.Host
	}
	return net.JoinHostPort(u.Hostname(), "2097")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func (s *Server) createNodeEnrollment(r *http.Request, n *store.Node) (*nodeEnrollmentView, error) {
	code := newEnrollmentCode()
	expires := time.Now().UTC().Add(nodeEnrollmentTTL)
	if err := s.st.CreateNodeEnrollment(n.ID, enrollmentCodeHash(code), expires); err != nil {
		return nil, err
	}
	panelURL := strings.TrimRight(s.baseURL(r), "/")
	listen := agentListenFromURL(n.AgentURL)
	command := fmt.Sprintf("noctra-node init --panel %s --code %s --listen %s",
		shellQuote(panelURL), shellQuote(code), shellQuote(listen))
	return &nodeEnrollmentView{
		Code: code, Command: command, PanelURL: panelURL,
		PanelHTTPS: strings.HasPrefix(strings.ToLower(panelURL), "https://"),
		ExpiresAt:  expires.Format(time.RFC3339),
	}, nil
}

func (s *Server) handleNodeEnroll(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	if !s.enrollmentAllowed(ip) {
		writeJSON(w, http.StatusTooManyRequests, nodeapi.APIError{Error: "too many enrollment attempts"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var req nodeapi.EnrollRequest
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, nodeapi.APIError{Error: "invalid JSON"})
		return
	}
	code := normalizeEnrollmentCode(req.Code)
	fingerprint := strings.ToLower(strings.TrimSpace(req.Fingerprint))
	if len(code) != 16 || !validNodeFingerprint(fingerprint) {
		writeJSON(w, http.StatusBadRequest, nodeapi.APIError{Error: "invalid or expired enrollment code"})
		return
	}
	fingerprint = strings.TrimPrefix(fingerprint, "sha256:")
	token := cryptox.RandomToken(32)
	tokenEnc, err := cryptox.Encrypt(s.key, token)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, nodeapi.APIError{Error: "internal error"})
		return
	}
	nodeID, err := s.st.ConsumeNodeEnrollment(enrollmentCodeHash(code), tokenEnc, fingerprint, time.Now().UTC())
	if err != nil {
		if !errors.Is(err, store.ErrNodeEnrollmentInvalid) {
			writeJSON(w, http.StatusInternalServerError, nodeapi.APIError{Error: "internal error"})
			return
		}
		writeJSON(w, http.StatusBadRequest, nodeapi.APIError{Error: "invalid or expired enrollment code"})
		return
	}
	n, _ := s.st.NodeByID(nodeID)
	name := fmt.Sprintf("#%d", nodeID)
	if n != nil {
		name = n.Name
	}
	_ = s.st.Audit("system", "node_enroll", fmt.Sprintf("%s from %s (agent %s)", name, ip, strings.TrimSpace(req.Version)), ip)
	writeJSON(w, http.StatusOK, nodeapi.EnrollResponse{Token: token})
}
