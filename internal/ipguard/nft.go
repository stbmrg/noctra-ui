package ipguard

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Table is the dedicated nftables table owned by the panel. It never touches
// other tables, so enabling or disabling the guard cannot break the rest of
// the host firewall.
const Table = "noctra_guard"

// NFT wraps the nft binary. An empty Bin means "nft" from PATH.
type NFT struct {
	Bin string
}

func (n NFT) binary() string {
	if strings.TrimSpace(n.Bin) != "" {
		return n.Bin
	}
	if p, err := exec.LookPath("nft"); err == nil {
		return p
	}
	for _, p := range []string{"/usr/sbin/nft", "/sbin/nft", "/usr/bin/nft"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "nft"
}

// Available reports whether the nft binary can be found.
func (n NFT) Available() bool {
	_, err := exec.LookPath(n.binary())
	return err == nil
}

// BuildTableScript renders the table: dynamic source sets with a fixed size
// and timeout. When a set is full, the update statement fails, the membership
// accept rule does not match, and the trailing drop rule rejects the new
// connection. Established connections are untouched.
func BuildTableScript(table string, ports []PortRange, maxEntries int, timeout time.Duration) (string, error) {
	if len(ports) == 0 {
		return "", fmt.Errorf("no ports")
	}
	if maxEntries < 1 {
		return "", fmt.Errorf("invalid set size")
	}
	minutes := int(timeout.Round(time.Minute) / time.Minute)
	if minutes < 1 {
		minutes = 1
	}
	svc := serviceSet(ports)
	var b strings.Builder
	fmt.Fprintf(&b, "table inet %s {\n", table)
	fmt.Fprintf(&b, "\tset sources4 { type ipv4_addr; flags dynamic,timeout; timeout %dm; size %d; }\n", minutes, maxEntries)
	fmt.Fprintf(&b, "\tset sources6 { type ipv6_addr; flags dynamic,timeout; timeout %dm; size %d; }\n", minutes, maxEntries)
	b.WriteString("\tchain input {\n")
	b.WriteString("\t\ttype filter hook input priority -10; policy accept;\n")
	for _, proto := range []string{"tcp", "udp"} {
		fmt.Fprintf(&b, "\t\tmeta nfproto ipv4 %s dport %s ct state new update @sources4 { ip saddr }\n", proto, svc)
		fmt.Fprintf(&b, "\t\tmeta nfproto ipv4 %s dport %s ct state new ip saddr @sources4 accept\n", proto, svc)
		fmt.Fprintf(&b, "\t\tmeta nfproto ipv4 %s dport %s ct state new drop\n", proto, svc)
		fmt.Fprintf(&b, "\t\tmeta nfproto ipv6 %s dport %s ct state new update @sources6 { ip6 saddr }\n", proto, svc)
		fmt.Fprintf(&b, "\t\tmeta nfproto ipv6 %s dport %s ct state new ip6 saddr @sources6 accept\n", proto, svc)
		fmt.Fprintf(&b, "\t\tmeta nfproto ipv6 %s dport %s ct state new drop\n", proto, svc)
	}
	b.WriteString("\t}\n}\n")
	return b.String(), nil
}

func serviceSet(ports []PortRange) string {
	if len(ports) == 1 {
		return ports[0].String()
	}
	parts := make([]string, 0, len(ports))
	for _, p := range ports {
		parts = append(parts, p.String())
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}

// Apply replaces the panel-owned table with a fresh one.
func (n NFT) Apply(ctx context.Context, table string, ports []PortRange, maxEntries int, timeout time.Duration) error {
	script, err := BuildTableScript(table, ports, maxEntries, timeout)
	if err != nil {
		return err
	}
	_ = n.Remove(ctx, table)
	cmd := exec.CommandContext(ctx, n.binary(), "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft apply: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Remove deletes the panel-owned table, ignoring "does not exist".
func (n NFT) Remove(ctx context.Context, table string) error {
	cmd := exec.CommandContext(ctx, n.binary(), "delete", "table", "inet", table)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	msg := strings.ToLower(string(out))
	if strings.Contains(msg, "no such file") || strings.Contains(msg, "does not exist") {
		return nil
	}
	return fmt.Errorf("nft remove: %v: %s", err, strings.TrimSpace(string(out)))
}

// Applied reports whether the panel-owned table currently exists.
func (n NFT) Applied(ctx context.Context, table string) bool {
	if !n.Available() {
		return false
	}
	return exec.CommandContext(ctx, n.binary(), "list", "table", "inet", table).Run() == nil
}

// PortTokens converts mieru port bindings into nft-friendly tokens. It is kept
// here so tests can cover the happy path without importing the mita package.
func PortTokens(singles []int, ranges []string) []string {
	out := make([]string, 0, len(singles)+len(ranges))
	for _, p := range singles {
		if p > 0 {
			out = append(out, strconv.Itoa(p))
		}
	}
	for _, r := range ranges {
		if strings.TrimSpace(r) != "" {
			out = append(out, strings.TrimSpace(r))
		}
	}
	return out
}

// ApplyScript feeds an arbitrary script to nft -f. Callers are responsible for
// scoping the script to a panel-owned table.
func (n NFT) ApplyScript(ctx context.Context, script string) error {
	cmd := exec.CommandContext(ctx, n.binary(), "-f", "-")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft script: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ListTableJSON returns `nft -j list table` output for parsing.
func (n NFT) ListTableJSON(ctx context.Context, table string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, n.binary(), "-j", "list", "table", "inet", table).Output()
	if err != nil {
		return nil, fmt.Errorf("nft list table: %w", err)
	}
	return out, nil
}

// AddElement appends a value to a named set (the set defines the timeout).
func (n NFT) AddElement(ctx context.Context, table, set, value string) error {
	if _, ok := Addr(value); !ok {
		return fmt.Errorf("invalid address %q", value)
	}
	out, err := exec.CommandContext(ctx, n.binary(), "add", "element", "inet", table, set, "{", value, "}").CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft add element: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (n NFT) DeleteElement(ctx context.Context, table, set, value string) error {
	if _, ok := Addr(value); !ok {
		return fmt.Errorf("invalid address %q", value)
	}
	out, err := exec.CommandContext(ctx, n.binary(), "delete", "element", "inet", table, set, "{", value, "}").CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft delete element: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (n NFT) FlushSet(ctx context.Context, table, set string) error {
	out, err := exec.CommandContext(ctx, n.binary(), "flush", "set", "inet", table, set).CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft flush set: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
