// Package cascade manages the local mieru connector used by an entry server
// to reach an exit mita server.
package cascade

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

// BuildClientConfig turns a mieru sharing link into a complete local client
// configuration. mieru itself decodes both mierus:// and mieru:// links; this
// keeps traffic-pattern and future profile fields compatible with the server.
func BuildClientConfig(ctx context.Context, mieruBin, link string, socksPort, rpcPort int) ([]byte, error) {
	link = strings.TrimSpace(link)
	if link == "" {
		return nil, fmt.Errorf("cascade link is empty")
	}
	if !strings.HasPrefix(link, "mierus://") && !strings.HasPrefix(link, "mieru://") {
		return nil, fmt.Errorf("cascade link must start with mierus:// or mieru://")
	}
	if socksPort < 1025 || socksPort > 65535 {
		return nil, fmt.Errorf("local SOCKS5 port must be 1025..65535")
	}
	if rpcPort < 1025 || rpcPort > 65535 {
		return nil, fmt.Errorf("local RPC port must be 1025..65535")
	}
	if socksPort == rpcPort {
		return nil, fmt.Errorf("local SOCKS5 and RPC ports must differ")
	}
	bin := strings.TrimSpace(mieruBin)
	if bin == "" {
		bin = "/usr/local/bin/mieru"
	}
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, "explain", "config", link)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("mieru explain config: %s", msg)
	}
	var root map[string]any
	if err := json.Unmarshal(out, &root); err != nil {
		return nil, fmt.Errorf("decode mieru client config: %w", err)
	}
	profiles, ok := root["profiles"].([]any)
	if !ok || len(profiles) == 0 {
		return nil, fmt.Errorf("cascade link contains no profiles")
	}
	activeProfile := "default"
	if first, ok := profiles[0].(map[string]any); ok {
		if name, ok := first["profileName"].(string); ok && strings.TrimSpace(name) != "" {
			activeProfile = name
		}
	}
	root["activeProfile"] = activeProfile
	root["rpcPort"] = rpcPort
	root["socks5Port"] = socksPort
	root["socks5ListenLAN"] = false
	root["loggingLevel"] = "INFO"
	return json.MarshalIndent(root, "", "  ")
}

// EgressProxyFor returns the local SOCKS5 proxy that mita on the entry server
// must use for this cascade.
func EgressProxyFor(c *store.Cascade) mita.EgressProxy {
	name := fmt.Sprintf("cascade-%d", c.ID)
	return mita.EgressProxy{
		Name:     name,
		Protocol: "SOCKS5_PROXY_PROTOCOL",
		Host:     "127.0.0.1",
		Port:     int32(c.LocalSocksPort),
	}
}

// EgressRuleFor returns the managed rule for a cascade. User rules are placed
// before it so an explicit DIRECT/BLOCK rule still wins. The "manual" route
// mode adds no managed rule: only rules with the CASCADE action use the tunnel.
func EgressRuleFor(c *store.Cascade) mita.EgressRule {
	name := fmt.Sprintf("cascade-%d", c.ID)
	rule := mita.EgressRule{Action: "PROXY", ProxyNames: []string{name}}
	switch c.RouteMode {
	case "manual":
		return mita.EgressRule{}
	case "rules":
		rule.IPRanges = splitList(c.RouteIPs)
		rule.DomainNames = splitList(c.RouteDomains)
		return rule
	default:
		rule.IPRanges = []string{"*"}
		rule.DomainNames = []string{"*"}
		return rule
	}
}

func splitList(v string) []string {
	var out []string
	for _, item := range strings.FieldsFunc(v, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
	}) {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

// CheckLocalSocks verifies that the connector is listening on localhost.
func CheckLocalSocks(c *store.Cascade) error {
	if c == nil {
		return fmt.Errorf("cascade is nil")
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(c.LocalSocksPort))
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).Dial("tcp", addr)
	if err != nil {
		return fmt.Errorf("local SOCKS5 %s: %w", addr, err)
	}
	_ = conn.Close()
	return nil
}
