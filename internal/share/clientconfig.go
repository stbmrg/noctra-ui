package share

import (
	"encoding/json"

	"github.com/stbmrg/mieru-panel/internal/mita"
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

// SingBoxJSON renders a Hiddify-compatible sing-box profile with a mieru outbound.
func (p Profile) SingBoxJSON() ([]byte, error) {
	bindings := make([]map[string]any, 0, len(p.Ports))
	for _, b := range p.Ports {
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
		"server_port":    0,
		"username":       p.Username,
		"password":       p.Password,
		"multiplexing":   p.multiplexing(),
		"handshake_mode": p.handshake(),
		"portBindings":   bindings,
	}
	cfg := map[string]any{
		"log": map[string]any{"level": "info", "timestamp": true},
		"dns": map[string]any{
			"servers": []any{
				map[string]any{"tag": "dns-remote", "address": "tcp://1.1.1.1", "detour": "Select", "strategy": "prefer_ipv4", "address_resolver": "dns-local"},
				map[string]any{"tag": "dns-local", "address": "8.8.8.8", "detour": "direct"},
				map[string]any{"tag": "dns-block", "address": "rcode://success"},
			},
			"rules": []any{
				map[string]any{"outbound": "direct", "server": "dns-local"},
			},
			"final": "dns-local", "strategy": "prefer_ipv4", "independent_cache": true,
		},
		"inbounds": []any{
			map[string]any{"type": "tun", "tag": "tun-in", "address": []string{"172.19.0.1/30"}, "mtu": 9000, "auto_route": true, "strict_route": true, "stack": "system"},
			map[string]any{"type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": 2334},
			map[string]any{"type": "direct", "tag": "dns-in", "listen": "127.0.0.1", "listen_port": 6450, "override_address": "8.8.8.8", "override_port": 53},
		},
		"outbounds": []any{
			map[string]any{"type": "selector", "tag": "Select", "outbounds": []string{"Auto", tag}, "default": "Auto"},
			map[string]any{"type": "urltest", "tag": "Auto", "outbounds": []string{tag}, "url": "https://www.gstatic.com/generate_204", "interval": "10m", "tolerance": 200},
			mieru,
			map[string]any{"type": "direct", "tag": "direct"},
		},
		"route": map[string]any{
			"auto_detect_interface": true,
			"final":                 "Select",
			"rules": []any{
				map[string]any{"inbound": []string{"tun-in", "mixed-in"}, "action": "sniff", "timeout": "1s"},
				map[string]any{"inbound": []string{"tun-in", "mixed-in"}, "port": []int{53}, "action": "hijack-dns"},
			},
		},
		"experimental": map[string]any{
			"clash_api": map[string]any{"external_controller": "127.0.0.1:9090"},
		},
	}
	return json.MarshalIndent(cfg, "", "  ")
}
