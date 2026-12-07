package web

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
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

// desiredNodeRevision hashes the exact snapshot the panel wants a node to
// apply. Passwords are included (a rotated credential is a new revision), the
// user list is sorted for determinism and the network section mirrors what the
// agent will write into the mita config.
func desiredNodeRevision(users []nodeapi.User, network *nodeapi.Network) string {
	cp := append([]nodeapi.User(nil), users...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Name < cp[j].Name })
	payload, _ := json.Marshal(struct {
		Users   []nodeapi.User
		Network *nodeapi.Network
	}{cp, network})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])[:32]
}

// nodeStatusFromHealth maps an agent response to the panel status.
//
//	online   — the agent confirms mita is serving
//	degraded — the agent is reachable but mita is stopped or unknown
//	offline  — the agent cannot be reached at all
func nodeStatusFromHealth(h nodeapi.Health, err error) string {
	if err != nil {
		return "offline"
	}
	if h.OK {
		return "online"
	}
	return "degraded"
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
	revision := desiredNodeRevision(users, network)
	_ = s.st.SetNodeDesiredRevision(node.ID, revision)
	result, err := s.nodes.Sync(ctx, node, users, network, revision)
	now := time.Now().UTC().Format(time.RFC3339)
	if err != nil {
		_ = s.st.SetNodeStatus(node.ID, "offline", err.Error(), now, "")
		s.notifyNodeStatus(node.Name, node.Status, "offline", err.Error())
		return err
	}
	if !result.OK {
		msg := result.Error
		if msg == "" {
			state := strings.TrimSpace(result.Status)
			if state == "" {
				state = "unknown"
			}
			msg = fmt.Sprintf("mita state after sync is %s", state)
		}
		_ = s.st.SetNodeStatus(node.ID, "degraded", msg, now, "")
		s.notifyNodeStatus(node.Name, node.Status, "degraded", msg)
		return fmt.Errorf("%s", msg)
	}
	applied := result.Revision
	if applied == "" {
		applied = revision
	}
	_ = s.st.SetNodeAppliedRevision(node.ID, applied)
	_ = s.st.SetNodeStatus(node.ID, "online", "", now, now)
	s.notifyNodeStatus(node.Name, node.Status, "online", "")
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
		status := nodeStatusFromHealth(health, err)
		msg := ""
		if err != nil {
			msg = err.Error()
		} else if !health.OK {
			msg = health.Error
			if msg == "" {
				state := strings.TrimSpace(health.Status)
				if state == "" {
					state = "unknown"
				}
				msg = fmt.Sprintf("mita state is %s", state)
			}
		}
		_ = s.st.SetNodeStatus(id, status, msg, now, "")
		s.notifyNodeStatus(node.Name, node.Status, status, msg)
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
		// A wave is already running; make sure it runs once more so the
		// latest change is delivered instead of being dropped.
		s.nodeSyncPending.Store(true)
		return
	}
	go func() {
		defer s.nodeMu.Unlock()
		for {
			s.nodeSyncPending.Store(false)
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			nodes, err := s.st.ListNodes()
			if err == nil {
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
			}
			cancel()
			if !s.nodeSyncPending.Load() {
				return
			}
		}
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
