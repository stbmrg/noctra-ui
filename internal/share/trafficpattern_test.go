package share

import (
	"bytes"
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

func TestTrafficPatternExtendedTCPFragment(t *testing.T) {
	tp := &mita.TrafficPattern{
		TCPFragment: &mita.TCPFragment{
			Enable: true, MaxSleepMs: 20,
			Target: mita.TCPFragmentTargetFirstWrite, MinLen: 8, MaxLen: 16, MaxFragments: 2,
		},
	}
	const want = "GgwIARAUGAEgCCgQMAI="
	if got := TrafficPatternBase64(tp); got != want {
		t.Fatalf("TrafficPatternBase64 = %q, want %q", got, want)
	}
	session := &mita.TrafficPattern{TCPFragment: &mita.TCPFragment{Enable: true, MaxSleepMs: 20, Target: mita.TCPFragmentTargetSession}}
	plain := &mita.TrafficPattern{TCPFragment: &mita.TCPFragment{Enable: true, MaxSleepMs: 20}}
	if TrafficPatternBase64(session) != TrafficPatternBase64(plain) {
		t.Fatalf("explicit SESSION target must match the default: %q vs %q",
			TrafficPatternBase64(session), TrafficPatternBase64(plain))
	}
}

func TestClientJSONIncludesTrafficPattern(t *testing.T) {
	tp := &mita.TrafficPattern{LowEntropy: &mita.LowEntropyPattern{Mode: "LOW_ENTROPY_MODE_56", MaskRotation: "LOW_ENTROPY_MASK_ROTATE_RIGHT_4"}}
	p := Profile{
		Username: "u", Password: "p", Host: "203.0.113.1",
		Ports:          []mita.PortBinding{{Port: 42242, Protocol: "TCP"}},
		TrafficPattern: TrafficPatternBase64(tp), TrafficPatternConfig: tp,
	}
	b, err := p.ClientJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(`"trafficPattern"`)) || !bytes.Contains(b, []byte(`LOW_ENTROPY_MODE_56`)) {
		t.Fatalf("client.json does not contain the traffic pattern: %s", b)
	}
}
