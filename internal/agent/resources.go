package agent

import (
	"context"
	"maps"
	"slices"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
)

// StoredImages implements Agent.
func (l *Local) StoredImages(ctx context.Context, in instance.Managed) ([]instance.StoredImage, map[instance.Engine]string) {
	return gatherFrom(ctx, l.driversOf(in), func(ctx context.Context, d driver.Driver) ([]instance.StoredImage, error) { return d.StoredImages(ctx) })
}

// Links implements Agent.
func (l *Local) Links(context.Context) (instance.Links, error) { return l.Machine.Links() }

// NodeBridges implements Agent.
func (l *Local) NodeBridges(context.Context) (nodebridge.State, error) { return l.Machine.Bridges() }

// ChangeBridge implements Agent.
func (l *Local) ChangeBridge(ctx context.Context, o nodebridge.Order) (nodebridge.Answer, error) {
	return l.Machine.ChangeBridge(ctx, o)
}

// NodeUpdate implements Agent.
func (l *Local) NodeUpdate(context.Context) (nodeupdate.State, error) { return l.Machine.Update() }

// InstallUpdate implements Agent.
func (l *Local) InstallUpdate(ctx context.Context, version string) error {
	return l.Machine.InstallUpdate(ctx, version)
}

// NodeWall gives an order to the helper that holds the firewall of the node.
func (l *Local) NodeWall(ctx context.Context, o nodewall.Order) (nodewall.Answer, error) {
	return l.Machine.Wall(ctx, o)
}

// Exposure implements Agent.
func (l *Local) Exposure(ctx context.Context) (nodeguard.State, error) {
	return l.Machine.Exposure(ctx)
}

// MoveNetwork implements Agent.
func (l *Local) MoveNetwork(ctx context.Context, target instance.Managed, spec instance.NetworkSpec) error {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return err
	}
	return d.MoveNetwork(ctx, target, spec)
}

// Pools implements Agent.
func (l *Local) Pools(ctx context.Context) ([]instance.Pool, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	if d, err := l.driver(instance.VM); err == nil {
		if p, ok := d.(driver.Pooler); ok {
			return p.Pools(ctx)
		}
	}
	return nil, nil
}

func (l *Local) pooler(target instance.Managed) (driver.Pooler, error) {
	d, err := l.driver(target.Kind())
	if err != nil {
		return nil, err
	}
	p, ok := d.(driver.Pooler)
	if !ok {
		return nil, instance.Errorf(instance.CodeInvalid, "%s has no storage pools", d.Engine())
	}
	return p, nil
}

// AddPool implements Agent.
func (l *Local) AddPool(ctx context.Context, target instance.Managed, path string) error {
	p, err := l.pooler(target)
	if err != nil {
		return err
	}
	return p.AddPool(ctx, target, path)
}

// DeletePool implements Agent.
func (l *Local) DeletePool(ctx context.Context, target instance.Managed) error {
	p, err := l.pooler(target)
	if err != nil {
		return err
	}
	return p.DeletePool(ctx, target)
}

// AddNetwork implements Agent.
func (l *Local) AddNetwork(ctx context.Context, target instance.Managed, spec instance.NetworkSpec) error {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return err
	}
	return d.AddNetwork(ctx, target, spec)
}

// DeleteNetwork implements Agent.
func (l *Local) DeleteNetwork(ctx context.Context, target instance.Managed) error {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return err
	}
	return d.DeleteNetwork(ctx, target)
}

// AddVolume implements Agent.
func (l *Local) AddVolume(ctx context.Context, target instance.Managed, place instance.VolumePlace) error {
	d, err := l.driver(target.Kind())
	if err != nil {
		return err
	}
	k, ok := d.(driver.Keeper)
	if !ok {
		return instance.Errorf(instance.CodeInvalid, "%s has no volumes for containers", d.Engine())
	}
	return k.AddVolume(ctx, target, place)
}

// DeleteVolume implements Agent.
func (l *Local) DeleteVolume(ctx context.Context, target instance.Managed, pool, name string) error {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return err
	}
	return d.DeleteVolume(ctx, target, pool, name)
}

// FetchImage implements Agent.
func (l *Local) FetchImage(ctx context.Context, kind instance.Kind, name string) error {
	d, err := l.driver(kind)
	if err != nil {
		return err
	}
	return d.FetchImage(ctx, name)
}

// LatestImage implements Agent.
func (l *Local) LatestImage(ctx context.Context, kind instance.Kind, name string) (string, error) {
	d, err := l.driver(kind)
	if err != nil {
		return "", err
	}
	return d.LatestImage(ctx, name)
}

// DeleteImage implements Agent.
func (l *Local) DeleteImage(ctx context.Context, in instance.Managed, kind instance.Kind, id string) error {
	d, err := l.driverOf(in, kind)
	if err != nil {
		return err
	}
	return d.DeleteImage(ctx, id)
}

// SetRegistries implements Agent. The engines inside the instances get the
// accounts too, which they only see when they download an image.
func (l *Local) SetRegistries(_ context.Context, accounts []instance.RegistryAccount) {
	l.guests.mu.Lock()
	defer l.guests.mu.Unlock()
	l.guests.accounts = accounts
	all := slices.Clone(l.drivers)
	for _, g := range l.guests.open {
		all = slices.AppendSeq(all, maps.Values(g.drivers))
	}
	for _, d := range all {
		if p, ok := d.(driver.Puller); ok {
			p.SetRegistries(accounts)
		}
	}
}

// CheckRegistry implements Agent.
func (l *Local) CheckRegistry(ctx context.Context, account instance.RegistryAccount) error {
	d, err := l.driver(instance.Container)
	if err != nil {
		return err
	}
	p, ok := d.(driver.Puller)
	if !ok {
		return instance.Errorf(instance.CodeInvalid, "%s has no registries", d.Engine())
	}
	return p.CheckRegistry(ctx, account)
}
