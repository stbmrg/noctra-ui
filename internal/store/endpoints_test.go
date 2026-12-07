package store

import (
	"path/filepath"
	"testing"

	"github.com/stbmrg/noctra-ui/internal/mita"
)

func TestEndpointsReplaceAndList(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	endpoints := []*Endpoint{
		{Name: "exit-2", Host: "198.51.100.20", Enabled: true, PortBindings: []mita.PortBinding{
			{Port: 42242, Protocol: "TCP"},
			{PortRange: "20200-20210", Protocol: "UDP"},
		}},
		{Name: "exit-3", Host: "2001:db8::20", Enabled: false, PortBindings: []mita.PortBinding{
			{Port: 43333, Protocol: "TCP"},
		}},
	}
	if err := st.ReplaceEndpoints(endpoints); err != nil {
		t.Fatal(err)
	}
	got, err := st.ListEndpoints()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d endpoints, want 2", len(got))
	}
	if got[0].Name != "exit-2" || got[0].Host != "198.51.100.20" || !got[0].Enabled {
		t.Fatalf("unexpected first endpoint: %#v", got[0])
	}
	if len(got[0].PortBindings) != 2 || got[0].PortBindings[1].PortRange != "20200-20210" || got[0].PortBindings[1].Protocol != "UDP" {
		t.Fatalf("port bindings were not preserved: %#v", got[0].PortBindings)
	}
	if got[1].Enabled || got[1].Host != "2001:db8::20" {
		t.Fatalf("unexpected second endpoint: %#v", got[1])
	}

	if err := st.ReplaceEndpoints([]*Endpoint{{Name: "only", Host: "203.0.113.5", Enabled: true, PortBindings: []mita.PortBinding{{Port: 42242, Protocol: "TCP"}}}}); err != nil {
		t.Fatal(err)
	}
	got, err = st.ListEndpoints()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "only" {
		t.Fatalf("replace did not clear old endpoints: %#v", got)
	}
}

func TestEndpointsEmptyList(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceEndpoints(nil); err != nil {
		t.Fatal(err)
	}
	got, err := st.ListEndpoints()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no endpoints, got %#v", got)
	}
}
