package share

import (
	"encoding/base64"
	"strconv"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

// TrafficPatternBase64 serializes a mita traffic pattern into the base64
// protobuf form understood by the official mieru client ("traffic-pattern"
// link parameter and Clash/mihomo profile). An empty pattern returns "".
func TrafficPatternBase64(tp *mita.TrafficPattern) string {
	if tp == nil {
		return ""
	}
	var out []byte
	out = append(out, pbInt(1, int64(tp.Seed))...)
	if tp.UnlockAll {
		out = append(out, pbKey(2, 0)...)
		out = append(out, 1)
	}
	if f := tp.TCPFragment; f != nil && f.Enable {
		var b []byte
		b = append(b, pbInt(1, 1)...)
		b = append(b, pbInt(2, int64(f.MaxSleepMs))...)
		// Fields 3-6 were added in mieru v3.41.0. Older clients ignore
		// unknown protobuf fields, so they are safe to emit unconditionally.
		if f.Target == mita.TCPFragmentTargetFirstWrite {
			b = append(b, pbInt(3, 1)...)
		}
		if f.MinLen > 0 {
			b = append(b, pbInt(4, int64(f.MinLen))...)
		}
		if f.MaxLen > 0 {
			b = append(b, pbInt(5, int64(f.MaxLen))...)
		}
		if f.MaxFragments > 0 {
			b = append(b, pbInt(6, int64(f.MaxFragments))...)
		}
		out = append(out, pbBytes(3, b)...)
	}
	if n := tp.Nonce; n != nil {
		mode := protoNonceType(n.Type)
		if mode != 0 || n.ApplyToAllUDPPacket || n.MinLen > 0 || n.MaxLen > 0 || len(n.CustomHexStrings) > 0 {
			var b []byte
			b = append(b, pbInt(1, int64(mode))...)
			if n.ApplyToAllUDPPacket {
				b = append(b, pbKey(2, 0)...)
				b = append(b, 1)
			}
			b = append(b, pbInt(3, int64(n.MinLen))...)
			b = append(b, pbInt(4, int64(n.MaxLen))...)
			for _, s := range n.CustomHexStrings {
				b = append(b, pbBytes(5, []byte(s))...)
			}
			out = append(out, pbBytes(4, b)...)
		}
	}
	if p := tp.Padding; p != nil && (p.MaxMiddlePaddingLen > 0 || p.MaxEndPaddingLen > 0) {
		var b []byte
		b = append(b, pbInt(1, int64(p.MaxMiddlePaddingLen))...)
		b = append(b, pbInt(2, int64(p.MaxEndPaddingLen))...)
		out = append(out, pbBytes(5, b)...)
	}
	if le := tp.LowEntropy; le != nil {
		if mode := protoLowEntropyMode(le.Mode); mode != 0 {
			var b []byte
			b = append(b, pbInt(1, int64(mode))...)
			b = append(b, pbInt(2, int64(protoLowEntropyRotation(le.MaskRotation)))...)
			out = append(out, pbBytes(6, b)...)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(out)
}

func protoNonceType(v string) int64 {
	switch v {
	case "NONCE_TYPE_PRINTABLE":
		return 1
	case "NONCE_TYPE_PRINTABLE_SUBSET":
		return 2
	case "NONCE_TYPE_FIXED":
		return 3
	default:
		return 0
	}
}

func protoLowEntropyMode(v string) int64 {
	switch v {
	case "LOW_ENTROPY_MODE_32":
		return 1
	case "LOW_ENTROPY_MODE_40":
		return 2
	case "LOW_ENTROPY_MODE_48":
		return 3
	case "LOW_ENTROPY_MODE_56":
		return 4
	default:
		return 0
	}
}

func protoLowEntropyRotation(v string) int64 {
	if v == "" || v == "LOW_ENTROPY_MASK_NO_ROTATION" {
		return 0
	}
	// RIGHT_1..15 map to 1..15, LEFT_1..13 map to 16..208.
	for n := int64(1); n <= 13; n++ {
		if v == "LOW_ENTROPY_MASK_ROTATE_LEFT_"+strconv.FormatInt(n, 10) {
			return n * 16
		}
	}
	for n := int64(1); n <= 15; n++ {
		if v == "LOW_ENTROPY_MASK_ROTATE_RIGHT_"+strconv.FormatInt(n, 10) {
			return n
		}
	}
	return 4 // panel default: right 4
}
