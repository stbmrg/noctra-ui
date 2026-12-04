package share

import (
	"encoding/json"
	"strings"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

type clientUser struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

type clientServer struct {
	IPAddress    string             `json:"ipAddress,omitempty"`
	DomainName   string             `json:"domainName,omitempty"`
	PortBindings []mita.PortBinding `json:"portBindings"`
}

type clientMultiplexing struct {
	Level string `json:"level"`
}

type clientProfile struct {
	ProfileName   string             `json:"profileName"`
	User          clientUser         `json:"user"`
	Servers       []clientServer     `json:"servers"`
	MTU           int32              `json:"mtu"`
	Multiplexing  clientMultiplexing `json:"multiplexing"`
	HandshakeMode string             `json:"handshakeMode"`
}

type clientConfig struct {
	Profiles      []clientProfile `json:"profiles"`
	ActiveProfile string          `json:"activeProfile"`
	RPCPort       int32           `json:"rpcPort"`
	SOCKS5Port    int32           `json:"socks5Port"`
	HTTPProxyPort int32           `json:"httpProxyPort,omitempty"`
	LoggingLevel  string          `json:"loggingLevel"`
}

// ClientJSON renders an official mieru client.json for this profile.
func (p Profile) ClientJSON() ([]byte, error) {
	server := clientServer{PortBindings: p.Ports}
	if p.HostIsDomain {
		server.DomainName = p.Host
	} else {
		server.IPAddress = p.Host
	}
	cfg := clientConfig{
		Profiles: []clientProfile{{
			ProfileName:   "default",
			User:          clientUser{Name: p.Username, Password: p.Password},
			Servers:       []clientServer{server},
			MTU:           p.mtu(),
			Multiplexing:  clientMultiplexing{Level: p.multiplexing()},
			HandshakeMode: p.handshake(),
		}},
		ActiveProfile: "default",
		RPCPort:       8964,
		SOCKS5Port:    1080,
		LoggingLevel:  "INFO",
	}
	return json.MarshalIndent(cfg, "", "  ")
}

// SingBoxJSON renders a Hiddify-compatible subscription payload. Hiddify builds
// its own TUN, DNS and routing around the imported outbounds, so only the mieru
// outbound is returned here. A full sing-box config can conflict with the
// network extension on iOS.
func (p Profile) SingBoxJSON() ([]byte, error) {
	// Prefer TCP for Hiddify. Its iOS network extension has been observed to
	// crash with a mieru UDP underlay; UDP remains available to other clients
	// through the panel's port bindings.
	ports := p.Ports
	tcp := make([]mita.PortBinding, 0, len(ports))
	for _, b := range ports {
		if strings.EqualFold(b.Protocol, "TCP") {
			tcp = append(tcp, b)
		}
	}
	if len(tcp) > 0 {
		ports = tcp
	}
	bindings := make([]map[string]any, 0, len(ports))
	for _, b := range ports {
		bindings = append(bindings, map[string]any{
			"protocol":  b.Protocol,
			"port":      b.Port,
			"portRange": b.PortRange,
		})
	}
	tag := p.Username + " · mieru"
	mieru := map[string]any{
		"type":           "mieru",
		"tag":            tag,
		"server":         p.Host,
		"username":       p.Username,
		"password":       p.Password,
		"multiplexing":   p.multiplexing(),
		"handshake_mode": p.handshake(),
		"portBindings":   bindings,
	}
	cfg := map[string]any{
		"outbounds": []any{mieru},
	}
	return json.MarshalIndent(cfg, "", "  ")
}
