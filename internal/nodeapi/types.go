// Package nodeapi defines the private protocol between the Noctra UI panel and
// a managed noctra-node agent.
package nodeapi

import "github.com/stbmrg/noctra-ui/internal/mita"

// User is a managed user as stored by a remote mita instance.
type User struct {
	Name            string       `json:"name"`
	Password        string       `json:"password"`
	Quotas          []mita.Quota `json:"quotas,omitempty"`
	AllowPrivateIP  bool         `json:"allowPrivateIP,omitempty"`
	AllowLoopbackIP bool         `json:"allowLoopbackIP,omitempty"`
}

// Network is the node-local mita network configuration. It deliberately does
// not contain egress, cascades or panel rules.
type Network struct {
	PortBindings   []mita.PortBinding   `json:"portBindings"`
	MTU            int32                `json:"mtu,omitempty"`
	TrafficPattern *mita.TrafficPattern `json:"trafficPattern,omitempty"`
}

// EnrollRequest registers a new agent with a one-time code. The code is bound
// to a node record in the panel; the permanent token is returned only after a
// successful registration.
type EnrollRequest struct {
	Code        string `json:"code"`
	Fingerprint string `json:"fingerprint"`
	Version     string `json:"version,omitempty"`
}

// EnrollResponse contains the permanent node token. It is returned over HTTPS
// once and stored by the agent in its root-only config.
type EnrollResponse struct {
	Token string `json:"token"`
}

// Health is a non-secret status response. OK is true only when the agent can
// confirm that mita is serving (RUNNING and systemd active); a reachable agent
// with a stopped or unknown mita reports OK=false plus the details below.
type Health struct {
	OK              bool   `json:"ok"`
	AgentVersion    string `json:"agent_version,omitempty"`
	Status          string `json:"status,omitempty"`
	Systemd         string `json:"systemd,omitempty"`
	MitaVersion     string `json:"mita_version,omitempty"`
	UserCount       int    `json:"user_count"`
	AppliedRevision string `json:"applied_revision,omitempty"`
	CheckedAt       string `json:"checked_at,omitempty"`
	Error           string `json:"error,omitempty"`
}

// SyncRequest replaces the complete user list on a node. Passwords are
// generated per node by the panel; an agent never receives credentials that
// belong to another node. Network is omitted for older clients and preserves
// the node's existing ports/MTU/traffic pattern. Revision identifies the exact
// snapshot the panel wants applied; the agent echoes it back so the panel can
// detect drift.
type SyncRequest struct {
	Users    []User   `json:"users"`
	Network  *Network `json:"network,omitempty"`
	Revision string   `json:"revision,omitempty"`
}

// SyncResponse confirms that the node applied the user list. OK is true only
// when the resulting mita state is verified serving (RUNNING) or intentionally
// idle (zero users). Status carries the raw mita state for the panel UI.
type SyncResponse struct {
	OK        bool   `json:"ok"`
	Status    string `json:"status,omitempty"`
	UserCount int    `json:"user_count"`
	Revision  string `json:"revision,omitempty"`
	Error     string `json:"error,omitempty"`
}

// APIError is a safe error body returned by the agent. It never contains
// tokens, request bodies or mita credentials.
type APIError struct {
	Error string `json:"error"`
}
