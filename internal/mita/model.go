// Package mita wraps the mieru server daemon (mita) management commands.
package mita

import "encoding/json"

// PortBinding mirrors mita's portBindings entry.
type PortBinding struct {
	Port      int32  `json:"port,omitempty"`
	Protocol  string `json:"protocol"`
	PortRange string `json:"portRange,omitempty"`
}

// Quota mirrors mita's rolling traffic quota.
type Quota struct {
	Days      int32 `json:"days"`
	Megabytes int32 `json:"megabytes"`
}

// User mirrors mita's users entry. Password is sent in plain text and hashed by mita.
type User struct {
	Name            string  `json:"name"`
	Password        string  `json:"password,omitempty"`
	HashedPassword  string  `json:"hashedPassword,omitempty"`
	Quotas          []Quota `json:"quotas,omitempty"`
	AllowPrivateIP  bool    `json:"allowPrivateIP,omitempty"`
	AllowLoopbackIP bool    `json:"allowLoopbackIP,omitempty"`
}

type AdvancedSettings struct {
	MetricsLoggingInterval string `json:"metricsLoggingInterval,omitempty"`
	UserHintIsMandatory    bool   `json:"userHintIsMandatory,omitempty"`
	TCPIdleTimeout         string `json:"tcpIdleTimeout,omitempty"`
}

type DNS struct {
	DualStack string            `json:"dualStack,omitempty"`
	Hosts     map[string]string `json:"hosts,omitempty"`
}

// TCPFragment mirrors mita's tcpFragment traffic pattern. Target, MinLen,
// MaxLen and MaxFragments were added in mieru v3.41.0; older mita versions
// reject unknown JSON fields, so strip them before sending to old servers.
type TCPFragment struct {
	Enable       bool   `json:"enable"`
	MaxSleepMs   int32  `json:"maxSleepMs,omitempty"`
	Target       string `json:"target,omitempty"`
	MinLen       int32  `json:"minLen,omitempty"`
	MaxLen       int32  `json:"maxLen,omitempty"`
	MaxFragments int32  `json:"maxFragments,omitempty"`
}

const (
	TCPFragmentTargetSession    = "TCP_FRAGMENT_TARGET_SESSION"
	TCPFragmentTargetFirstWrite = "TCP_FRAGMENT_TARGET_FIRST_WRITE"
)

// Extended reports whether the fragment pattern uses fields added in mieru v3.41.0.
func (f *TCPFragment) Extended() bool {
	if f == nil {
		return false
	}
	return (f.Target != "" && f.Target != TCPFragmentTargetSession) || f.MinLen > 0 || f.MaxLen > 0 || f.MaxFragments > 0
}

// StripExtended removes fields added in mieru v3.41.0 for older servers.
func (f *TCPFragment) StripExtended() {
	if f == nil {
		return
	}
	f.Target = ""
	f.MinLen = 0
	f.MaxLen = 0
	f.MaxFragments = 0
}

type NoncePattern struct {
	Type                string   `json:"type,omitempty"`
	ApplyToAllUDPPacket bool     `json:"applyToAllUDPPacket,omitempty"`
	MinLen              int32    `json:"minLen,omitempty"`
	MaxLen              int32    `json:"maxLen,omitempty"`
	CustomHexStrings    []string `json:"customHexStrings,omitempty"`
}

type PaddingPattern struct {
	MaxMiddlePaddingLen int32 `json:"maxMiddlePaddingLen,omitempty"`
	MaxEndPaddingLen    int32 `json:"maxEndPaddingLen,omitempty"`
}

type LowEntropyPattern struct {
	Mode         string `json:"mode,omitempty"`
	MaskRotation string `json:"maskRotation,omitempty"`
}

type TrafficPattern struct {
	Seed        int32              `json:"seed,omitempty"`
	UnlockAll   bool               `json:"unlockAll,omitempty"`
	TCPFragment *TCPFragment       `json:"tcpFragment,omitempty"`
	Nonce       *NoncePattern      `json:"nonce,omitempty"`
	Padding     *PaddingPattern    `json:"padding,omitempty"`
	LowEntropy  *LowEntropyPattern `json:"lowEntropy,omitempty"`
}

type EgressProxy struct {
	Name                 string `json:"name,omitempty"`
	Protocol             string `json:"protocol,omitempty"`
	Host                 string `json:"host,omitempty"`
	Port                 int32  `json:"port,omitempty"`
	Socks5Authentication *struct {
		User     string `json:"user"`
		Password string `json:"password"`
	} `json:"socks5Authentication,omitempty"`
}

type EgressRule struct {
	// Name and Disabled are panel-only metadata. They are stripped before mita
	// receives the configuration; mita does not know these fields.
	Name        string   `json:"name,omitempty"`
	Disabled    bool     `json:"disabled,omitempty"`
	IPRanges    []string `json:"ipRanges,omitempty"`
	DomainNames []string `json:"domainNames,omitempty"`
	Action      string   `json:"action,omitempty"`
	ProxyNames  []string `json:"proxyNames,omitempty"`
}

type Egress struct {
	Proxies []EgressProxy `json:"proxies,omitempty"`
	Rules   []EgressRule  `json:"rules,omitempty"`
}

// ServerConfig is the mita server configuration in protobuf JSON form.
type ServerConfig struct {
	ListenIPAddress  string            `json:"listenIPAddress,omitempty"`
	PortBindings     []PortBinding     `json:"portBindings,omitempty"`
	Users            []User            `json:"users,omitempty"`
	AdvancedSettings *AdvancedSettings `json:"advancedSettings,omitempty"`
	LoggingLevel     string            `json:"loggingLevel,omitempty"`
	MTU              int32             `json:"mtu,omitempty"`
	Egress           *Egress           `json:"egress,omitempty"`
	DNS              *DNS              `json:"dns,omitempty"`
	TrafficPattern   *TrafficPattern   `json:"trafficPattern,omitempty"`
}

// EffectiveConfig is a lenient view of `mita describe config` output.
type EffectiveConfig struct {
	ServerConfig
}

func ParseServerConfig(b []byte) (*ServerConfig, error) {
	var c ServerConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}
