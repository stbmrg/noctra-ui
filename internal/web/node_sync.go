package web

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/nodeapi"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func nodeUserActive(u *store.User) bool {
	if u == nil || !u.Enabled {
		return false
	}
	if u.ExpiresAt == "" {
		return true
	}
	t, err := time.Parse("2006-01-02", u.ExpiresAt)
	if err != nil {
		return false
	}
	return !time.Now().After(t.Add(24 * time.Hour))
}

// ensureNodeUser returns a credential that belongs to exactly one node. If it
// is missing or cannot be decrypted, a new random password is generated.
func (s *Server) ensureNodeUser(nodeID int64, username string) (string, error) {
	if existing, err := s.st.NodeUserByUsername(nodeID, username); err == nil && existing != nil {
		if password, err := cryptox.Decrypt(s.key, existing.PasswordEnc); err == nil && password != "" {
			return password, nil
		}
	}
	password := cryptox.RandomPassword(28)
	enc, err := cryptox.Encrypt(s.key, password)
	if err != nil {
		return "", err
	}
	if err := s.st.SetNodeUser(nodeID, username, enc); err != nil {
		return "", err
	}
	return password, nil
}

// nodeUsers builds the user list for one node. Every node receives a distinct
// password for a given username; a compromised node cannot reuse a credential
// on another node.
func (s *Server) nodeAccessSet(node *store.Node) (map[string]bool, error) {
	if node.UserMode != "selected" {
		return nil, nil
	}
	names, err := s.st.ListNodeAccess(node.ID)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set, nil
}

func (s *Server) nodeAllowsUser(node *store.Node, username string) bool {
	if node.UserMode != "selected" {
		return true
	}
	names, err := s.st.ListNodeAccess(node.ID)
	if err != nil {
		return false
	}
	for _, name := range names {
		if name == username {
			return true
		}
	}
	return false
}

func (s *Server) nodeUsers(node *store.Node) ([]nodeapi.User, error) {
	users, err := s.st.ListUsers()
	if err != nil {
		return nil, err
	}
	access, err := s.nodeAccessSet(node)
	if err != nil {
		return nil, err
	}
	out := make([]nodeapi.User, 0, len(users))
	for _, u := range users {
		if !nodeUserActive(u) || (access != nil && !access[u.Username]) {
			continue
		}
		password, err := s.ensureNodeUser(node.ID, u.Username)
		if err != nil {
			return nil, fmt.Errorf("node credential for %s: %w", u.Username, err)
		}
		entry := nodeapi.User{
			Name: u.Username, Password: password,
			AllowPrivateIP: u.AllowPrivate, AllowLoopbackIP: u.AllowLoopback,
		}
		if u.QuotaDays > 0 && u.QuotaMB > 0 {
			entry.Quotas = []mita.Quota{{Days: int32(u.QuotaDays), Megabytes: int32(u.QuotaMB)}}
		}
		out = append(out, entry)
	}
	return out, nil
}

func nodeNetwork(node *store.Node) *nodeapi.Network {
	if node == nil || !node.NetworkConfigured {
		return nil
	}
	return &nodeapi.Network{
		PortBindings:   node.PortBindings,
		MTU:            node.MTU,
		TrafficPattern: node.TrafficPattern,
	}
}

func (s *Server) syncNode(ctx context.Context, node *store.Node) error {
	users, err := s.nodeUsers(node)
	if err != nil {
		return err
	}
	return s.syncNodeWithUsers(ctx, node, users, nodeNetwork(node))
}

func (s *Server) syncNodeWithUsers(ctx context.Context, node *store.Node, users []nodeapi.User, network *nodeapi.Network) error {
	if s.nodes == nil {
		return fmt.Errorf("node manager is unavailable")
	}
	result, err := s.nodes.Sync(ctx, node, users, network)
	now := time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		_ = s.st.SetNodeStatus(node.ID, "offline", err.Error(), now, "")
		return err
	}
	if !result.OK {
		msg := result.Error
		if msg == "" {
			msg = "node rejected the user list"
		}
		_ = s.st.SetNodeStatus(node.ID, "offline", msg, now, "")
		return fmt.Errorf("%s", msg)
	}
	_ = s.st.SetNodeStatus(node.ID, "online", "", now, now)
	return nil
}

func (s *Server) checkNodeAsync(id int64) {
	if s.nodes == nil {
		return
	}
	go func() {
		healthCtx, healthCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer healthCancel()
		node, err := s.st.NodeByID(id)
		if err != nil || node == nil {
			return
		}
		health, err := s.nodes.Check(healthCtx, node)
		now := time.Now().UTC().Format(time.RFC3339)
		if err != nil {
			_ = s.st.SetNodeStatus(id, "offline", err.Error(), now, "")
			return
		}
		status := "offline"
		if health.OK {
			status = "online"
		}
		_ = s.st.SetNodeStatus(id, status, health.Error, now, "")
		if health.OK {
			syncCtx, syncCancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer syncCancel()
			_ = s.syncNode(syncCtx, node)
		}
	}()
}

// syncNodesAsync sends the current user list to every enabled node. It is
// best-effort and serialised with a mutex so a burst of user edits does not
// create overlapping sync storms.
func (s *Server) syncNodesAsync() {
	if s.nodes == nil {
		return
	}
	if !s.nodeMu.TryLock() {
		return
	}
	go func() {
		defer s.nodeMu.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		nodes, err := s.st.ListNodes()
		if err != nil {
			return
		}
		var wg sync.WaitGroup
		for _, node := range nodes {
			if !node.Enabled {
				continue
			}
			wg.Add(1)
			go func(n *store.Node) {
				defer wg.Done()
				nctx, ncancel := context.WithTimeout(ctx, 45*time.Second)
				defer ncancel()
				_ = s.syncNode(nctx, n)
			}(node)
		}
		wg.Wait()
	}()
}

// revokeNode removes every user from the agent and stops mita. It is a
// deliberate destructive action for a node that must no longer serve clients.
func (s *Server) revokeNode(ctx context.Context, node *store.Node) error {
	if err := s.syncNodeWithUsers(ctx, node, nil, nil); err != nil {
		return err
	}
	// Remove the credentials too: if the node is enabled again, the next
	// sync must generate fresh passwords instead of reviving old client configs.
	return s.st.DeleteNodeUsers(node.ID)
}

// rotateNodeCredentials revokes all per-node passwords for a user. The next
// sync creates new credentials, so a local password reset also revokes access
// on managed nodes.
func (s *Server) rotateNodeCredentials(username string) {
	_ = s.st.DeleteNodeUsersByUsername(username)
}
