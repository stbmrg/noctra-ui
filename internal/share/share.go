// Package share builds client configuration and subscription payloads for mieru.
package share

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/stbmrg/mieru-panel/internal/mita"
)

// Profile is everything needed to build a client configuration for one user.
type Profile struct {
	Username       string
	Password       string
	Host           string
	Ports          []mita.PortBinding
	MTU            int32
	Multiplexing   string
	Handshake      string
	TrafficPattern string // base64 encoded, optional
	Remark         string
	HostIsDomain   bool
}

func (p Profile) hostForURL() string {
	if ip := net.ParseIP(p.Host); ip != nil && strings.Contains(p.Host, ":") {
		return "[" + p.Host + "]"
	}
	return p.Host
}

func (p Profile) multiplexing() string {
	if p.Multiplexing == "" {
		return "MULTIPLEXING_LOW"
	}
	return p.Multiplexing
}

func (p Profile) handshake() string {
	if p.Handshake == "" {
		return "HANDSHAKE_STANDARD"
	}
	return p.Handshake
}

func (p Profile) mtu() int32 {
	if p.MTU <= 0 {
		return 1400
	}
	return p.MTU
}

func bindingPort(b mita.PortBinding) string {
	if b.PortRange != "" {
		return b.PortRange
	}
	return strconv.Itoa(int(b.Port))
}

// HiddifyLink matches the link format produced by Hiddify Manager for mieru.
func (p Profile) HiddifyLink() string {
	var b strings.Builder
	fmt.Fprintf(&b, "mieru://%s:%s@%s/?handshake-mode=%s&mtu=%d&multiplexing=%s",
		p.Username, p.Password, p.hostForURL(), p.handshake(), p.mtu(), p.multiplexing())
	for _, pb := range p.Ports {
		fmt.Fprintf(&b, "&port=%s&protocol=%s", bindingPort(pb), strings.ToUpper(pb.Protocol))
	}
	if p.TrafficPattern != "" {
		b.WriteString("&traffic-pattern=")
		b.WriteString(url.QueryEscape(p.TrafficPattern))
	}
	if p.Remark != "" {
		b.WriteString("#")
		b.WriteString(url.PathEscape(p.Remark))
	}
	return b.String()
}

// SimpleLink is the official mieru simple sharing link (mierus://).
func (p Profile) SimpleLink() string {
	var b strings.Builder
	fmt.Fprintf(&b, "mierus://%s:%s@%s?mtu=%d&multiplexing=%s&handshake-mode=%s&profile=default",
		p.Username, p.Password, p.hostForURL(), p.mtu(), p.multiplexing(), p.handshake())
	for _, pb := range p.Ports {
		fmt.Fprintf(&b, "&port=%s&protocol=%s", bindingPort(pb), strings.ToUpper(pb.Protocol))
	}
	if p.TrafficPattern != "" {
		b.WriteString("&traffic-pattern=")
		b.WriteString(url.QueryEscape(p.TrafficPattern))
	}
	return b.String()
}

// ClashYAML renders a mihomo/Clash Meta profile with one proxy per port binding.
func (p Profile) ClashYAML() string {
	var b strings.Builder
	b.WriteString("# Mieru Panel — mihomo / Clash Meta profile\n")
	b.WriteString("mixed-port: 7890\nallow-lan: false\nmode: rule\nlog-level: info\nipv6: true\n")
	b.WriteString("proxies:\n")
	names := make([]string, 0, len(p.Ports))
	for _, pb := range p.Ports {
		name := fmt.Sprintf("%s · mieru %s %s", p.Username, strings.ToUpper(pb.Protocol), bindingPort(pb))
		if p.Remark != "" {
			name = p.Remark + " · " + strings.ToUpper(pb.Protocol) + " " + bindingPort(pb)
		}
		names = append(names, name)
		b.WriteString("  - name: " + yamlQuote(name) + "\n")
		b.WriteString("    type: mieru\n")
		b.WriteString("    server: " + yamlQuote(p.Host) + "\n")
		if pb.PortRange != "" {
			b.WriteString("    port-range: " + yamlQuote(pb.PortRange) + "\n")
		} else {
			fmt.Fprintf(&b, "    port: %d\n", pb.Port)
		}
		b.WriteString("    transport: " + strings.ToUpper(pb.Protocol) + "\n")
		b.WriteString("    udp: true\n")
		b.WriteString("    username: " + yamlQuote(p.Username) + "\n")
		b.WriteString("    password: " + yamlQuote(p.Password) + "\n")
		b.WriteString("    multiplexing: " + p.multiplexing() + "\n")
		b.WriteString("    handshake-mode: " + p.handshake() + "\n")
		if p.TrafficPattern != "" {
			b.WriteString("    traffic-pattern: " + yamlQuote(p.TrafficPattern) + "\n")
		}
	}
	b.WriteString("proxy-groups:\n")
	b.WriteString("  - name: PROXY\n    type: select\n    proxies:\n")
	for _, n := range names {
		b.WriteString("      - " + yamlQuote(n) + "\n")
	}
	b.WriteString("      - DIRECT\n")
	b.WriteString("rules:\n  - MATCH,PROXY\n")
	return b.String()
}

func yamlQuote(s string) string {
	return strconv.Quote(s)
}
