package web

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
	"github.com/stbmrg/noctra-ui/internal/store"
)

func TestProfileCarriesTrafficPatternAndTransportFilter(t *testing.T) {
	s, st := shieldTestServer(t)
	cfg := mita.ServerConfig{
		PortBindings: []mita.PortBinding{{Port: 1541, Protocol: "TCP"}, {PortRange: "1560-1590", Protocol: "UDP"}},
		TrafficPattern: &mita.TrafficPattern{
			TCPFragment: &mita.TCPFragment{Enable: true, MaxSleepMs: 20},
			LowEntropy:  &mita.LowEntropyPattern{Mode: "LOW_ENTROPY_MODE_56", MaskRotation: "LOW_ENTROPY_MASK_ROTATE_RIGHT_4"},
		},
	}
	raw, _ := json.Marshal(cfg)
	if err := st.SetServerConfig(string(raw)); err != nil {
		t.Fatal(err)
	}
	u := &store.User{Username: "tp-user", PasswordEnc: "x", Enabled: true, SubToken: "tok-tp"}
	if err := st.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	v := &userView{User: u, Password: "secret"}

	udp := s.profileFor(httptest.NewRequest("GET", "/sub/tok-tp?transport=udp", nil), v)
	if len(udp.Ports) != 1 || udp.Ports[0].Protocol != "UDP" {
		t.Fatalf("UDP filter ports = %+v", udp.Ports)
	}
	if udp.TrafficPattern == "" {
		t.Fatalf("traffic pattern was not passed to the client profile")
	}
	tcp := s.profileFor(httptest.NewRequest("GET", "/sub/tok-tp?transport=tcp", nil), v)
	if len(tcp.Ports) != 1 || tcp.Ports[0].Protocol != "TCP" {
		t.Fatalf("TCP filter ports = %+v", tcp.Ports)
	}
	all := s.profileFor(httptest.NewRequest("GET", "/sub/tok-tp", nil), v)
	if len(all.Ports) != 2 {
		t.Fatalf("unfiltered ports = %+v", all.Ports)
	}
	if !s.hasLocalTransport("udp") || !s.hasLocalTransport("tcp") || s.hasLocalTransport("quic") {
		t.Fatalf("hasLocalTransport mismatch")
	}
}
