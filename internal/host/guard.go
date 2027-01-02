package host

import (
	"context"
	"errors"
	"io/fs"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
)

// Exposure tells what this machine is exposed to. Without the service of root, as on a
// node where VirtualFleet was not installed by its package, it tells what anybody may see.
func (Machine) Exposure(ctx context.Context) (nodeguard.State, error) {
	out, err := nodeguard.Ask(ctx, nodeguard.Socket)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nodeguard.NewMachine().Look(ctx)
	case err != nil:
		return out.State, unreachable(err, "looks at the security of the node", "virtualfleet-security.socket")
	case out.Error != "":
		return out.State, instance.Errorf(instance.CodeUnavailable, "%s", out.Error)
	}
	return out.State, nil
}
