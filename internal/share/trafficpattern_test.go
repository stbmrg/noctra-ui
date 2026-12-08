package share

import (
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func TestTrafficPatternBase64(t *testing.T) {
	if got := TrafficPatternBase64(nil); got != "" {
		t.Fatalf("nil pattern = %q", got)
	}
	if got := TrafficPatternBase64(&mita.TrafficPattern{}); got != "" {
		t.Fatalf("empty pattern = %q", got)
	}
	tp := &mita.TrafficPattern{
		Seed:        7,
		TCPFragment: &mita.TCPFragment{Enable: true, MaxSleepMs: 20},
		Nonce:       &mita.NoncePattern{Type: "NONCE_TYPE_PRINTABLE_SUBSET"},
		Padding:     &mita.PaddingPattern{MaxEndPaddingLen: 32},
		LowEntropy:  &mita.LowEntropyPattern{Mode: "LOW_ENTROPY_MODE_56", MaskRotation: "LOW_ENTROPY_MASK_ROTATE_RIGHT_4"},
	}
	const want = "CAcaBAgBEBQiAggCKgIQIDIECAQQBA=="
	if got := TrafficPatternBase64(tp); got != want {
		t.Fatalf("TrafficPatternBase64 = %q, want %q", got, want)
	}
	if got := TrafficPatternBase64(&mita.TrafficPattern{LowEntropy: &mita.LowEntropyPattern{Mode: "LOW_ENTROPY_MODE_OFF"}}); got != "" {
		t.Fatalf("disabled low entropy should not be emitted: %q", got)
	}
}
