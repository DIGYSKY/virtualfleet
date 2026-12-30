package docker

import (
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestIsolatedContainerHasNoNetwork(t *testing.T) {
	b := newBlueprint()
	spec := instance.Spec{Image: "web", Network: "shop", NICs: []string{"other"}, Ports: []instance.Port{{Host: 80, Container: 80, Protocol: "tcp"}}}
	if err := b.apply(instance.Spec{}, spec, surroundings{}, everything); err != nil {
		t.Fatal(err)
	}
	if len(b.networks) == 0 || len(b.host.PortBindings) == 0 {
		t.Fatalf("this blueprint shows nothing: %+v", b)
	}
	b.isolate()
	if !b.host.NetworkMode.IsNone() || len(b.networks) > 0 || len(b.host.PortBindings) > 0 || len(b.config.ExposedPorts) > 0 {
		t.Errorf("host = %+v, networks = %v", b.host, b.networks)
	}
}
