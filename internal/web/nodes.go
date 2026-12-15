package web

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/cryptox"
	"github.com/stbmrg/noctra-ui/internal/mita"
	nodepkg "github.com/stbmrg/noctra-ui/internal/nodes"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type nodesPageData struct {
	Nodes        []*store.Node
	Edit         *store.Node
	Users        []*store.User
	Access       map[string]bool
	AuthMode     string
	Enrollment   *nodeEnrollmentView
	Errors       []string
	JobID        string
	EnabledNodes int
}

func nodeStatusText(status, lang string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "online":
		return T(lang, "nodes.status_online")
	case "offline":
		return T(lang, "nodes.status_offline")
	case "degraded":
		return T(lang, "nodes.status_degraded")
	case "syncing":
		return T(lang, "nodes.status_syncing")
	default:
		return T(lang, "nodes.status_unknown")
	}
}

func (s *Server) nodesData(editID int64) *nodesPageData {
	d := &nodesPageData{Access: map[string]bool{}, AuthMode: "manual"}
	d.Nodes, _ = s.st.ListNodes()
	for _, n := range d.Nodes {
		if n != nil && n.Enabled {
			d.EnabledNodes++
		}
	}
	d.Users, _ = s.st.ListUsers()
	if editID != 0 {
		if n, err := s.st.NodeByID(editID); err == nil {
			d.Edit = n
			if n.TokenEnc == "" {
				d.AuthMode = "enroll"
			}
			if names, err := s.st.ListNodeAccess(n.ID); err == nil {
				for _, name := range names {
					d.Access[name] = true
				}
			}
		}
	}
	return d
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	lang := s.lang(r)
	editID := int64(parseIntDefault(r.URL.Query().Get("edit"), 0))
	d := s.nodesData(editID)
	d.JobID = strings.TrimSpace(r.URL.Query().Get("job"))
	s.render(w, r, "nodes", pageData{
		Title: T(lang, "nodes.title"), Active: "nodes",
		Data: d,
	})
}

func normalizeAgentURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", fmt.Errorf("management URL must be https://host:port")
	}
	if u.User != nil {
		return "", fmt.Errorf("management URL must not contain credentials")
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("management URL must not contain a path")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("management URL must not contain a query or fragment")
	}
	return "https://" + u.Host, nil
}

func validNodeToken(token string) bool {
	return len(token) >= 32 && len(token) <= 512
}

const nodeHealthTTL = 15 * time.Minute

func nodeHealthy(n *store.Node) bool {
	if n == nil || !n.Enabled || n.Status != "online" || n.LastCheck == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339, n.LastCheck)
	if err != nil {
		return false
	}
	return time.Since(t) <= nodeHealthTTL
}

func nodeTPEnabled(n *store.Node) bool { return nodeTP(n) != nil }

func nodeTP(n *store.Node) *mita.TrafficPattern {
	if n == nil {
		return nil
	}
	return n.TrafficPattern
}

func nodeTPSeed(n *store.Node) int32 {
	if tp := nodeTP(n); tp != nil {
		return tp.Seed
	}
	return 0
}

func nodeTPFragment(n *store.Node) bool {
	return nodeTP(n) != nil && nodeTP(n).TCPFragment != nil
}

func nodeTPFragmentMS(n *store.Node) int32 {
	if tp := nodeTP(n); tp != nil && tp.TCPFragment != nil {
		return tp.TCPFragment.MaxSleepMs
	}
	return 10
}

func nodeTPFragTarget(n *store.Node) string {
	if tp := nodeTP(n); tp != nil && tp.TCPFragment != nil && tp.TCPFragment.Target != "" {
		return tp.TCPFragment.Target
	}
	return mita.TCPFragmentTargetSession
}

func nodeTPFragMin(n *store.Node) int32 {
	if tp := nodeTP(n); tp != nil && tp.TCPFragment != nil {
		return tp.TCPFragment.MinLen
	}
	return 0
}

func nodeTPFragMax(n *store.Node) int32 {
	if tp := nodeTP(n); tp != nil && tp.TCPFragment != nil {
		return tp.TCPFragment.MaxLen
	}
	return 0
}

func nodeTPFragMaxFragments(n *store.Node) int32 {
	if tp := nodeTP(n); tp != nil && tp.TCPFragment != nil {
		return tp.TCPFragment.MaxFragments
	}
	return 0
}

func nodeTPNonce(n *store.Node) string {
	if tp := nodeTP(n); tp != nil && tp.Nonce != nil && tp.Nonce.Type != "" {
		return tp.Nonce.Type
	}
	return "NONCE_TYPE_RANDOM"
}

func nodeTPPadding(n *store.Node) (int32, int32) {
	if tp := nodeTP(n); tp != nil && tp.Padding != nil {
		return tp.Padding.MaxMiddlePaddingLen, tp.Padding.MaxEndPaddingLen
	}
	return 0, 0
}

func nodeTPPaddingMid(n *store.Node) int32 {
	mid, _ := nodeTPPadding(n)
	return mid
}

func nodeTPPaddingEnd(n *store.Node) int32 {
	_, end := nodeTPPadding(n)
	return end
}

func nodeTPHex(n *store.Node) string {
	if tp := nodeTP(n); tp != nil && tp.Nonce != nil {
		return strings.Join(tp.Nonce.CustomHexStrings, ",")
	}
	return ""
}

func nodeTPLowEntropy(n *store.Node) string {
	if tp := nodeTP(n); tp != nil && tp.LowEntropy != nil && tp.LowEntropy.Mode != "" {
		return tp.LowEntropy.Mode
	}
	return "LOW_ENTROPY_MODE_OFF"
}

func nodeNetworkSignature(n *store.Node) string {
	if n == nil {
		return ""
	}
	b, _ := json.Marshal(struct {
		Ports []mita.PortBinding
		MTU   int32
		TP    *mita.TrafficPattern
	}{n.PortBindings, n.MTU, n.TrafficPattern})
	return string(b)
}

func parseNodeForm(r *http.Request, existing *store.Node, lang string) (*store.Node, string, []string) {
	var errs []string
	name := strings.TrimSpace(r.FormValue("name"))
	agentURL, err := normalizeAgentURL(r.FormValue("agent_url"))
	if err != nil {
		errs = append(errs, T(lang, "nodes.err_agent_url"))
	}
	publicHost := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.FormValue("public_host")), "."))
	if !validEndpointHost(publicHost) {
		errs = append(errs, T(lang, "nodes.err_public_host"))
	}
	ports, portErrs := parseEndpointPorts(r.FormValue("ports"), lang)
	errs = append(errs, portErrs...)
	mtu := parseIntDefault(r.FormValue("mtu"), 1400)
	if mtu != 0 && (mtu < 1280 || mtu > 1400) {
		errs = append(errs, T(lang, "nodes.err_mtu"))
	}
	trafficPattern, trafficErrs := buildTrafficPattern(r)
	errs = append(errs, trafficErrs...)
	userMode := strings.TrimSpace(r.FormValue("user_mode"))
	if userMode != "selected" {
		userMode = "all"
	}
	authMode := strings.TrimSpace(r.FormValue("auth_mode"))
	if authMode != "enroll" {
		authMode = "manual"
	}
	token := strings.TrimSpace(r.FormValue("token"))
	if token != "" && !validNodeToken(token) {
		errs = append(errs, T(lang, "nodes.err_token"))
	}
	if existing == nil && token == "" && authMode != "enroll" {
		errs = append(errs, T(lang, "nodes.err_token_required"))
	}
	fingerprint := nodepkg.NormalizeFingerprint(r.FormValue("tls_fingerprint"))
	if existing != nil && authMode == "enroll" && fingerprint == "" {
		fingerprint = existing.TLSFingerprint
	}
	if fingerprint != "" {
		if len(fingerprint) != 64 {
			errs = append(errs, T(lang, "nodes.err_fingerprint"))
		} else if _, err := hex.DecodeString(fingerprint); err != nil {
			errs = append(errs, T(lang, "nodes.err_fingerprint"))
		}
	}
	if name == "" {
		errs = append(errs, T(lang, "nodes.err_name"))
	} else if len(name) > 64 || strings.ContainsAny(name, "\r\n\t") {
		errs = append(errs, T(lang, "nodes.err_name_long"))
	}
	n := &store.Node{
		Name: name, AgentURL: agentURL, PublicHost: publicHost,
		PortBindings: ports, TLSFingerprint: fingerprint,
		UserMode: userMode, MTU: int32(mtu), TrafficPattern: trafficPattern,
		Enabled: r.FormValue("enabled") == "on",
	}
	if existing != nil {
		n.ID = existing.ID
		n.TokenEnc = existing.TokenEnc
		n.Status = existing.Status
		n.LastError = existing.LastError
		n.LastSync = existing.LastSync
		n.LastCheck = existing.LastCheck
		n.AppliedRevision = existing.AppliedRevision
		n.DesiredRevision = existing.DesiredRevision
		n.PendingConfirmUntil = existing.PendingConfirmUntil
		n.RollbackNetwork = existing.RollbackNetwork
		n.CreatedAt = existing.CreatedAt
		if n.AgentURL != existing.AgentURL || n.TLSFingerprint != existing.TLSFingerprint {
			n.Status = "unknown"
			n.LastError = ""
		}
	}
	return n, token, errs
}

func (s *Server) handleNodeSave(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	lang := s.lang(r)
	id := int64(parseIntDefault(r.FormValue("id"), 0))
	var existing *store.Node
	if id != 0 {
		existing, _ = s.st.NodeByID(id)
		if existing == nil {
			http.NotFound(w, r)
			return
		}
	}
	n, token, errs := parseNodeForm(r, existing, lang)
	authMode := strings.TrimSpace(r.FormValue("auth_mode"))
	if authMode != "enroll" {
		authMode = "manual"
	}
	n.NetworkConfigured = true
	if authMode == "enroll" && n.TokenEnc == "" {
		n.Status = "unknown"
		n.LastError = ""
		n.LastSync = ""
		n.LastCheck = ""
	}
	if existing != nil && (token != "" || n.AgentURL != existing.AgentURL || n.TLSFingerprint != existing.TLSFingerprint ||
		!existing.NetworkConfigured || nodeNetworkSignature(n) != nodeNetworkSignature(existing) || n.UserMode != existing.UserMode) {
		n.Status = "unknown"
		n.LastSync = ""
		n.LastError = ""
	}
	// A changed network opens a commit-confirm window: unless the admin
	// confirms within nodeConfirmWindow, the previous ports/MTU/traffic
	// pattern are restored automatically.
	if existing != nil && existing.NetworkConfigured && !nodePendingConfirm(existing) &&
		nodeNetworkSignature(n) != nodeNetworkSignature(existing) {
		if snap := networkSnapshot(existing); snap != "" {
			n.PendingConfirmUntil = time.Now().UTC().Add(nodeConfirmWindow).Format(time.RFC3339)
			n.RollbackNetwork = snap
		}
	}
	nodes, _ := s.st.ListNodes()
	for _, other := range nodes {
		if other.ID != n.ID && strings.EqualFold(other.Name, n.Name) {
			errs = append(errs, fmt.Sprintf(T(lang, "nodes.err_duplicate"), n.Name))
			break
		}
	}
	if token != "" {
		enc, err := cryptox.Encrypt(s.key, token)
		if err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		n.TokenEnc = enc
	}
	selectedUsers := r.Form["node_user"]
	if len(errs) > 0 {
		d := s.nodesData(0)
		d.Edit = n
		d.AuthMode = authMode
		d.Access = make(map[string]bool, len(selectedUsers))
		for _, username := range selectedUsers {
			d.Access[username] = true
		}
		d.Errors = errs
		s.render(w, r, "nodes", pageData{
			Title: T(lang, "nodes.title"), Active: "nodes",
			Error: T(lang, "nodes.validation"), Data: d,
		})
		return
	}
	if err := s.st.SaveNode(n); err != nil {
		http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
		return
	}
	if n.UserMode == "selected" {
		if err := s.st.SetNodeAccess(n.ID, selectedUsers); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		if err := s.st.PruneNodeUsers(n.ID, selectedUsers); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	} else {
		if err := s.st.SetNodeAccess(n.ID, nil); err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
	}
	actor := actorName(adminFrom(r))
	_ = s.st.Audit(actor, "node_save", n.Name, s.clientIP(r))
	if authMode == "enroll" {
		enrollment, err := s.createNodeEnrollment(r, n)
		if err != nil {
			http.Error(w, T(lang, "errors.internal"), http.StatusInternalServerError)
			return
		}
		_ = s.st.Audit(actor, "node_enroll_code", n.Name, s.clientIP(r))
		d := s.nodesData(n.ID)
		d.AuthMode = "enroll"
		d.Enrollment = enrollment
		w.Header().Set("Cache-Control", "no-store")
		s.render(w, r, "nodes", pageData{
			Title: T(lang, "nodes.title"), Active: "nodes", Data: d,
		})
		return
	}
	_ = s.st.DeleteNodeEnrollments(n.ID)
	if n.Enabled {
		go s.checkNodeAsync(n.ID)
	}
	http.Redirect(w, r, "/nodes?m=nodes.saved", http.StatusSeeOther)
}

func (s *Server) handleNodeTest(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	health, checkErr := s.nodes.Check(ctx, n)
	status := nodeStatusFromHealth(health, checkErr)
	msg := ""
	if checkErr != nil {
		msg = checkErr.Error()
	} else if !health.OK {
		msg = health.Error
		if msg == "" {
			msg = fmt.Sprintf("mita state is %s", blank(health.Status))
		}
	}
	_ = s.st.SetNodeStatus(id, status, msg, time.Now().UTC().Format(time.RFC3339), "")
	s.notifyNodeStatus(n.Name, n.Status, status, msg)
	_ = s.st.Audit(actorName(adminFrom(r)), "node_check", n.Name+": "+status, s.clientIP(r))
	switch status {
	case "online":
		http.Redirect(w, r, "/nodes?m=nodes.online", http.StatusSeeOther)
	case "degraded":
		http.Redirect(w, r, "/nodes?e=nodes.check_degraded", http.StatusSeeOther)
	default:
		http.Redirect(w, r, "/nodes?e=nodes.offline", http.StatusSeeOther)
	}
}

func (s *Server) handleNodeSync(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	if !n.Enabled {
		http.Redirect(w, r, "/nodes?e=nodes.sync_disabled", http.StatusSeeOther)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if err := s.syncNode(ctx, n); err != nil {
		http.Redirect(w, r, "/nodes?e=nodes.sync_failed", http.StatusSeeOther)
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "node_sync", n.Name, s.clientIP(r))
	http.Redirect(w, r, "/nodes?m=nodes.synced", http.StatusSeeOther)
}

func (s *Server) handleNodeRevoke(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	n.Enabled = false
	if err := s.st.SaveNode(n); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.DeleteNodeEnrollments(id)
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if err := s.revokeNode(ctx, n); err != nil {
		_ = s.st.SetNodeStatus(id, "offline", err.Error(), time.Now().UTC().Format(time.RFC3339), "")
		http.Redirect(w, r, "/nodes?e=nodes.revoke_failed", http.StatusSeeOther)
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "node_revoke", n.Name, s.clientIP(r))
	http.Redirect(w, r, "/nodes?m=nodes.revoked", http.StatusSeeOther)
}

func (s *Server) handleNodeToggle(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	n.Enabled = !n.Enabled
	if err := s.st.SaveNode(n); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "node_toggle", fmt.Sprintf("%s=%v", n.Name, n.Enabled), s.clientIP(r))
	if n.Enabled {
		go s.checkNodeAsync(n.ID)
	}
	http.Redirect(w, r, "/nodes?m=nodes.saved", http.StatusSeeOther)
}

func (s *Server) handleNodeDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	n, err := s.st.NodeByID(id)
	if err != nil || n == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.st.DeleteNode(id); err != nil {
		http.Error(w, T(s.lang(r), "errors.internal"), http.StatusInternalServerError)
		return
	}
	_ = s.st.Audit(actorName(adminFrom(r)), "node_delete", n.Name, s.clientIP(r))
	http.Redirect(w, r, "/nodes?m=nodes.deleted", http.StatusSeeOther)
}
