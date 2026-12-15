package warp

import (
	"strings"
	"testing"
)

func testProfile() *Profile {
	return &Profile{
		PrivateKey:    "cHJpdmF0ZQ==",
		PeerPublicKey: "cGVlcg==",
		AddressV4:     "172.16.0.2",
		AddressV6:     "2606:4700:110::1",
		Endpoint:      "engage.cloudflareclient.com:2408",
	}
}

func TestFormatEndpoint(t *testing.T) {
	cases := []struct {
		in   apiEndpoint
		want string
	}{
		{apiEndpoint{Host: "engage.cloudflareclient.com:2408"}, "engage.cloudflareclient.com:2408"},
		{apiEndpoint{Host: "engage.cloudflareclient.com", Ports: []int{500}}, "engage.cloudflareclient.com:500"},
		{apiEndpoint{V4: "162.159.192.8:0", Host: "engage.cloudflareclient.com:2408", Ports: []int{2408}}, "162.159.192.8:2408"},
		{apiEndpoint{V6: "[2606:4700:d0::a29f:c008]:0"}, "[2606:4700:d0::a29f:c008]:2408"},
		{apiEndpoint{}, ""},
	}
	for _, tc := range cases {
		if got := formatEndpoint(tc.in); got != tc.want {
			t.Errorf("formatEndpoint(%+v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRenderNetdev(t *testing.T) {
	out := RenderNetdev(testProfile())
	for _, want := range []string{
		"[NetDev]", "Name=noctra-warp", "Kind=wireguard",
		"PrivateKey=cHJpdmF0ZQ==", "PublicKey=cGVlcg==",
		"Endpoint=engage.cloudflareclient.com:2408",
		"AllowedIPs=0.0.0.0/0,::/0", "RouteTable=51820", "PersistentKeepalive=25",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("netdev is missing %q:\n%s", want, out)
		}
	}
}

func TestRenderNetwork(t *testing.T) {
	out := RenderNetwork(testProfile(), RouteOptions{UID: 1001, Priority: 1005})
	for _, want := range []string{
		"[Match]", "Name=noctra-warp",
		"Address=172.16.0.2/32", "Address=2606:4700:110::1/128",
		"[RoutingPolicyRule]", "User=1001", "Family=both", "Table=51820", "Priority=1005",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("network is missing %q:\n%s", want, out)
		}
	}
}

func TestRenderNetworkNoIPv6(t *testing.T) {
	p := testProfile()
	p.AddressV6 = ""
	netdev := RenderNetdev(p)
	if strings.Contains(netdev, "::/0") {
		t.Errorf("netdev must not route IPv6 without an address:\n%s", netdev)
	}
	network := RenderNetwork(p, RouteOptions{UID: 42})
	if strings.Contains(network, "Address=2606") {
		t.Errorf("network must not contain an IPv6 address:\n%s", network)
	}
	if !strings.Contains(network, "Priority=1000") {
		t.Errorf("default priority is missing:\n%s", network)
	}
}

func TestFreePriority(t *testing.T) {
	out := "0:\tfrom all lookup local\n1000:\tfrom all uidrange 1001-1001 lookup 51820\n1001:\tfrom all lookup other\n32766:\tfrom all lookup main\n"
	if got := freePriority(out); got != 1002 {
		t.Fatalf("freePriority = %d, want 1002", got)
	}
	if got := freePriority(""); got != DefaultPriority {
		t.Fatalf("freePriority(empty) = %d, want %d", got, DefaultPriority)
	}
}

func TestProfileValidate(t *testing.T) {
	if err := (*Profile)(nil).Validate(); err == nil {
		t.Fatal("nil profile must be rejected")
	}
	p := testProfile()
	if err := p.Validate(); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}
	p.PeerPublicKey = ""
	if err := p.Validate(); err == nil {
		t.Fatal("profile without peer key must be rejected")
	}
}
