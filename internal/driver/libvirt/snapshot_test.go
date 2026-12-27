package libvirt

import (
	"slices"
	"testing"

	"libvirt.org/go/libvirtxml"
)

func TestReadOnlyDisksComeBackAfterARevert(t *testing.T) {
	disk := func(target, file, kind string, readOnly bool) libvirtxml.DomainDisk {
		d := libvirtxml.DomainDisk{
			Device: "disk", Driver: &libvirtxml.DomainDiskDriver{Type: kind}, Target: &libvirtxml.DomainDiskTarget{Dev: target},
			Source: &libvirtxml.DomainDiskSource{File: &libvirtxml.DomainDiskSourceFile{File: file}},
		}
		if readOnly {
			d.ReadOnly = &libvirtxml.DomainDiskReadOnly{}
		}
		return d
	}
	domain := func(disks ...libvirtxml.DomainDisk) *libvirtxml.Domain {
		return &libvirtxml.Domain{Devices: &libvirtxml.DomainDeviceList{Disks: disks}}
	}
	before := domain(disk("vda", "/p/x.s1.qcow2", "qcow2", false), disk("vdb", "/p/x-seed.iso", "raw", true), disk("sda", "/p/a.iso", "raw", true))
	after := domain(disk("vda", "/p/x.1798089472", "qcow2", false), disk("vdb", "/p/x-seed.1798089472", "qcow2", true), disk("sda", "/p/other.iso", "raw", true))
	if got := restoreReadOnly(after, before); !slices.Equal(got, []string{"/p/x-seed.1798089472"}) {
		t.Errorf("layers = %q", got)
	}
	var paths []string
	for _, d := range after.Devices.Disks {
		paths = append(paths, diskSource(d))
	}
	if !slices.Equal(paths, []string{"/p/x.1798089472", "/p/x-seed.iso", "/p/other.iso"}) || after.Devices.Disks[1].Driver.Type != "raw" {
		t.Errorf("disks = %q", paths)
	}
}

func TestLibvirtFindsTheFilesBehindTheDisks(t *testing.T) {
	domain := &libvirtxml.Domain{Devices: &libvirtxml.DomainDeviceList{Disks: []libvirtxml.DomainDisk{
		{BackingStore: &libvirtxml.DomainDiskBackingStore{}}, {},
	}}}
	if !forgetChains(domain) || domain.Devices.Disks[0].BackingStore != nil || forgetChains(domain) || forgetChains(&libvirtxml.Domain{}) {
		t.Errorf("disks = %+v", domain.Devices.Disks)
	}
}

func TestASnapshotNamesTheFilesInUse(t *testing.T) {
	const domain = `<domain type='kvm'><name>x</name><devices><disk type='file' device='disk'><source file='/p/x.qcow2'/><target dev='vda'/></disk>` +
		`<disk type='file' device='disk'><source file='/p/x-seed.iso'/><target dev='vdb'/><readonly/></disk></devices></domain>`
	const text = `<domainsnapshot><name>virtualfleet-1</name><disks>
    <disk name='vda' snapshot='external' type='file'>
      <driver type='qcow2'/>
      <source file='/p/x.s1.qcow2'/>
    </disk>
    <disk name='vdb' snapshot='external' type='file'>
      <source file='/p/x-seed.17'/>
    </disk>
    <disk name='vdc' snapshot='external' type='file'>
      <source file='/p/x-data.s1.qcow2'/>
    </disk>
  </disks>` + domain + `</domainsnapshot>`
	for file, files := range map[string]map[string]string{
		"/p/x.s1.qcow2": nil,
		"/p/a&amp;b.17": {"vda": "/p/a&b.17", "vdb": "/p/x-seed.iso"},
	} {
		want := `<domainsnapshot><name>virtualfleet-1</name><disks>
    <disk name='vda' snapshot='external' type='file'>
      <driver type='qcow2'/>
      <source file='` + file + `'/>
    </disk>
    <disk name='vdb' snapshot='no'/>
    <disk name='vdc' snapshot='external' type='file'>
      <source file='/p/x-data.s1.qcow2'/>
    </disk>
  </disks>` + domain + `</domainsnapshot>`
		if got, err := alignSnapshot(text, files); err != nil || got != want {
			t.Errorf("got %s %v", got, err)
		}
	}
}

func TestAppArmorDeniesTheMerge(t *testing.T) {
	const rules = `  "/p/x.1" rwk,
  "/p/x.qcow2" rk,
  # don't audit writes to readonly files
  deny "/p/x.qcow2" w,
  "/p/x.qcow2" rwk,
`
	for path, want := range map[string]bool{"/p/x.qcow2": true, "/p/x.1": false, "/p/x": false} {
		if got := deniesWrites(rules, []kept{{"vdb", "/p/other"}, {"vda", path}}); got != want {
			t.Errorf("%s: denied = %t", path, got)
		}
	}
}
