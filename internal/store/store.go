// Package store persists panel state in SQLite.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

type Store struct {
	db *sql.DB
}

const timeLayout = time.RFC3339

// AdminPasswordEncKey stores a reversibly encrypted copy of the current admin
// password for the local management menu. The value is encrypted with the
// panel's /etc/noctra-ui/secret.key; it is never returned by the web UI.
const AdminPasswordEncKey = "admin_password_enc"

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Snapshot(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_, err := s.db.Exec(`VACUUM INTO ?`, path)
	return err
}

// ClearRuntimeData removes data that must not be included in configuration
// backups: traffic history, audit log, sessions and login attempts.
func (s *Store) ClearRuntimeData() error {
	for _, stmt := range []string{
		`DELETE FROM traffic`,
		`DELETE FROM audit`,
		`DELETE FROM sessions`,
		`DELETE FROM login_attempts`,
		`DELETE FROM login_challenges`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`VACUUM`)
	return err
}

func (s *Store) Migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS admins (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			must_change INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			last_login TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			password_enc TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			note TEXT NOT NULL DEFAULT '',
			tags TEXT NOT NULL DEFAULT '',
			quota_days INTEGER NOT NULL DEFAULT 0,
			quota_mb INTEGER NOT NULL DEFAULT 0,
			allow_private INTEGER NOT NULL DEFAULT 0,
			allow_loopback INTEGER NOT NULL DEFAULT 0,
			expires_at TEXT NOT NULL DEFAULT '',
			sub_token TEXT UNIQUE NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS server_config (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			config_json TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS cascades (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 0,
			link_enc TEXT NOT NULL,
			local_socks_port INTEGER NOT NULL,
			rpc_port INTEGER NOT NULL,
			route_mode TEXT NOT NULL DEFAULT 'all',
			route_domains TEXT NOT NULL DEFAULT '',
			route_ips TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			last_error TEXT NOT NULL DEFAULT '',
			last_check TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS endpoints (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			host TEXT NOT NULL,
			port_bindings TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS nodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			agent_url TEXT NOT NULL,
			public_host TEXT NOT NULL,
			port_bindings TEXT NOT NULL,
			token_enc TEXT NOT NULL,
			tls_fingerprint TEXT NOT NULL DEFAULT '',
			user_mode TEXT NOT NULL DEFAULT 'all',
			mtu INTEGER NOT NULL DEFAULT 1400,
			traffic_pattern TEXT NOT NULL DEFAULT '',
			network_configured INTEGER NOT NULL DEFAULT 0,
			enabled INTEGER NOT NULL DEFAULT 1,
			status TEXT NOT NULL DEFAULT 'unknown',
			last_error TEXT NOT NULL DEFAULT '',
			last_sync TEXT NOT NULL DEFAULT '',
			last_check TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS node_access (
			node_id INTEGER NOT NULL,
			username TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			PRIMARY KEY(node_id, username),
			FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS node_enrollments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			node_id INTEGER NOT NULL,
			code_hash TEXT NOT NULL UNIQUE,
			expires_at INTEGER NOT NULL,
			used_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_node_enrollments_node ON node_enrollments(node_id)`,
		`CREATE TABLE IF NOT EXISTS node_users (
			node_id INTEGER NOT NULL,
			username TEXT NOT NULL,
			password_enc TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			PRIMARY KEY(node_id, username),
			FOREIGN KEY(node_id) REFERENCES nodes(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS traffic (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL,
			ts INTEGER NOT NULL,
			down INTEGER NOT NULL DEFAULT 0,
			up INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_traffic_ts ON traffic(ts)`,
		`CREATE INDEX IF NOT EXISTS idx_traffic_user_ts ON traffic(username, ts)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token_hash TEXT PRIMARY KEY,
			admin_id INTEGER NOT NULL,
			csrf TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			ip TEXT NOT NULL DEFAULT '',
			ua TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS audit (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ts TEXT NOT NULL,
			actor TEXT NOT NULL,
			action TEXT NOT NULL,
			details TEXT NOT NULL DEFAULT '',
			ip TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS login_attempts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ip TEXT NOT NULL,
			ts INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_login_ip_ts ON login_attempts(ip, ts)`,
		`CREATE TABLE IF NOT EXISTS login_challenges (
			token_hash TEXT PRIMARY KEY,
			admin_id INTEGER NOT NULL,
			expires_at INTEGER NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_login_challenges_expiry ON login_challenges(expires_at)`,
		`CREATE TABLE IF NOT EXISTS config_versions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ts TEXT NOT NULL,
			actor TEXT NOT NULL,
			action TEXT NOT NULL,
			config_json TEXT NOT NULL,
			previous_json TEXT NOT NULL DEFAULT '',
			summary TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_config_versions_ts ON config_versions(ts)`,
		`CREATE TABLE IF NOT EXISTS sub_access (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			ip_hash TEXT NOT NULL,
			seen_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sub_access_user_seen ON sub_access(user_id, seen_at)`,
		`CREATE TABLE IF NOT EXISTS guard_state (
			user_id INTEGER PRIMARY KEY,
			suspended_until TEXT NOT NULL,
			baseline_enabled INTEGER NOT NULL DEFAULT 1,
			reason TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	if err := s.ensureColumn("users", "tags", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("migrate tags: %w", err)
	}
	for _, column := range []struct {
		name string
		def  string
	}{
		{"totp_secret_enc", "TEXT NOT NULL DEFAULT ''"},
		{"totp_enabled", "INTEGER NOT NULL DEFAULT 0"},
		{"totp_last_step", "INTEGER NOT NULL DEFAULT 0"},
		{"totp_recovery", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := s.ensureColumn("admins", column.name, column.def); err != nil {
			return fmt.Errorf("migrate %s: %w", column.name, err)
		}
	}
	for _, column := range []struct {
		name string
		def  string
	}{
		{"user_mode", "TEXT NOT NULL DEFAULT 'all'"},
		{"mtu", "INTEGER NOT NULL DEFAULT 1400"},
		{"traffic_pattern", "TEXT NOT NULL DEFAULT ''"},
		{"network_configured", "INTEGER NOT NULL DEFAULT 0"},
		{"applied_revision", "TEXT NOT NULL DEFAULT ''"},
		{"desired_revision", "TEXT NOT NULL DEFAULT ''"},
		{"pending_confirm_until", "TEXT NOT NULL DEFAULT ''"},
		{"rollback_network", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := s.ensureColumn("nodes", column.name, column.def); err != nil {
			return fmt.Errorf("migrate nodes.%s: %w", column.name, err)
		}
	}
	return nil
}

func (s *Store) ensureColumn(table, column, definition string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, kind string
		var notnull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &kind, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + definition)
	return err
}

// ---------- settings ----------

func (s *Store) GetSetting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) AllSettings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// ---------- admins ----------

type Admin struct {
	ID            int64
	Username      string
	PasswordHash  string
	MustChange    bool
	CreatedAt     string
	LastLogin     string
	TOTPSecretEnc string
	TOTPEnabled   bool
	TOTPLastStep  int64
	TOTPRecovery  string
}

func (s *Store) CountAdmins() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM admins`).Scan(&n)
	return n, err
}

func (s *Store) CreateAdmin(username, hash string, mustChange bool) (*Admin, error) {
	now := time.Now().UTC().Format(timeLayout)
	res, err := s.db.Exec(`INSERT INTO admins(username, password_hash, must_change, created_at) VALUES(?,?,?,?)`,
		username, hash, boolInt(mustChange), now)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Admin{ID: id, Username: username, PasswordHash: hash, MustChange: mustChange, CreatedAt: now}, nil
}

func (s *Store) AdminByUsername(username string) (*Admin, error) {
	return s.scanAdmin(`SELECT id, username, password_hash, must_change, created_at, last_login,
		totp_secret_enc, totp_enabled, totp_last_step, totp_recovery FROM admins WHERE username = ?`, username)
}

func (s *Store) AdminByID(id int64) (*Admin, error) {
	return s.scanAdmin(`SELECT id, username, password_hash, must_change, created_at, last_login,
		totp_secret_enc, totp_enabled, totp_last_step, totp_recovery FROM admins WHERE id = ?`, id)
}

func (s *Store) scanAdmin(query string, arg any) (*Admin, error) {
	var a Admin
	var must, totp int
	err := s.db.QueryRow(query, arg).Scan(&a.ID, &a.Username, &a.PasswordHash, &must, &a.CreatedAt, &a.LastLogin,
		&a.TOTPSecretEnc, &totp, &a.TOTPLastStep, &a.TOTPRecovery)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a.MustChange = must != 0
	a.TOTPEnabled = totp != 0
	return &a, nil
}

func (s *Store) UpdateAdminPassword(id int64, hash string, mustChange bool) error {
	_, err := s.db.Exec(`UPDATE admins SET password_hash = ?, must_change = ? WHERE id = ?`, hash, boolInt(mustChange), id)
	return err
}

func (s *Store) TouchAdminLogin(id int64) error {
	_, err := s.db.Exec(`UPDATE admins SET last_login = ? WHERE id = ?`, time.Now().UTC().Format(timeLayout), id)
	return err
}

func (s *Store) SetAdminTOTP(id int64, secretEnc string, enabled bool, recovery string) error {
	_, err := s.db.Exec(`UPDATE admins SET totp_secret_enc = ?, totp_enabled = ?, totp_recovery = ? WHERE id = ?`,
		secretEnc, boolInt(enabled), recovery, id)
	return err
}

func (s *Store) SetAdminTOTPStep(id int64, step int64) error {
	_, err := s.db.Exec(`UPDATE admins SET totp_last_step = ? WHERE id = ?`, step, id)
	return err
}

func (s *Store) ClearAdminTOTP(id int64) error {
	_, err := s.db.Exec(`UPDATE admins SET totp_secret_enc = '', totp_enabled = 0, totp_last_step = 0, totp_recovery = '' WHERE id = ?`, id)
	return err
}

// ---------- login challenges ----------

type LoginChallenge struct {
	TokenHash string
	AdminID   int64
	ExpiresAt int64
	Attempts  int
	CreatedAt int64
}

func (s *Store) CreateLoginChallenge(ch *LoginChallenge) error {
	_, err := s.db.Exec(`INSERT INTO login_challenges(token_hash, admin_id, expires_at, attempts, created_at)
		VALUES(?,?,?,?,?)`, ch.TokenHash, ch.AdminID, ch.ExpiresAt, ch.Attempts, ch.CreatedAt)
	return err
}

func (s *Store) LoginChallengeByHash(hash string) (*LoginChallenge, error) {
	var ch LoginChallenge
	err := s.db.QueryRow(`SELECT token_hash, admin_id, expires_at, attempts, created_at FROM login_challenges WHERE token_hash = ?`, hash).
		Scan(&ch.TokenHash, &ch.AdminID, &ch.ExpiresAt, &ch.Attempts, &ch.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

func (s *Store) IncrementLoginChallengeAttempts(hash string) error {
	_, err := s.db.Exec(`UPDATE login_challenges SET attempts = attempts + 1 WHERE token_hash = ?`, hash)
	return err
}

func (s *Store) DeleteLoginChallenge(hash string) error {
	_, err := s.db.Exec(`DELETE FROM login_challenges WHERE token_hash = ?`, hash)
	return err
}

func (s *Store) DeleteExpiredLoginChallenges(now int64) error {
	_, err := s.db.Exec(`DELETE FROM login_challenges WHERE expires_at < ?`, now)
	return err
}

// ---------- users ----------

type User struct {
	ID            int64
	Username      string
	PasswordEnc   string
	Enabled       bool
	Note          string
	Tags          string
	QuotaDays     int
	QuotaMB       int
	AllowPrivate  bool
	AllowLoopback bool
	ExpiresAt     string
	SubToken      string
	CreatedAt     string
	UpdatedAt     string
}

const userColumns = `id, username, password_enc, enabled, note, tags, quota_days, quota_mb,
	allow_private, allow_loopback, expires_at, sub_token, created_at, updated_at`

func (s *Store) ListUsers() ([]*User, error) {
	rows, err := s.db.Query(`SELECT ` + userColumns + ` FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) UserByID(id int64) (*User, error) {
	return s.scanUserOne(`SELECT `+userColumns+` FROM users WHERE id = ?`, id)
}

func (s *Store) UserByUsername(username string) (*User, error) {
	return s.scanUserOne(`SELECT `+userColumns+` FROM users WHERE username = ?`, username)
}

func (s *Store) UserByToken(token string) (*User, error) {
	return s.scanUserOne(`SELECT `+userColumns+` FROM users WHERE sub_token = ?`, token)
}

func (s *Store) scanUserOne(query string, arg any) (*User, error) {
	u, err := scanUser(s.db.QueryRow(query, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

type scanner interface{ Scan(dest ...any) error }

func scanUser(sc scanner) (*User, error) {
	var u User
	var enabled, allowPriv, allowLoop int
	err := sc.Scan(&u.ID, &u.Username, &u.PasswordEnc, &enabled, &u.Note, &u.Tags, &u.QuotaDays, &u.QuotaMB,
		&allowPriv, &allowLoop, &u.ExpiresAt, &u.SubToken, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	u.Enabled = enabled != 0
	u.AllowPrivate = allowPriv != 0
	u.AllowLoopback = allowLoop != 0
	return &u, nil
}

func (s *Store) CreateUser(u *User) error {
	now := time.Now().UTC().Format(timeLayout)
	if u.CreatedAt == "" {
		u.CreatedAt = now
	}
	u.UpdatedAt = now
	res, err := s.db.Exec(`INSERT INTO users(username, password_enc, enabled, note, tags, quota_days, quota_mb,
		allow_private, allow_loopback, expires_at, sub_token, created_at, updated_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		u.Username, u.PasswordEnc, boolInt(u.Enabled), u.Note, u.Tags, u.QuotaDays, u.QuotaMB,
		boolInt(u.AllowPrivate), boolInt(u.AllowLoopback), u.ExpiresAt, u.SubToken, u.CreatedAt, u.UpdatedAt)
	if err != nil {
		return err
	}
	u.ID, _ = res.LastInsertId()
	return nil
}

func (s *Store) UpdateUser(u *User) error {
	u.UpdatedAt = time.Now().UTC().Format(timeLayout)
	_, err := s.db.Exec(`UPDATE users SET username = ?, password_enc = ?, enabled = ?, note = ?, tags = ?,
		quota_days = ?, quota_mb = ?, allow_private = ?, allow_loopback = ?, expires_at = ?, updated_at = ?
		WHERE id = ?`,
		u.Username, u.PasswordEnc, boolInt(u.Enabled), u.Note, u.Tags, u.QuotaDays, u.QuotaMB,
		boolInt(u.AllowPrivate), boolInt(u.AllowLoopback), u.ExpiresAt, u.UpdatedAt, u.ID)
	return err
}

func (s *Store) DeleteUser(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM node_access WHERE username IN (SELECT username FROM users WHERE id = ?)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM node_users WHERE username IN (SELECT username FROM users WHERE id = ?)`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM users WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RotateSubToken(id int64, token string) error {
	_, err := s.db.Exec(`UPDATE users SET sub_token = ?, updated_at = ? WHERE id = ?`,
		token, time.Now().UTC().Format(timeLayout), id)
	return err
}

// ---------- server config ----------

func (s *Store) GetServerConfig() (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT config_json FROM server_config WHERE id = 1`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *Store) SetServerConfig(jsonStr string) error {
	_, err := s.db.Exec(`INSERT INTO server_config(id, config_json, updated_at) VALUES(1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET config_json = excluded.config_json, updated_at = excluded.updated_at`,
		jsonStr, time.Now().UTC().Format(timeLayout))
	return err
}

// ---------- cascades ----------

type Cascade struct {
	ID             int64
	Name           string
	Enabled        bool
	LinkEnc        string
	LocalSocksPort int
	RPCPort        int
	RouteMode      string
	RouteDomains   string
	RouteIPs       string
	Status         string
	LastError      string
	LastCheck      string
	CreatedAt      string
	UpdatedAt      string
}

const cascadeColumns = `id, name, enabled, link_enc, local_socks_port, rpc_port,
	route_mode, route_domains, route_ips, status, last_error, last_check, created_at, updated_at`

func scanCascade(sc scanner) (*Cascade, error) {
	var c Cascade
	var enabled int
	if err := sc.Scan(&c.ID, &c.Name, &enabled, &c.LinkEnc, &c.LocalSocksPort, &c.RPCPort,
		&c.RouteMode, &c.RouteDomains, &c.RouteIPs, &c.Status, &c.LastError, &c.LastCheck,
		&c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	c.Enabled = enabled != 0
	return &c, nil
}

func (s *Store) ListCascades() ([]*Cascade, error) {
	rows, err := s.db.Query(`SELECT ` + cascadeColumns + ` FROM cascades ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Cascade
	for rows.Next() {
		c, err := scanCascade(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CascadeByID(id int64) (*Cascade, error) {
	c, err := scanCascade(s.db.QueryRow(`SELECT `+cascadeColumns+` FROM cascades WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func (s *Store) SaveCascade(c *Cascade) error {
	now := time.Now().UTC().Format(timeLayout)
	if c.RouteMode == "" {
		c.RouteMode = "all"
	}
	if c.ID == 0 {
		c.CreatedAt = now
		c.UpdatedAt = now
		res, err := s.db.Exec(`INSERT INTO cascades(name, enabled, link_enc, local_socks_port, rpc_port,
			route_mode, route_domains, route_ips, status, last_error, last_check, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			c.Name, boolInt(c.Enabled), c.LinkEnc, c.LocalSocksPort, c.RPCPort,
			c.RouteMode, c.RouteDomains, c.RouteIPs, c.Status, c.LastError, c.LastCheck,
			c.CreatedAt, c.UpdatedAt)
		if err != nil {
			return err
		}
		c.ID, _ = res.LastInsertId()
		return nil
	}
	c.UpdatedAt = now
	_, err := s.db.Exec(`UPDATE cascades SET name = ?, enabled = ?, link_enc = ?, local_socks_port = ?,
		rpc_port = ?, route_mode = ?, route_domains = ?, route_ips = ?, status = ?,
		last_error = ?, last_check = ?, updated_at = ? WHERE id = ?`,
		c.Name, boolInt(c.Enabled), c.LinkEnc, c.LocalSocksPort, c.RPCPort,
		c.RouteMode, c.RouteDomains, c.RouteIPs, c.Status, c.LastError, c.LastCheck,
		c.UpdatedAt, c.ID)
	return err
}

func (s *Store) DisableOtherCascades(id int64) error {
	_, err := s.db.Exec(`UPDATE cascades SET enabled = 0, updated_at = ? WHERE id != ?`, time.Now().UTC().Format(timeLayout), id)
	return err
}

func (s *Store) DeleteCascade(id int64) error {
	_, err := s.db.Exec(`DELETE FROM cascades WHERE id = ?`, id)
	return err
}

func (s *Store) SetCascadeStatus(id int64, status, lastError string) error {
	now := time.Now().UTC().Format(timeLayout)
	_, err := s.db.Exec(`UPDATE cascades SET status = ?, last_error = ?, last_check = ?, updated_at = ? WHERE id = ?`,
		status, lastError, now, now, id)
	return err
}

// ---------- additional subscription endpoints ----------

// Endpoint is an additional mieru server included in client subscriptions.
// The panel does not manage that server; it only publishes its address.
type Endpoint struct {
	ID           int64
	Name         string
	Host         string
	PortBindings []mita.PortBinding
	Enabled      bool
	CreatedAt    string
	UpdatedAt    string
}

func (s *Store) ListEndpoints() ([]*Endpoint, error) {
	rows, err := s.db.Query(`SELECT id, name, host, port_bindings, enabled, created_at, updated_at
		FROM endpoints ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Endpoint, 0)
	for rows.Next() {
		var e Endpoint
		var raw string
		var enabled int
		if err := rows.Scan(&e.ID, &e.Name, &e.Host, &raw, &enabled, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &e.PortBindings); err != nil {
			return nil, fmt.Errorf("endpoint %d port bindings: %w", e.ID, err)
		}
		e.Enabled = enabled != 0
		out = append(out, &e)
	}
	return out, rows.Err()
}

// ReplaceEndpoints atomically replaces the additional endpoint list. The UI
// edits the list as a whole, so keeping stable IDs is not required.
func (s *Store) ReplaceEndpoints(endpoints []*Endpoint) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM endpoints`); err != nil {
		return err
	}
	now := time.Now().UTC().Format(timeLayout)
	for _, e := range endpoints {
		if e == nil {
			continue
		}
		raw, err := json.Marshal(e.PortBindings)
		if err != nil {
			return fmt.Errorf("endpoint %q port bindings: %w", e.Name, err)
		}
		if e.CreatedAt == "" {
			e.CreatedAt = now
		}
		e.UpdatedAt = now
		res, err := tx.Exec(`INSERT INTO endpoints(name, host, port_bindings, enabled, created_at, updated_at)
			VALUES(?,?,?,?,?,?)`, e.Name, e.Host, string(raw), boolInt(e.Enabled), e.CreatedAt, e.UpdatedAt)
		if err != nil {
			return err
		}
		e.ID, _ = res.LastInsertId()
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// ---------- managed nodes ----------

// Node is a mita server controlled through the noctra-node agent. The agent
// address is private management traffic; PublicHost/PortBindings are what
// clients receive in a subscription.
type Node struct {
	ID                  int64
	Name                string
	AgentURL            string
	PublicHost          string
	PortBindings        []mita.PortBinding
	TokenEnc            string
	TLSFingerprint      string
	UserMode            string // all | selected
	MTU                 int32
	TrafficPattern      *mita.TrafficPattern
	NetworkConfigured   bool
	Enabled             bool
	Status              string
	LastError           string
	LastSync            string
	LastCheck           string
	AppliedRevision     string
	DesiredRevision     string
	PendingConfirmUntil string
	RollbackNetwork     string
	CreatedAt           string
	UpdatedAt           string
}

const nodeColumns = `id, name, agent_url, public_host, port_bindings, token_enc,
	tls_fingerprint, user_mode, mtu, traffic_pattern, network_configured, enabled, status, last_error,
	last_sync, last_check, applied_revision, desired_revision, pending_confirm_until, rollback_network,
	created_at, updated_at`

func scanNode(sc scanner) (*Node, error) {
	var n Node
	var raw, trafficRaw string
	var enabled, networkConfigured int
	var mtu int64
	if err := sc.Scan(&n.ID, &n.Name, &n.AgentURL, &n.PublicHost, &raw, &n.TokenEnc,
		&n.TLSFingerprint, &n.UserMode, &mtu, &trafficRaw, &networkConfigured, &enabled, &n.Status,
		&n.LastError, &n.LastSync, &n.LastCheck, &n.AppliedRevision, &n.DesiredRevision,
		&n.PendingConfirmUntil, &n.RollbackNetwork, &n.CreatedAt, &n.UpdatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &n.PortBindings); err != nil {
		return nil, fmt.Errorf("node %d port bindings: %w", n.ID, err)
	}
	n.MTU = int32(mtu)
	if n.MTU == 0 {
		n.MTU = 1400
	}
	if n.UserMode != "selected" {
		n.UserMode = "all"
	}
	if trafficRaw != "" {
		var tp mita.TrafficPattern
		if err := json.Unmarshal([]byte(trafficRaw), &tp); err != nil {
			return nil, fmt.Errorf("node %d traffic pattern: %w", n.ID, err)
		}
		n.TrafficPattern = &tp
	}
	n.NetworkConfigured = networkConfigured != 0
	n.Enabled = enabled != 0
	return &n, nil
}

func (s *Store) ListNodes() ([]*Node, error) {
	rows, err := s.db.Query(`SELECT ` + nodeColumns + ` FROM nodes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Node, 0)
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) NodeByID(id int64) (*Node, error) {
	n, err := scanNode(s.db.QueryRow(`SELECT `+nodeColumns+` FROM nodes WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return n, err
}

func (s *Store) SaveNode(n *Node) error {
	now := time.Now().UTC().Format(timeLayout)
	raw, err := json.Marshal(n.PortBindings)
	if err != nil {
		return fmt.Errorf("node %q port bindings: %w", n.Name, err)
	}
	trafficRaw := ""
	if n.TrafficPattern != nil {
		b, err := json.Marshal(n.TrafficPattern)
		if err != nil {
			return fmt.Errorf("node %q traffic pattern: %w", n.Name, err)
		}
		trafficRaw = string(b)
	}
	if n.UserMode != "selected" {
		n.UserMode = "all"
	}
	if n.MTU == 0 {
		n.MTU = 1400
	}
	if n.Status == "" {
		n.Status = "unknown"
	}
	n.UpdatedAt = now
	if n.ID == 0 {
		n.CreatedAt = now
		res, err := s.db.Exec(`INSERT INTO nodes(name, agent_url, public_host, port_bindings, token_enc,
			tls_fingerprint, user_mode, mtu, traffic_pattern, network_configured, enabled, status,
			last_error, last_sync, last_check, applied_revision, desired_revision, pending_confirm_until,
			rollback_network, created_at, updated_at)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			n.Name, n.AgentURL, n.PublicHost, string(raw), n.TokenEnc, n.TLSFingerprint,
			n.UserMode, n.MTU, trafficRaw, boolInt(n.NetworkConfigured), boolInt(n.Enabled),
			n.Status, n.LastError, n.LastSync, n.LastCheck, n.AppliedRevision, n.DesiredRevision,
			n.PendingConfirmUntil, n.RollbackNetwork, n.CreatedAt, n.UpdatedAt)
		if err != nil {
			return err
		}
		n.ID, _ = res.LastInsertId()
		return nil
	}
	_, err = s.db.Exec(`UPDATE nodes SET name = ?, agent_url = ?, public_host = ?, port_bindings = ?,
		token_enc = ?, tls_fingerprint = ?, user_mode = ?, mtu = ?, traffic_pattern = ?,
		network_configured = ?, enabled = ?, status = ?, last_error = ?, last_sync = ?, last_check = ?,
		applied_revision = ?, desired_revision = ?, pending_confirm_until = ?, rollback_network = ?,
		updated_at = ? WHERE id = ?`,
		n.Name, n.AgentURL, n.PublicHost, string(raw), n.TokenEnc, n.TLSFingerprint,
		n.UserMode, n.MTU, trafficRaw, boolInt(n.NetworkConfigured), boolInt(n.Enabled),
		n.Status, n.LastError, n.LastSync, n.LastCheck, n.AppliedRevision, n.DesiredRevision,
		n.PendingConfirmUntil, n.RollbackNetwork, n.UpdatedAt, n.ID)
	return err
}

func (s *Store) DeleteNode(id int64) error {
	_, err := s.db.Exec(`DELETE FROM nodes WHERE id = ?`, id)
	return err
}

func (s *Store) SetNodeStatus(id int64, status, lastError, lastCheck, lastSync string) error {
	_, err := s.db.Exec(`UPDATE nodes SET status = ?, last_error = ?, last_check = ?,
		last_sync = CASE WHEN ? = '' THEN last_sync ELSE ? END, updated_at = ? WHERE id = ?`,
		status, lastError, lastCheck, lastSync, lastSync, time.Now().UTC().Format(timeLayout), id)
	return err
}

// SetNodeDesiredRevision records the snapshot the panel wants to apply. It is
// written before a sync attempt, so a failed delivery is visible as drift even
// when the agent still reports an older applied revision.
func (s *Store) SetNodeDesiredRevision(id int64, revision string) error {
	_, err := s.db.Exec(`UPDATE nodes SET desired_revision = ?, updated_at = ? WHERE id = ?`,
		revision, time.Now().UTC().Format(timeLayout), id)
	return err
}

// SetNodeAppliedRevision records the revision the agent confirmed after a
// successful sync.
func (s *Store) SetNodeAppliedRevision(id int64, revision string) error {
	_, err := s.db.Exec(`UPDATE nodes SET applied_revision = ?, updated_at = ? WHERE id = ?`,
		revision, time.Now().UTC().Format(timeLayout), id)
	return err
}

// SetNodePendingConfirm stores the rollback snapshot and the commit-confirm
// deadline for a risky network change.
func (s *Store) SetNodePendingConfirm(id int64, until, rollbackJSON string) error {
	_, err := s.db.Exec(`UPDATE nodes SET pending_confirm_until = ?, rollback_network = ?, updated_at = ? WHERE id = ?`,
		until, rollbackJSON, time.Now().UTC().Format(timeLayout), id)
	return err
}

// ClearNodePendingConfirm drops the pending confirmation and its snapshot.
func (s *Store) ClearNodePendingConfirm(id int64) error {
	_, err := s.db.Exec(`UPDATE nodes SET pending_confirm_until = '', rollback_network = '', updated_at = ? WHERE id = ?`,
		time.Now().UTC().Format(timeLayout), id)
	return err
}

// ListNodesPastConfirm returns nodes whose commit-confirm deadline has passed.
func (s *Store) ListNodesPastConfirm(now string) ([]*Node, error) {
	rows, err := s.db.Query(`SELECT `+nodeColumns+` FROM nodes
		WHERE pending_confirm_until <> '' AND pending_confirm_until <= ? ORDER BY id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*Node, 0)
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// NodeUser is a per-node credential. The password is encrypted with the
// panel key and is never shared with another node.
type NodeUser struct {
	NodeID      int64
	Username    string
	PasswordEnc string
	UpdatedAt   string
}

func (s *Store) ListNodeUsers(nodeID int64) ([]*NodeUser, error) {
	rows, err := s.db.Query(`SELECT node_id, username, password_enc, updated_at
		FROM node_users WHERE node_id = ? ORDER BY username`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]*NodeUser, 0)
	for rows.Next() {
		var u NodeUser
		if err := rows.Scan(&u.NodeID, &u.Username, &u.PasswordEnc, &u.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, &u)
	}
	return out, rows.Err()
}

func (s *Store) NodeUserByUsername(nodeID int64, username string) (*NodeUser, error) {
	var u NodeUser
	err := s.db.QueryRow(`SELECT node_id, username, password_enc, updated_at
		FROM node_users WHERE node_id = ? AND username = ?`, nodeID, username).
		Scan(&u.NodeID, &u.Username, &u.PasswordEnc, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &u, err
}

func (s *Store) SetNodeUser(nodeID int64, username, passwordEnc string) error {
	_, err := s.db.Exec(`INSERT INTO node_users(node_id, username, password_enc, updated_at)
		VALUES(?,?,?,?) ON CONFLICT(node_id, username) DO UPDATE SET
		password_enc = excluded.password_enc, updated_at = excluded.updated_at`,
		nodeID, username, passwordEnc, time.Now().UTC().Format(timeLayout))
	return err
}

func (s *Store) DeleteNodeUsersByUsername(username string) error {
	_, err := s.db.Exec(`DELETE FROM node_users WHERE username = ?`, username)
	return err
}

func (s *Store) DeleteNodeUsers(nodeID int64) error {
	_, err := s.db.Exec(`DELETE FROM node_users WHERE node_id = ?`, nodeID)
	return err
}

func (s *Store) ListNodeAccess(nodeID int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT username FROM node_access WHERE node_id = ? AND enabled = 1 ORDER BY username`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var username string
		if err := rows.Scan(&username); err != nil {
			return nil, err
		}
		out = append(out, username)
	}
	return out, rows.Err()
}

func (s *Store) SetNodeAccess(nodeID int64, usernames []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM node_access WHERE node_id = ?`, nodeID); err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, username := range usernames {
		username = strings.TrimSpace(username)
		if username == "" || seen[username] {
			continue
		}
		seen[username] = true
		if _, err := tx.Exec(`INSERT INTO node_access(node_id, username, enabled) VALUES(?,?,1)`, nodeID, username); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeleteNodeAccessByUsername(username string) error {
	_, err := s.db.Exec(`DELETE FROM node_access WHERE username = ?`, username)
	return err
}

// ErrNodeEnrollmentInvalid is returned for an unknown, expired or already used
// enrollment code. Callers must not distinguish these cases in API responses.
var ErrNodeEnrollmentInvalid = errors.New("node enrollment code is invalid")

// CreateNodeEnrollment replaces any pending code for a node. The code itself
// is never stored; only its SHA-256 hash is kept.
func (s *Store) CreateNodeEnrollment(nodeID int64, codeHash string, expires time.Time) error {
	if strings.TrimSpace(codeHash) == "" {
		return ErrNodeEnrollmentInvalid
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC()
	if _, err := tx.Exec(`DELETE FROM node_enrollments WHERE node_id = ? OR expires_at < ?`,
		nodeID, now.Unix()); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO node_enrollments(node_id, code_hash, expires_at, used_at, created_at)
		VALUES(?,?,?,?,?)`, nodeID, codeHash, expires.Unix(), "", now.Format(timeLayout)); err != nil {
		return err
	}
	return tx.Commit()
}

// ConsumeNodeEnrollment atomically marks a code as used and installs the new
// token/fingerprint on the node. The returned id is the node id.
func (s *Store) ConsumeNodeEnrollment(codeHash, tokenEnc, fingerprint string, now time.Time) (int64, error) {
	if strings.TrimSpace(codeHash) == "" {
		return 0, ErrNodeEnrollmentInvalid
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var id, nodeID, expiresAt int64
	err = tx.QueryRow(`SELECT id, node_id, expires_at FROM node_enrollments
		WHERE code_hash = ? AND used_at = ''`, codeHash).Scan(&id, &nodeID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNodeEnrollmentInvalid
	}
	if err != nil {
		return 0, err
	}
	if expiresAt < now.Unix() {
		_, _ = tx.Exec(`DELETE FROM node_enrollments WHERE id = ?`, id)
		_ = tx.Commit()
		return 0, ErrNodeEnrollmentInvalid
	}
	res, err := tx.Exec(`UPDATE node_enrollments SET used_at = ? WHERE id = ? AND used_at = ''`,
		now.UTC().Format(timeLayout), id)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrNodeEnrollmentInvalid
	}
	res, err = tx.Exec(`UPDATE nodes SET token_enc = ?, tls_fingerprint = ?, status = 'unknown',
		last_error = '', last_sync = '', last_check = '', updated_at = ? WHERE id = ?`,
		tokenEnc, fingerprint, now.UTC().Format(timeLayout), nodeID)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrNodeEnrollmentInvalid
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return nodeID, nil
}

func (s *Store) DeleteNodeEnrollments(nodeID int64) error {
	_, err := s.db.Exec(`DELETE FROM node_enrollments WHERE node_id = ?`, nodeID)
	return err
}

// PruneNodeUsers removes credentials for users that are no longer selected on
// a node. A later re-selection will generate a fresh per-node password.
func (s *Store) PruneNodeUsers(nodeID int64, keep []string) error {
	allowed := make(map[string]bool, len(keep))
	for _, username := range keep {
		allowed[strings.TrimSpace(username)] = true
	}
	rows, err := s.db.Query(`SELECT username FROM node_users WHERE node_id = ?`, nodeID)
	if err != nil {
		return err
	}
	var remove []string
	for rows.Next() {
		var username string
		if err := rows.Scan(&username); err != nil {
			rows.Close()
			return err
		}
		if !allowed[username] {
			remove = append(remove, username)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, username := range remove {
		if _, err := s.db.Exec(`DELETE FROM node_users WHERE node_id = ? AND username = ?`, nodeID, username); err != nil {
			return err
		}
	}
	return nil
}

// ---------- config history ----------

type ConfigVersion struct {
	ID           int64
	TS           string
	Actor        string
	Action       string
	ConfigJSON   string
	PreviousJSON string
	Summary      string
}

func (s *Store) AddConfigVersion(actor, action, previous, current, summary string) error {
	_, err := s.db.Exec(`INSERT INTO config_versions(ts, actor, action, config_json, previous_json, summary)
		VALUES(?,?,?,?,?,?)`,
		time.Now().UTC().Format(timeLayout), actor, action, current, previous, summary)
	return err
}

func (s *Store) ListConfigVersions(limit int) ([]ConfigVersion, error) {
	if limit <= 0 || limit > 500 {
		limit = 30
	}
	rows, err := s.db.Query(`SELECT id, ts, actor, action, config_json, previous_json, summary
		FROM config_versions ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConfigVersion
	for rows.Next() {
		var v ConfigVersion
		if err := rows.Scan(&v.ID, &v.TS, &v.Actor, &v.Action, &v.ConfigJSON, &v.PreviousJSON, &v.Summary); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) ConfigVersionByID(id int64) (*ConfigVersion, error) {
	var v ConfigVersion
	err := s.db.QueryRow(`SELECT id, ts, actor, action, config_json, previous_json, summary
		FROM config_versions WHERE id = ?`, id).
		Scan(&v.ID, &v.TS, &v.Actor, &v.Action, &v.ConfigJSON, &v.PreviousJSON, &v.Summary)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (s *Store) PruneConfigVersions(keep int) error {
	if keep <= 0 {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM config_versions WHERE id NOT IN (
		SELECT id FROM config_versions ORDER BY id DESC LIMIT ?)`, keep)
	return err
}

// ---------- traffic ----------

type TrafficPoint struct {
	Username string
	TS       int64
	Down     int64
	Up       int64
}

func (s *Store) AddTraffic(points []TrafficPoint) error {
	if len(points) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO traffic(username, ts, down, up) VALUES(?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, p := range points {
		if _, err := stmt.Exec(p.Username, p.TS, p.Down, p.Up); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) TrafficSeries(since int64) ([]TrafficPoint, error) {
	rows, err := s.db.Query(`SELECT username, ts, down, up FROM traffic WHERE ts >= ? ORDER BY ts`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrafficPoint
	for rows.Next() {
		var p TrafficPoint
		if err := rows.Scan(&p.Username, &p.TS, &p.Down, &p.Up); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) PruneTraffic(before int64) error {
	_, err := s.db.Exec(`DELETE FROM traffic WHERE ts < ?`, before)
	return err
}

// PruneLoginAttempts removes old failed-login rows so the table stays bounded.
func (s *Store) PruneLoginAttempts(before int64) error {
	_, err := s.db.Exec(`DELETE FROM login_attempts WHERE ts < ?`, before)
	return err
}

// PruneAudit trims the audit log older than the given RFC3339 timestamp.
func (s *Store) PruneAudit(before string) error {
	_, err := s.db.Exec(`DELETE FROM audit WHERE ts < ?`, before)
	return err
}

// ---------- subscription guard ----------

// RecordSubAccess stores a hashed source address of a subscription fetch.
// The panel never keeps plain client IPs for this feature.
func (s *Store) RecordSubAccess(userID int64, ipHash string, at time.Time) error {
	_, err := s.db.Exec(`INSERT INTO sub_access(user_id, ip_hash, seen_at) VALUES(?,?,?)`,
		userID, ipHash, at.UTC().Format(time.RFC3339))
	return err
}

// CountSubAccessByUser returns the number of distinct hashed sources per user
// since the given time.
func (s *Store) CountSubAccessByUser(since time.Time) (map[int64]int, error) {
	rows, err := s.db.Query(`SELECT user_id, COUNT(DISTINCT ip_hash) FROM sub_access
		WHERE seen_at >= ? GROUP BY user_id`, since.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]int)
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// CountSubAccessForUser counts distinct hashed sources for one user.
func (s *Store) CountSubAccessForUser(userID int64, since time.Time) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(DISTINCT ip_hash) FROM sub_access
		WHERE user_id = ? AND seen_at >= ?`, userID, since.UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}

// PruneSubAccess removes subscription source rows older than the retention.
func (s *Store) PruneSubAccess(before time.Time) error {
	_, err := s.db.Exec(`DELETE FROM sub_access WHERE seen_at < ?`, before.UTC().Format(time.RFC3339))
	return err
}

// GuardState tracks a guard-driven suspension separately from the user's
// enabled flag so a manual enable/disable never fights the automatic unban.
type GuardState struct {
	UserID          int64
	SuspendedUntil  string
	BaselineEnabled bool
	Reason          string
	CreatedAt       string
}

const guardStateColumns = `user_id, suspended_until, baseline_enabled, reason, created_at`

func (s *Store) SaveGuardState(st GuardState) error {
	_, err := s.db.Exec(`INSERT INTO guard_state(user_id, suspended_until, baseline_enabled, reason, created_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET
			suspended_until = excluded.suspended_until,
			baseline_enabled = excluded.baseline_enabled,
			reason = excluded.reason`,
		st.UserID, st.SuspendedUntil, boolInt(st.BaselineEnabled), st.Reason, st.CreatedAt)
	return err
}

func (s *Store) GuardStateByUser(userID int64) (*GuardState, error) {
	var st GuardState
	var baseline int
	err := s.db.QueryRow(`SELECT `+guardStateColumns+` FROM guard_state WHERE user_id = ?`, userID).
		Scan(&st.UserID, &st.SuspendedUntil, &baseline, &st.Reason, &st.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	st.BaselineEnabled = baseline != 0
	return &st, nil
}

func (s *Store) ListGuardStates() ([]GuardState, error) {
	rows, err := s.db.Query(`SELECT ` + guardStateColumns + ` FROM guard_state ORDER BY user_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GuardState
	for rows.Next() {
		var st GuardState
		var baseline int
		if err := rows.Scan(&st.UserID, &st.SuspendedUntil, &baseline, &st.Reason, &st.CreatedAt); err != nil {
			return nil, err
		}
		st.BaselineEnabled = baseline != 0
		out = append(out, st)
	}
	return out, rows.Err()
}

func (s *Store) DeleteGuardState(userID int64) error {
	_, err := s.db.Exec(`DELETE FROM guard_state WHERE user_id = ?`, userID)
	return err
}

// ---------- sessions ----------

type Session struct {
	TokenHash string
	AdminID   int64
	CSRF      string
	CreatedAt int64
	ExpiresAt int64
	IP        string
	UA        string
}

func (s *Store) CreateSession(sess *Session) error {
	_, err := s.db.Exec(`INSERT INTO sessions(token_hash, admin_id, csrf, created_at, expires_at, ip, ua)
		VALUES(?,?,?,?,?,?,?)`, sess.TokenHash, sess.AdminID, sess.CSRF, sess.CreatedAt, sess.ExpiresAt, sess.IP, sess.UA)
	return err
}

func (s *Store) SessionByHash(hash string) (*Session, error) {
	var sess Session
	err := s.db.QueryRow(`SELECT token_hash, admin_id, csrf, created_at, expires_at, ip, ua FROM sessions WHERE token_hash = ?`, hash).
		Scan(&sess.TokenHash, &sess.AdminID, &sess.CSRF, &sess.CreatedAt, &sess.ExpiresAt, &sess.IP, &sess.UA)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sess, nil
}

func (s *Store) DeleteSession(hash string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, hash)
	return err
}

func (s *Store) DeleteAdminSessions(adminID int64, exceptHash string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE admin_id = ? AND token_hash <> ?`, adminID, exceptHash)
	return err
}

func (s *Store) DeleteExpiredSessions(now int64) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, now)
	return err
}

// ---------- audit / login attempts ----------

type AuditEntry struct {
	ID      int64
	TS      string
	Actor   string
	Action  string
	Details string
	IP      string
}

func (s *Store) Audit(actor, action, details, ip string) error {
	_, err := s.db.Exec(`INSERT INTO audit(ts, actor, action, details, ip) VALUES(?,?,?,?,?)`,
		time.Now().UTC().Format(timeLayout), actor, action, details, ip)
	return err
}

func (s *Store) RecentAudit(limit int) ([]AuditEntry, error) {
	rows, err := s.db.Query(`SELECT id, ts, actor, action, details, ip FROM audit ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.TS, &e.Actor, &e.Action, &e.Details, &e.IP); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) AddLoginAttempt(ip string) error {
	_, err := s.db.Exec(`INSERT INTO login_attempts(ip, ts) VALUES(?, ?)`, ip, time.Now().Unix())
	return err
}

func (s *Store) CountLoginAttempts(ip string, since int64) (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM login_attempts WHERE ip = ? AND ts >= ?`, ip, since).Scan(&n)
	return n, err
}

func (s *Store) ClearLoginAttempts(ip string) error {
	_, err := s.db.Exec(`DELETE FROM login_attempts WHERE ip = ?`, ip)
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
