package drivertest

import (
	"context"
	"errors"
	"slices"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var (
	_ driver.Pooler = (*Fake)(nil)
	_ driver.Puller = (*Fake)(nil)
	_ driver.Carded = (*Fake)(nil)
	_ driver.Keeper = (*Fake)(nil)
)

// SetNetworks replaces the networks, as someone else would.
func (f *Fake) SetNetworks(list ...instance.Network) { set(f, &f.networks, list) }

// SetVolumes replaces the volumes.
func (f *Fake) SetVolumes(list ...instance.Volume) { set(f, &f.volumes, list) }

// SetStoredImages replaces the images.
func (f *Fake) SetStoredImages(list ...instance.StoredImage) { set(f, &f.images, list) }

// SetPools replaces the pools.
func (f *Fake) SetPools(list ...instance.Pool) { set(f, &f.pools, list) }

func set[T any](f *Fake, field *[]T, list []T) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*field = list
}

// Publish gives the latest version of an image.
func (f *Fake) Publish(name, version string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latest[name] = version
}

// Networks implements driver.Driver.
func (f *Fake) Networks(context.Context) ([]instance.Network, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.networks), f.down
}

// MoveNetwork implements driver.Driver.
func (f *Fake) MoveNetwork(ctx context.Context, m instance.Managed, spec instance.NetworkSpec) error {
	if err := f.begin(ctx, "move network", m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.networks {
		if f.networks[i].ID == m.ID() {
			f.networks[i].Interface, f.networks[i].OnBridge = spec.Interface, spec.OnBridge
		}
	}
	return nil
}

// AddNetwork implements driver.Driver.
func (f *Fake) AddNetwork(ctx context.Context, m instance.Managed, spec instance.NetworkSpec) error {
	if err := f.begin(ctx, "add network", m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if slices.ContainsFunc(f.networks, func(n instance.Network) bool { return n.ID == m.ID() }) {
		return nil
	}
	n := instance.Network{Engine: f.Engine(), Name: m.Name(), ID: m.ID(), Kind: spec.Kind, Interface: spec.Interface}
	if spec.Range != "" {
		n.Subnets = []string{spec.Range}
	}
	if spec.Range6 != "" {
		n.Subnets = append(n.Subnets, spec.Range6)
	}
	f.networks = append(f.networks, n)
	return nil
}

// DeleteNetwork implements driver.Driver.
func (f *Fake) DeleteNetwork(ctx context.Context, m instance.Managed) error {
	if err := f.begin(ctx, "delete network", m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.networks = slices.DeleteFunc(f.networks, func(n instance.Network) bool { return n.ID == m.ID() })
	return nil
}

// Volumes implements driver.Driver.
func (f *Fake) Volumes(context.Context) ([]instance.Volume, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.volumes), f.down
}

// AddVolume implements driver.Keeper.
func (f *Fake) AddVolume(ctx context.Context, m instance.Managed, place instance.VolumePlace) error {
	if err := f.begin(ctx, "add volume", m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.ContainsFunc(f.volumes, func(v instance.Volume) bool { return v.Name == place.Name }) {
		f.volumes = append(f.volumes, instance.Volume{Engine: f.Engine(), Name: place.Name, Kind: instance.VolumeData, Owner: m.ID()})
	}
	return nil
}

// DeleteVolume implements driver.Driver.
func (f *Fake) DeleteVolume(ctx context.Context, m instance.Managed, pool, name string) error {
	if err := f.begin(ctx, "delete volume", m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.volumes = slices.DeleteFunc(f.volumes, func(v instance.Volume) bool { return v.Pool == pool && v.Name == name && v.Owner == m.ID() })
	return nil
}

// StoredImages implements driver.Driver.
func (f *Fake) StoredImages(context.Context) ([]instance.StoredImage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.images), f.down
}

// FetchImage implements driver.Driver.
func (f *Fake) FetchImage(ctx context.Context, name string) error {
	f.mu.Lock()
	block := f.block
	f.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := errors.Join(f.down, f.fail["fetch image"]); err != nil {
		return err
	}
	f.images = append(f.images, instance.StoredImage{Kind: f.kind, ID: name + "-" + f.latest[name], Name: name, Version: f.latest[name], Size: 1 << 20})
	return nil
}

// LatestImage implements driver.Driver.
func (f *Fake) LatestImage(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.latest[name] == "" {
		return "", instance.Errorf(instance.CodeInvalid, "unknown image %q", name)
	}
	return f.latest[name], f.down
}

// DeleteImage implements driver.Driver.
func (f *Fake) DeleteImage(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.images = slices.DeleteFunc(f.images, func(i instance.StoredImage) bool { return i.ID == id || i.Name == id })
	return f.down
}

// Pools implements driver.Pooler.
func (f *Fake) Pools(context.Context) ([]instance.Pool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.pools), f.down
}

// AddPool implements driver.Pooler.
func (f *Fake) AddPool(ctx context.Context, m instance.Managed, path string) error {
	if err := f.begin(ctx, "add pool", m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pools = append(f.pools, instance.Pool{Name: m.Name(), ID: m.ID(), Path: path, Active: true, Capacity: 100 << 30, Available: 50 << 30})
	return nil
}

// DeletePool implements driver.Pooler.
func (f *Fake) DeletePool(ctx context.Context, m instance.Managed) error {
	if err := f.begin(ctx, "delete pool", m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pools = slices.DeleteFunc(f.pools, func(p instance.Pool) bool { return p.ID == m.ID() })
	return nil
}

// SetRegistries implements driver.Puller.
func (f *Fake) SetRegistries(accounts []instance.RegistryAccount) { set(f, &f.registries, accounts) }

// Registries returns the accounts that the engine has.
func (f *Fake) Registries() []instance.RegistryAccount {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.registries)
}

// Expect gives the only password that the registries accept.
func (f *Fake) Expect(password string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.password = password
}

// CheckRegistry implements driver.Puller.
func (f *Fake) CheckRegistry(_ context.Context, a instance.RegistryAccount) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if a.Password != f.password {
		return instance.Errorf(instance.CodeInvalid, "%s refuses this account", a.Host)
	}
	return f.down
}
