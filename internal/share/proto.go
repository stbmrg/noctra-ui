package share

import (
	"encoding/base64"
	"fmt"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

// Minimal protobuf writer for the official mieru:// sharing link.

func pbVarint(v uint64) []byte {
	var out []byte
	for v >= 0x80 {
		out = append(out, byte(v)|0x80)
		v >>= 7
	}
	return append(out, byte(v))
}

func pbKey(field, wire int) []byte { return pbVarint(uint64(field<<3 | wire)) }

func pbBytes(field int, b []byte) []byte {
	out := pbKey(field, 2)
	out = append(out, pbVarint(uint64(len(b)))...)
	return append(out, b...)
}

func pbString(field int, s string) []byte {
	if s == "" {
		return nil
	}
	return pbBytes(field, []byte(s))
}

func pbInt(field int, v int64) []byte {
	if v == 0 {
		return nil
	}
	out := pbKey(field, 0)
	return append(out, pbVarint(uint64(v))...)
}

func protoTransport(protocol string) int64 {
	if protocol == "TCP" {
		return 2
	}
	return 1
}

func protoMultiplexing(level string) int64 {
	switch level {
	case "MULTIPLEXING_OFF":
		return 1
	case "MULTIPLEXING_MIDDLE":
		return 3
	case "MULTIPLEXING_HIGH":
		return 4
	case "MULTIPLEXING_LOW":
		return 2
	default:
		return 2
	}
}

func protoHandshake(mode string) int64 {
	if mode == "HANDSHAKE_NO_WAIT" {
		return 2
	}
	return 1
}

func (p Profile) pbPortBinding(b mita.PortBinding) []byte {
	var out []byte
	out = append(out, pbInt(1, int64(b.Port))...)
	out = append(out, pbInt(2, protoTransport(b.Protocol))...)
	out = append(out, pbString(3, b.PortRange)...)
	return out
}

func (p Profile) pbServer() []byte {
	var out []byte
	if p.HostIsDomain {
		out = append(out, pbString(2, p.Host)...)
	} else {
		out = append(out, pbString(1, p.Host)...)
	}
	for _, b := range p.Ports {
		out = append(out, pbBytes(3, p.pbPortBinding(b))...)
	}
	return out
}

func (p Profile) pbUser() []byte {
	var out []byte
	out = append(out, pbString(1, p.Username)...)
	out = append(out, pbString(2, p.Password)...)
	return out
}

func (p Profile) pbProfile() []byte {
	return p.pbProfileWithServers([]Profile{p})
}

func (p Profile) pbProfileWithServers(servers []Profile) []byte {
	var out []byte
	out = append(out, pbString(1, "default")...)
	out = append(out, pbBytes(2, p.pbUser())...)
	for _, server := range servers {
		out = append(out, pbBytes(3, server.pbServer())...)
	}
	out = append(out, pbInt(4, int64(p.mtu()))...)
	var mux []byte
	mux = append(mux, pbInt(1, protoMultiplexing(p.multiplexing()))...)
	out = append(out, pbBytes(5, mux)...)
	out = append(out, pbInt(6, protoHandshake(p.handshake()))...)
	return out
}

// StandardLink renders the official mieru:// link (base64 protobuf).
func (p Profile) StandardLink() (string, error) {
	return StandardLinkProfiles([]Profile{p})
}

// StandardLinkProfiles renders one official mieru:// link containing all
// servers of the profile. The official client supports a repeated servers
// list and can use the imported configuration as a multi-server profile.
func StandardLinkProfiles(profiles []Profile) (string, error) {
	if len(profiles) == 0 {
		return "", fmt.Errorf("no profiles")
	}
	first := profiles[0]
	var cfg []byte
	cfg = append(cfg, pbBytes(1, first.pbProfileWithServers(profiles))...)
	cfg = append(cfg, pbString(2, "default")...)
	cfg = append(cfg, pbInt(3, 8964)...)
	cfg = append(cfg, pbInt(4, 1080)...)
	cfg = append(cfg, pbInt(6, 4)...) // LoggingLevel INFO
	return "mieru://" + base64.StdEncoding.EncodeToString(cfg), nil
}
