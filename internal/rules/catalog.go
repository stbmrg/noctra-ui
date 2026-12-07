// Package rules contains the small, auditable catalog of client rule sets used
// by subscription profiles. Only sources whose license permits mirroring are
// downloaded by Noctra UI; other sources are linked directly.
package rules

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Source struct {
	Key     string
	NameRU  string
	NameEN  string
	License string
	Mirror  bool
	URLs    map[string]string
}

// Sources is deliberately small. MetaCubeX geoip is GPL-3.0 and is therefore
// referenced by URL but never copied into the panel mirror. itdoginfo data has
// no declared license and is not present here.
var Sources = []Source{
	{
		Key: "ru-domains", NameRU: "Российские домены", NameEN: "Russian domains",
		License: "MIT", Mirror: true,
		URLs: map[string]string{
			"mrs": "https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geosite/release/mihomo/category-ru.mrs",
			"srs": "https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geosite/release/sing-box/category-ru.srs",
		},
	},
	{
		Key: "ru-whitelist", NameRU: "Белый список РФ", NameEN: "Russian whitelist",
		License: "MIT", Mirror: true,
		URLs: map[string]string{
			"mrs": "https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geosite/release/mihomo/whitelist.mrs",
			"srs": "https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geosite/release/sing-box/whitelist.srs",
		},
	},
	{
		Key: "ru-ip", NameRU: "Российские IP", NameEN: "Russian IPs",
		License: "GPL-3.0 (external only)", Mirror: false,
		URLs: map[string]string{
			"mrs": "https://github.com/MetaCubeX/meta-rules-dat/raw/meta/geo/geoip/ru.mrs",
		},
	},
}

func SourceByKey(key string) (Source, bool) {
	for _, source := range Sources {
		if source.Key == key {
			return source, true
		}
	}
	return Source{}, false
}

type Manager struct {
	root      string
	client    *http.Client
	mu        sync.Mutex
	lastSync  time.Time
	lastError string
}

func NewManager(dataDir string) *Manager {
	return &Manager{
		root:   filepath.Join(dataDir, "rules"),
		client: &http.Client{Timeout: 45 * time.Second},
	}
}

func (m *Manager) Root() string { return m.root }

func (m *Manager) Path(key, ext string) string {
	return filepath.Join(m.root, key+"."+strings.TrimPrefix(ext, "."))
}

func (m *Manager) Has(key, ext string) bool {
	info, err := os.Stat(m.Path(key, ext))
	return err == nil && info.Size() >= 32
}

// URL returns the panel mirror URL when the file is present, otherwise the
// upstream URL. The caller supplies the public rules base URL.
func (m *Manager) URL(key, ext, base string) string {
	if source, ok := SourceByKey(key); ok {
		if source.Mirror && m.Has(key, ext) {
			return strings.TrimRight(base, "/") + "/" + key + "." + ext
		}
		return source.URLs[ext]
	}
	return ""
}

func (m *Manager) SyncIfDue(ctx context.Context) {
	m.mu.Lock()
	if !m.lastSync.IsZero() && time.Since(m.lastSync) < 12*time.Hour {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	_ = m.Sync(ctx)
}

func (m *Manager) Sync(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := os.MkdirAll(m.root, 0o750); err != nil {
		return err
	}
	var errs []error
	for _, source := range Sources {
		if !source.Mirror {
			continue
		}
		for ext, url := range source.URLs {
			if err := m.fetchAndStore(ctx, source.Key, ext, url); err != nil {
				errs = append(errs, fmt.Errorf("%s.%s: %w", source.Key, ext, err))
			}
		}
	}
	m.lastSync = time.Now()
	if len(errs) > 0 {
		m.lastError = errs[0].Error()
		return errors.Join(errs...)
	}
	m.lastError = ""
	return nil
}

func (m *Manager) fetchAndStore(ctx context.Context, key, ext, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Noctra-UI rules mirror")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 20*1024*1024+1))
	if err != nil {
		return err
	}
	if len(body) < 32 || len(body) > 20*1024*1024 {
		return fmt.Errorf("unexpected size %d", len(body))
	}
	if !validPayload(ext, body) {
		return fmt.Errorf("invalid %s payload", ext)
	}
	old, _ := os.Stat(m.Path(key, ext))
	if old != nil && old.Size() > 64 && int64(len(body))*2 < old.Size() {
		return fmt.Errorf("size dropped from %d to %d; keeping previous version", old.Size(), len(body))
	}
	tmp, err := os.CreateTemp(m.root, key+"-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, m.Path(key, ext)); err != nil {
		return err
	}
	sum := sha256.Sum256(body)
	_ = os.WriteFile(m.Path(key, ext)+".sha256", []byte(hex.EncodeToString(sum[:])+"\n"), 0o640)
	return nil
}

func validPayload(ext string, body []byte) bool {
	switch strings.TrimPrefix(ext, ".") {
	case "srs":
		return len(body) >= 4 && string(body[:3]) == "SRS"
	case "mrs":
		return len(body) >= 4 && body[0] == 0x28 && body[1] == 0xb5 && body[2] == 0x2f && body[3] == 0xfd
	default:
		return false
	}
}
