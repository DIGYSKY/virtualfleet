//go:build integration && linux

package nodeguard

import (
	"net"
	"slices"
	"testing"
)

// It only reads, on the machine that runs the test.
func TestLookAtThisMachine(t *testing.T) {
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	port := uint16(l.Addr().(*net.TCPAddr).Port) //nolint:gosec // a port
	state, err := NewMachine().Look(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("firewall: %+v", state.Firewall)
	for _, link := range state.Links {
		t.Logf("link: %+v", link)
	}
	for _, p := range state.Ports {
		t.Logf("port: %+v", p)
	}
	i := slices.IndexFunc(state.Ports, func(p Port) bool { return p.Protocol == "tcp" && p.Port == port })
	if i < 0 || state.Ports[i].Program != "nodeguard.test" {
		t.Errorf("the port of this test is not found: %d", port)
	}
}
