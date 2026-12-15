package warp

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	IfaceName       = "noctra-warp"
	RouteTableID    = 51820
	DefaultPriority = 1000
	NetdevFileName  = "90-noctra-warp.netdev"
	NetworkFileName = "90-noctra-warp.network"
)

// RouteOptions controls which local users are routed through the WARP table.
type RouteOptions struct {
	UID      int
	Priority int
}

func withPrefix(addr, prefix string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	if strings.Contains(addr, "/") {
		return addr
	}
	return addr + prefix
}

func (p *Profile) ipv6Enabled() bool {
	return p != nil && strings.TrimSpace(p.AddressV6) != ""
}

// RenderNetdev returns the systemd.netdev file for the WARP interface.
func RenderNetdev(p *Profile) string {
	var b strings.Builder
	b.WriteString("# Managed by Noctra UI (WARP exit). Do not edit.\n")
	b.WriteString("[NetDev]\n")
	b.WriteString("Name=" + IfaceName + "\n")
	b.WriteString("Kind=wireguard\n")
	b.WriteString("Description=Noctra UI WARP exit\n\n")
	b.WriteString("[WireGuard]\n")
	b.WriteString("PrivateKey=" + p.PrivateKey + "\n\n")
	b.WriteString("[WireGuardPeer]\n")
	b.WriteString("PublicKey=" + p.PeerPublicKey + "\n")
	b.WriteString("Endpoint=" + p.Endpoint + "\n")
	allowed := "0.0.0.0/0"
	if p.ipv6Enabled() {
		allowed += ",::/0"
	}
	b.WriteString("AllowedIPs=" + allowed + "\n")
	b.WriteString("PersistentKeepalive=25\n")
	fmt.Fprintf(&b, "RouteTable=%d\n", RouteTableID)
	return b.String()
}

// RenderNetwork returns the systemd.network file: addresses plus a policy
// rule that sends traffic of the given UID into the WARP routing table.
func RenderNetwork(p *Profile, opts RouteOptions) string {
	priority := opts.Priority
	if priority <= 0 {
		priority = DefaultPriority
	}
	var b strings.Builder
	b.WriteString("# Managed by Noctra UI (WARP exit). Do not edit.\n")
	b.WriteString("[Match]\n")
	b.WriteString("Name=" + IfaceName + "\n\n")
	b.WriteString("[Network]\n")
	b.WriteString("Address=" + withPrefix(p.AddressV4, "/32") + "\n")
	if p.ipv6Enabled() {
		b.WriteString("Address=" + withPrefix(p.AddressV6, "/128") + "\n")
	}
	b.WriteString("IPForward=no\n")
	b.WriteString("IPv6AcceptRA=no\n")
	if opts.UID > 0 {
		fmt.Fprintf(&b, "\n[RoutingPolicyRule]\nUser=%d\nFamily=both\nTable=%d\nPriority=%d\n",
			opts.UID, RouteTableID, priority)
	}
	return b.String()
}

// freePriority picks the first unused routing rule priority starting at
// DefaultPriority. Existing rules are parsed from `ip rule show` output.
func freePriority(out string) int {
	used := map[int]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		head, _, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimSpace(head)); err == nil {
			used[n] = true
		}
	}
	for p := DefaultPriority; p < DefaultPriority+100; p++ {
		if !used[p] {
			return p
		}
	}
	return DefaultPriority
}
