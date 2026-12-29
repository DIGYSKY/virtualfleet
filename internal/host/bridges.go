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
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED):
		return out, instance.Errorf(instance.CodeUnavailable, "the service that changes the network of the node does not run: see \"systemctl status virtualfleet-network.socket\"")
	case errors.Is(err, fs.ErrPermission):
		return out, instance.Errorf(instance.CodeUnavailable, "only the service of VirtualFleet may change the network of the node")
	case err != nil:
		return out, instance.Errorf(instance.CodeUnavailable, "the service that changes the network of the node does not answer: %s", err)
	case out.Error != "":
		return out, instance.Errorf(instance.CodeInvalid, "%s", out.Error)
	}
	return out, nil
}
