package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stbmrg/noctra-ui/internal/backup"
	"github.com/stbmrg/noctra-ui/internal/cascade"
	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/ipguard"
	"github.com/stbmrg/noctra-ui/internal/mita"
	nodepkg "github.com/stbmrg/noctra-ui/internal/nodes"
	"github.com/stbmrg/noctra-ui/internal/rules"
	"github.com/stbmrg/noctra-ui/internal/store"
	"github.com/stbmrg/noctra-ui/internal/sysmon"
	"github.com/stbmrg/noctra-ui/internal/telegram"
	"github.com/stbmrg/noctra-ui/internal/warp"
)

//go:embed templates/*.html
var templatesFS embed.FS

//go:embed static
var staticFS embed.FS

type Server struct {
	cfg             *config.Config
	st              *store.Store
	mita            mita.Runner
	key             []byte
	pages           map[string]*template.Template
	jobs            *jobManager
	backups         *backup.Manager
	updateMu        sync.Mutex
	updating        bool
	backupMu        sync.Mutex
	sys             *sysmon.Sampler
	sysOnce         sync.Once
	cascades        *cascade.Manager
	nodes           *nodepkg.Manager
	nodeMu          sync.Mutex
	nodeSyncPending atomic.Bool
	enrollMu        sync.Mutex
	enrollAttempts  map[string][]time.Time
	subLimiter      *subRateLimiter
	rules           *rules.Manager
	warp            *warp.Manager

	// telegram bot state
	tgMu       sync.Mutex
	tgClient   *telegram.Client
	tgKey      string
	tgQueue    chan tgMessage
	tgCooldown map[string]time.Time
	tgRate     map[int64][]time.Time

	tgPendingMu sync.Mutex
	tgPending   map[string]tgPendingAction

	// IP guard state
	guardMu     sync.Mutex
	guardNftMu  sync.Mutex
	guardWindow *ipguard.Window
	guardNotify map[string]time.Time
	guardCount  int
	guardNFT    bool
	guardErr    string

	// Scanner shield state
	shieldMu         sync.Mutex
	shieldNftMu      sync.Mutex
	shieldApplied    bool
	shieldScanCount  int
	shieldBanCount   int
	shieldBans       []ipguard.SetEntry
	shieldErr        string
	shieldSig        string
	shieldLastListen time.Time
}

func defaultStr(def, v string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func divide(a, b int) int {
	if b == 0 {
		return 0
	}
	return a / b
}

func New(cfg *config.Config, st *store.Store, runner mita.Runner, key []byte) *Server {
	s := &Server{cfg: cfg, st: st, mita: runner, key: key, jobs: newJobManager(), subLimiter: newSubRateLimiter(), guardWindow: ipguard.NewWindow()}
	s.cascades = cascade.NewManager(cfg.DataDir, cfg.MieruBin)
	s.nodes = nodepkg.NewManager(st, key)
	s.rules = rules.NewManager(cfg.DataDir)
	s.warp = warp.NewManager()
	s.backups = backup.NewManager(backup.DefaultRoot, cfg.DataDir, cfg.Version)
	s.ensureShieldPorts()
	funcs := template.FuncMap{
		"human":       mita.HumanBytes,
		"shortTime":   shortTime,
		"upper":       strings.ToUpper,
		"lower":       strings.ToLower,
		"join":        strings.Join,
		"pct":         percent,
		"add":         func(a, b int) int { return a + b },
		"sub":         func(a, b int) int { return a - b },
		"splitTags":   splitTags,
		"default":     defaultStr,
		"u64":         func(v uint64) int64 { return int64(v) },
		"f1":          func(v float64) string { return fmt.Sprintf("%.1f", v) },
		"f2":          func(v float64) string { return fmt.Sprintf("%.2f", v) },
		"rate":        func(v float64) string { return mita.HumanBytes(int64(v)) + "/s" },
		"div":         divide,
		"nodePending": nodePendingConfirm,
		"nodeDrift":   nodeRevisionDrift,
		"list":        func(items ...string) []string { return items },
		"has": func(list, item string) bool {
			for _, p := range strings.Split(list, ",") {
				if strings.TrimSpace(p) == item {
					return true
				}
			}
			return false
		},
		"safeURL":                func(s string) template.URL { return template.URL(s) },
		"statusText":             statusText,
		"systemdText":            systemdText,
		"ntpText":                ntpText,
		"shortVersion":           shortPanelVersion,
		"endpointPorts":          endpointPortsText,
		"nodeStatusText":         nodeStatusText,
		"nodeHealthy":            nodeHealthy,
		"nodeTPEnabled":          nodeTPEnabled,
		"nodeTPSeed":             nodeTPSeed,
		"nodeTPFragment":         nodeTPFragment,
		"nodeTPFragmentMS":       nodeTPFragmentMS,
		"nodeTPFragTarget":       nodeTPFragTarget,
		"nodeTPFragMin":          nodeTPFragMin,
		"nodeTPFragMax":          nodeTPFragMax,
		"nodeTPFragMaxFragments": nodeTPFragMaxFragments,
		"nodeTPNonce":            nodeTPNonce,
		"nodeTPPaddingMid":       nodeTPPaddingMid,
		"nodeTPPaddingEnd":       nodeTPPaddingEnd,
		"nodeTPHex":              nodeTPHex,
		"nodeTPLowEntropy":       nodeTPLowEntropy,
	}
	s.pages = buildTemplates(funcs, []string{
		"login", "login2fa", "dashboard", "users", "user", "connections", "server", "nodes", "outbounds", "terminal", "diagnostics", "settings", "backups", "config_history", "config_version", "whatsnew", "updates", "sub", "exit",
	})
	s.startBackground()
	return s
}

func statusText(status, lang string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "RUNNING":
		return T(lang, "status.running")
	case "IDLE", "STOPPED":
		return T(lang, "status.idle")
	case "", "UNKNOWN":
		return T(lang, "status.unknown")
	default:
		return status
	}
}

func systemdText(status, lang string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active":
		return T(lang, "diag.systemd_active")
	case "inactive", "failed", "dead":
		return T(lang, "diag.systemd_inactive")
	case "activating":
		return T(lang, "diag.systemd_active")
	case "", "unknown":
		return T(lang, "diag.systemd_unknown")
	default:
		return status
	}
}

func ntpText(status, lang string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "yes":
		return T(lang, "diag.ntp_yes")
	case "no":
		return T(lang, "diag.ntp_no")
	default:
		return T(lang, "diag.ntp_unknown")
	}
}

func percent(part, total int64) int {
	if total <= 0 {
		return 0
	}
	p := int(part * 100 / total)
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func shortTime(v string) string {
	if v == "" || v == "-" {
		return "—"
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Local().Format("02.01.2006 15:04")
		}
	}
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.Format("02.01.2006")
	}
	return v
}

func (s *Server) serveEmbeddedFile(w http.ResponseWriter, name, contentType string) {
	b, err := staticFS.ReadFile("static/" + name)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if name == "sw.js" {
		// The cache name embeds the panel version so a new release never keeps
		// serving stale static assets in an installed PWA.
		b = bytes.ReplaceAll(b, []byte("__VERSION__"), []byte(s.cfg.Version))
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(b)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// public
	staticHandler := http.FileServer(http.FS(staticFS))
	mux.HandleFunc("GET /static/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		staticHandler.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		s.serveEmbeddedFile(w, "manifest.webmanifest", "application/manifest+json")
	})
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		s.serveEmbeddedFile(w, "sw.js", "application/javascript")
	})
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("GET /login/2fa", s.handleLogin2FA)
	mux.HandleFunc("POST /login/2fa", s.handleLogin2FA)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /sub/{token}", s.handleSubscriptionPage)
	mux.HandleFunc("GET /sub/{token}/{format}", s.handleSubscription)
	mux.HandleFunc("GET /sub/rules/{name}", s.handleRuleAsset)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	mux.HandleFunc("GET /metrics", s.handleMetrics)
	mux.HandleFunc("GET /api/monitoring", s.handleMonitoringJSON)
	mux.HandleFunc("POST /api/node/enroll", s.handleNodeEnroll)
	mux.HandleFunc("GET /lang/{code}", s.handleLang)
	mux.HandleFunc("GET /theme/{name}", s.handleTheme)

	// authenticated
	mux.Handle("GET /{$}", s.auth(http.HandlerFunc(s.handleDashboard)))
	mux.Handle("GET /users", s.auth(http.HandlerFunc(s.handleUsers)))
	mux.Handle("POST /users", s.auth(http.HandlerFunc(s.handleUserCreate)))
	mux.Handle("POST /users/bulk", s.auth(http.HandlerFunc(s.handleUsersBulk)))
	mux.Handle("POST /users/export", s.auth(http.HandlerFunc(s.handleUsersExport)))
	mux.Handle("POST /users/import", s.auth(http.HandlerFunc(s.handleUsersImport)))
	mux.Handle("GET /users/{id}", s.auth(http.HandlerFunc(s.handleUserPage)))
	mux.Handle("POST /users/{id}", s.auth(http.HandlerFunc(s.handleUserUpdate)))
	mux.Handle("POST /users/{id}/delete", s.auth(http.HandlerFunc(s.handleUserDelete)))
	mux.Handle("POST /users/{id}/toggle", s.auth(http.HandlerFunc(s.handleUserToggle)))
	mux.Handle("POST /users/{id}/rotate", s.auth(http.HandlerFunc(s.handleUserRotate)))
	mux.Handle("POST /users/{id}/password", s.auth(http.HandlerFunc(s.handleUserPassword)))
	mux.Handle("GET /connections", s.auth(http.HandlerFunc(s.handleConnections)))
	mux.Handle("GET /server", s.auth(http.HandlerFunc(s.handleServerPage)))
	mux.Handle("POST /server", s.auth(http.HandlerFunc(s.handleServerSave)))
	mux.Handle("GET /server/history", s.auth(http.HandlerFunc(s.handleConfigHistory)))
	mux.Handle("GET /server/history/{id}", s.auth(http.HandlerFunc(s.handleConfigVersionPage)))
	mux.Handle("POST /server/history/{id}/rollback", s.auth(http.HandlerFunc(s.handleConfigRollback)))
	mux.Handle("GET /nodes", s.auth(http.HandlerFunc(s.handleNodes)))
	mux.Handle("POST /nodes", s.auth(http.HandlerFunc(s.handleNodeSave)))
	mux.Handle("POST /nodes/{id}/test", s.auth(http.HandlerFunc(s.handleNodeTest)))
	mux.Handle("POST /nodes/{id}/sync", s.auth(http.HandlerFunc(s.handleNodeSync)))
	mux.Handle("POST /nodes/{id}/revoke", s.auth(http.HandlerFunc(s.handleNodeRevoke)))
	mux.Handle("POST /nodes/{id}/toggle", s.auth(http.HandlerFunc(s.handleNodeToggle)))
	mux.Handle("POST /nodes/{id}/delete", s.auth(http.HandlerFunc(s.handleNodeDelete)))
	mux.Handle("POST /nodes/{id}/confirm", s.auth(http.HandlerFunc(s.handleNodeConfirm)))
	mux.Handle("POST /nodes/{id}/rollback", s.auth(http.HandlerFunc(s.handleNodeRollback)))
	mux.Handle("GET /nodes/{id}/diagnose", s.auth(http.HandlerFunc(s.handleNodeDiagnose)))
	mux.Handle("POST /nodes/rollout", s.auth(http.HandlerFunc(s.handleNodeRollout)))
	mux.Handle("GET /outbounds", s.auth(http.HandlerFunc(s.handleOutbounds)))
	mux.Handle("GET /outbounds/explain", s.auth(http.HandlerFunc(s.handleOutboundsExplain)))
	mux.Handle("POST /outbounds", s.auth(http.HandlerFunc(s.handleOutboundsSave)))
	mux.Handle("POST /outbounds/endpoints", s.auth(http.HandlerFunc(s.handleEndpointsSave)))
	mux.Handle("POST /outbounds/cascade", s.auth(http.HandlerFunc(s.handleCascadeSave)))
	mux.Handle("POST /outbounds/cascade/toggle", s.auth(http.HandlerFunc(s.handleCascadeToggle)))
	mux.Handle("POST /outbounds/cascade/delete", s.auth(http.HandlerFunc(s.handleCascadeDelete)))
	mux.Handle("POST /outbounds/cascade/test", s.auth(http.HandlerFunc(s.handleCascadeTest)))
	mux.Handle("GET /exit", s.auth(http.HandlerFunc(s.handleExitPage)))
	mux.Handle("POST /exit", s.auth(http.HandlerFunc(s.handleExitSave)))
	mux.Handle("POST /exit/check", s.auth(http.HandlerFunc(s.handleExitCheck)))
	mux.Handle("GET /terminal", s.auth(http.HandlerFunc(s.handleTerminal)))
	mux.Handle("GET /terminal/ws", s.auth(http.HandlerFunc(s.handleTerminalWS)))
	mux.Handle("GET /diagnostics", s.auth(http.HandlerFunc(s.handleDiagnostics)))
	mux.Handle("GET /diagnostics/netstat", s.auth(http.HandlerFunc(s.handleDiagNetstat)))
	mux.Handle("POST /diagnostics/action", s.auth(http.HandlerFunc(s.handleDiagAction)))
	mux.Handle("POST /diagnostics/install", s.auth(http.HandlerFunc(s.handleInstall)))
	mux.Handle("POST /updates/check", s.auth(http.HandlerFunc(s.handlePanelCheck)))
	mux.Handle("POST /updates/check/mieru", s.auth(http.HandlerFunc(s.handleMitaCheck)))
	mux.Handle("POST /updates/install", s.auth(http.HandlerFunc(s.handlePanelInstall)))
	mux.Handle("GET /updates/status", s.auth(http.HandlerFunc(s.handlePanelUpdateStatus)))
	mux.Handle("GET /updates", s.auth(http.HandlerFunc(s.handleUpdatesPage)))
	mux.Handle("POST /updates/mieru", s.auth(http.HandlerFunc(s.handleInstall)))
	mux.Handle("GET /updates/whats-new", s.auth(http.HandlerFunc(s.handleWhatsNew)))
	mux.Handle("GET /settings", s.auth(http.HandlerFunc(s.handleSettings)))
	mux.Handle("POST /settings", s.auth(http.HandlerFunc(s.handleSettingsSave)))
	mux.Handle("POST /settings/tls", s.auth(http.HandlerFunc(s.handleTLSSettings)))
	mux.Handle("POST /settings/updates", s.auth(http.HandlerFunc(s.handleUpdateSettings)))
	mux.Handle("POST /settings/password", s.auth(http.HandlerFunc(s.handlePasswordChange)))
	mux.Handle("POST /settings/2fa/start", s.auth(http.HandlerFunc(s.handleTOTPStart)))
	mux.Handle("POST /settings/2fa/enable", s.auth(http.HandlerFunc(s.handleTOTPEnable)))
	mux.Handle("POST /settings/2fa/policy", s.auth(http.HandlerFunc(s.handleTOTPPolicy)))
	mux.Handle("POST /settings/monitoring", s.auth(http.HandlerFunc(s.handleMonitoringSettings)))
	mux.Handle("POST /settings/subguard", s.auth(http.HandlerFunc(s.handleSubguardSettings)))
	mux.Handle("POST /settings/globalguard", s.auth(http.HandlerFunc(s.handleGlobalguardSettings)))
	mux.Handle("POST /settings/shield", s.auth(http.HandlerFunc(s.handleShieldSettings)))
	mux.Handle("POST /settings/shield/regenerate", s.auth(http.HandlerFunc(s.handleShieldRegenerate)))
	mux.Handle("POST /settings/shield/unban", s.auth(http.HandlerFunc(s.handleShieldUnban)))
	mux.Handle("POST /settings/shield/unban-all", s.auth(http.HandlerFunc(s.handleShieldUnbanAll)))
	mux.Handle("POST /settings/monitoring/token", s.auth(http.HandlerFunc(s.handleMonitoringToken)))
	mux.Handle("POST /settings/telegram", s.auth(http.HandlerFunc(s.handleTelegramSettings)))
	mux.Handle("POST /settings/telegram/test", s.auth(http.HandlerFunc(s.handleTelegramTest)))
	mux.Handle("GET /backups", s.auth(http.HandlerFunc(s.handleBackups)))
	mux.Handle("POST /backups/create", s.auth(http.HandlerFunc(s.handleBackupCreate)))
	mux.Handle("POST /backups/delete", s.auth(http.HandlerFunc(s.handleBackupDelete)))
	mux.Handle("POST /backups/settings", s.auth(http.HandlerFunc(s.handleBackupSettings)))
	mux.Handle("POST /backups/password", s.auth(http.HandlerFunc(s.handleBackupPassword)))
	mux.Handle("POST /backups/restore", s.auth(http.HandlerFunc(s.handleBackupRestore)))
	mux.Handle("GET /backups/download/{kind}/{name}", s.auth(http.HandlerFunc(s.handleBackupDownload)))
	mux.Handle("GET /api/overview", s.auth(http.HandlerFunc(s.handleAPIOverview)))
	mux.Handle("GET /api/system", s.auth(http.HandlerFunc(s.handleAPISystem)))
	mux.Handle("GET /api/users/{id}/links", s.auth(http.HandlerFunc(s.handleAPILinks)))
	mux.Handle("GET /api/jobs/{id}", s.auth(http.HandlerFunc(s.handleAPIJob)))
	mux.Handle("GET /api/traffic", s.auth(http.HandlerFunc(s.handleAPITraffic)))

	return s.securityHeaders(s.subPathRouter(s.loadSession(mux)))
}

// subPathRouter keeps legacy /sub URLs working while exposing the current
// subscription prefix from settings. The panel itself remains at its existing
// paths; only subscription URLs move.
func (s *Server) subPathRouter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := s.subBasePath()
		if base == "" || base == "sub" {
			next.ServeHTTP(w, r)
			return
		}
		prefix := "/" + base
		if r.URL.Path == prefix {
			target := prefix + "/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusTemporaryRedirect)
			return
		}
		if strings.HasPrefix(r.URL.Path, prefix+"/") {
			clone := r.Clone(r.Context())
			clone.URL.Path = "/sub/" + strings.TrimPrefix(r.URL.Path, prefix+"/")
			clone.URL.RawPath = ""
			next.ServeHTTP(w, clone)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'")
		next.ServeHTTP(w, r)
	})
}

type ctxKey int

const (
	ctxSession ctxKey = iota
	ctxAdmin
)

func (s *Server) loadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("noctra_session")
		if err != nil || c.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		sess, err := s.st.SessionByHash(sessionHash(c.Value))
		if err != nil || sess == nil || sess.ExpiresAt < time.Now().Unix() {
			next.ServeHTTP(w, r)
			return
		}
		admin, err := s.st.AdminByID(sess.AdminID)
		if err != nil || admin == nil {
			next.ServeHTTP(w, r)
			return
		}
		ctx := context.WithValue(r.Context(), ctxSession, sess)
		ctx = context.WithValue(ctx, ctxAdmin, admin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFrom(r) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		admin := adminFrom(r)
		if admin != nil && admin.MustChange && r.URL.Path != "/settings" && r.URL.Path != "/settings/password" && r.URL.Path != "/logout" {
			http.Redirect(w, r, "/settings?force=1", http.StatusSeeOther)
			return
		}
		if admin != nil && s.require2FA() && !admin.TOTPEnabled {
			allowed := r.URL.Path == "/settings" || r.URL.Path == "/settings/2fa/start" || r.URL.Path == "/settings/2fa/enable" || r.URL.Path == "/settings/2fa/policy" || r.URL.Path == "/logout"
			if !allowed {
				http.Redirect(w, r, "/settings?force=2fa", http.StatusSeeOther)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if err := s.checkCSRF(r); err != nil {
				http.Error(w, T(s.lang(r), "errors.csrf"), http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sessionHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *Server) checkCSRF(r *http.Request) error {
	sess := sessionFrom(r)
	if sess == nil {
		return fmt.Errorf("no session")
	}
	token := r.Header.Get("X-CSRF-Token")
	if token == "" {
		token = r.FormValue("csrf")
	}
	if token == "" || token != sess.CSRF {
		return fmt.Errorf("csrf mismatch")
	}
	return nil
}

func (s *Server) clientIP(r *http.Request) string {
	remote := remoteHost(r)
	if remote == "" {
		return r.RemoteAddr
	}
	if !s.trustedProxy(remote) {
		return remote
	}
	xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if xff == "" {
		return remote
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := strings.TrimSpace(parts[i])
		if net.ParseIP(ip) == nil {
			continue
		}
		if !s.trustedProxy(ip) {
			return ip
		}
	}
	return remote
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) trustedProxy(ip string) bool {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return false
	}
	raw := s.setting("trusted_proxies", "127.0.0.1/32,::1/128")
	for _, entry := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == ' ' || r == '\t' }) {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			_, network, err := net.ParseCIDR(entry)
			if err == nil && network.Contains(parsed) {
				return true
			}
			continue
		}
		if candidate := net.ParseIP(entry); candidate != nil && candidate.Equal(parsed) {
			return true
		}
	}
	return false
}

func (s *Server) requestSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return s.trustedProxy(remoteHost(r)) && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func (s *Server) lang(r *http.Request) string {
	if c, err := r.Cookie("noctra_lang"); err == nil {
		if c.Value == "ru" || c.Value == "en" {
			return c.Value
		}
	}
	if v, ok, _ := s.st.GetSetting("panel_lang"); ok && v == "en" {
		return "en"
	}
	return "ru"
}

func (s *Server) theme(r *http.Request) string {
	if c, err := r.Cookie("noctra_theme"); err == nil {
		if c.Value == "light" || c.Value == "dark" {
			return c.Value
		}
	}
	if v, ok, _ := s.st.GetSetting("panel_theme"); ok && v == "light" {
		return "light"
	}
	return "dark"
}

func (s *Server) setting(key, def string) string {
	if v, ok, err := s.st.GetSetting(key); err == nil && ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func validBasePath(v string) bool {
	if len(v) < 1 || len(v) > 32 {
		return false
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func (s *Server) subBasePath() string {
	v := strings.Trim(strings.TrimSpace(s.setting("sub_base_path", "sub")), "/")
	if !validSubPath(v) {
		return "sub"
	}
	return v
}

func validSubPath(v string) bool {
	if !validBasePath(v) {
		return false
	}
	switch v {
	case "login", "login2fa", "static", "api", "server", "nodes", "settings", "outbounds", "users", "terminal", "diagnostics", "backups", "updates", "connections", "lang", "theme", "healthz", "metrics", "manifest.webmanifest", "sw.js":
		return false
	}
	return true
}

func (s *Server) routingMode() string {
	if s.setting("routing_mode", "all") == "ru-direct" {
		return "ru-direct"
	}
	return "all"
}

func (s *Server) publicHost(r *http.Request) string {
	if v := s.setting("public_host", ""); v != "" {
		return v
	}
	if ip := detectPublicIP(); ip != "" {
		return ip
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return host
}

func detectPublicIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok || ipNet.IP.IsLoopback() || !ipNet.IP.IsGlobalUnicast() {
			continue
		}
		if v4 := ipNet.IP.To4(); v4 != nil {
			return v4.String()
		}
	}
	return ""
}

func (s *Server) baseURL(r *http.Request) string {
	if v := s.setting("panel_base_url", ""); v != "" {
		return strings.TrimRight(v, "/")
	}
	scheme := "http"
	if s.requestSecure(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func (s *Server) flash(r *http.Request) (msg, errMsg string) {
	if m := r.URL.Query().Get("m"); m != "" {
		msg = T(s.lang(r), m)
	}
	if e := r.URL.Query().Get("e"); e != "" {
		errMsg = T(s.lang(r), e)
	}
	return
}

func parseIntDefault(v string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func sessionFrom(r *http.Request) *store.Session {
	v, _ := r.Context().Value(ctxSession).(*store.Session)
	return v
}

func adminFrom(r *http.Request) *store.Admin {
	v, _ := r.Context().Value(ctxAdmin).(*store.Admin)
	return v
}
