package host

import (
	"context"
	"errors"
	"io/fs"
	"syscall"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
)

// Bridges tells the bridges that VirtualFleet made on this machine.
func (Machine) Bridges() (nodebridge.State, error) {
	return nodebridge.Read(nodebridge.RunDir, nodebridge.StateDir)
}

// ChangeBridge asks the only program that may change the network of this machine.
func (Machine) ChangeBridge(ctx context.Context, o nodebridge.Order) (nodebridge.Answer, error) {
	out, err := nodebridge.Ask(ctx, nodebridge.Socket, o)
	if err != nil {
		return out, unreachable(err, "changes the network of the node", "virtualfleet-network.socket")
	}
	if out.Error != "" {
		return out, instance.Errorf(instance.CodeInvalid, "%s", out.Error)
	}
	return out, nil
}

// unreachable says why one of the services of root does not answer.
func unreachable(err error, does, unit string) error {
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED):
		return instance.Errorf(instance.CodeUnavailable, "the service that %s does not run: see \"systemctl status %s\"", does, unit)
	case errors.Is(err, fs.ErrPermission):
		return instance.Errorf(instance.CodeUnavailable, "only the service of VirtualFleet may ask the one that %s", does)
	}
	return instance.Errorf(instance.CodeUnavailable, "the service that %s does not answer: %s", does, err)
}
