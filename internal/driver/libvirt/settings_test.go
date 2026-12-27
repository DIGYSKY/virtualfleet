package libvirt

import (
	"testing"

	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestDevicesChangedWithoutVirtualFleet(t *testing.T) {
	spec := instance.Spec{
		VCPU: 1, Memory: 1 << 30, Network: "lan", NICs: []string{"other"}, PCI: []string{"0000:01:00.1"}, USB: []string{"1a86:55d4"},
		Disks: []*instance.Disk{{Name: "disk2", Size: 1}, {Name: "data", Size: 2}},
	}
	domain := parse(t, newXML(t, spec))
	differ := func() (out []string) {
		for _, c := range instance.Compare(instance.VM, spec, settingsOf(domain, testID).Over(instance.VM, spec)) {
			out = append(out, c.Setting)
		}
		return out
	}
	if got := differ(); len(got) != 0 {
		t.Errorf("as VirtualFleet made it: %v", got)
	}
	devices := domain.Devices
	devices.Sounds = []libvirtxml.DomainSound{{Model: "ich9"}} // a spec cannot say it
	if got := differ(); len(got) != 0 {
		t.Errorf("with another device: %v", got)
	}
	devices.Disks = devices.Disks[:len(devices.Disks)-1]
	devices.Hostdevs = nil
	devices.Interfaces = devices.Interfaces[1:]
	if got := differ(); len(got) != 5 {
		t.Errorf("without its devices: %v", got)
	}
	is := func(names ...string) bool {
		return instance.Touches(instance.Compare(instance.VM, instance.Spec{}, spec), names...)
	}
	configure(domain, target(), spec, somewhere(), "svm", is)
	if got := differ(); len(got) != 0 {
		t.Errorf("restored: %v", got)
	}
	domain.Devices.Interfaces = nil
	if got := differ(); len(got) != 0 {
		t.Errorf("without any card: %v", got)
	}
}
