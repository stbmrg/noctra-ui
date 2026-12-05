package mita

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// Mock emulates mita for UI development (`--demo`).
type Mock struct {
	mu      sync.Mutex
	running bool
	cfg     ServerConfig
}

func NewMock() *Mock {
	m := &Mock{running: true}
	m.cfg = ServerConfig{
		PortBindings: []PortBinding{
			{Port: 42242, Protocol: "TCP"},
			{PortRange: "20200-20210", Protocol: "UDP"},
		},
		Users: []User{
			{Name: "stas", Password: "demo-password-1"},
			{Name: "mama", Password: "demo-password-2", Quotas: []Quota{{Days: 30, Megabytes: 102400}}},
			{Name: "test", Password: "demo-password-3"},
		},
		LoggingLevel: "INFO",
		MTU:          1400,
		DNS:          &DNS{DualStack: "PREFER_IPv4"},
		AdvancedSettings: &AdvancedSettings{
			UserHintIsMandatory:    true,
			MetricsLoggingInterval: "10m",
			TCPIdleTimeout:         "15m",
		},
	}
	return m
}

func (m *Mock) Available() bool { return true }

func (m *Mock) Version(ctx context.Context) (string, error) { return "mita 3.40.0 (demo)", nil }

func (m *Mock) Status(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return "RUNNING", nil
	}
	return "IDLE", nil
}

func (m *Mock) SystemdActive(ctx context.Context) (string, error) { return "active", nil }

func (m *Mock) DescribeConfig(ctx context.Context) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return json.MarshalIndent(m.cfg, "", "  ")
}

func (m *Mock) GetUsers(ctx context.Context) ([]UserUsage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]UserUsage, 0, len(m.cfg.Users))
	for i, u := range m.cfg.Users {
		out = append(out, UserUsage{
			Username: u.Name, LastActive: time.Now().Add(-time.Duration(i*7) * time.Minute).Format(time.RFC3339),
			Down1d: int64(1.2e9) + int64(i)*2.4e8, Up1d: int64(8.1e7) + int64(i)*1.1e7,
			Down7d: int64(6.4e9) + int64(i)*1.1e9, Up7d: int64(4.2e8) + int64(i)*6.0e7,
			Down30d: int64(2.1e10) + int64(i)*3.3e9, Up30d: int64(1.3e9) + int64(i)*2.0e8,
		})
	}
	return out, nil
}

func (m *Mock) GetQuotas(ctx context.Context) ([]QuotaUsage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []QuotaUsage
	for _, u := range m.cfg.Users {
		for _, q := range u.Quotas {
			out = append(out, QuotaUsage{Username: u.Name, Days: int(q.Days), Limit: int64(q.Megabytes) * 1024 * 1024, Usage: int64(q.Megabytes) * 1024 * 1024 / 3})
		}
	}
	return out, nil
}

func (m *Mock) GetConnections(ctx context.Context) ([]Connection, error) {
	return []Connection{
		{SessionID: "3078661580", Protocol: "TCP", Local: "0.0.0.0:42242", Remote: "203.0.113.44:51234", State: "ESTABLISHED", RecvQ: "0+0", SendQ: "0+0", LastRecv: "0s (31)", LastSend: "0s (28)"},
		{SessionID: "3408448183", Protocol: "UDP", Local: "0.0.0.0:20200", Remote: "198.51.100.7:40404", State: "ESTABLISHED", RecvQ: "0+0", SendQ: "0+0", LastRecv: "3s (22)", LastSend: "3s (21)"},
	}, nil
}

func (m *Mock) GetMetrics(ctx context.Context) (string, error) {
	return `{"connections":{"ActiveOpens":130,"CurrEstablished":2,"MaxConn":35,"PassiveOpens":0},"cipher - client":{"DirectDecrypt":64540,"FailedDirectDecrypt":0}}`, nil
}

func (m *Mock) ReplaceConfig(ctx context.Context, data []byte) error {
	var c ServerConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return err
	}
	m.mu.Lock()
	m.cfg = c
	m.mu.Unlock()
	return nil
}

func (m *Mock) ApplyConfig(ctx context.Context, data []byte) error {
	var patch ServerConfig
	if err := json.Unmarshal(data, &patch); err != nil {
		return err
	}
	m.mu.Lock()
	if len(patch.PortBindings) > 0 {
		m.cfg.PortBindings = patch.PortBindings
	}
	m.mu.Unlock()
	return nil
}

func (m *Mock) Reload(ctx context.Context) error { return nil }

func (m *Mock) Start(ctx context.Context) error {
	m.mu.Lock()
	m.running = true
	m.mu.Unlock()
	return nil
}

func (m *Mock) Stop(ctx context.Context) error {
	m.mu.Lock()
	m.running = false
	m.mu.Unlock()
	return nil
}

func (m *Mock) SystemctlStart(ctx context.Context) error { return m.Start(ctx) }

func (m *Mock) CheckUpdate(ctx context.Context) (string, error) {
	return fmt.Sprintf("mita %s is up to date (demo)", "3.40.0"), nil
}
