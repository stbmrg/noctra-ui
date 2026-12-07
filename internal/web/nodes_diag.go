package web

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/store"
)

// nodeDiagStep is one stage of the diagnostic passport shown in the UI.
type nodeDiagStep struct {
	Key    string `json:"key"`
	Status string `json:"status"` // ok | warn | fail
	Detail string `json:"detail"`
}

type nodeDiagResult struct {
	NodeID    int64          `json:"node_id"`
	Node      string         `json:"node"`
	CheckedAt string         `json:"checked_at"`
	Steps     []nodeDiagStep `json:"steps"`
	Summary   string         `json:"summary"`
}

// nodeExpectedUserCount mirrors nodeUsers() without generating credentials, so
// diagnostics stay read-only.
func (s *Server) nodeExpectedUserCount(node *store.Node) int {
	users, err := s.st.ListUsers()
	if err != nil {
		return -1
	}
	access, err := s.nodeAccessSet(node)
	if err != nil {
		return -1
	}
	n := 0
	for _, u := range users {
		if !nodeUserActive(u) || (access != nil && !access[u.Username]) {
			continue
		}
		n++
	}
	return n
}

func dialNodePort(host string, port int) error {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 3*time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}

func bindingStartPort(pb struct {
	Port      int32
	PortRange string
}) int {
	if pb.PortRange == "" {
		return int(pb.Port)
	}
	start, _, _ := strings.Cut(pb.PortRange, "-")
	v, _ := strconv.Atoi(strings.TrimSpace(start))
	return v
}

// handleNodeDiagnose runs the staged diagnostic passport. It reports what is
// verified and from where: the port probe runs from the panel host, so a green
// result does not prove reachability from every network.
func (s *Server) handleNodeDiagnose(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	if s.nodes == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "node manager is unavailable"})
		return
	}
	lang := s.lang(r)
	res := nodeDiagResult{NodeID: n.ID, Node: n.Name, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	health, herr := s.nodes.Check(ctx, n)
	status := nodeStatusFromHealth(health, herr)
	msg := ""
	if herr != nil {
		msg = herr.Error()
	} else if !health.OK {
		msg = health.Error
	}
	_ = s.st.SetNodeStatus(id, status, msg, res.CheckedAt, "")
	s.notifyNodeStatus(n.Name, n.Status, status, msg)

	if herr != nil {
		res.Steps = append(res.Steps, nodeDiagStep{"agent", "fail", herr.Error()})
	} else {
		version := health.AgentVersion
		if version == "" {
			version = "unknown version"
		}
		res.Steps = append(res.Steps, nodeDiagStep{"agent", "ok", fmt.Sprintf(T(lang, "diag.d_agent"), version)})
		if health.Status == "RUNNING" && health.Systemd == "active" {
			res.Steps = append(res.Steps, nodeDiagStep{"mita", "ok", T(lang, "diag.d_mita_ok")})
		} else {
			detail := fmt.Sprintf(T(lang, "diag.d_mita_fail"), blank(health.Status), blank(health.Systemd))
			res.Steps = append(res.Steps, nodeDiagStep{"mita", "fail", detail})
		}
		switch {
		case health.AppliedRevision == "":
			res.Steps = append(res.Steps, nodeDiagStep{"revision", "warn", T(lang, "diag.d_rev_none_agent")})
		case n.DesiredRevision == "":
			res.Steps = append(res.Steps, nodeDiagStep{"revision", "warn", T(lang, "diag.d_rev_none_panel")})
		case health.AppliedRevision == n.DesiredRevision:
			res.Steps = append(res.Steps, nodeDiagStep{"revision", "ok", T(lang, "diag.d_rev_ok")})
		default:
			res.Steps = append(res.Steps, nodeDiagStep{"revision", "warn",
				fmt.Sprintf(T(lang, "diag.d_rev_drift"), shortRev(health.AppliedRevision), shortRev(n.DesiredRevision))})
		}
		if expected := s.nodeExpectedUserCount(n); expected >= 0 {
			if expected == health.UserCount {
				res.Steps = append(res.Steps, nodeDiagStep{"users", "ok", fmt.Sprintf(T(lang, "diag.d_users_ok"), expected)})
			} else {
				res.Steps = append(res.Steps, nodeDiagStep{"users", "warn",
					fmt.Sprintf(T(lang, "diag.d_users_mismatch"), health.UserCount, expected)})
			}
		}
	}

	dialed, reachable, firstPort := 0, 0, 0
	var lastErr string
	for _, pb := range n.PortBindings {
		if dialed >= 4 {
			break
		}
		if !strings.EqualFold(pb.Protocol, "tcp") {
			continue
		}
		port := bindingStartPort(struct {
			Port      int32
			PortRange string
		}{pb.Port, pb.PortRange})
		if port == 0 {
			continue
		}
		dialed++
		if firstPort == 0 {
			firstPort = port
		}
		if err := dialNodePort(n.PublicHost, port); err != nil {
			lastErr = err.Error()
			continue
		}
		reachable++
	}
	switch {
	case dialed == 0:
		res.Steps = append(res.Steps, nodeDiagStep{"ports", "warn", T(lang, "diag.d_ports_none")})
	case reachable == dialed:
		res.Steps = append(res.Steps, nodeDiagStep{"ports", "ok", fmt.Sprintf(T(lang, "diag.d_ports_ok"), reachable, dialed)})
	case reachable == 0:
		res.Steps = append(res.Steps, nodeDiagStep{"ports", "fail",
			fmt.Sprintf(T(lang, "diag.d_ports_fail"), n.PublicHost, firstPort, lastErr)})
	default:
		res.Steps = append(res.Steps, nodeDiagStep{"ports", "warn", fmt.Sprintf(T(lang, "diag.d_ports_ok"), reachable, dialed)})
	}

	res.Summary = "ok"
	for _, step := range res.Steps {
		if step.Status == "fail" {
			res.Summary = "fail"
			break
		}
		if step.Status == "warn" {
			res.Summary = "warn"
		}
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "node_diagnose", n.Name+": "+res.Summary, s.clientIP(r))
	writeJSON(w, http.StatusOK, res)
}

func blank(v string) string {
	if strings.TrimSpace(v) == "" {
		return "unknown"
	}
	return v
}

func shortRev(v string) string {
	if len(v) > 8 {
		return v[:8]
	}
	if v == "" {
		return "none"
	}
	return v
}
