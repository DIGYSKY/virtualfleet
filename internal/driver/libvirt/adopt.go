package libvirt

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// renamePause is about what it takes a VM to stop and to start again.
const renamePause = time.Minute

// Examine implements driver.Driver.
func (d *Driver) Examine(ctx context.Context, engineID string) (instance.Adoptable, error) {
	uuid, err := parseUUID(engineID)
	if err != nil {
		return instance.Adoptable{}, err
	}
	out, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (instance.Adoptable, error) {
		out := instance.Adoptable{Kind: instance.VM, ID: engineID}
		ref, err := l.DomainLookupByUUID(uuid)
		if golibvirt.IsNotFound(err) {
			return out, instance.Errorf(instance.CodeNotFound, "VM %s no longer exists", engineID)
		}
		if err != nil {
			return out, err
		}
		domain, err := describe(l, ref)
		if err != nil {
			return out, err
		}
		out.Origin = instance.Origin{EngineID: engineID, Name: domain.Name, Running: domain.State != golibvirt.DomainShutoff && domain.State != golibvirt.DomainCrashed}
		if lasting, err := l.DomainIsPersistent(ref); err != nil {
			return out, err
		} else if lasting == 0 {
			out.Obstacle = instance.Transient
			return out, nil
		}
		if state(domain.State) == instance.Paused {
			out.Obstacle = instance.PausedNow
		}
		if out.Origin.Running {
			out.Pause = renamePause // only to rename it
		}
		if out.Spec, err = readSpec(l, ref); err != nil {
			return out, err
		}
		if domain.XML.Devices == nil {
			return out, nil
		}
		for _, card := range domain.XML.Devices.Interfaces {
			if name := interfaceSource(card); !slices.Contains(out.Networks, name) {
				out.Networks = append(out.Networks, name)
			}
		}
		for _, disk := range domain.XML.Devices.Disks {
			if source := diskSource(disk); source != "" {
				mount := instance.Mount{Source: source, ReadOnly: disk.ReadOnly != nil}
				if disk.Target != nil {
					mount.Target = disk.Target.Dev
				}
				out.Volumes = append(out.Volumes, mount)
			}
		}
		if readMarker(domain.XML) != nil { // VirtualFleet made it, then lost its state
			volumes, err := ownedVolumes(l, engineID)
			if err != nil {
				return out, err
			}
			for _, v := range volumes {
				if !strings.HasSuffix(v.Name, "-seed.iso") {
					out.Owned = append(out.Owned, v.Name)
				}
			}
		}
		return out, nil
	})
	return out, translate(err)
}

// readSpec gives the spec of a domain, as it will start the next time.
func readSpec(l *golibvirt.Libvirt, ref golibvirt.Domain) (instance.Spec, error) {
	next, err := persistent(l, ref)
	if err != nil {
		return instance.Spec{}, err
	}
	out := specOf(next)
	if auto, err := l.DomainGetAutostart(ref); err != nil {
		return out, err
	} else if auto == 0 {
		out.Autostart = new(false)
	}
	if out.Image != "" {
		if volume, err := l.StorageVolLookupByPath(out.Image); err == nil {
			if _, capacity, _, err := l.StorageVolGetInfo(volume); err == nil {
				out.Disk = int64(capacity) //nolint:gosec // far below 2^63
			}
		}
	}
	return out, nil
}

// specOf reads back what configure writes. It leaves out what a spec cannot say,
// which stays in the domain.
func specOf(domain *libvirtxml.Domain) instance.Spec {
	observed := observe(Domain{XML: domain})
	out := instance.Spec{Source: instance.SourceNetwork, VCPU: observed.VCPU, Memory: observed.Memory}
	if disk := mainDisk(domain); disk != nil && diskSource(*disk) != "" {
		out.Source, out.Image = instance.SourceDisk, diskSource(*disk)
		readDisk(&out, *disk)
	}
	readProcessor(&out, domain)
	readPower(&out, domain)
	if domain.Devices != nil {
		readCards(&out, domain.Devices.Interfaces)
		readDevices(&out, domain.Devices)
	}
	return out
}

func readDisk(out *instance.Spec, disk libvirtxml.DomainDisk) {
	if disk.Target != nil && disk.Target.Bus != busVirtio && slices.Contains([]string{busSCSI, busSATA}, disk.Target.Bus) {
		out.DiskBus = disk.Target.Bus
	}
	out.Discard = new(false)
	if disk.Driver != nil {
		if slices.Contains([]string{"writeback", "writethrough"}, disk.Driver.Cache) {
			out.DiskCache = disk.Driver.Cache
		}
		if disk.Driver.Discard == "unmap" {
			out.Discard = nil
		}
	}
	if disk.IOTune != nil {
		out.DiskIOPS = int(disk.IOTune.TotalIopsSec) //nolint:gosec // a number of operations
	}
}

func readProcessor(out *instance.Spec, domain *libvirtxml.Domain) {
	if domain.VCPU != nil {
		out.CPUSet = domain.VCPU.CPUSet
	}
	if cpu := domain.CPU; cpu != nil {
		has := func(names ...string) bool {
			return !slices.ContainsFunc(names, func(name string) bool {
				return !slices.ContainsFunc(cpu.Features, func(f libvirtxml.DomainCPUFeature) bool { return f.Name == name && f.Policy == "require" })
			})
		}
		out.Nested = cpu.Mode == "host-passthrough" || has("svm") || has("vmx")
		if cpu.Mode == "custom" && cpu.Model != nil && cpu.Model.Value == "kvm64" {
			switch {
			case has(levelV3...):
				out.CPUModel = "x86-64-v3"
			case has(levelV2...):
				out.CPUModel = "x86-64-v2"
			}
		}
		if t := cpu.Topology; t != nil {
			switch {
			case t.Threads > 1:
				out.CPUTopology = "threads"
			case t.Sockets > 1:
				out.CPUTopology = "sockets"
			default:
				out.CPUTopology = "cores"
			}
		}
	}
	if tune := domain.CPUTune; tune != nil {
		if tune.Quota != nil && tune.Quota.Value > 0 && tune.Period != nil && tune.Period.Value > 0 {
			out.CPULimit = int(tune.Quota.Value * 100 / int64(tune.Period.Value)) //nolint:gosec // microseconds
		}
		if tune.Shares != nil {
			switch {
			case tune.Shares.Value < 100:
				out.CPUPriority = "low"
			case tune.Shares.Value > 100:
				out.CPUPriority = "high"
			}
		}
	}
}

func readPower(out *instance.Spec, domain *libvirtxml.Domain) {
	if domain.MemoryBacking != nil && domain.MemoryBacking.MemoryHugePages != nil {
		out.HugePages = true
	}
	if system := domain.OS; system != nil {
		if system.Firmware == "efi" || system.Loader != nil && system.Loader.Type == "pflash" {
			out.Firmware = "uefi"
			out.SecureBoot = system.Loader != nil && system.Loader.Secure == yes
		}
		if system.Type != nil && !strings.Contains(system.Type.Machine, "q35") {
			out.Machine = "i440fx"
		}
		if len(system.BootDevices) > 0 {
			switch system.BootDevices[0].Dev {
			case "cdrom":
				out.Boot = "cdrom"
			case "network":
				out.Boot = "network"
			}
		}
	}
	switch domain.OnCrash {
	case "destroy", "preserve", "":
		out.OnCrash = "stop"
	case "coredump-restart", "coredump-destroy":
		out.OnCrash = "dump"
	}
	if domain.Features != nil && domain.Features.HyperV != nil {
		out.OS = osWindows
	}
}

func readCards(out *instance.Spec, cards []libvirtxml.DomainInterface) {
	for i, card := range cards {
		if i > 0 {
			out.NICs = append(out.NICs, interfaceSource(card))
			continue
		}
		if name := interfaceSource(card); name != defaultNetwork {
			out.Network = name
		}
		if card.MAC != nil {
			out.MAC = card.MAC.Address
		}
		if card.Model != nil && card.Model.Type != busVirtio {
			out.NICModel = "e1000e"
		}
		if card.MTU != nil {
			out.MTU = int(card.MTU.Size) //nolint:gosec // a few thousands
		}
		if b := card.Bandwidth; b != nil && b.Inbound != nil && b.Inbound.Average != nil {
			out.Rate = (*b.Inbound.Average*1024*8 + 500_000) / 1_000_000
		}
	}
}

func readDevices(out *instance.Spec, devices *libvirtxml.DomainDeviceList) {
	off := func(field **bool, there bool) {
		if !there {
			*field = new(false)
		}
	}
	off(&out.Balloon, devices.MemBalloon == nil || devices.MemBalloon.Model != "none")
	off(&out.VNC, slices.ContainsFunc(devices.Graphics, func(g libvirtxml.DomainGraphic) bool { return g.VNC != nil }))
	off(&out.Serial, len(devices.Consoles)+len(devices.Serials) > 0)
	off(&out.Agent, slices.ContainsFunc(devices.Channels, isAgentChannel))
	out.TPM = len(devices.TPMs) > 0
	// libvirt adds one of another model by itself.
	out.Watchdog = slices.ContainsFunc(devices.Watchdogs, func(w libvirtxml.DomainWatchdog) bool { return w.Model == watchdogModel })
	switch {
	case len(devices.Videos) == 0 || devices.Videos[0].Model.Type == "none":
		out.Video = "none"
	case devices.Videos[0].Model.Type == busVirtio:
		out.Video = busVirtio
	}
	for _, device := range devices.Hostdevs {
		if pci := device.SubsysPCI; pci != nil && pci.Source != nil && pci.Source.Address != nil {
			a := pci.Source.Address
			part := func(p *uint) uint {
				if p == nil {
					return 0
				}
				return *p
			}
			out.PCI = append(out.PCI, fmt.Sprintf("%04x:%02x:%02x.%x", part(a.Domain), part(a.Bus), part(a.Slot), part(a.Function)))
		}
		if usb := device.SubsysUSB; usb != nil && usb.Source != nil && usb.Source.Vendor != nil && usb.Source.Product != nil {
			out.USB = append(out.USB, strings.ToLower(strings.TrimPrefix(usb.Source.Vendor.ID, "0x")+":"+strings.TrimPrefix(usb.Source.Product.ID, "0x")))
		}
	}
}

// Adopt implements driver.Driver. libvirt can mark a VM while it runs: only a
// new name takes a restart.
func (d *Driver) Adopt(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	if m.ID() != a.Origin.EngineID {
		return instance.Errorf(instance.CodeReadOnly, "a VM keeps its identifier: %q cannot take another", a.Origin.Name)
	}
	_, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		uuid, err := parseUUID(m.ID())
		if err != nil {
			return struct{}{}, err
		}
		ref, err := l.DomainLookupByUUID(uuid)
		if golibvirt.IsNotFound(err) {
			return struct{}{}, instance.Errorf(instance.CodeNotFound, "the VM %q no longer exists", a.Origin.Name)
		}
		if err != nil {
			return struct{}{}, err
		}
		current, err := describe(l, ref)
		if err != nil {
			return struct{}{}, err
		}
		next, err := persistent(l, ref)
		if err != nil {
			return struct{}{}, err
		}
		md := newMetadata(m, a.Spec)
		if running := active(current); running != nil {
			now := md
			if !sameSettings(running, next) { // someone changed it since it started
				now.Revision = "older"
			}
			if err := setMarker(l, ref, now, golibvirt.DomainAffectLive); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, setMarker(l, ref, md, golibvirt.DomainAffectConfig)
	})
	if err != nil {
		return translate(err)
	}
	return d.callIt(ctx, m, m.Name(), a)
}

// sameSettings compares what a VM runs with and what it will start with. libvirt
// replaces the model of a running processor with its details.
func sameSettings(running, next *libvirtxml.Domain) bool {
	a, b := specOf(running), specOf(next)
	a.CPUModel, a.Nested = b.CPUModel, b.Nested
	return revision(a) == revision(b)
}

// callIt renames a VM, which has to be off.
func (d *Driver) callIt(ctx context.Context, m instance.Managed, name string, a driver.Adoption) error {
	off := false
	named := func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		state, _, err := l.DomainGetState(ref, 0)
		if err != nil || ref.Name == name {
			return err
		}
		if off = golibvirt.DomainState(state) == golibvirt.DomainShutoff; !off {
			return nil
		}
		_, err = l.DomainRename(ref, golibvirt.OptString{name}, 0)
		return err
	}
	other := false
	err := d.write(ctx, m, func(_ *golibvirt.Libvirt, ref golibvirt.Domain) error {
		other = ref.Name != name
		return nil
	})
	if err == nil && other {
		if err = d.write(ctx, m, named); err == nil && !off {
			if err = d.Stop(ctx, m, a.Timeout); err == nil {
				err = d.write(ctx, m, named)
			}
			if err != nil { // it keeps its name, and must not stay off for that
				err = errors.Join(err, d.Start(context.WithoutCancel(ctx), m))
			}
		}
	}
	if err != nil || !a.Origin.Running {
		return err
	}
	return d.Start(ctx, m)
}

func setMarker(l *golibvirt.Libvirt, ref golibvirt.Domain, md metadata, where golibvirt.DomainModificationImpact) error {
	text := md.markerXML()
	// libvirt adds the prefix and the namespace itself.
	text = strings.Replace(strings.Replace(text, "<virtualfleet:instance", "<instance", 1), ` xmlns:virtualfleet="`+metadataNamespace+`"`, "", 1)
	err := l.DomainSetMetadata(ref, int32(golibvirt.DomainMetadataElement), golibvirt.OptString{text}, golibvirt.OptString{"virtualfleet"},
		golibvirt.OptString{metadataNamespace}, where)
	if err != nil {
		return fmt.Errorf("mark %s: %w", ref.Name, err)
	}
	return nil
}

// Settle implements driver.Driver. Nothing was kept.
func (d *Driver) Settle(ctx context.Context, m instance.Managed, _ driver.Adoption) error {
	return d.write(ctx, m, func(*golibvirt.Libvirt, golibvirt.Domain) error { return nil })
}

// Release implements driver.Driver.
func (d *Driver) Release(ctx context.Context, m instance.Managed, a driver.Adoption) error {
	ref, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (*golibvirt.Domain, error) { return find(l, m) })
	if instance.CodeOf(err) == instance.CodeReadOnly {
		return nil // it never had the marker, or no longer does
	}
	if err != nil || ref == nil {
		return translate(err)
	}
	if err := d.callIt(ctx, m, a.Origin.Name, a); err != nil {
		return err
	}
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		if !a.Spec.SelfStarts() {
			if err := l.DomainSetAutostart(ref, 0); err != nil {
				return err
			}
		}
		domain, err := persistent(l, ref)
		if err != nil {
			return err
		}
		if err := reserve(l, reservationOf(domain), reservation{}); err != nil {
			return err
		}
		state, _, err := l.DomainGetState(ref, 0)
		if err != nil {
			return err
		}
		if golibvirt.DomainState(state) != golibvirt.DomainShutoff {
			if err := unmark(l, ref, golibvirt.DomainAffectLive); err != nil {
				return err
			}
		}
		return unmark(l, ref, golibvirt.DomainAffectConfig)
	})
}

func unmark(l *golibvirt.Libvirt, ref golibvirt.Domain, where golibvirt.DomainModificationImpact) error {
	err := l.DomainSetMetadata(ref, int32(golibvirt.DomainMetadataElement), nil, golibvirt.OptString{"virtualfleet"}, golibvirt.OptString{metadataNamespace}, where)
	if err != nil {
		return fmt.Errorf("unmark %s: %w", ref.Name, err)
	}
	return nil
}
