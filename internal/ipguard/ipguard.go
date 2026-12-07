// Package ipguard contains shared helpers for the subscription guard and the
// global nftables IP guard: address normalisation, salted hashing, CIDR
// whitelists and sliding-window accounting.
package ipguard

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"strings"
)

// IPv6Prefix is the number of leading bits that identify one IPv6 subscriber.
// Privacy addresses rotate inside a /64, so counting full addresses would turn
// a single device into many "unique" IPs.
const IPv6Prefix = 64

// Normalize parses raw (optionally host:port) and returns a canonical key.
// IPv4-mapped IPv6 is unmapped; IPv6 is masked to v6Prefix bits.
func Normalize(raw string, v6Prefix int) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		s = ap.Addr().String()
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return "", false
	}
	a = a.Unmap()
	if a.Is4() {
		return a.String(), true
	}
	if v6Prefix <= 0 || v6Prefix > 128 {
		v6Prefix = IPv6Prefix
	}
	p, err := a.Prefix(v6Prefix)
	if err != nil {
		return "", false
	}
	return p.Addr().String(), true
}

// Addr parses a concrete address (no port) for whitelist matching.
func Addr(raw string) (netip.Addr, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, false
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		s = ap.Addr().String()
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

// Hash returns a deterministic, non-reversible key for an already normalized
// address. The panel never stores plain client IPs for subscription fetches.
func Hash(secret []byte, normalized string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(normalized))
	sum := mac.Sum(nil)
	return hex.EncodeToString(sum[:16])
}

// ParseCIDRs validates a whitespace/comma separated CIDR list.
func ParseCIDRs(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, fmt.Errorf("invalid CIDR %q", part)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// Whitelisted reports whether raw falls into one of the prefixes.
func Whitelisted(raw string, prefixes []netip.Prefix) bool {
	a, ok := Addr(raw)
	if !ok {
		return false
	}
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
