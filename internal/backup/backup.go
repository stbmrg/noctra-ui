// Package backup creates and restores encrypted Noctra UI configuration
// backups without touching TLS material.
package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/scrypt"

	"github.com/stbmrg/noctra-ui/internal/store"
)

const (
	DefaultRoot = "/var/backups/noctra-ui"

	TypeManual    = "manual"
	TypeScheduled = "scheduled"
	TypePreUpdate = "pre-update"
	TypeUpload    = "upload"

	ScheduleOff     = "off"
	ScheduleDaily   = "daily"
	Schedule3Days   = "3days"
	ScheduleWeekly  = "weekly"
	ScheduleMonthly = "monthly"

	backupSuffix = ".ncbak"
	backupMagic  = "NUIBAK1"
)

var typeDirs = map[string]string{
	TypeManual:    "manual",
	TypeScheduled: "scheduled",
	TypePreUpdate: "pre-update",
	TypeUpload:    "upload",
}

type Manifest struct {
	Format         string   `json:"format"`
	AppVersion     string   `json:"app_version"`
	CreatedAt      string   `json:"created_at"`
	Type           string   `json:"type"`
	Includes       []string `json:"includes"`
	DatabaseSHA256 string   `json:"database_sha256"`
}

type FileInfo struct {
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"created_at"`
}

type Manager struct {
	Root    string
	DataDir string
	Version string
	Now     func() time.Time
}

func NewManager(root, dataDir, version string) *Manager {
	if strings.TrimSpace(root) == "" {
		root = DefaultRoot
	}
	return &Manager{Root: root, DataDir: dataDir, Version: version, Now: time.Now}
}

func (m *Manager) dir(kind string) string {
	sub, ok := typeDirs[kind]
	if !ok {
		sub = "manual"
	}
	return filepath.Join(m.Root, sub)
}

func (m *Manager) ensureDirs() error {
	for _, kind := range []string{TypeManual, TypeScheduled, TypePreUpdate, TypeUpload} {
		dir := m.dir(kind)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) List(kind string) ([]FileInfo, error) {
	dir := m.dir(kind)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]FileInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), backupSuffix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, FileInfo{
			Name: entry.Name(), Type: kind, Path: filepath.Join(dir, entry.Name()),
			Size: info.Size(), CreatedAt: info.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func validKind(kind string) bool {
	_, ok := typeDirs[kind]
	return ok && kind != TypeUpload
}

func validName(name string) bool {
	return name != "" && filepath.Base(name) == name && strings.HasSuffix(name, backupSuffix)
}

func (m *Manager) Path(kind, name string) (string, error) {
	if !validKind(kind) || !validName(name) {
		return "", fmt.Errorf("invalid backup name")
	}
	return filepath.Join(m.dir(kind), name), nil
}

func (m *Manager) Remove(kind, name string) error {
	path, err := m.Path(kind, name)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (m *Manager) Prune(kind string, keep int) error {
	if keep <= 0 {
		return nil
	}
	files, err := m.List(kind)
	if err != nil {
		return err
	}
	for i := keep; i < len(files); i++ {
		_ = os.Remove(files[i].Path)
	}
	return nil
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeTarGz(dst, root, manifestPath string) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"panel.db", "secret.key", "manifest.json"} {
		path := filepath.Join(root, name)
		if name == "manifest.json" {
			path = manifestPath
		}
		info, err := os.Stat(path)
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = out.Close()
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = out.Close()
			return err
		}
		hdr.Name = name
		if err := tw.WriteHeader(hdr); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = out.Close()
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = out.Close()
			return err
		}
		_, err = io.Copy(tw, f)
		_ = f.Close()
		if err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = out.Close()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		_ = out.Close()
		return err
	}
	if err := gz.Close(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func encryptFile(src, dst, password string) error {
	plain, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	key, err := scrypt.Key([]byte(password), salt, 1<<15, 8, 1, 32)
	if err != nil {
		return err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	header := append([]byte(backupMagic), salt...)
	header = append(header, nonce...)
	body := gcm.Seal(nil, nonce, plain, nil)
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := out.Write(header); err != nil {
		_ = out.Close()
		return err
	}
	if _, err := out.Write(body); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func (m *Manager) Create(st *store.Store, secretKey []byte, password, kind string) (FileInfo, error) {
	if !validKind(kind) {
		return FileInfo{}, fmt.Errorf("invalid backup type")
	}
	if strings.TrimSpace(password) == "" {
		return FileInfo{}, fmt.Errorf("backup password is required")
	}
	if err := m.ensureDirs(); err != nil {
		return FileInfo{}, err
	}
	tmp, err := os.MkdirTemp(m.Root, ".create-*")
	if err != nil {
		return FileInfo{}, err
	}
	defer os.RemoveAll(tmp)
	dbPath := filepath.Join(tmp, "panel.db")
	if err := st.Snapshot(dbPath); err != nil {
		return FileInfo{}, fmt.Errorf("snapshot database: %w", err)
	}
	snap, err := store.Open(dbPath)
	if err != nil {
		return FileInfo{}, fmt.Errorf("open snapshot: %w", err)
	}
	if err := snap.ClearRuntimeData(); err != nil {
		_ = snap.Close()
		return FileInfo{}, fmt.Errorf("clear runtime data: %w", err)
	}
	if err := snap.Close(); err != nil {
		return FileInfo{}, err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(dbPath + suffix)
	}
	keyPath := filepath.Join(tmp, "secret.key")
	if err := copyFile(filepath.Join(m.DataDir, "secret.key"), keyPath, 0o600); err != nil {
		return FileInfo{}, fmt.Errorf("copy secret key: %w", err)
	}
	dbSum, err := fileSHA256(dbPath)
	if err != nil {
		return FileInfo{}, err
	}
	now := m.now()
	manifest := Manifest{
		Format:         "noctra-ui-backup-v1",
		AppVersion:     m.Version,
		CreatedAt:      now.UTC().Format(time.RFC3339),
		Type:           kind,
		Includes:       []string{"panel.db", "secret.key"},
		DatabaseSHA256: dbSum,
	}
	mb, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return FileInfo{}, err
	}
	manifestPath := filepath.Join(tmp, "manifest.json")
	if err := os.WriteFile(manifestPath, mb, 0o600); err != nil {
		return FileInfo{}, err
	}
	tarPath := filepath.Join(tmp, "backup.tar.gz")
	if err := writeTarGz(tarPath, tmp, manifestPath); err != nil {
		return FileInfo{}, err
	}
	name := fmt.Sprintf("noctra-%s-%s%s", kind, now.Format("20060102-150405"), backupSuffix)
	dst := filepath.Join(m.dir(kind), name)
	if err := encryptFile(tarPath, dst, password); err != nil {
		return FileInfo{}, err
	}
	info, err := os.Stat(dst)
	if err != nil {
		return FileInfo{}, err
	}
	return FileInfo{Name: name, Type: kind, Path: dst, Size: info.Size(), CreatedAt: info.ModTime()}, nil
}

func decryptFile(src, password string) ([]byte, error) {
	raw, err := os.ReadFile(src)
	if err != nil {
		return nil, err
	}
	if len(raw) < len(backupMagic)+16+12 {
		return nil, fmt.Errorf("backup file is corrupted")
	}
	if string(raw[:len(backupMagic)]) != backupMagic {
		return nil, fmt.Errorf("unsupported backup format")
	}
	salt := raw[len(backupMagic) : len(backupMagic)+16]
	nonce := raw[len(backupMagic)+16 : len(backupMagic)+28]
	body := raw[len(backupMagic)+28:]
	key, err := scrypt.Key([]byte(password), salt, 1<<15, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, nonce, body, nil)
	if err != nil {
		return nil, fmt.Errorf("wrong backup password or corrupted file")
	}
	return plain, nil
}

func extractArchive(src, password, dest string) (*Manifest, error) {
	plain, err := decryptFile(src, password)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		return nil, fmt.Errorf("open backup archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var manifest Manifest
	seen := map[string]bool{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := filepath.Base(filepath.Clean(hdr.Name))
		if name != "panel.db" && name != "secret.key" && name != "manifest.json" {
			continue
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate file in backup: %s", name)
		}
		seen[name] = true
		if hdr.Size <= 0 || hdr.Size > 256<<20 {
			return nil, fmt.Errorf("invalid file size in backup: %s", name)
		}
		path := filepath.Join(dest, name)
		mode := os.FileMode(0o600)
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return nil, err
		}
		if _, err := io.CopyN(out, tr, hdr.Size); err != nil {
			_ = out.Close()
			return nil, err
		}
		if err := out.Close(); err != nil {
			return nil, err
		}
		if name == "manifest.json" {
			b, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			if err := json.Unmarshal(b, &manifest); err != nil {
				return nil, fmt.Errorf("invalid manifest: %w", err)
			}
		}
	}
	if !seen["panel.db"] || !seen["secret.key"] || !seen["manifest.json"] {
		return nil, fmt.Errorf("backup is incomplete")
	}
	if manifest.Format != "noctra-ui-backup-v1" {
		return nil, fmt.Errorf("unsupported backup version")
	}
	sum, err := fileSHA256(filepath.Join(dest, "panel.db"))
	if err != nil {
		return nil, err
	}
	if sum != manifest.DatabaseSHA256 {
		return nil, fmt.Errorf("database checksum mismatch")
	}
	return &manifest, nil
}

func (m *Manager) InspectArchive(src, password string) (*Manifest, error) {
	tmp, err := os.MkdirTemp(m.Root, ".inspect-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	return extractArchive(src, password, tmp)
}

func (m *Manager) RestoreArchive(src, password, baseURL, publicHost string) (*Manifest, error) {
	if err := m.ensureDirs(); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(m.DataDir, ".restore-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	manifest, err := extractArchive(src, password, tmp)
	if err != nil {
		return nil, err
	}
	dbPath := filepath.Join(tmp, "panel.db")
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("open restored database: %w", err)
	}
	if err := st.Migrate(); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("migrate restored database: %w", err)
	}
	if baseURL != "" {
		_ = st.SetSetting("panel_base_url", strings.TrimRight(baseURL, "/"))
	}
	if publicHost != "" {
		_ = st.SetSetting("public_host", publicHost)
	}
	_ = st.SetSetting("restore_needs_apply", "1")
	if err := st.Close(); err != nil {
		return nil, err
	}
	// Keep a raw root-only copy of the previous data for emergency rollback.
	pre := filepath.Join(m.Root, "pre-restore")
	if err := os.MkdirAll(pre, 0o700); err != nil {
		return nil, err
	}
	_ = copyFile(filepath.Join(m.DataDir, "panel.db"), filepath.Join(pre, "panel.db"), 0o600)
	_ = copyFile(filepath.Join(m.DataDir, "secret.key"), filepath.Join(pre, "secret.key"), 0o600)
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(filepath.Join(m.DataDir, "panel.db"+suffix))
	}
	if err := os.Rename(dbPath, filepath.Join(m.DataDir, "panel.db")); err != nil {
		return nil, fmt.Errorf("install restored database: %w", err)
	}
	if err := os.Chmod(filepath.Join(m.DataDir, "panel.db"), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(filepath.Join(tmp, "secret.key"), filepath.Join(m.DataDir, "secret.key")); err != nil {
		return nil, fmt.Errorf("install restored secret key: %w", err)
	}
	if err := os.Chmod(filepath.Join(m.DataDir, "secret.key"), 0o600); err != nil {
		return nil, err
	}
	return manifest, nil
}

type RestoreOptions struct {
	Archive       string
	PasswordFile  string
	BaseURL       string
	PublicHost    string
	DataDir       string
	Root          string
	StopService   bool
	DeleteArchive bool
}

func hostFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Hostname()
}

func RestoreWithService(opts RestoreOptions) (*Manifest, error) {
	if opts.DataDir == "" {
		opts.DataDir = "/etc/noctra-ui"
	}
	if opts.Root == "" {
		opts.Root = DefaultRoot
	}
	passwordBytes, err := os.ReadFile(opts.PasswordFile)
	if err != nil {
		return nil, fmt.Errorf("read backup password: %w", err)
	}
	password := strings.TrimSpace(string(passwordBytes))
	if password == "" {
		return nil, fmt.Errorf("empty backup password")
	}
	if opts.PublicHost == "" {
		opts.PublicHost = hostFromURL(opts.BaseURL)
	}
	stopped := false
	if opts.StopService {
		if err := exec.Command("systemctl", "stop", "noctra-ui").Run(); err != nil {
			return nil, fmt.Errorf("stop noctra-ui: %w", err)
		}
		stopped = true
	}
	m := NewManager(opts.Root, opts.DataDir, "")
	manifest, err := m.RestoreArchive(opts.Archive, password, opts.BaseURL, opts.PublicHost)
	if err != nil {
		_ = os.Remove(opts.PasswordFile)
		if stopped {
			_ = exec.Command("systemctl", "start", "noctra-ui").Run()
		}
		return nil, err
	}
	if stopped {
		if err := exec.Command("systemctl", "start", "noctra-ui").Run(); err != nil {
			return manifest, fmt.Errorf("backup installed, start noctra-ui: %w", err)
		}
	}
	if opts.DeleteArchive {
		_ = os.Remove(opts.Archive)
	}
	_ = os.Remove(opts.PasswordFile)
	return manifest, nil
}

func RunRestoreCLI(args []string) error {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	archive := fs.String("file", "", "encrypted backup file")
	passwordFile := fs.String("password-file", "", "file containing the backup password")
	baseURL := fs.String("base-url", "", "new panel base URL")
	publicHost := fs.String("public-host", "", "new public host")
	dataDir := fs.String("data-dir", "/etc/noctra-ui", "panel data directory")
	root := fs.String("root", DefaultRoot, "backup storage directory")
	deleteArchive := fs.Bool("delete-archive", false, "delete uploaded archive after restore")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *archive == "" || *passwordFile == "" {
		return fmt.Errorf("--file and --password-file are required")
	}
	manifest, err := RestoreWithService(RestoreOptions{
		Archive: *archive, PasswordFile: *passwordFile, BaseURL: *baseURL,
		PublicHost: *publicHost, DataDir: *dataDir, Root: *root,
		StopService: true, DeleteArchive: *deleteArchive,
	})
	if err != nil {
		return err
	}
	fmt.Printf("restored backup from %s (version %s)\n", manifest.CreatedAt, manifest.AppVersion)
	return nil
}
