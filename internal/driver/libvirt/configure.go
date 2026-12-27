package libvirt

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job"
)

const (
	busVirtio = "virtio"
	busSCSI   = "scsi"
	busSATA   = "sata"

	watchdogModel = "i6300esb"

	osWindows = "windows"
	stateOn   = "on"
	stateOff  = "off"
	yes       = "yes"
	no        = "no"
)

// placed is a volume where QEMU finds it.
type placed struct {
	path   string
	format string
	block  bool
}

func (p placed) source() *libvirtxml.DomainDiskSource {
	if p.block {
		return &libvirtxml.DomainDiskSource{Block: &libvirtxml.DomainDiskSourceBlock{Dev: p.path}}
	}
	return &libvirtxml.DomainDiskSource{File: &libvirtxml.DomainDiskSourceFile{File: p.path}}
}

// layout is where the disks of a VM are.
type layout struct {
	main  placed
	seed  string // what cloud-init reads, if it is there
	iso   *placed
	extra map[string]placed // by name
}

// changed says whether one of the settings is new. For a creation, they all are.
type changed func(settings ...string) bool

func everything(...string) bool { return true }

// newDomain describes a new VM.
func newDomain(m instance.Managed, spec instance.Spec, disks layout, virtualization string) *libvirtxml.Domain {
	domain := &libvirtxml.Domain{
		Type: "kvm",
		Name: m.Name(),
		UUID: m.ID(),
		OS: &libvirtxml.DomainOS{
			Type: &libvirtxml.DomainOSType{Arch: "x86_64", Machine: "q35", Type: "hvm"},
		},
		Features:   &libvirtxml.DomainFeatureList{ACPI: &libvirtxml.DomainFeature{}, APIC: &libvirtxml.DomainFeatureAPIC{}},
		OnPoweroff: "destroy",
		OnReboot:   "restart",
		Devices: &libvirtxml.DomainDeviceList{
			Disks: []libvirtxml.DomainDisk{{
				Device: "disk",
				Driver: &libvirtxml.DomainDiskDriver{Name: "qemu", Type: disks.main.format},
				Source: disks.main.source(),
			}},
			Interfaces: []libvirtxml.DomainInterface{{}},
			// A tablet gives the position of the pointer, a mouse only its moves:
			// the pointer of the guest would drift away from the one of the browser.
			Inputs: []libvirtxml.DomainInput{{Type: "tablet", Bus: "usb"}},
			RNGs: []libvirtxml.DomainRNG{{
				Model:   "virtio",
				Backend: &libvirtxml.DomainRNGBackend{Random: &libvirtxml.DomainRNGBackendRandom{Device: "/dev/urandom"}},
			}},
			// The guest tells when its kernel crashes.
			Panics: []libvirtxml.DomainPanic{{Model: "isa"}},
		},
	}
	if disks.seed != "" {
		// Not a CD-ROM drive: the kernel of some cloud images only knows virtio,
		// and would not find its configuration.
		domain.Devices.Disks = append(domain.Devices.Disks, libvirtxml.DomainDisk{
			Device:   "disk",
			Driver:   &libvirtxml.DomainDiskDriver{Name: "qemu", Type: "raw"},
			Source:   placed{path: disks.seed}.source(),
			Target:   &libvirtxml.DomainDiskTarget{Dev: "vdb", Bus: busVirtio},
			ReadOnly: &libvirtxml.DomainDiskReadOnly{},
		})
	}
	if disks.iso != nil {
		domain.Devices.Disks = append(domain.Devices.Disks, libvirtxml.DomainDisk{
			Device:   "cdrom",
			Driver:   &libvirtxml.DomainDiskDriver{Name: "qemu", Type: "raw"},
			Source:   disks.iso.source(),
			Target:   &libvirtxml.DomainDiskTarget{Dev: "sda", Bus: busSATA},
			ReadOnly: &libvirtxml.DomainDiskReadOnly{},
		})
	}
	configure(domain, m, spec, disks, virtualization, everything)
	return domain
}

// configure writes the settings that changed, and nothing else: what someone
// added to the domain stays there. virtualization is the feature of the
// processor that lets a VM run others, svm or vmx.
func configure(domain *libvirtxml.Domain, m instance.Managed, spec instance.Spec, disks layout, virtualization string, is changed) {
	if domain.Devices == nil {
		domain.Devices = &libvirtxml.DomainDeviceList{}
	}
	if domain.Features == nil {
		domain.Features = &libvirtxml.DomainFeatureList{}
	}
	mark(domain, newMetadata(m, spec))
	configureProcessor(domain, spec, virtualization, is)
	configureMemory(domain, spec, is)
	configureBoot(domain, spec, is)
	configureDisks(domain, m, spec, disks, is)
	configureNetwork(domain, m, spec, is)
	configureDevices(domain, spec, is)
}

func configureProcessor(domain *libvirtxml.Domain, spec instance.Spec, virtualization string, is changed) {
	if is("vcpu", "cpuset") {
		domain.VCPU = &libvirtxml.DomainVCPU{Value: uint(spec.VCPU), CPUSet: spec.CPUSet}
	}
	if is("cpu_model", "nested") {
		cpu := processor(spec, virtualization)
		if domain.CPU != nil {
			cpu.Topology, cpu.Numa = domain.CPU.Topology, domain.CPU.Numa
		}
		domain.CPU = cpu
	}
	if is("vcpu", "cpu_topology") {
		if domain.CPU == nil {
			domain.CPU = &libvirtxml.DomainCPU{}
		}
		n := int(spec.VCPU)
		switch spec.CPUTopology {
		case "sockets":
			domain.CPU.Topology = &libvirtxml.DomainCPUTopology{Sockets: n, Cores: 1, Threads: 1}
		case "cores":
			domain.CPU.Topology = &libvirtxml.DomainCPUTopology{Sockets: 1, Cores: n, Threads: 1}
		case "threads":
			domain.CPU.Topology = &libvirtxml.DomainCPUTopology{Sockets: 1, Cores: n / 2, Threads: 2}
		default:
			domain.CPU.Topology = nil
		}
	}
	if !is("cpu_limit", "cpu_priority") {
		return
	}
	if domain.CPUTune == nil {
		domain.CPUTune = &libvirtxml.DomainCPUTune{}
	}
	tune := domain.CPUTune
	tune.Period, tune.Quota, tune.Shares = nil, nil, nil
	if spec.CPULimit > 0 {
		const period = 100_000 // microseconds, for each vcpu
		tune.Period = &libvirtxml.DomainCPUTunePeriod{Value: period}
		tune.Quota = &libvirtxml.DomainCPUTuneQuota{Value: int64(period / 100 * spec.CPULimit)}
	}
	switch spec.CPUPriority { // weights of cgroup v2, where the usual one is 100
	case "low":
		tune.Shares = &libvirtxml.DomainCPUTuneShares{Value: 25}
	case "high":
		tune.Shares = &libvirtxml.DomainCPUTuneShares{Value: 400}
	}
	if tune.Period == nil && tune.Shares == nil && len(tune.VCPUPin) == 0 && tune.EmulatorPin == nil {
		domain.CPUTune = nil
	}
}

// The levels of x86-64, as its ABI defines them, on top of the kvm64 model.
var (
	levelV2 = []string{"cx16", "lahf_lm", "popcnt", "pni", "sse4.1", "sse4.2", "ssse3"}
	levelV3 = append(slices.Clone(levelV2), "avx", "avx2", "bmi1", "bmi2", "f16c", "fma", "abm", "movbe", "xsave")
)

func processor(spec instance.Spec, virtualization string) *libvirtxml.DomainCPU {
	require := func(cpu *libvirtxml.DomainCPU, names ...string) *libvirtxml.DomainCPU {
		for _, name := range names {
			cpu.Features = append(cpu.Features, libvirtxml.DomainCPUFeature{Policy: "require", Name: name})
		}
		return cpu
	}
	var cpu *libvirtxml.DomainCPU
	switch level := map[string][]string{"x86-64-v2": levelV2, "x86-64-v3": levelV3}[spec.CPUModel]; {
	case level != nil:
		cpu = require(&libvirtxml.DomainCPU{
			Mode: "custom", Match: "exact", Model: &libvirtxml.DomainCPUModel{Fallback: "forbid", Value: "kvm64"},
		}, level...)
	case spec.Nested: // host-model leaves out what a VM needs to run others
		cpu = &libvirtxml.DomainCPU{Mode: "host-passthrough"}
	default:
		cpu = &libvirtxml.DomainCPU{Mode: "host-model"}
	}
	if spec.Nested && virtualization != "" {
		require(cpu, virtualization)
	}
	return cpu
}

func configureMemory(domain *libvirtxml.Domain, spec instance.Spec, is changed) {
	if is("memory") {
		domain.Memory = &libvirtxml.DomainMemory{Unit: "b", Value: uint(spec.Memory)} //nolint:gosec // checked by the core
		domain.CurrentMemory = nil
	}
	if is("huge_pages") {
		if domain.MemoryBacking == nil {
			domain.MemoryBacking = &libvirtxml.DomainMemoryBacking{}
		}
		domain.MemoryBacking.MemoryHugePages = nil
		if spec.HugePages {
			domain.MemoryBacking.MemoryHugePages = &libvirtxml.DomainMemoryHugepages{}
		} else if *domain.MemoryBacking == (libvirtxml.DomainMemoryBacking{}) {
			domain.MemoryBacking = nil
		}
	}
	if is("balloon") {
		// The guest says how much memory it really needs, and gives back the rest.
		domain.Devices.MemBalloon = &libvirtxml.DomainMemBalloon{
			Model: busVirtio, FreePageReporting: stateOn, Stats: &libvirtxml.DomainMemBalloonStats{Period: guestStatsPeriod},
		}
		if !instance.On(spec.Balloon) {
			domain.Devices.MemBalloon = &libvirtxml.DomainMemBalloon{Model: "none"}
		}
	}
}

func configureBoot(domain *libvirtxml.Domain, spec instance.Spec, is changed) {
	if domain.OS == nil {
		domain.OS = &libvirtxml.DomainOS{}
	}
	if is("machine") && domain.OS.Type != nil {
		domain.OS.Type.Machine = "q35"
		if spec.Machine == "i440fx" {
			domain.OS.Type.Machine = "pc"
		}
	}
	if is("firmware", "secure_boot") {
		firmware(domain, spec)
	}
	if is("boot", "source") {
		order := []string{"hd"}
		switch {
		case spec.Boot == "cdrom":
			order = []string{"cdrom", "hd"}
		case spec.Boot == "network":
			order = []string{"network", "hd"}
		// An empty disk starts nothing: the installer runs until it has filled it.
		case spec.Source == instance.SourceISO:
			order = []string{"hd", "cdrom"}
		case spec.Source == instance.SourceNetwork:
			order = []string{"hd", "network"}
		}
		domain.OS.BootDevices = nil
		for _, dev := range order {
			domain.OS.BootDevices = append(domain.OS.BootDevices, libvirtxml.DomainBootDevice{Dev: dev})
		}
	}
	if is("tpm") {
		domain.Devices.TPMs = nil
		if spec.TPM {
			domain.Devices.TPMs = []libvirtxml.DomainTPM{{
				Model:   "tpm-crb",
				Backend: &libvirtxml.DomainTPMBackend{Emulator: &libvirtxml.DomainTPMBackendEmulator{Version: "2.0"}},
			}}
		}
	}
	if is("on_crash") {
		domain.OnCrash = "restart"
		switch spec.OnCrash {
		case "stop":
			domain.OnCrash = "destroy"
		case "dump":
			domain.OnCrash = "coredump-restart"
		}
	}
	if is("os") {
		domain.Clock = &libvirtxml.DomainClock{Offset: "utc"}
		domain.Features.HyperV = nil
		if spec.OS == osWindows {
			on := &libvirtxml.DomainFeatureState{State: stateOn}
			domain.Features.HyperV = &libvirtxml.DomainFeatureHyperV{
				Relaxed: on, VAPIC: on,
				Spinlocks: &libvirtxml.DomainFeatureHyperVSpinlocks{DomainFeatureState: *on, Retries: 8191},
			}
			domain.Clock = &libvirtxml.DomainClock{Offset: "localtime", Timer: []libvirtxml.DomainTimer{{Name: "hypervclock", Present: yes}}}
		}
	}
}

// firmware lets libvirt find the files: they differ between distributions.
func firmware(domain *libvirtxml.Domain, spec instance.Spec) {
	domain.OS.Firmware, domain.OS.FirmwareInfo, domain.OS.Loader, domain.OS.NVRam = "", nil, nil, nil
	domain.Features.SMM = nil
	if spec.Firmware != "uefi" {
		return
	}
	domain.OS.Firmware = "efi"
	enabled := no // said either way: libvirt may prefer a firmware with Secure Boot
	if spec.SecureBoot {
		enabled = yes
		domain.OS.Loader = &libvirtxml.DomainLoader{Secure: yes}
		domain.Features.SMM = &libvirtxml.DomainFeatureSMM{State: stateOn}
	}
	domain.OS.FirmwareInfo = &libvirtxml.DomainOSFirmwareInfo{Features: []libvirtxml.DomainOSFirmwareFeature{
		{Enabled: enabled, Name: "enrolled-keys"}, {Enabled: enabled, Name: "secure-boot"},
	}}
}

// mainDisk is the first one that the VM can write to.
func mainDisk(domain *libvirtxml.Domain) *libvirtxml.DomainDisk {
	if domain.Devices == nil {
		return nil
	}
	for i := range domain.Devices.Disks {
		if d := &domain.Devices.Disks[i]; (d.Device == "disk" || d.Device == "") && d.ReadOnly == nil {
			return d
		}
	}
	return nil
}

func configureDisks(domain *libvirtxml.Domain, m instance.Managed, spec instance.Spec, disks layout, is changed) {
	devices := domain.Devices
	if is("disks") {
		// Those that VirtualFleet made, and that nobody wants anymore.
		devices.Disks = slices.DeleteFunc(devices.Disks, func(d libvirtxml.DomainDisk) bool {
			name := extraDisk(m.ID(), diskSource(d))
			return name != "" && !slices.ContainsFunc(spec.Disks, func(e *instance.Disk) bool { return e.Name == name })
		})
		for _, extra := range spec.Disks {
			if slices.ContainsFunc(devices.Disks, func(d libvirtxml.DomainDisk) bool { return extraDisk(m.ID(), diskSource(d)) == extra.Name }) {
				continue
			}
			volume := disks.extra[extra.Name]
			devices.Disks = append(devices.Disks, libvirtxml.DomainDisk{
				Device: "disk", Serial: extra.Name, // seen in /dev/disk/by-id
				Driver: &libvirtxml.DomainDiskDriver{Name: "qemu", Type: volume.format},
				Source: volume.source(),
			})
		}
	}
	if !is("disks", "disk_bus", "disk_cache", "disk_iops", "discard") {
		return
	}
	bus := spec.DiskBus
	if bus == "" {
		bus = busVirtio
	}
	main := mainDisk(domain)
	for i := range devices.Disks {
		d := &devices.Disks[i]
		if d != main && extraDisk(m.ID(), diskSource(*d)) == "" {
			continue
		}
		if d.Driver == nil {
			d.Driver = &libvirtxml.DomainDiskDriver{Name: "qemu"}
		}
		added := d.Target == nil
		if added || is("disk_bus") && d.Target.Bus != bus {
			d.Target = &libvirtxml.DomainDiskTarget{Dev: freeTarget(devices.Disks, bus), Bus: bus}
			d.Address = nil
		}
		if added || is("disk_cache") {
			d.Driver.Cache = spec.DiskCache
		}
		if added || is("discard") {
			d.Driver.Discard = "unmap"
			if !instance.On(spec.Discard) {
				d.Driver.Discard = "ignore"
			}
		}
		if added || is("disk_iops") {
			d.IOTune = nil
			if spec.DiskIOPS > 0 {
				d.IOTune = &libvirtxml.DomainDiskIOTune{TotalIopsSec: uint64(spec.DiskIOPS)} //nolint:gosec // checked by the core
			}
		}
	}
	isSCSI := func(c libvirtxml.DomainController) bool { return c.Type == busSCSI }
	if bus == busSCSI && !slices.ContainsFunc(devices.Controllers, isSCSI) {
		devices.Controllers = append(devices.Controllers, libvirtxml.DomainController{Type: busSCSI, Model: "virtio-scsi"})
	}
}

// freeTarget names a new disk. vdb is left to the seed, which a VM may not have.
func freeTarget(disks []libvirtxml.DomainDisk, bus string) string {
	prefix := "vd"
	if bus != busVirtio {
		prefix = "sd"
	}
	for letter := 'a'; ; letter++ {
		dev := prefix + string(letter)
		if dev != "vdb" && !slices.ContainsFunc(disks, func(d libvirtxml.DomainDisk) bool { return d.Target != nil && d.Target.Dev == dev }) {
			return dev
		}
	}
}

// macOf gives each network card of an instance an address that never changes, so
// that the first boot can tell them apart.
func macOf(m instance.Managed, card int) string {
	sum := sha256.Sum256([]byte(m.ID() + "/" + strconv.Itoa(card)))
	return fmt.Sprintf("52:54:00:%02x:%02x:%02x", sum[0], sum[1], sum[2])
}

func mainMAC(m instance.Managed, spec instance.Spec) string {
	if spec.MAC != "" {
		return spec.MAC
	}
	return macOf(m, 0)
}

func configureNetwork(domain *libvirtxml.Domain, m instance.Managed, spec instance.Spec, is changed) {
	devices := domain.Devices
	if is("nics") && len(devices.Interfaces) > 0 {
		rest := slices.Clone(devices.Interfaces[1:])
		cards := devices.Interfaces[:1:1]
		card := 0
		free := func() string { // the ones that stay keep theirs
			for {
				card++
				address := macOf(m, card)
				if !slices.ContainsFunc(devices.Interfaces, func(i libvirtxml.DomainInterface) bool { return i.MAC != nil && i.MAC.Address == address }) {
					return address
				}
			}
		}
		for _, network := range spec.NICs {
			if i := slices.IndexFunc(rest, func(i libvirtxml.DomainInterface) bool { return interfaceSource(i) == network }); i >= 0 {
				cards = append(cards, rest[i])
				rest = slices.Delete(rest, i, i+1)
				continue
			}
			cards = append(cards, libvirtxml.DomainInterface{
				MAC:    &libvirtxml.DomainInterfaceMAC{Address: free()},
				Source: &libvirtxml.DomainInterfaceSource{Network: &libvirtxml.DomainInterfaceSourceNetwork{Network: network}},
			})
		}
		devices.Interfaces = cards
	}
	for i := range devices.Interfaces {
		card := &devices.Interfaces[i]
		if i == 0 && is("network") {
			card.Source = &libvirtxml.DomainInterfaceSource{Network: &libvirtxml.DomainInterfaceSourceNetwork{Network: networkOf(spec)}}
			card.VirtualPort, card.Target = nil, nil
		}
		if i == 0 && card.MAC == nil {
			card.MAC = &libvirtxml.DomainInterfaceMAC{Address: mainMAC(m, spec)}
		}
		if is("nic_model") || card.Model == nil {
			model := spec.NICModel
			if model == "" {
				model = busVirtio
			}
			if card.Model == nil || card.Model.Type != model {
				card.Model, card.Address = &libvirtxml.DomainInterfaceModel{Type: model}, nil
			}
		}
		if is("mtu", "nics") {
			card.MTU = nil
			if spec.MTU > 0 {
				card.MTU = &libvirtxml.DomainInterfaceMTU{Size: uint(spec.MTU)} //nolint:gosec // checked by the core
			}
		}
		if is("rate", "nics") {
			card.Bandwidth = nil
			if spec.Rate > 0 {
				limit := &libvirtxml.DomainInterfaceBandwidthParams{Average: new(spec.Rate * 1_000_000 / 8 / 1024)} // KiB/s
				card.Bandwidth = &libvirtxml.DomainInterfaceBandwidth{Inbound: limit, Outbound: limit}
			}
		}
	}
}

func configureDevices(domain *libvirtxml.Domain, spec instance.Spec, is changed) {
	devices := domain.Devices
	if is("video") {
		// With a serial console but no video card, the kernel of the Debian images
		// resets as soon as GRUB starts it, forever.
		model := "vga"
		switch spec.Video {
		case busVirtio, "none":
			model = spec.Video
		}
		devices.Videos = []libvirtxml.DomainVideo{{Model: libvirtxml.DomainVideoModel{Type: model}}}
	}
	if is("vnc") {
		devices.Graphics = nil
		if instance.On(spec.VNC) {
			// It listens nowhere: only libvirt can open it (ADR-0015).
			devices.Graphics = []libvirtxml.DomainGraphic{{VNC: &libvirtxml.DomainGraphicVNC{
				Listeners: []libvirtxml.DomainGraphicListener{{}}, // <listen type="none"/>
			}}}
		}
	}
	if is("serial") {
		devices.Consoles, devices.Serials = nil, nil
		if instance.On(spec.Serial) {
			devices.Consoles = []libvirtxml.DomainConsole{{
				Source: &libvirtxml.DomainChardevSource{Pty: &libvirtxml.DomainChardevSourcePty{}},
				Target: &libvirtxml.DomainConsoleTarget{Type: "serial"},
			}}
		}
	}
	if is("agent") {
		devices.Channels = slices.DeleteFunc(devices.Channels, isAgentChannel)
		if instance.On(spec.Agent) {
			devices.Channels = append(devices.Channels, libvirtxml.DomainChannel{
				Source: &libvirtxml.DomainChardevSource{UNIX: &libvirtxml.DomainChardevSourceUNIX{}},
				Target: &libvirtxml.DomainChannelTarget{VirtIO: &libvirtxml.DomainChannelTargetVirtIO{Name: agentChannel}},
			})
		}
	}
	if is("runner") && spec.Runner {
		devices.Channels = append(devices.Channels, libvirtxml.DomainChannel{
			Source: &libvirtxml.DomainChardevSource{UNIX: &libvirtxml.DomainChardevSourceUNIX{}},
			Target: &libvirtxml.DomainChannelTarget{VirtIO: &libvirtxml.DomainChannelTargetVirtIO{Name: job.Port}},
		})
	}
	if is("watchdog") {
		devices.Watchdogs = nil
		if spec.Watchdog {
			devices.Watchdogs = []libvirtxml.DomainWatchdog{{Model: watchdogModel, Action: "reset"}}
		}
	}
	if is("inside") {
		devices.VSock = nil
		if len(spec.Inside) > 0 { // the way to its engines
			devices.VSock = &libvirtxml.DomainVSock{Model: busVirtio, CID: &libvirtxml.DomainVSockCID{Auto: yes}}
		}
	}
	if is("pci", "usb") {
		devices.Hostdevs = slices.DeleteFunc(devices.Hostdevs, func(d libvirtxml.DomainHostdev) bool {
			return d.SubsysPCI != nil && is("pci") || d.SubsysUSB != nil && is("usb")
		})
	}
	if is("pci") {
		for _, address := range spec.PCI {
			devices.Hostdevs = append(devices.Hostdevs, libvirtxml.DomainHostdev{
				Managed: yes, SubsysPCI: &libvirtxml.DomainHostdevSubsysPCI{
					Source: &libvirtxml.DomainHostdevSubsysPCISource{Address: pciAddress(address)},
				},
			})
		}
	}
	if is("usb") {
		for _, id := range spec.USB {
			vendor, product, _ := strings.Cut(id, ":")
			devices.Hostdevs = append(devices.Hostdevs, libvirtxml.DomainHostdev{
				SubsysUSB: &libvirtxml.DomainHostdevSubsysUSB{Source: &libvirtxml.DomainHostdevSubsysUSBSource{
					StartUpPolicy: "optional", // unplugged, it must not keep the VM from starting
					Vendor:        &libvirtxml.DomainHostDevProductVendorID{ID: "0x" + vendor},
					Product:       &libvirtxml.DomainHostDevProductVendorID{ID: "0x" + product},
				}},
			})
		}
	}
}

const agentChannel = "org.qemu.guest_agent.0"

func isAgentChannel(c libvirtxml.DomainChannel) bool {
	return c.Target != nil && c.Target.VirtIO != nil && c.Target.VirtIO.Name == agentChannel
}

// pciAddress reads an address that the core has checked, such as 0000:01:00.0.
func pciAddress(s string) *libvirtxml.DomainAddressPCI {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ':' || r == '.' })
	numbers := make([]*uint, 4)
	for i := range numbers {
		n := uint64(0)
		if i < len(parts) {
			n, _ = strconv.ParseUint(parts[i], 16, 32)
		}
		numbers[i] = new(uint(n))
	}
	return &libvirtxml.DomainAddressPCI{Domain: numbers[0], Bus: numbers[1], Slot: numbers[2], Function: numbers[3]}
}
