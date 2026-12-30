package instance

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Spec is what the user asked for. A field that is missing means what it meant
// before the field existed, so that the instances of an older version do not
// change: the defaults of the new ones are written when they are created.
//
// The names in JSON are those of the public API, except for the mounts, which it
// calls volumes.
type Spec struct {
	Image   string  `json:"image,omitempty"`
	VCPU    float64 `json:"vcpu,omitempty"`
	Memory  int64   `json:"memory,omitempty"`
	Network string  `json:"network,omitempty"` // the engine's NAT network when empty

	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Protected   bool     `json:"protected,omitempty"`    // it cannot be deleted
	StopTimeout int      `json:"stop_timeout,omitempty"` // in seconds, before a stop is forced
	// After names the instances that start before this one, and Delay is how long to
	// wait then, in seconds. They count when several start: a group, or the VMs with
	// the node.
	After    []string `json:"after,omitempty"`
	Delay    int      `json:"delay,omitempty"`
	Hostname string   `json:"hostname,omitempty"` // the name of the instance when empty
	CPUSet   string   `json:"cpuset,omitempty"`   // the cores it may use, such as 0,2-3
	IP       string   `json:"ip,omitempty"`       // fixed: 10.0.0.5, or 10.0.0.5/24 for a VM
	IP6      string   `json:"ip6,omitempty"`      // fixed too, written the same way
	DNS      []string `json:"dns,omitempty"`
	Ports    []Port   `json:"ports,omitempty"`
	NICs     []string `json:"nics,omitempty"` // the networks of the other network cards
	// Inside lists what VirtualFleet manages inside this instance: the containers and the
	// VMs of a VM, or the containers of a container that has its own Docker.
	Inside []Kind `json:"inside,omitempty"`
	// User is the account created in a VM, or the one that runs the program of a
	// container.
	User string `json:"user,omitempty"`

	// Containers only.
	Env map[string]string `json:"env,omitempty"`
	// EnvSecrets says which of the variables of Env are secrets of the group, with the
	// names of these. Env holds the values that the container has.
	EnvSecrets map[string]string `json:"env_secrets,omitempty"`
	// FileSecrets gives the secrets of the group that are files of the container, by
	// their paths, and FileValues what these files have. A path that only the latter has
	// follows no secret.
	FileSecrets     map[string]string `json:"file_secrets,omitempty"`
	FileValues      map[string]string `json:"file_values,omitempty"`
	Mounts          []Mount           `json:"mounts,omitempty"`
	Command         []string          `json:"command,omitempty"`
	Restart         string            `json:"restart,omitempty"`
	Pull            string            `json:"pull,omitempty"`          // missing, always or never
	ShareNetwork    string            `json:"share_network,omitempty"` // the name of another container
	Entrypoint      []string          `json:"entrypoint,omitempty"`
	Directory       string            `json:"directory,omitempty"`
	Init            bool              `json:"init,omitempty"`
	ReadOnly        bool              `json:"read_only,omitempty"`
	Swap            *int64            `json:"swap,omitempty"` // as much as the memory when nil
	Pids            int64             `json:"pids,omitempty"`
	SharedMemory    int64             `json:"shared_memory,omitempty"`
	LogSize         int64             `json:"log_size,omitempty"` // of each file, 0 for no limit
	LogFiles        int               `json:"log_files,omitempty"`
	Health          *HealthCheck      `json:"health_check,omitempty"` // the one of the image when nil
	Capabilities    []string          `json:"capabilities,omitempty"`
	Devices         []string          `json:"devices,omitempty"`           // /dev/x, or /dev/x:/dev/y
	GPU             string            `json:"gpu,omitempty"`               // dri or nvidia
	NoNewPrivileges *bool             `json:"no_new_privileges,omitempty"` // off when nil
	Privileged      bool              `json:"privileged,omitempty"`
	// Aliases are the other names that the containers of its network give it.
	Aliases []string `json:"aliases,omitempty"`
	// BackupExport is what the container runs just before each backup, and what it writes
	// is kept with it: postgresql, mariadb, or a command for its shell. none says that
	// nobody wants one. BackupExportTimeout is in seconds.
	BackupExport        string `json:"backup_export,omitempty"`
	BackupExportTimeout int    `json:"backup_export_timeout,omitempty"`

	Hosts            []string          `json:"hosts,omitempty"`             // name:address, for /etc/hosts
	Tmpfs            []string          `json:"tmpfs,omitempty"`             // /path, or /path:size=64m
	DropCapabilities []string          `json:"drop_capabilities,omitempty"` // or ALL
	Ulimits          []string          `json:"ulimits,omitempty"`           // nofile=1024:4096
	Sysctls          map[string]string `json:"sysctls,omitempty"`
	StopSignal       string            `json:"stop_signal,omitempty"`

	// Virtual machines only.
	Source  Source   `json:"source,omitempty"` // SourceImage when empty
	Disk    int64    `json:"disk,omitempty"`
	SSHKeys []string `json:"ssh_keys,omitempty"`
	// PasswordHash is what the VM keeps in /etc/shadow. Without it, only keys work.
	PasswordHash string `json:"password_hash,omitempty"`

	OS          string `json:"os,omitempty"`           // linux, windows or other
	CPUModel    string `json:"cpu_model,omitempty"`    // host, x86-64-v2 or x86-64-v3
	CPUTopology string `json:"cpu_topology,omitempty"` // sockets, cores or threads
	CPULimit    int    `json:"cpu_limit,omitempty"`    // in percent of its cores
	CPUPriority string `json:"cpu_priority,omitempty"` // low, normal or high
	// MemoryMin allows the memory to shrink down to it while the VM runs.
	MemoryMin int64 `json:"memory_min,omitempty"`
	Balloon   *bool `json:"balloon,omitempty"` // on when nil
	HugePages bool  `json:"huge_pages,omitempty"`
	Nested    bool  `json:"nested,omitempty"` // it can run VMs

	Pool       string  `json:"pool,omitempty"`        // VirtualFleet's own when empty
	DiskFormat string  `json:"disk_format,omitempty"` // qcow2 or raw
	DiskBus    string  `json:"disk_bus,omitempty"`    // virtio, scsi or sata
	DiskCache  string  `json:"disk_cache,omitempty"`  // none, writeback or writethrough
	DiskIOPS   int     `json:"disk_iops,omitempty"`
	Discard    *bool   `json:"discard,omitempty"` // on when nil
	Disks      []*Disk `json:"disks,omitempty"`

	// ReservedIP is the IPv4 address that the DHCP of its network always gives it.
	ReservedIP string `json:"reserved_ip,omitempty"`

	Gateway  string `json:"gateway,omitempty"`
	Gateway6 string `json:"gateway6,omitempty"`
	MAC      string `json:"mac,omitempty"`
	NICModel string `json:"nic_model,omitempty"` // virtio or e1000e
	MTU      int    `json:"mtu,omitempty"`
	Rate     int    `json:"rate,omitempty"` // in Mbit/s
	// Firewall refuses what comes in, except from the node and to the ports of Open,
	// such as 22, 53/udp or 8000-8010.
	Firewall *bool    `json:"firewall,omitempty"` // off when nil
	Open     []string `json:"open,omitempty"`

	Timezone    string   `json:"timezone,omitempty"`
	Packages    []string `json:"packages,omitempty"`
	SSHPassword *bool    `json:"ssh_password,omitempty"` // when nil, on if there is a password
	Upgrade     *bool    `json:"upgrade,omitempty"`      // off when nil
	CloudConfig string   `json:"cloud_config,omitempty"`
	Runner      bool     `json:"runner,omitempty"` // it runs the scripts that VirtualFleet gives it

	Firmware   string `json:"firmware,omitempty"`    // uefi, or bios when empty
	Boot       string `json:"boot,omitempty"`        // disk, cdrom or network
	Machine    string `json:"machine,omitempty"`     // q35 or i440fx
	Autostart  *bool  `json:"autostart,omitempty"`   // on when nil
	SecureBoot bool   `json:"secure_boot,omitempty"` // needs UEFI
	TPM        bool   `json:"tpm,omitempty"`

	Video  string   `json:"video,omitempty"` // virtio or none, std when empty
	PCI    []string `json:"pci,omitempty"`   // 0000:01:00.0
	USB    []string `json:"usb,omitempty"`   // 1a86:55d4
	VNC    *bool    `json:"vnc,omitempty"`   // on when nil
	Serial *bool    `json:"serial,omitempty"`
	Agent  *bool    `json:"agent,omitempty"` // QEMU's, for a clean stop and the addresses

	OnCrash  string `json:"on_crash,omitempty"` // restart, stop or dump
	Watchdog bool   `json:"watchdog,omitempty"`
}

// Source is what a VM starts from.
type Source string

// The sources. Spec.Image names the image, the ISO or the disk.
const (
	SourceImage   Source = "image"
	SourceISO     Source = "iso"
	SourceDisk    Source = "disk"
	SourceNetwork Source = "network"
)

// Disk is another disk of a VM. Its name tells it apart from the others.
type Disk struct {
	Name string `json:"name,omitempty"`
	Size int64  `json:"size"`
	Pool string `json:"pool,omitempty"`
	// Owner is the ID of the app whose data it holds. Such a disk goes from one VM of
	// the app to the next, and stays when they are deleted.
	Owner string `json:"owner,omitempty"`
}

// HealthCheck is a command that says whether a container works.
type HealthCheck struct {
	Command string `json:"command"` // for the shell of the container
	// Exec is a program to run without any shell, instead of Command.
	Exec        []string `json:"exec,omitempty"`
	Interval    int      `json:"interval,omitempty"` // in seconds
	Timeout     int      `json:"timeout,omitempty"`
	StartPeriod int      `json:"start_period,omitempty"` // during which a failure does not count
	Retries     int      `json:"retries,omitempty"`
}

// NoExport is the BackupExport of an instance whose data nobody wants to export.
const NoExport = "none"

// Exports says whether something is exported before each backup.
func (s Spec) Exports() bool { return s.BackupExport != "" && s.BackupExport != NoExport }

// Guarded says whether the firewall protects a VM.
func (s Spec) Guarded() bool { return s.Firewall != nil && *s.Firewall }

// On reads a setting that is on unless someone turned it off.
func On(setting *bool) bool { return setting == nil || *setting }

// Ordered says whether an instance waits for others, or for a while, before it
// starts.
func (s Spec) Ordered() bool { return len(s.After) > 0 || s.Delay > 0 }

// SelfStarts says whether libvirt starts a VM with the node. It would start one
// that waits for others at the same time as them: VirtualFleet does it instead.
func (s Spec) SelfStarts() bool { return On(s.Autostart) && !s.Ordered() }

// Effect is what it takes to apply a change.
type Effect string

// The effects, from the lightest.
const (
	Live     Effect = "live"     // at once
	Reboot   Effect = "restart"  // when the instance starts again
	Recreate Effect = "recreate" // in a new container, with the same volumes
	Fixed    Effect = "fixed"    // never: it only counts for the creation
)

// Changed is one setting that differs between two specs.
type Changed struct {
	Setting string          `json:"setting"` // its name in JSON
	Before  json.RawMessage `json:"before,omitempty"`
	After   json.RawMessage `json:"after,omitempty"`
	Effect  Effect          `json:"effect"`
}

// known holds the settings that only VirtualFleet cares about.
var known = []string{"description", "tags", "protected", "stop_timeout", "pull", "env_secrets", "file_secrets", "backup_export", "backup_export_timeout"}

// Docker lets a limit change while the container runs, but not go away.
var limits = []string{"vcpu", "memory", "cpuset", "swap"}

// A VM reads these on its first boot, or its disks were made with them.
var fixedInVM = []string{
	"source", "image", "user", "ssh_keys", "password_hash", "hostname", "timezone", "packages", "ssh_password", "upgrade", "cloud_config",
	"ip", "gateway", "ip6", "gateway6", "dns", "mac", "pool", "disk_format", "firmware", "machine", "secure_boot", "runner",
}

// AccessSettings are who enters a VM. It reads them on its first boot, then its
// guest agent changes them while it runs.
var AccessSettings = []string{"ssh_keys", "password_hash"}

var liveInVM = []string{"autostart", "disk", "ports", "firewall", "open", "after", "delay", "reserved_ip"}

// Docker knows nothing of the order in which VirtualFleet starts the containers.
var order = []string{"after", "delay"}

// Docker changes these while the container runs.
var liveInContainer = []string{"restart", "pids", "nics"}

// HasVariable says whether a container has a variable, or is about to.
func (s Spec) HasVariable(name string) bool {
	_, there := s.Env[name]
	_, secret := s.EnvSecrets[name]
	return there || secret
}

// Shown is a spec without the values of the secrets of a group.
func (s Spec) Shown() Spec {
	s.FileValues = nil
	if len(s.EnvSecrets) == 0 {
		return s
	}
	out := s.Clone()
	for name := range s.EnvSecrets {
		delete(out.Env, name)
	}
	if len(out.Env) == 0 {
		out.Env = nil
	}
	return out
}

// Fields gives each setting that is not at its zero value, by its name in JSON.
func (s Spec) Fields() map[string]json.RawMessage {
	data, err := json.Marshal(s)
	if err != nil {
		panic(err) // plain data
	}
	out := map[string]json.RawMessage{}
	_ = json.Unmarshal(data, &out)
	return out
}

// FixedInVM says whether a setting only counts for the creation of a VM.
func FixedInVM(setting string) bool { return slices.Contains(fixedInVM, setting) }

// Startup gives the settings that a VM reads each time it starts.
func Startup(s Spec) map[string]json.RawMessage {
	out := s.Fields()
	for _, list := range [][]string{known, fixedInVM, liveInVM} {
		for _, name := range list {
			delete(out, name)
		}
	}
	return out
}

// Compare lists what differs between two specs, and what it takes to apply it.
func Compare(kind Kind, before, after Spec) []Changed {
	a, b := before.Fields(), after.Fields()
	names := make([]string, 0, len(a)+len(b))
	for name := range a {
		names = append(names, name)
	}
	for name := range b {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []Changed
	for _, name := range slices.Compact(names) {
		if bytes.Equal(a[name], b[name]) {
			continue
		}
		out = append(out, Changed{Setting: name, Before: a[name], After: b[name], Effect: effect(kind, name, before, after)})
	}
	return out
}

func effect(kind Kind, name string, before, after Spec) Effect {
	switch {
	case slices.Contains(known, name):
		return Live
	case kind == Container:
		if slices.Contains(liveInContainer, name) || slices.Contains(order, name) || slices.Contains(limits, name) && after.Fields()[name] != nil {
			return Live
		}
		return Recreate
	case slices.Contains(AccessSettings, name):
		return Live
	case slices.Contains(fixedInVM, name):
		return Fixed
	case slices.Contains(liveInVM, name):
		return Live
	case name == "memory" && before.MemoryMin > 0 && after.Memory >= before.MemoryMin && after.Memory < before.Memory && On(before.Balloon):
		return Live
	default:
		return Reboot
	}
}

// Heaviest returns the strongest of the effects, or Live when nothing changes.
func Heaviest(changes []Changed) Effect {
	weights := []Effect{Live, Reboot, Recreate, Fixed}
	out := 0
	for _, c := range changes {
		out = max(out, slices.Index(weights, c.Effect))
	}
	return weights[out]
}

// Touches says whether one of the settings changed.
func Touches(changes []Changed, settings ...string) bool {
	return slices.ContainsFunc(changes, func(c Changed) bool { return slices.Contains(settings, c.Setting) })
}

// OnlyKnown says whether the engine has nothing to do.
func OnlyKnown(kind Kind, changes []Changed) bool {
	return !slices.ContainsFunc(changes, func(c Changed) bool {
		return !slices.Contains(known, c.Setting) && (kind != Container || !slices.Contains(order, c.Setting))
	})
}
