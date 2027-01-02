package host

import (
	"context"
	"path/filepath"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodenet"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
)

// Wall asks the only program that may change the firewall of this machine.
func (Machine) Wall(ctx context.Context, o nodewall.Order) (nodewall.Answer, error) {
	// Nobody wakes it up every few minutes on a node whose firewall VirtualFleet does not hold.
	if o.Op == nodewall.OpMend && !nodenet.Exists(filepath.Join(nodewall.StateDir, nodewall.ConfigFile)) && !nodenet.Exists(filepath.Join(nodewall.RunDir, nodewall.TrialFile)) {
		return nodewall.Answer{}, nil
	}
	out, err := nodewall.Ask(ctx, nodewall.Socket, o)
	switch {
	case err != nil:
		return out, unreachable(err, "holds the firewall of the node", "virtualfleet-nodewall.socket")
	case out.Stale:
		return out, instance.Errorf(instance.CodeOutdated, "%s", out.Error)
	case out.Error != "":
		return out, instance.Errorf(instance.CodeInvalid, "%s", out.Error)
	}
	return out, nil
}
