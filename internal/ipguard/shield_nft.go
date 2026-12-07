package ipguard

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// BuildShieldScript renders the scanner-shield table. The chain only records
// traffic to trap ports and drops traffic from banned sources to the mieru and
// trap ports; the panel, SSH and everything else stay untouched.
func BuildShieldScript(table string, trapPorts []int, mieru []PortRange, scanTimeout, banTimeout time.Duration) (string, error) {
	if len(trapPorts) == 0 {
		return "", fmt.Errorf("no trap ports")
	}
	protected := map[int]bool{}
	for _, p := range trapPorts {
		if p < 1 || p > 65535 {
			return "", fmt.Errorf("invalid trap port %d", p)
		}
		protected[p] = true
	}
	for _, r := range mieru {
		if r.Lo < 1 || r.Hi > 65535 || r.Lo > r.Hi {
			return "", fmt.Errorf("invalid mieru range %s", r)
		}
		for p := r.Lo; p <= r.Hi; p++ {
			if protected[p] {
				return "", fmt.Errorf("trap port %d overlaps mieru ports", p)
			}
		}
	}
	scanMin := int(scanTimeout.Round(time.Minute) / time.Minute)
	if scanMin < 1 {
		scanMin = 1
	}
	banMin := int(banTimeout.Round(time.Minute) / time.Minute)
	if banMin < 1 {
		banMin = 1
	}
	traps := serviceSet(portRangesFromSorted(trapPorts))
	protectedRanges := append([]PortRange(nil), mieru...)
	protectedRanges = append(protectedRanges, portRangesFromSorted(trapPorts)...)

	var b strings.Builder
	fmt.Fprintf(&b, "table inet %s {\n", table)
	fmt.Fprintf(&b, "\tset scanners4 { type ipv4_addr; flags dynamic,timeout; timeout %dm; }\n", scanMin)
	fmt.Fprintf(&b, "\tset scanners6 { type ipv6_addr; flags dynamic,timeout; timeout %dm; }\n", scanMin)
	fmt.Fprintf(&b, "\tset banned4 { type ipv4_addr; flags dynamic,timeout; timeout %dm; }\n", banMin)
	fmt.Fprintf(&b, "\tset banned6 { type ipv6_addr; flags dynamic,timeout; timeout %dm; }\n", banMin)
	b.WriteString("\tchain input {\n\t\ttype filter hook input priority -20; policy accept;\n")
	fmt.Fprintf(&b, "\t\ttcp dport %s ct state new update @scanners4 { ip saddr }\n", traps)
	fmt.Fprintf(&b, "\t\tudp dport %s ct state new update @scanners4 { ip saddr }\n", traps)
	fmt.Fprintf(&b, "\t\ttcp dport %s ct state new update @scanners6 { ip6 saddr }\n", traps)
	fmt.Fprintf(&b, "\t\tudp dport %s ct state new update @scanners6 { ip6 saddr }\n", traps)
	fmt.Fprintf(&b, "\t\tip saddr @banned4 tcp dport %s drop\n", serviceSet(protectedRanges))
	fmt.Fprintf(&b, "\t\tip saddr @banned4 udp dport %s drop\n", serviceSet(protectedRanges))
	fmt.Fprintf(&b, "\t\tip6 saddr @banned6 tcp dport %s drop\n", serviceSet(protectedRanges))
	fmt.Fprintf(&b, "\t\tip6 saddr @banned6 udp dport %s drop\n", serviceSet(protectedRanges))
	b.WriteString("\t}\n}\n")
	return b.String(), nil
}

func portRangesFromSorted(ports []int) []PortRange {
	var out []PortRange
	for i := 0; i < len(ports); {
		j := i
		for j+1 < len(ports) && ports[j+1] == ports[j]+1 {
			j++
		}
		out = append(out, PortRange{Lo: ports[i], Hi: ports[j]})
		i = j + 1
	}
	return out
}

// SetEntry is one element of an nftables set.
type SetEntry struct {
	Value   string
	Expires int64
}

// ParseShieldTable extracts scanners/banned elements from `nft -j list table`.
func ParseShieldTable(data []byte) (map[string][]SetEntry, error) {
	type elem struct {
		Val     string `json:"val"`
		Expires int64  `json:"expires"`
	}
	type set struct {
		Name string `json:"name"`
		Elem []struct {
			Elem elem `json:"elem"`
		} `json:"elem"`
	}
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	out := map[string][]SetEntry{}
	for _, item := range doc.Nftables {
		raw, ok := item["set"]
		if !ok {
			continue
		}
		var s set
		if err := json.Unmarshal(raw, &s); err != nil {
			continue
		}
		if s.Name == "" {
			continue
		}
		entries := make([]SetEntry, 0, len(s.Elem))
		for _, e := range s.Elem {
			if e.Elem.Val == "" {
				continue
			}
			entries = append(entries, SetEntry{Value: e.Elem.Val, Expires: e.Elem.Expires})
		}
		out[s.Name] = entries
	}
	return out, nil
}
