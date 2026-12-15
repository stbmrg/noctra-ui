// Package nodeagent implements the small privileged helper that runs on a
// managed mita server. It only exposes a token-protected HTTPS API for status
// and user synchronisation; it never accepts shell commands or node lists.
package nodeagent

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
)

const (
	DefaultListen = "127.0.0.1:2097"
	maxUsers      = 5000
	maxBodyBytes  = 2 << 20
)

// Config is stored at /etc/noctra-node/config.json by `noctra-node init`.
type Config struct {
	Listen     string   `json:"listen"`
	Token      string   `json:"token"`
	TLSCert    string   `json:"tls_cert"`
	TLSKey     string   `json:"tls_key"`
	MitaBin    string   `json:"mita_bin"`
	AllowCIDRs []string `json:"allow_cidrs,omitempty"`
}

// Server is the HTTP agent. It deliberately depends on the same Runner
// abstraction as the panel, so tests can use mita.NewMock without root.
type Server struct {
	cfg       Config
	runner    mita.Runner
	allowList []*net.IPNet
	insecure  bool

	// applyMu serializes config applies: overlapping DescribeConfig →
	// ReplaceConfig → Stop/Start sequences could otherwise interleave and
	// leave mita with a half-applied snapshot.
	applyMu sync.Mutex

	// revMu guards appliedRevision, the last revision the agent applied.
	// It is intentionally in-memory: after an agent restart the panel re-syncs
	// within its next pass and the revision is re-confirmed.
	revMu           sync.Mutex
	appliedRevision string
}

var userNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,31}$`)

// New validates the agent configuration. TLS is mandatory unless
// allowInsecure is explicitly enabled for local development/tests.
func New(cfg Config, allowInsecure bool) (*Server, error) {
	return NewWithRunner(cfg, allowInsecure, nil)
}

func NewWithRunner(cfg Config, allowInsecure bool, runner mita.Runner) (*Server, error) {
	cfg.Listen = strings.TrimSpace(cfg.Listen)
	if cfg.Listen == "" {
		cfg.Listen = DefaultListen
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
	if len(cfg.Token) < 32 {
		return nil, errors.New("node token must contain at least 32 characters")
	}
	if !allowInsecure && (strings.TrimSpace(cfg.TLSCert) == "" || strings.TrimSpace(cfg.TLSKey) == "") {
		return nil, errors.New("TLS certificate and key are required; use init or --allow-insecure only for local tests")
	}
	s := &Server{cfg: cfg, insecure: allowInsecure}
	for _, entry := range cfg.AllowCIDRs {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if !strings.Contains(entry, "/") {
			ip := net.ParseIP(entry)
			if ip == nil {
				return nil, fmt.Errorf("invalid allowed CIDR %q", entry)
			}
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			entry = fmt.Sprintf("%s/%d", ip.String(), bits)
		}
		_, network, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid allowed CIDR %q: %w", entry, err)
		}
		s.allowList = append(s.allowList, network)
	}
	if runner == nil {
		runner = mita.NewCLI(cfg.MitaBin)
	}
	s.runner = runner
	return s, nil
}

// Handler returns the authenticated agent API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", s.handleHealth)
	mux.HandleFunc("POST /v1/sync", s.handleSync)
	return s.auth(mux)
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.remoteAllowed(r) {
			writeJSON(w, http.StatusForbidden, nodeapi.APIError{Error: "forbidden"})
			return
		}
		auth := r.Header.Get("Authorization")
		want := "Bearer " + s.cfg.Token
		if !strings.HasPrefix(auth, "Bearer ") || subtle.ConstantTimeCompare([]byte(auth), []byte(want)) != 1 {
			writeJSON(w, http.StatusUnauthorized, nodeapi.APIError{Error: "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) remoteAllowed(r *http.Request) bool {
	if len(s.allowList) == 0 {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return false
	}
	for _, network := range s.allowList {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	out := nodeapi.Health{OK: false, AgentVersion: config.Version, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	out.AppliedRevision = s.revision()
	if !s.runner.Available() {
		out.Status = "UNKNOWN"
		out.Systemd = "unknown"
		out.Error = "mita binary is not available"
		writeJSON(w, http.StatusOK, out)
		return
	}
	var errs []string
	statusOK := false
	if status, err := s.runner.Status(ctx); err != nil {
		errs = append(errs, err.Error())
		out.Status = "UNKNOWN"
	} else {
		out.Status = status
		statusOK = status == "RUNNING"
	}
	systemdOK := false
	if systemd, err := s.runner.SystemdActive(ctx); err != nil {
		errs = append(errs, err.Error())
		out.Systemd = "unknown"
	} else {
		out.Systemd = systemd
		systemdOK = systemd == "active"
	}
	if version, err := s.runner.Version(ctx); err != nil {
		errs = append(errs, err.Error())
	} else {
		out.MitaVersion = version
	}
	if users, err := s.runner.GetUsers(ctx); err != nil {
		errs = append(errs, err.Error())
	} else {
		out.UserCount = len(users)
	}
	// OK means "this node is verified to serve clients". Errors while reading
	// the version or the user list are reported but do not make a serving
	// node unhealthy; a stopped or unknown mita does.
	out.OK = statusOK && systemdOK
	if len(errs) > 0 {
		out.Error = strings.Join(errs, "; ")
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	defer r.Body.Close()
	var req nodeapi.SyncRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, nodeapi.APIError{Error: "invalid JSON: " + err.Error()})
		return
	}
	if err := validateUsers(req.Users); err != nil {
		writeJSON(w, http.StatusBadRequest, nodeapi.APIError{Error: err.Error()})
		return
	}
	if err := validateNetwork(req.Network); err != nil {
		writeJSON(w, http.StatusBadRequest, nodeapi.APIError{Error: err.Error()})
		return
	}
	s.applyMu.Lock()
	status, err := s.applyUsers(ctx, req.Users, req.Network)
	if err == nil {
		s.setRevision(req.Revision)
	}
	s.applyMu.Unlock()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, nodeapi.APIError{Error: err.Error()})
		return
	}
	ok := status == "RUNNING" || (len(req.Users) == 0 && mitaIdle(status))
	writeJSON(w, http.StatusOK, nodeapi.SyncResponse{
		OK: ok, Status: status, UserCount: len(req.Users), Revision: req.Revision,
	})
}

func validateUsers(users []nodeapi.User) error {
	if len(users) > maxUsers {
		return fmt.Errorf("too many users: %d (maximum %d)", len(users), maxUsers)
	}
	seen := make(map[string]bool, len(users))
	for i := range users {
		users[i].Name = strings.TrimSpace(users[i].Name)
		u := &users[i]
		if !userNameRe.MatchString(u.Name) {
			return fmt.Errorf("user %d has an invalid name", i)
		}
		if seen[u.Name] {
			return fmt.Errorf("duplicate user %q", u.Name)
		}
		seen[u.Name] = true
		if len(u.Password) < 8 || len(u.Password) > 256 {
			return fmt.Errorf("user %q has an invalid password length", u.Name)
		}
		for _, q := range u.Quotas {
			if q.Days < 0 || q.Days > 3650 || q.Megabytes < 0 {
				return fmt.Errorf("user %q has an invalid quota", u.Name)
			}
		}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func validateNetwork(network *nodeapi.Network) error {
	if network == nil {
		return nil
	}
	if len(network.PortBindings) == 0 {
		return errors.New("network must contain at least one port binding")
	}
	for _, b := range network.PortBindings {
		proto := strings.ToUpper(strings.TrimSpace(b.Protocol))
		if proto != "TCP" && proto != "UDP" {
			return fmt.Errorf("invalid transport %q", b.Protocol)
		}
		if b.PortRange != "" {
			parts := strings.SplitN(b.PortRange, "-", 2)
			if len(parts) != 2 {
				return fmt.Errorf("invalid port range %q", b.PortRange)
			}
			lo, err := strconv.Atoi(strings.TrimSpace(parts[0]))
			if err != nil || lo < 1025 || lo > 65535 {
				return fmt.Errorf("invalid port range %q", b.PortRange)
			}
			hi, err := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err != nil || hi < 1025 || hi > 65535 || lo >= hi {
				return fmt.Errorf("invalid port range %q", b.PortRange)
			}
		} else if b.Port < 1025 || b.Port > 65535 {
			return fmt.Errorf("invalid port %d", b.Port)
		}
	}
	if network.MTU != 0 && (network.MTU < 1280 || network.MTU > 1400) {
		return errors.New("MTU must be 0 or 1280..1400")
	}
	return nil
}

func networkFingerprint(cfg *mita.ServerConfig) string {
	if cfg == nil {
		return ""
	}
	clone := *cfg
	clone.Users = nil
	clone.Egress = nil
	clone.DNS = nil
	clone.AdvancedSettings = nil
	clone.LoggingLevel = ""
	b, _ := json.Marshal(clone)
	return string(b)
}

func (s *Server) applyUsers(ctx context.Context, users []nodeapi.User, network *nodeapi.Network) (string, error) {
	if !s.runner.Available() {
		return "", errors.New("mita binary is not available")
	}
	raw, err := s.runner.DescribeConfig(ctx)
	if err != nil {
		return "", fmt.Errorf("read mita config: %w", err)
	}
	cfg, err := mita.ParseServerConfig(raw)
	if err != nil {
		return "", fmt.Errorf("parse mita config: %w", err)
	}
	beforeNetwork := networkFingerprint(cfg)
	if network != nil {
		cfg.PortBindings = network.PortBindings
		cfg.MTU = network.MTU
		cfg.TrafficPattern = network.TrafficPattern
	}
	// mita before v3.41.0 rejects unknown JSON fields; drop the extended
	// tcpFragment fields so a mixed-version node still syncs.
	if cfg.TrafficPattern != nil && cfg.TrafficPattern.TCPFragment != nil && cfg.TrafficPattern.TCPFragment.Extended() {
		if ver, verErr := s.runner.Version(ctx); verErr != nil || !mita.SupportsExtendedTCPFragment(ver) {
			cfg.TrafficPattern.TCPFragment.StripExtended()
		}
	}
	restart := beforeNetwork != networkFingerprint(cfg)
	cfg.Users = make([]mita.User, 0, len(users))
	for _, u := range users {
		cfg.Users = append(cfg.Users, mita.User{
			Name: u.Name, Password: u.Password,
			AllowPrivateIP: u.AllowPrivateIP, AllowLoopbackIP: u.AllowLoopbackIP,
			Quotas: u.Quotas,
		})
	}
	desired, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	if active, _ := s.runner.SystemdActive(ctx); active != "active" {
		if err := s.runner.SystemctlStart(ctx); err != nil {
			return "", fmt.Errorf("start mita: %w", err)
		}
		time.Sleep(900 * time.Millisecond)
	}
	if err := s.runner.ReplaceConfig(ctx, desired); err != nil {
		return "", fmt.Errorf("replace mita config: %w", err)
	}
	if len(users) == 0 {
		if st, err := s.runner.Status(ctx); err == nil && st == "RUNNING" {
			if err := s.runner.Stop(ctx); err != nil {
				return "", fmt.Errorf("stop mita: %w", err)
			}
		}
		status, err := s.runner.Status(ctx)
		if err != nil {
			return "UNKNOWN", fmt.Errorf("verify mita stopped: %w", err)
		}
		if !mitaIdle(status) {
			return status, fmt.Errorf("mita is %s after stop; expected idle with zero users", status)
		}
		return status, nil
	}
	status, err := s.runner.Status(ctx)
	if err != nil {
		return "UNKNOWN", fmt.Errorf("read mita status: %w", err)
	}
	if restart && status == "RUNNING" {
		if err := s.runner.Stop(ctx); err != nil {
			return status, fmt.Errorf("stop mita after network change: %w", err)
		}
		status = "STOPPED"
	}
	if status != "RUNNING" {
		if err := s.runner.Start(ctx); err != nil {
			return status, fmt.Errorf("start mita: %w", err)
		}
		status = s.waitRunning(ctx)
		if status != "RUNNING" {
			return status, fmt.Errorf("mita did not reach RUNNING after start (status %s)", status)
		}
	}
	return status, nil
}

// mitaIdle reports whether a status means "not serving", which is expected
// when a node intentionally has zero users.
func mitaIdle(status string) bool {
	return status == "STOPPED" || status == "IDLE"
}

// waitRunning re-reads the mita status a few times after start; a single
// status call right after Start can race the daemon startup.
func (s *Server) waitRunning(ctx context.Context) string {
	status := "UNKNOWN"
	for i := 0; i < 6; i++ {
		select {
		case <-ctx.Done():
			return "UNKNOWN"
		case <-time.After(400 * time.Millisecond):
		}
		st, err := s.runner.Status(ctx)
		if err != nil {
			status = "UNKNOWN"
			continue
		}
		status = st
		if st == "RUNNING" {
			return st
		}
	}
	return status
}

func (s *Server) revision() string {
	s.revMu.Lock()
	defer s.revMu.Unlock()
	return s.appliedRevision
}

func (s *Server) setRevision(rev string) {
	if rev == "" {
		return
	}
	s.revMu.Lock()
	s.appliedRevision = rev
	s.revMu.Unlock()
}

// Serve starts the agent. TLS is required for a real deployment.
func (s *Server) Serve(ctx context.Context) error {
	httpSrv := &http.Server{
		Addr:              s.cfg.Listen,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
	}
	errCh := make(chan error, 1)
	go func() {
		if s.insecure {
			errCh <- httpSrv.ListenAndServe()
			return
		}
		errCh <- httpSrv.ListenAndServeTLS(s.cfg.TLSCert, s.cfg.TLSKey)
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		return ctx.Err()
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
