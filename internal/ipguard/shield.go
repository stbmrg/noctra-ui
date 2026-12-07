package ipguard

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// ShieldTable is the panel-owned nftables table for the scanner shield.
const ShieldTable = "noctra_shield"

const (
	trapPortMin = 20000
	trapPortMax = 65000
)

// RandomTrapCount returns a random number of trap ports in [15, 30].
func RandomTrapCount(rng io.Reader) (int, error) {
	if rng == nil {
		rng = rand.Reader
	}
	var b [1]byte
	if _, err := io.ReadFull(rng, b[:]); err != nil {
		return 0, err
	}
	return 15 + int(b[0])%16, nil
}

// GenerateTrapPorts picks count distinct random ports from the high range,
// skipping every port in exclude. Ports are unique per panel installation and
// are stored in the settings table.
func GenerateTrapPorts(count int, exclude map[int]bool, rng io.Reader) ([]int, error) {
	if count < 1 || count > 512 {
		return nil, fmt.Errorf("invalid trap port count %d", count)
	}
	if rng == nil {
		rng = rand.Reader
	}
	span := trapPortMax - trapPortMin + 1
	if count > span-len(exclude) {
		return nil, fmt.Errorf("not enough free ports")
	}
	seen := make(map[int]bool, count)
	out := make([]int, 0, count)
	var buf [4]byte
	for len(out) < count {
		if _, err := io.ReadFull(rng, buf[:]); err != nil {
			return nil, err
		}
		p := trapPortMin + int(binary.BigEndian.Uint32(buf[:])%uint32(span))
		if exclude[p] || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Ints(out)
	return out, nil
}

// ParsePortList accepts comma/space separated ports and ranges ("30000-30009").
func ParsePortList(raw string) ([]int, error) {
	seen := make(map[int]bool)
	var out []int
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	}) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi := part, part
		if a, b, ok := strings.Cut(part, "-"); ok {
			lo, hi = strings.TrimSpace(a), strings.TrimSpace(b)
		}
		l, err1 := strconv.Atoi(lo)
		h, err2 := strconv.Atoi(hi)
		if err1 != nil || err2 != nil || l < 1 || h > 65535 || l > h {
			return nil, fmt.Errorf("invalid port %q", part)
		}
		for p := l; p <= h; p++ {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
			if len(out) > 512 {
				return nil, fmt.Errorf("too many ports")
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty port list")
	}
	sort.Ints(out)
	return out, nil
}

// FormatPortList compresses consecutive ports into ranges for compact display.
func FormatPortList(ports []int) string {
	if len(ports) == 0 {
		return ""
	}
	sorted := append([]int(nil), ports...)
	sort.Ints(sorted)
	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && sorted[j+1] == sorted[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, strconv.Itoa(sorted[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", sorted[i], sorted[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}
