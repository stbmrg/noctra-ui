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
	return ClientJSONProfiles([]Profile{p})
}

// ClientJSONProfiles renders one official mieru profile with every server in
// its server list. The official client uses the list to reach the same user
// through any of the configured servers.
func ClientJSONProfiles(profiles []Profile) ([]byte, error) {
	if len(profiles) == 0 {
		return nil, fmt.Errorf("no profiles")
	}
	first := profiles[0]
	servers := make([]clientServer, 0, len(profiles))
	for _, p := range profiles {
		server := clientServer{PortBindings: p.Ports}
		if p.HostIsDomain {
			server.DomainName = p.Host
		} else {
			server.IPAddress = p.Host
		}
		servers = append(servers, server)
	}
	cfg := clientConfig{
		Profiles: []clientProfile{{
			ProfileName:   "default",
			User:          clientUser{Name: first.Username, Password: first.Password},
			Servers:       servers,
			MTU:           first.mtu(),
			Multiplexing:  clientMultiplexing{Level: first.multiplexing()},
			HandshakeMode: first.handshake(),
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
	return SingBoxJSONProfiles([]Profile{p})
}

// SingBoxJSONProfiles builds a Hiddify-compatible payload for one or more
// servers. With multiple servers it adds a urltest outbound; Hiddify clients
// that support sing-box groups expose it as an automatic failover choice.
func SingBoxJSONProfiles(profiles []Profile) ([]byte, error) {
	multi := len(profiles) > 1
	outbounds := make([]any, 0, len(profiles)*2+1)
	usedTags := make(map[string]int)
	healthTargets := make([]string, 0, len(profiles))
	nextTag := func(p Profile, transport string) string {
		tag := fmt.Sprintf("%s · mieru %s", p.Username, transport)
		if multi && p.Remark != "" {
			tag = p.Remark + " " + transport
		}
		usedTags[tag]++
		if usedTags[tag] > 1 {
			tag = fmt.Sprintf("%s #%d", tag, usedTags[tag])
		}
		return tag
	}
	for _, p := range profiles {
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
				"tag":            nextTag(p, transport),
				"server":         p.Host,
				"username":       p.Username,
				"password":       p.Password,
				"multiplexing":   p.multiplexing(),
				"handshake_mode": p.handshake(),
				"portBindings":   bindings,
			}
		}
		if len(tcpBindings) > 0 {
			out := makeOutbound("TCP", tcpBindings)
			healthTargets = append(healthTargets, out["tag"].(string))
			outbounds = append(outbounds, out)
		}
		if len(udpBindings) > 0 {
			out := makeOutbound("UDP", udpBindings)
			if len(tcpBindings) == 0 {
				healthTargets = append(healthTargets, out["tag"].(string))
			}
			outbounds = append(outbounds, out)
		}
	}
	if multi && len(healthTargets) > 1 {
		group := map[string]any{
			"type":      "urltest",
			"tag":       "AUTO",
			"outbounds": healthTargets,
			"url":       "https://www.gstatic.com/generate_204",
			"interval":  "3m",
			"tolerance": 50,
		}
		outbounds = append([]any{group}, outbounds...)
	}
	cfg := map[string]any{
		"outbounds": outbounds,
	}
	return json.MarshalIndent(cfg, "", "  ")
}
