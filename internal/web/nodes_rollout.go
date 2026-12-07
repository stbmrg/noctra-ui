package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

// handleNodeRollout applies the same network settings to every enabled node
// as a canary rollout: the canary node is applied and verified first (mita
// RUNNING plus a TCP probe of the new port from the panel), the rest follow
// only if the canary passed. Every change opens a commit-confirm window.
func (s *Server) handleNodeRollout(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	ports, errs := parseEndpointPorts(r.FormValue("ports"), lang)
	// MTU is optional: an empty field keeps every node's current MTU, so a
	// ports-only rollout never silently rewrites MTU values.
	var mtu *int32
	if raw := strings.TrimSpace(r.FormValue("mtu")); raw != "" {
		v := parseIntDefault(raw, 0)
		if v != 0 && (v < 1280 || v > 1400) {
			errs = append(errs, T(lang, "nodes.err_mtu"))
		} else if v != 0 {
			m := int32(v)
			mtu = &m
		}
	}
	if s.nodes == nil {
		http.Redirect(w, r, "/nodes?e=nodes.rollout_invalid", http.StatusSeeOther)
		return
	}
	nodes, _ := s.st.ListNodes()
	enabled := make([]*store.Node, 0, len(nodes))
	for _, n := range nodes {
		if n.Enabled {
			enabled = append(enabled, n)
		}
	}
	if len(errs) > 0 || len(enabled) == 0 {
		http.Redirect(w, r, "/nodes?e=nodes.rollout_invalid", http.StatusSeeOther)
		return
	}
	canaryID := int64(parseIntDefault(r.FormValue("canary"), 0))
	var canary *store.Node
	for _, n := range enabled {
		if n.ID == canaryID {
			canary = n
			break
		}
	}
	if canary == nil {
		canary = enabled[0]
	}
	others := make([]*store.Node, 0, len(enabled)-1)
	for _, n := range enabled {
		if n.ID != canary.ID {
			others = append(others, n)
		}
	}

	job := s.jobs.start("node-network-rollout", func(logf func(string, ...any)) error {
		apply := func(n *store.Node) error {
			snapshot := networkSnapshot(n)
			n.PortBindings = ports
			if mtu != nil {
				n.MTU = *mtu
			}
			n.NetworkConfigured = true
			if err := s.st.SaveNode(n); err != nil {
				return fmt.Errorf("%s: save: %w", n.Name, err)
			}
			until := time.Now().UTC().Add(nodeConfirmWindow).Format(time.RFC3339)
			_ = s.st.SetNodePendingConfirm(n.ID, until, snapshot)
			actx, acancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer acancel()
			if err := s.syncNode(actx, n); err != nil {
				return fmt.Errorf("%s: sync failed: %w", n.Name, err)
			}
			health, herr := s.nodes.Check(actx, n)
			if herr != nil {
				return fmt.Errorf("%s: health check failed: %w", n.Name, herr)
			}
			if !health.OK {
				return fmt.Errorf("%s: mita is not serving after apply (status %s)", n.Name, blank(health.Status))
			}
			probed := 0
			for _, pb := range n.PortBindings {
				if probed >= 4 {
					break
				}
				if !strings.EqualFold(pb.Protocol, "tcp") {
					continue
				}
				port := int(pb.Port)
				if pb.PortRange != "" {
					start, _, _ := strings.Cut(pb.PortRange, "-")
					fmt.Sscanf(start, "%d", &port)
				}
				if port == 0 {
					continue
				}
				if err := dialNodePort(n.PublicHost, port); err != nil {
					return fmt.Errorf("%s: port %d unreachable from the panel: %v", n.Name, port, err)
				}
				probed++
			}
			logf("%s: applied, mita RUNNING, %d TCP port(s) reachable", n.Name, probed)
			return nil
		}

		logf("canary: %s", canary.Name)
		if err := apply(canary); err != nil {
			// A broken canary must not stay broken: restore its previous
			// network immediately and try to sync the old settings back.
			if restoreNetworkSnapshot(canary, canary.RollbackNetwork) {
				if serr := s.st.SaveNode(canary); serr == nil {
					_ = s.st.ClearNodePendingConfirm(canary.ID)
					rctx, rcancel := context.WithTimeout(context.Background(), 45*time.Second)
					_ = s.syncNode(rctx, canary)
					rcancel()
					logf("%s: previous network restored", canary.Name)
				}
			}
			return fmt.Errorf("canary failed: %w", err)
		}
		for _, n := range others {
			logf("applying to %s", n.Name)
			if err := apply(n); err != nil {
				return err
			}
		}
		logf("rollout complete; confirm or roll back within %s", nodeConfirmWindow)
		return nil
	})
	_ = s.st.Audit(actorName(adminFrom(r)), "node_network_rollout", "canary:"+canary.Name, s.clientIP(r))
	http.Redirect(w, r, "/nodes?job="+job.ID+"&m=nodes.rollout_started", http.StatusSeeOther)
}
