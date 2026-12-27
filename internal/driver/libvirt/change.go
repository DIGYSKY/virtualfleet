package libvirt

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Change implements driver.Driver. What cannot change while the VM runs waits in
// its definition until it starts again.
func (d *Driver) Change(ctx context.Context, m instance.Managed, c driver.Change) (err error) {
	changes := instance.Compare(instance.VM, c.Before, c.After)
	is := func(settings ...string) bool { return instance.Touches(changes, settings...) }
	if c.Force { // but for what only counts on the first boot
		is = func(settings ...string) bool {
			return slices.ContainsFunc(settings, func(s string) bool { return !instance.FixedInVM(s) })
		}
	}
	if c.Force {
		if done, err := d.recover(ctx, m, c.After); err != nil || done {
			return translate(err)
		}
	}
	if !c.Force && is(instance.AccessSettings...) { // first: nothing else changes when the guest refuses
		if err := d.changeAccess(ctx, m, c); err != nil {
			return err
		}
	}
	restart := c.Restart
	if c.Force {
		stopped, err := d.rename(ctx, m, c)
		if err != nil {
			return err
		}
		if stopped {
			restart = false
			defer func() {
				if err == nil {
					err = d.Start(ctx, m)
				}
			}()
		}
	}
	var previous, wanted *libvirtxml.Domain
	err = d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		current, err := describe(l, ref)
		if err != nil {
			return err
		}
		if previous, err = persistent(l, ref); err != nil {
			return err
		}
		running := current.State != golibvirt.DomainShutoff
		next, err := persistent(l, ref)
		if err != nil {
			return err
		}
		disks := layout{}
		if is("disks") {
			// Those that it has stay: their names say too little once a snapshot kept them.
			missing := c.After
			missing.Disks = slices.DeleteFunc(slices.Clone(missing.Disks), func(e *instance.Disk) bool {
				return next.Devices != nil && slices.ContainsFunc(next.Devices.Disks, func(o libvirtxml.DomainDisk) bool {
					return extraDisk(m.ID(), diskSource(o)) == e.Name
				})
			})
			if disks.extra, err = createExtras(l, m, missing); err != nil {
				return err
			}
		}
		if err := resizeDisks(ctx, l, m, ref, next, active(current), c, is); err != nil {
			return err
		}
		configure(next, m, c.After, disks, d.virtualization(), is)
		if md := readMarker(current.XML); !c.Force && !current.Pending && instance.Heaviest(changes) == instance.Live {
			own := newMetadata(m, c.After)
			own.Revision = md.Revision // it already runs with everything that it will start with
			mark(next, own)
		}
		if err := redefine(l, previous, next); err != nil {
			return err
		}
		wanted = next
		if !running {
			return nil
		}
		// An earlier increase may still wait: only what it runs with counts.
		if is("memory") && c.After.Memory < memoryBytes(current.XML.Memory) && c.Before.MemoryMin > 0 && c.After.Memory >= c.Before.MemoryMin {
			if err := l.DomainSetMemoryFlags(ref, uint64(c.After.Memory>>10), uint32(golibvirt.DomainMemLive)); err != nil { //nolint:gosec // checked by the core
				return fmt.Errorf("shrink the memory of %s: %w", m.Name(), err)
			}
		}
		if is("autostart", "after", "delay") {
			return setAutostart(l, ref, readMarker(next))
		}
		return nil
	})
	if err != nil || !restart {
		return err
	}
	c.Drain(ctx)
	if err := d.Stop(ctx, m, c.Timeout); err != nil {
		return err
	}
	if err = d.Start(ctx, m); err == nil || ctx.Err() != nil {
		return err
	}
	// QEMU refuses the new settings: the VM comes back with the old ones.
	undo := d.write(ctx, m, func(l *golibvirt.Libvirt, _ golibvirt.Domain) error { return redefine(l, wanted, previous) })
	if undo == nil {
		undo = d.Start(ctx, m)
	}
	return errors.Join(err, undo)
}

// rename gives its name back to a VM. libvirt can only do it while it is off.
func (d *Driver) rename(ctx context.Context, m instance.Managed, c driver.Change) (stopped bool, err error) {
	other, running := false, false
	err = d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		state, _, err := l.DomainGetState(ref, 0)
		other, running = ref.Name != m.Name(), golibvirt.DomainState(state) != golibvirt.DomainShutoff
		return err
	})
	if err != nil || !other {
		return false, err
	}
	if running {
		if !c.Restart {
			return false, instance.Errorf(instance.CodeRestart, "the VM %q runs: it must stop to get its name back", m.Name())
		}
		c.Drain(ctx)
		if err := d.Stop(ctx, m, c.Timeout); err != nil {
			return false, err
		}
	}
	return running, d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		_, err := l.DomainRename(ref, golibvirt.OptString{m.Name()}, 0)
		return err
	})
}

// recover defines again a VM that libvirt lost, around its own disks. It never
// makes a new system: that would hide the loss of the old one.
func (d *Driver) recover(ctx context.Context, m instance.Managed, spec instance.Spec) (done bool, err error) {
	return call(ctx, d.conn, func(l *golibvirt.Libvirt) (bool, error) {
		ref, err := find(l, m)
		if err != nil || ref != nil {
			return false, err
		}
		pools, _, err := l.ConnectListAllStoragePools(1, golibvirt.ConnectListStoragePoolsActive)
		if err != nil {
			return false, fmt.Errorf("list storage pools: %w", err)
		}
		for _, pool := range pools { // a file that libvirt does not know may be the last one
			if err := reread(ctx, l, pool, rereadWait); instance.CodeOf(err) == instance.CodeBusy || ctx.Err() != nil {
				return false, err // any other error is about a pool that may have nothing to do with it
			}
		}
		volumes, err := ownedVolumes(l, m.ID())
		if err != nil {
			return false, err
		}
		disks := layout{}
		for _, v := range volumes {
			parsed, err := describeVolume(l, v)
			if err != nil {
				return false, err
			}
			if b := parsed.BackingStore; b != nil && isOwned(m.ID(), path.Base(b.Path)) {
				return false, instance.Errorf(instance.CodeInvalid,
					"the VM %q had snapshots, which libvirt lost: VirtualFleet cannot tell which of its disks is the right one. Define it again by hand, or restore a backup", m.Name())
			}
			at, err := place(l, v)
			if err != nil {
				return false, err
			}
			if isSeed(m, v.Name) {
				disks.seed = at.path
			} else if extraDisk(m.ID(), v.Name) == "" {
				if disks.main.path != "" {
					return false, instance.Errorf(instance.CodeInvalid, "VirtualFleet cannot tell which disk of %q is the right one: %s or %s. Delete the other one", m.Name(), disks.main.path, at.path)
				}
				disks.main = at
			}
		}
		if disks.main.path == "" && spec.Source == instance.SourceDisk { // a copy has its own instead
			volume, err := volumeAt(l, spec.Image)
			if err != nil {
				return false, err
			}
			if disks.main, err = place(l, volume); err != nil {
				return false, err
			}
			if user, err := userOf(l, disks.main.path); err != nil {
				return false, err
			} else if user != "" {
				return false, instance.Errorf(instance.CodeInvalid, "the VM %q now uses the disk %s", user, spec.Image)
			}
		}
		if disks.main.path == "" {
			return false, instance.Errorf(instance.CodeNotFound, "the disk of the VM %q no longer exists: there is nothing to restore", m.Name())
		}
		if disks.extra, err = createExtras(l, m, spec); err != nil {
			return false, err
		}
		return true, define(l, newDomain(m, spec, disks, d.virtualization()))
	})
}

// active is what a VM runs with, or nil when it is off.
func active(d Domain) *libvirtxml.Domain {
	if d.State == golibvirt.DomainShutoff {
		return nil
	}
	return d.XML
}

// resizeDisks makes disks larger, at once. A running VM may not have them all
// yet, or under another name.
func resizeDisks(ctx context.Context, l *golibvirt.Libvirt, m instance.Managed, ref golibvirt.Domain, domain, running *libvirtxml.Domain, c driver.Change, is changed) error {
	resize := func(disk libvirtxml.DomainDisk, size int64) error {
		attached := -1
		if running != nil && running.Devices != nil {
			attached = slices.IndexFunc(running.Devices.Disks, func(r libvirtxml.DomainDisk) bool {
				return r.Target != nil && diskSource(r) == diskSource(disk)
			})
		}
		if attached >= 0 {
			disk = running.Devices.Disks[attached]
			if _, capacity, _, err := l.DomainGetBlockInfo(ref, disk.Target.Dev, 0); err == nil && capacity >= uint64(size) { //nolint:gosec // checked by the core
				return nil
			}
			if err := l.DomainBlockResize(ref, disk.Target.Dev, uint64(size), golibvirt.DomainBlockResizeBytes); err != nil { //nolint:gosec // checked by the core
				return fmt.Errorf("resize the disk %s: %w", disk.Target.Dev, err)
			}
			return nil
		}
		volume, err := findVolume(ctx, l, diskSource(disk))
		if err != nil {
			return fmt.Errorf("resize %s: %w", diskSource(disk), err)
		}
		return grow(l, volume, uint64(size)) //nolint:gosec // checked by the core
	}
	if main := mainDisk(domain); main != nil && c.After.Disk > 0 && is("disk") {
		if err := resize(*main, c.After.Disk); err != nil {
			return err
		}
	}
	if !is("disks") || domain.Devices == nil {
		return nil
	}
	for _, disk := range domain.Devices.Disks {
		name := extraDisk(m.ID(), diskSource(disk))
		i := slices.IndexFunc(c.After.Disks, func(e *instance.Disk) bool { return e.Name == name })
		if name == "" || i < 0 {
			continue
		}
		if err := resize(disk, c.After.Disks[i].Size); err != nil {
			return err
		}
	}
	return nil
}

// Clone implements driver.Driver. The copy starts from the definition of the
// source, so that it keeps what was changed outside VirtualFleet.
func (d *Driver) Clone(ctx context.Context, m, source instance.Managed, c driver.Change) error {
	existing, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (*golibvirt.Domain, error) { return find(l, m) })
	if err != nil || existing != nil {
		return translate(err) // nil when it already exists: nothing left to do
	}
	return d.write(ctx, source, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		current, err := describe(l, ref)
		if err != nil {
			return err
		}
		if current.State != golibvirt.DomainShutoff {
			return instance.Errorf(instance.CodeInvalid, "the VM %q runs: its disks can only be copied once it is stopped", source.Name())
		}
		domain, err := persistent(l, ref)
		if err != nil {
			return err
		}
		if err := d.cloneDisks(ctx, l, m, source, domain, c.After); err != nil {
			return err
		}
		domain.Name, domain.UUID, domain.ID, domain.Title = m.Name(), m.ID(), nil, ""
		if domain.OS != nil && domain.OS.NVRam != nil { // the copy gets its own, from the template
			domain.OS.NVRam.NVRam, domain.OS.NVRam.Source = "", nil
			if domain.OS.Firmware != "" {
				firmware(domain, c.After)
			}
		}
		if domain.Devices != nil {
			if v := domain.Devices.VSock; v != nil {
				v.CID = &libvirtxml.DomainVSockCID{Auto: yes}
			}
			for i := range domain.Devices.Interfaces {
				domain.Devices.Interfaces[i].MAC = &libvirtxml.DomainInterfaceMAC{Address: macOf(m, i)}
				domain.Devices.Interfaces[i].Target = nil
			}
		}
		if !d.inside {
			record(domain, m.ID()) // not in the file of the source
		}
		changes := instance.Compare(instance.VM, c.Before, c.After)
		configure(domain, m, c.After, layout{}, d.virtualization(), func(settings ...string) bool { return instance.Touches(changes, settings...) })
		return define(l, domain)
	})
}

// cloneDisks copies the disks that the source writes to, and points the domain to
// the copies. The CD-ROM stays shared, and the first boot is prepared again.
func (d *Driver) cloneDisks(ctx context.Context, l *golibvirt.Libvirt, m, source instance.Managed, domain *libvirtxml.Domain, spec instance.Spec) error {
	if domain.Devices == nil {
		return nil
	}
	main := mainDisk(domain)
	for i := range domain.Devices.Disks {
		disk := &domain.Devices.Disks[i]
		path := diskSource(*disk)
		if path == "" || disk.Device == "cdrom" || disk.Device == "floppy" {
			continue
		}
		if disk.ReadOnly != nil {
			if isSeed(source, path) {
				seed, err := writeSeed(ctx, l, m, spec, true)
				if err != nil {
					return err
				}
				disk.Source = placed{path: seed}.source()
			}
			continue
		}
		volume, err := findVolume(ctx, l, path)
		if hasCode(err, golibvirt.ErrNoStorageVol) {
			return instance.Errorf(instance.CodeInvalid, "the disk %s is in no storage pool: VirtualFleet cannot copy it", path)
		}
		if err != nil {
			return fmt.Errorf("look up %s: %w", path, err)
		}
		name := ""
		if disk != main {
			if name = extraDisk(source.ID(), path); name == "" && disk.Target != nil {
				name = disk.Target.Dev
			}
		}
		copied, err := cloneVolume(l, m, volume, name)
		if err != nil {
			return err
		}
		disk.Source = copied.source()
		if disk.Driver != nil {
			disk.Driver.Type = copied.format
		}
		disk.BackingStore = nil
	}
	return nil
}

func cloneVolume(l *golibvirt.Libvirt, m instance.Managed, from golibvirt.StorageVol, extra string) (placed, error) {
	pool, err := l.StoragePoolLookupByVolume(from)
	if err != nil {
		return placed{}, fmt.Errorf("find the pool of %s: %w", from.Name, err)
	}
	at, err := place(l, from)
	if err != nil {
		return placed{}, err
	}
	parsed, err := describeVolume(l, from)
	if err != nil {
		return placed{}, err
	}
	_, capacity, _, err := l.StorageVolGetInfo(from)
	if err != nil {
		return placed{}, fmt.Errorf("read volume: %w", err)
	}
	backing := ""
	if parsed.BackingStore != nil { // the image is shared, and only the rest is copied
		backing = parsed.BackingStore.Path
	}
	name := diskName(m, at.format)
	if extra != "" {
		name = extraName(m, extra, at.format)
	}
	// A crash may have left half a copy.
	if old, err := lookupVolume(l, pool, name); err != nil {
		return placed{}, err
	} else if old != nil {
		if err := deleteVolume(l, *old); err != nil {
			return placed{}, err
		}
	}
	volume, err := copyVolume(l, pool, from, name, at.format, capacity, backing)
	if err != nil {
		return placed{}, err
	}
	return place(l, volume)
}
