package main

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/config"
	"github.com/stbmrg/noctra-ui/internal/store"
)

type seededBinding struct {
	Port      int    `json:"port"`
	PortRange string `json:"portRange"`
	Protocol  string `json:"protocol"`
}

func TestSeedInitialPorts(t *testing.T) {
	cases := []struct {
		name      string
		tcp       string
		udp       string
		wantTCP   int
		wantUDP   string
		wantPorts int
	}{
		{name: "custom ports", tcp: "12345", udp: "23456-23460", wantTCP: 12345, wantUDP: "23456-23460", wantPorts: 2},
		{name: "udp disabled", tcp: "22345", udp: "none", wantTCP: 22345, wantPorts: 1},
		{name: "invalid falls back", tcp: "not-a-port", udp: "bad", wantTCP: 42242, wantUDP: "20200-20210", wantPorts: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			if err := st.Migrate(); err != nil {
				t.Fatal(err)
			}
			cfg := &config.Config{PanelURL: "https://panel.example.com", InitialTCPPort: tc.tcp, InitialUDPRange: tc.udp}
			if err := seed(st, cfg); err != nil {
				t.Fatal(err)
			}
			raw, err := st.GetServerConfig()
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				PortBindings []seededBinding `json:"portBindings"`
			}
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				t.Fatalf("server_config is not valid JSON: %v\n%s", err, raw)
			}
			if len(got.PortBindings) != tc.wantPorts {
				t.Fatalf("got %d bindings, want %d: %s", len(got.PortBindings), tc.wantPorts, raw)
			}
			if got.PortBindings[0].Protocol != "TCP" || got.PortBindings[0].Port != tc.wantTCP {
				t.Fatalf("TCP binding = %+v, want port %d", got.PortBindings[0], tc.wantTCP)
			}
			if tc.wantPorts == 2 {
				if got.PortBindings[1].Protocol != "UDP" || got.PortBindings[1].PortRange != tc.wantUDP {
					t.Fatalf("UDP binding = %+v, want range %s", got.PortBindings[1], tc.wantUDP)
				}
			}
		})
	}
}
