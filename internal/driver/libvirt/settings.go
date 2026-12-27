package libvirt

import (
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// settingsOf reads what someone may have changed in a VM without VirtualFleet. It
// takes the definition that the next start uses: a device that was only plugged
// into the running VM goes away by itself.
func settingsOf(domain *libvirtxml.Domain, id string) *instance.Actual {
	out := &instance.Actual{}
	devices := domain.Devices
	if devices == nil {
		return out
	}
	out.Read = []string{"disks", "pci", "usb"}
	readDevices(&out.Spec, devices)
	for _, disk := range devices.Disks {
		if name := extraDisk(id, diskSource(disk)); name != "" {
			out.Spec.Disks = append(out.Spec.Disks, &instance.Disk{Name: name})
		}
	}
	if len(devices.Interfaces) > 0 { // an adopted VM may have none, which a spec cannot say
		out.Read = append(out.Read, "network", "nics")
		readCards(&out.Spec, devices.Interfaces)
	}
	return out
}
