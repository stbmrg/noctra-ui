package nodes

import (
	"context"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/store"
)

// Manager owns the panel encryption key and builds a separate client for each
// node. It never shares a token or TLS pin between nodes.
type Manager struct {
	st  *store.Store
	key []byte
}

func NewManager(st *store.Store, key []byte) *Manager {
	return &Manager{st: st, key: key}
}

func (m *Manager) client(n *store.Node) (*Client, error) {
	token, err := cryptox.Decrypt(m.key, n.TokenEnc)
	if err != nil {
		return nil, err
	}
	return NewClient(n, token)
}

func (m *Manager) Check(ctx context.Context, n *store.Node) (nodeapi.Health, error) {
	c, err := m.client(n)
	if err != nil {
		return nodeapi.Health{}, err
	}
	return c.Health(ctx)
}

func (m *Manager) Sync(ctx context.Context, n *store.Node, users []nodeapi.User, network *nodeapi.Network, revision string) (nodeapi.SyncResponse, error) {
	c, err := m.client(n)
	if err != nil {
		return nodeapi.SyncResponse{}, err
	}
	return c.Sync(ctx, users, network, revision)
}
