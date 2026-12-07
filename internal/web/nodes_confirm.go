package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

// nodeConfirmWindow is how long a network change stays unconfirmed before the
// panel automatically restores the previous configuration.
const nodeConfirmWindow = 10 * time.Minute

// nodeNetworkSnapshot is the rollback payload stored with a pending
// commit-confirm change.
type nodeNetworkSnapshot struct {
	PortBindings      []mita.PortBinding   `json:"port_bindings"`
	MTU               int32                `json:"mtu"`
	TrafficPattern    *mita.TrafficPattern `json:"traffic_pattern,omitempty"`
	NetworkConfigured bool                 `json:"network_configured"`
}

func networkSnapshot(n *store.Node) string {
	if n == nil {
		return ""
	}
	b, err := json.Marshal(nodeNetworkSnapshot{
		PortBindings:      n.PortBindings,
		MTU:               n.MTU,
		TrafficPattern:    n.TrafficPattern,
		NetworkConfigured: n.NetworkConfigured,
	})
	if err != nil {
		return ""
	}
	return string(b)
}

func restoreNetworkSnapshot(n *store.Node, raw string) bool {
	if n == nil || raw == "" {
		return false
	}
	var snap nodeNetworkSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return false
	}
	n.PortBindings = snap.PortBindings
	n.MTU = snap.MTU
	n.TrafficPattern = snap.TrafficPattern
	n.NetworkConfigured = snap.NetworkConfigured
	return true
}

// nodePendingConfirm reports whether a commit-confirm window is still open.
func nodePendingConfirm(n *store.Node) bool {
	if n == nil || n.PendingConfirmUntil == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, n.PendingConfirmUntil)
	return err == nil && time.Now().Before(t)
}

// nodeRevisionDrift reports whether the applied snapshot differs from the
// snapshot the panel wants on the node.
func nodeRevisionDrift(n *store.Node) bool {
	if n == nil || n.DesiredRevision == "" {
		return false
	}
	return n.AppliedRevision != n.DesiredRevision
}

func (s *Server) handleNodeConfirm(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.st.ClearNodePendingConfirm(id); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "node_network_confirm", n.Name, s.clientIP(r))
	http.Redirect(w, r, "/nodes?m=nodes.confirmed", http.StatusSeeOther)
}

func (s *Server) handleNodeRollback(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	if !restoreNetworkSnapshot(n, n.RollbackNetwork) {
		http.Redirect(w, r, "/nodes?e=nodes.rollback_none", http.StatusSeeOther)
		return
	}
	if err := s.st.SaveNode(n); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.ClearNodePendingConfirm(id)
	_ = s.st.Audit(actorName(adminFrom(r)), "node_network_rollback", n.Name, s.clientIP(r))
	if n.Enabled {
		go s.checkNodeAsync(n.ID)
	}
	http.Redirect(w, r, "/nodes?m=nodes.rolled_back", http.StatusSeeOther)
}

// revertExpiredNodeChanges restores the previous network configuration for
// nodes whose commit-confirm window expired without an explicit confirmation.
// This runs from the background tick every 30 seconds.
func (s *Server) revertExpiredNodeChanges(ctx context.Context) {
	now := time.Now().UTC().Format(time.RFC3339)
	nodes, err := s.st.ListNodesPastConfirm(now)
	if err != nil {
		return
	}
	for _, n := range nodes {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if !restoreNetworkSnapshot(n, n.RollbackNetwork) {
			_ = s.st.ClearNodePendingConfirm(n.ID)
			continue
		}
		if err := s.st.SaveNode(n); err != nil {
			continue
		}
		_ = s.st.ClearNodePendingConfirm(n.ID)
		_ = s.st.Audit("system", "node_network_auto_rollback", n.Name, "")
		s.notifyRollback(n.Name)
		if n.Enabled {
			go s.checkNodeAsync(n.ID)
		}
	}
}
