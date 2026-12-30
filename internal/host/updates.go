package host

import (
	"context"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
)

// Update tells whether this machine can install a new version of VirtualFleet by itself,
// and how the last update went.
func (Machine) Update() (nodeupdate.State, error) {
	return nodeupdate.Read(nodeupdate.Socket, nodeupdate.StateDir)
}

// InstallUpdate asks the only program that may install one.
func (Machine) InstallUpdate(ctx context.Context, version string) error {
	out, err := nodeupdate.Ask(ctx, nodeupdate.Socket, nodeupdate.Order{Version: version})
	if err != nil {
		return unreachable(err, "installs the updates", "virtualfleet-update.socket")
	}
	if out.Error != "" {
		return instance.Errorf(instance.CodeInvalid, "%s", out.Error)
	}
	return nil
}
