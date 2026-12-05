package share

import (
	"encoding/json"
	"fmt"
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

// SingBoxJSON renders a Hiddify Manager-compatible subscription payload.
// Hiddify builds its own TUN, DNS and routing around imported outbounds, so
// only mieru outbounds are returned here. TCP and UDP are separate outbounds:
// Hiddify Manager exposes them as separate proxies too, and a single outbound
// with both transports is handled poorly by the iOS network extension.
func (p Profile) SingBoxJSON() ([]byte, error) {
	tcpBindings := make([]map[string]any, 0, len(p.Ports))
	udpBindings := make([]map[string]any, 0, len(p.Ports))
	for _, b := range p.Ports {
		binding := map[string]any{
			"protocol":  strings.ToUpper(b.Protocol),
			"port":      b.Port,
			"portRange": b.PortRange,
		}
		switch strings.ToUpper(b.Protocol) {
		case "TCP":
			tcpBindings = append(tcpBindings, binding)
		case "UDP":
			udpBindings = append(udpBindings, binding)
		}
	}
	makeOutbound := func(transport string, bindings []map[string]any) map[string]any {
		return map[string]any{
			"type":           "mieru",
			"tag":            fmt.Sprintf("%s · mieru %s", p.Username, transport),
			"server":         p.Host,
			"username":       p.Username,
			"password":       p.Password,
			"multiplexing":   p.multiplexing(),
			"handshake_mode": p.handshake(),
			"portBindings":   bindings,
		}
	}
	outbounds := make([]any, 0, 2)
	if len(tcpBindings) > 0 {
		outbounds = append(outbounds, makeOutbound("TCP", tcpBindings))
	}
	if len(udpBindings) > 0 {
		outbounds = append(outbounds, makeOutbound("UDP", udpBindings))
	}
	cfg := map[string]any{
		"outbounds": outbounds,
	}
	return json.MarshalIndent(cfg, "", "  ")
}
