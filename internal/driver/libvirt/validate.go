package libvirt

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strings"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Validate implements driver.Driver.
func (d *Driver) Validate(ctx context.Context, spec instance.Spec, before *instance.Spec) error {
	if runtime.GOARCH != "amd64" {
		return instance.Errorf(instance.CodeInvalid, "VMs can only be created on x86-64 hosts for now")
	}
	remote := strings.Contains(spec.Image, "://")
	if spec.Source == "" || spec.Source == instance.SourceImage || spec.Source == instance.SourceISO && remote {
		if _, _, err := lookupImage(spec.Image); err != nil {
			return err
		}
	}
	_, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		var kept []string
		if before != nil { // it may use a card of the node, which libvirt does not list
			kept = append([]string{networkOf(*before)}, before.NICs...)
		}
		for _, name := range append([]string{networkOf(spec)}, spec.NICs...) {
			if slices.Contains(kept, name) {
				continue
			}
			if err := validateNetwork(l, name); err != nil {
				return struct{}{}, err
			}
		}
		if len(spec.Ports) > 0 && (before == nil || networkOf(spec) != networkOf(*before) || !slices.Equal(spec.Ports, before.Ports)) {
			if err := validatePorts(l, networkOf(spec)); err != nil {
				return struct{}{}, err
			}
		}
		if spec.IP6 != "" && before == nil {
			if err := validateAddress6(l, networkOf(spec), spec.IP6); err != nil {
				return struct{}{}, err
			}
		}
		if spec.ReservedIP != "" && (before == nil || spec.ReservedIP != before.ReservedIP || networkOf(spec) != networkOf(*before)) {
			if err := validateReservation(l, reservation{network: networkOf(spec), mac: spec.MAC, ip: spec.ReservedIP}); err != nil {
				return struct{}{}, err
			}
		}
		if err := validateStorage(l, spec, remote); err != nil {
			return struct{}{}, err
		}
		if err := d.validateHardware(l, spec); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, nil
	})
	return translate(err)
}

func validateNetwork(l *golibvirt.Libvirt, name string) error {
	network, err := l.NetworkLookupByName(name)
	if hasCode(err, golibvirt.ErrNoNetwork) {
		return instance.Errorf(instance.CodeInvalid, "libvirt has no network named %q", name)
	}
	if err != nil {
		return err
	}
	active, err := l.NetworkIsActive(network)
	if err == nil && active == 0 { // not ours: starting it is not our decision
		return instance.Errorf(instance.CodeInvalid, "the libvirt network %q is not active: start it with \"virsh net-start %s\"", name, name)
	}
	return err
}

// validatePorts refuses the ports of the node for a VM that the node does not
// reach.
func validatePorts(l *golibvirt.Libvirt, name string) error {
	parsed, err := readNetwork(l, name)
	if err != nil {
		return err
	}
	if hidden(parsed) {
		return instance.Errorf(instance.CodeInvalid, "the node does not reach the VMs of the network %q, so that it cannot publish their ports. The local network reaches them at their own address", name)
	}
	return nil
}

// validateAddress6 refuses a fixed address that a network would not carry.
func validateAddress6(l *golibvirt.Libvirt, name, address string) error {
	n, err := readNetwork(l, name)
	if err != nil {
		return err
	}
	if n.Forward != nil && n.Forward.Mode == "bridge" {
		return nil // the local network decides
	}
	ip, err := netip.ParsePrefix(address)
	if err != nil {
		return instance.Errorf(instance.CodeInvalid, "invalid address %q", address)
	}
	for _, i := range n.IPs {
		subnet, _ := subnetOf(i)
		if p, err := netip.ParsePrefix(subnet); err == nil && p.Contains(ip.Addr()) {
			return nil
		}
	}
	return instance.Errorf(instance.CodeInvalid, "the network %q does not have the address %s: use one of its IPv6 range, if it has one", name, ip.Addr())
}

func readNetwork(l *golibvirt.Libvirt, name string) (libvirtxml.Network, error) {
	var out libvirtxml.Network
	network, err := l.NetworkLookupByName(name)
	if err != nil {
		return out, err
	}
	text, err := l.NetworkGetXMLDesc(network, 0)
	if err != nil {
		return out, err
	}
	if err := out.Unmarshal(text); err != nil {
		return out, fmt.Errorf("parse network %s: %w", name, err)
	}
	return out, nil
}

// hidden says whether a network keeps its VMs away from the node: one that is
// directly on a network card.
func hidden(n libvirtxml.Network) bool {
	return n.Forward != nil && n.Bridge == nil && len(n.Forward.Interfaces) > 0 &&
		slices.Contains([]string{"bridge", "private", "vepa", "passthrough"}, n.Forward.Mode)
}

func validateStorage(l *golibvirt.Libvirt, spec instance.Spec, remote bool) error {
	_, own, err := ownPool(l)
	if err != nil {
		return err
	}
	pools := []string{spec.Pool}
	for _, disk := range spec.Disks {
		pools = append(pools, disk.Pool)
	}
	for _, name := range pools {
		if name == "" || name == own { // it may not exist yet
			continue
		}
		pool, err := poolOf(l, name)
		if err != nil {
			return err
		}
		if files, err := holdsFiles(l, pool); err != nil {
			return err
		} else if !files && spec.DiskFormat == "qcow2" {
			return instance.Errorf(instance.CodeInvalid, "the storage pool %q only holds raw disks", name)
		}
	}
	if remote || spec.Source != instance.SourceISO && spec.Source != instance.SourceDisk {
		return nil
	}
	volume, err := volumeAt(l, spec.Image)
	if err != nil || spec.Source == instance.SourceISO {
		return err
	}
	at, err := place(l, volume)
	if err != nil {
		return err
	}
	user, err := userOf(l, at.path)
	if err != nil {
		return err
	}
	if user != "" {
		return instance.Errorf(instance.CodeInvalid, "the VM %q already uses the disk %s", user, spec.Image)
	}
	if id := ownerOf(volume.Name); id != "" { // detached, or being copied
		domains, _, err := l.ConnectListAllDomains(1, 0)
		if err != nil {
			return err
		}
		for _, owner := range domains {
			if formatUUID(owner.UUID) == id {
				return instance.Errorf(instance.CodeInvalid, "the disk %s belongs to the VM %q", spec.Image, owner.Name)
			}
		}
	} else if volume.Pool == own {
		return instance.Errorf(instance.CodeInvalid, "%s is an image that VirtualFleet keeps for new VMs: use it as an image", spec.Image)
	}
	child, err := childOf(l, at.path)
	if err == nil && child != "" {
		return instance.Errorf(instance.CodeInvalid, "the disk %s is the base of %s, which a change would damage", spec.Image, child)
	}
	return err
}

// childOf names a volume that only holds its differences with another, if any.
func childOf(l *golibvirt.Libvirt, path string) (string, error) {
	pools, _, err := l.ConnectListAllStoragePools(1, golibvirt.ConnectListStoragePoolsActive)
	if err != nil {
		return "", fmt.Errorf("list storage pools: %w", err)
	}
	for _, pool := range pools {
		volumes, _, err := l.StoragePoolListAllVolumes(pool, 1, 0)
		if err != nil {
			return "", fmt.Errorf("list volumes of pool %s: %w", pool.Name, err)
		}
		for _, v := range volumes {
			parsed, err := describeVolume(l, v)
			if hasCode(err, golibvirt.ErrNoStorageVol) {
				continue
			}
			if err != nil {
				return "", err
			}
			if parsed.BackingStore != nil && parsed.BackingStore.Path == path {
				return pool.Name + "/" + v.Name, nil
			}
		}
	}
	return "", nil
}

// userOf names the VM that uses a disk, if any.
func userOf(l *golibvirt.Libvirt, path string) (string, error) {
	domains, _, err := l.ConnectListAllDomains(1, 0)
	if err != nil {
		return "", err
	}
	for _, ref := range domains {
		domain, err := describe(l, ref)
		if golibvirt.IsNotFound(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if domain.XML.Devices != nil && slices.ContainsFunc(domain.XML.Devices.Disks, func(d libvirtxml.DomainDisk) bool { return diskSource(d) == path }) {
			return ref.Name, nil
		}
	}
	return "", nil
}

func (d *Driver) validateHardware(l *golibvirt.Libvirt, spec instance.Spec) error {
	caps, err := capabilities(l)
	if err != nil && d.inside {
		return instance.Errorf(instance.CodeInvalid, "this VM cannot run others: turn on its nested virtualization, then restart it (%s)", err)
	}
	if err != nil {
		return err
	}
	offers := func(enums []libvirtxml.DomainCapsEnum, name, value string) bool {
		return slices.ContainsFunc(enums, func(e libvirtxml.DomainCapsEnum) bool { return e.Name == name && slices.Contains(e.Values, value) })
	}
	if spec.Firmware == "uefi" && (caps.OS == nil || !offers(caps.OS.Enums, "firmware", "efi")) {
		return instance.Errorf(instance.CodeInvalid, "this node has no UEFI firmware for its VMs: install the ovmf package, or choose the BIOS")
	}
	if spec.SecureBoot && (caps.OS.Loader == nil || !offers(caps.OS.Loader.Enums, "secure", yes)) {
		return instance.Errorf(instance.CodeInvalid, "this node has no UEFI firmware with Secure Boot")
	}
	if spec.TPM && (caps.Devices == nil || caps.Devices.TPM == nil || !offers(caps.Devices.TPM.Enums, "backendModel", "emulator")) {
		return instance.Errorf(instance.CodeInvalid, "this node cannot emulate a TPM: install the swtpm package")
	}
	if spec.Video == busVirtio && (caps.Devices == nil || caps.Devices.Video == nil || !offers(caps.Devices.Video.Enums, "modelType", busVirtio)) {
		return instance.Errorf(instance.CodeInvalid, "this node has no VirtIO video card for its VMs: install the virtio-vga module of QEMU, or choose the standard card (video=std)")
	}
	if spec.Nested && d.virtualization() == "" {
		return instance.Errorf(instance.CodeInvalid, "this node does not let its VMs run others: turn on the nested option of its kvm_intel or kvm_amd module")
	}
	for _, address := range spec.PCI {
		name := "pci_" + strings.NewReplacer(":", "_", ".", "_").Replace(address)
		if _, err := l.NodeDeviceLookupByName(name); hasCode(err, golibvirt.ErrNoNodeDevice) {
			return instance.Errorf(instance.CodeInvalid, "this node has no PCI device %s", address)
		} else if err != nil {
			return err
		}
	}
	return nil
}

func capabilities(l *golibvirt.Libvirt) (libvirtxml.DomainCaps, error) {
	var out libvirtxml.DomainCaps
	text, err := l.ConnectGetDomainCapabilities(nil, golibvirt.OptString{"x86_64"}, golibvirt.OptString{"q35"}, golibvirt.OptString{"kvm"}, 0)
	if err != nil {
		return out, err
	}
	return out, out.Unmarshal(text)
}

// virtualization returns the feature of the processor that lets a VM run others,
// or "" when the node does not offer it. libvirt only tells for some models.
func (d *Driver) virtualization() string {
	if d.inside {
		return "" // only one level is sure to work
	}
	for module, feature := range map[string]string{"kvm_amd": "svm", "kvm_intel": "vmx"} {
		value, err := os.ReadFile("/sys/module/" + module + "/parameters/nested") //nolint:gosec // one of the two above
		if v := strings.TrimSpace(string(value)); err == nil && (v == "1" || v == "Y") {
			return feature
		}
	}
	return ""
}
