package core

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/netip"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // to check the time zones on a node that has no list of them
	"unicode"

	"github.com/DIGYSKY/virtualfleet/internal/firewall"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	defaultLogSize  = 10 << 20
	defaultLogFiles = 3

	maxDescription = 500
	maxTags        = 20
	maxStopTimeout = 3600
	maxExport      = 4000      // characters of a command
	maxExportTime  = 24 * 3600 // seconds, as long as a backup may last
	maxDisks       = 8
	maxNICs        = 8
	maxOpen        = 50
	maxCloudConfig = 64 << 10
)

var (
	volumePattern   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]+$`)
	tagPattern      = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _.:-]{0,49}$`)
	hostnamePattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)
	setPattern      = regexp.MustCompile(`^[0-9]+(-[0-9]+)?(,[0-9]+(-[0-9]+)?)*$`)
	macPattern      = regexp.MustCompile(`^[0-9a-f][02468ace](:[0-9a-f]{2}){5}$`) // not a group address
	pciPattern      = regexp.MustCompile(`^[0-9a-f]{4}:[0-9a-f]{2}:[0-9a-f]{2}\.[0-7]$`)
	usbPattern      = regexp.MustCompile(`^[0-9a-f]{4}:[0-9a-f]{4}$`)
	packagePattern  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.+_:-]*$`)
	capPattern      = regexp.MustCompile(`^[A-Z][A-Z_]+$`)
	devicePattern   = regexp.MustCompile(`^/dev/[^:\s]+(:/dev/[^:\s]+)?$`)
	ctrUserPattern  = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*(:[a-zA-Z0-9_][a-zA-Z0-9_.-]*)?$`)
	aliasPattern    = regexp.MustCompile(`^[a-zA-Z0-9_]([a-zA-Z0-9_.-]{0,252}[a-zA-Z0-9_])?$`)
	ulimitPattern   = regexp.MustCompile(`^(core|cpu|data|fsize|locks|memlock|msgqueue|nice|nofile|nproc|rss|rtprio|rttime|sigpending|stack)=-?[0-9]+(:-?[0-9]+)?$`)
	sysctlPattern   = regexp.MustCompile(`^[a-z0-9_]+(\.[a-zA-Z0-9_-]+)+$`)
	signalPattern   = regexp.MustCompile(`^(SIG)?[A-Z0-9+]{1,12}$`)
	timezonePattern = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+)*$`)
)

// onlyIn names the settings that make no sense for the other kind of instance.
// The names are those of the API.
var onlyIn = map[instance.Kind][]string{
	instance.Container: {
		"env", "env_secrets", "file_secrets", "file_values", "mounts", "command", "restart", "pull", "share_network", "entrypoint", "directory", "init", "read_only", "swap", "pids",
		"shared_memory", "log_size", "log_files", "health_check", "capabilities", "devices", "gpu", "no_new_privileges", "privileged",
		"aliases", "hosts", "tmpfs", "drop_capabilities", "ulimits", "sysctls", "stop_signal",
		"backup_export", "backup_export_timeout",
	},
	instance.VM: {
		"source", "disk", "ssh_keys", "password_hash", "os", "cpu_model", "cpu_topology", "cpu_limit", "cpu_priority", "memory_min", "balloon",
		"huge_pages", "nested", "pool", "disk_format", "disk_bus", "disk_cache", "disk_iops", "discard", "disks", "gateway", "gateway6", "reserved_ip", "firewall", "open", "mac", "nic_model",
		"mtu", "rate", "timezone", "packages", "ssh_password", "upgrade", "cloud_config", "firmware", "boot", "machine", "autostart",
		"secure_boot", "tpm", "video", "pci", "usb", "vnc", "serial", "agent", "on_crash", "watchdog", "runner",
	},
}

// apiName is what the API calls a setting.
func apiName(setting string) string {
	if setting == "mounts" {
		return "volumes"
	}
	return setting
}

func fillNew(kind instance.Kind, s *instance.Spec) {
	if kind == instance.VM {
		fillVM(s)
	} else {
		fillContainer(s)
	}
}

// reset gives settings the value that they have in a new instance. The caller
// has emptied them.
func reset(kind instance.Kind, s *instance.Spec, names []string) {
	full := s.Clone()
	fillNew(kind, &full)
	usual := full.Fields()
	maps.DeleteFunc(usual, func(name string, _ json.RawMessage) bool { return !slices.Contains(names, name) })
	data, err := json.Marshal(usual)
	if err == nil {
		err = json.Unmarshal(data, s)
	}
	if err != nil {
		panic(err) // plain data
	}
}

// fillVM gives a new VM the defaults that an older one does not have.
func fillVM(s *instance.Spec) {
	s.VCPU, s.Memory, s.Firmware = cmp.Or(s.VCPU, defaultVMVCPU), cmp.Or(s.Memory, defaultVMMemory), cmp.Or(s.Firmware, "uefi")
	s.CPUTopology = cmp.Or(s.CPUTopology, "cores")
	if s.OS != "windows" { // it knows no VirtIO card by itself
		// GRUB changes the mode of a standard card after the UEFI firmware told
		// it to Linux, whose screen then stays black.
		s.Video = cmp.Or(s.Video, "virtio")
	}
	if s.Source != instance.SourceDisk {
		s.Disk = cmp.Or(s.Disk, defaultVMDisk)
	}
	if s.Source == "" || s.Source == instance.SourceImage {
		s.Upgrade = cmp.Or(s.Upgrade, new(true))
	}
	if s.OS == "windows" { // it knows neither VirtIO disks nor VirtIO cards by itself
		s.DiskBus, s.NICModel = cmp.Or(s.DiskBus, "sata"), cmp.Or(s.NICModel, "e1000e")
	}
}

func fillContainer(s *instance.Spec) {
	if !s.Privileged {
		s.NoNewPrivileges = cmp.Or(s.NoNewPrivileges, new(true))
	}
	if s.LogSize == 0 && s.LogFiles == 0 {
		s.LogSize, s.LogFiles = defaultLogSize, defaultLogFiles
	}
}

// tidy writes a setting the same way whoever typed it, so that two specs that
// mean the same are equal.
func tidy(s *instance.Spec) {
	for field, usual := range map[*string]string{
		&s.CPUModel: "host", &s.CPUPriority: "normal", &s.OS: "linux", &s.DiskFormat: "qcow2", &s.DiskCache: "none",
		&s.Boot: "disk", &s.Machine: "q35", &s.OnCrash: "restart", &s.Pull: "missing", &s.Firmware: "bios",
		&s.Video: "std",
	} {
		if *field == usual {
			*field = ""
		}
	}
	if s.Source == instance.SourceImage {
		s.Source = ""
	}
	for _, field := range []**bool{&s.Balloon, &s.Discard, &s.Autostart, &s.VNC, &s.Serial, &s.Agent} {
		if *field != nil && **field {
			*field = nil
		}
	}
	for _, field := range []**bool{&s.NoNewPrivileges, &s.Upgrade} {
		if *field != nil && !**field {
			*field = nil
		}
	}
	s.Description, s.Hostname = strings.TrimSpace(s.Description), strings.ToLower(s.Hostname)
	s.MAC = strings.ToLower(s.MAC)
	switch s.BackupExport = strings.TrimSpace(s.BackupExport); s.BackupExport {
	case "postgres":
		s.BackupExport = "postgresql" // and not the program, which the image has
	case "mysql":
		s.BackupExport = "mariadb"
	}
	if !s.Exports() {
		s.BackupExportTimeout = 0
	}
	lower := func(list []string) []string {
		for i := range list {
			list[i] = strings.ToLower(list[i])
		}
		return list
	}
	if len(s.Inside) > 0 {
		s.Inside = slices.Compact(slices.Sorted(slices.Values(s.Inside)))
	}
	s.PCI, s.USB = lower(slices.Clone(s.PCI)), lower(slices.Clone(s.USB))
	for i := range s.Capabilities {
		s.Capabilities[i] = strings.TrimPrefix(strings.ToUpper(s.Capabilities[i]), "CAP_")
	}
	if s.Health != nil && s.Health.Command != "" && len(s.Health.Exec) > 0 {
		s.Health = new(*s.Health)
		s.Health.Exec = nil // the one that a person can write takes its place
	}
	for i := range s.DropCapabilities {
		s.DropCapabilities[i] = strings.TrimPrefix(strings.ToUpper(s.DropCapabilities[i]), "CAP_")
	}
}

// checkSpec refuses what cannot work, whatever the engine. It writes the
// settings in their usual form.
func checkSpec(kind instance.Kind, s *instance.Spec) error {
	other := instance.VM
	switch kind {
	case instance.VM:
		other = instance.Container
	case instance.Container:
	default:
		return invalid("unknown type %q: use vm or ctr", kind)
	}
	if s.Image == "" && s.Source != instance.SourceNetwork {
		return invalid("the image is missing")
	}
	fields := s.Fields()
	for _, name := range onlyIn[other] {
		if _, set := fields[name]; set {
			return invalid("%s only applies to a %s", apiName(name), map[instance.Kind]string{instance.VM: "VM", instance.Container: "container"}[other])
		}
	}
	tidy(s)
	if s.VCPU < 0 || s.VCPU > maxVCPU || math.IsNaN(s.VCPU) {
		return invalid("vcpu must be between 0 and %d", maxVCPU)
	}
	if name := negative(*s); name != "" {
		return invalid("%s cannot be negative", name)
	}
	if err := checkCommon(s); err != nil {
		return err
	}
	if err := checkPorts(kind, s); err != nil {
		return err
	}
	if err := checkInside(kind, s); err != nil {
		return err
	}
	if kind == instance.VM {
		return checkVM(s)
	}
	return checkContainer(s)
}

// negative names a number below zero. None of the settings may be.
func negative(s instance.Spec) string {
	v := reflect.ValueOf(s)
	for i := range v.NumField() {
		f := v.Field(i)
		if f.CanInt() && f.Int() < 0 {
			name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
			return name
		}
	}
	return ""
}

func checkCommon(s *instance.Spec) error {
	if len([]rune(s.Description)) > maxDescription {
		return invalid("the description is too long: %d characters at most", maxDescription)
	}
	if strings.ContainsFunc(s.Description, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) {
		return invalid("the description cannot hold a control character")
	}
	if len(s.Tags) > maxTags {
		return invalid("too many tags: %d at most", maxTags)
	}
	for i, tag := range s.Tags {
		if !tagPattern.MatchString(tag) {
			return invalid("invalid tag %q: use letters, digits, spaces, dots and dashes, 50 characters at most", tag)
		}
		if slices.Contains(s.Tags[:i], tag) {
			return invalid("the tag %q is given twice", tag)
		}
	}
	if s.StopTimeout > maxStopTimeout {
		return invalid("stop_timeout must be at most %d seconds", maxStopTimeout)
	}
	if s.Hostname != "" && (!hostnamePattern.MatchString(s.Hostname) || len(s.Hostname) > 253) {
		return invalid("invalid hostname %q", s.Hostname)
	}
	if s.CPUSet != "" && !setPattern.MatchString(s.CPUSet) {
		return invalid("invalid cpuset %q: use core numbers, such as 2-3 or 0,2", s.CPUSet)
	}
	for _, server := range s.DNS {
		if _, err := netip.ParseAddr(server); err != nil {
			return invalid("invalid DNS server %q: use an address", server)
		}
	}
	return nil
}

func checkPorts(kind instance.Kind, s *instance.Spec) error {
	s.Ports = slices.Clone(s.Ports)
	published := map[string]bool{}
	for i := range s.Ports {
		p := &s.Ports[i]
		if p.Protocol == "" {
			p.Protocol = "tcp"
		}
		if p.Protocol != "tcp" && p.Protocol != "udp" {
			return invalid("unknown protocol %q: use tcp or udp", p.Protocol)
		}
		if p.Container == 0 {
			return invalid("a container port is missing")
		}
		if p.HostIP != "" {
			if _, err := netip.ParseAddr(p.HostIP); err != nil {
				return invalid("invalid host address %q", p.HostIP)
			}
		}
		if kind == instance.VM && (p.Protocol != "tcp" || p.Host == 0) {
			return invalid("the port of a VM needs a port of the node, in tcp")
		}
		key := fmt.Sprintf("%s:%d/%s", p.HostIP, p.Host, p.Protocol)
		if p.Host != 0 && published[key] {
			return invalid("host port %d/%s is published twice", p.Host, p.Protocol)
		}
		published[key] = true
	}
	return nil
}

func oneOf(name, value string, allowed ...string) error {
	if value != "" && !slices.Contains(allowed, value) {
		return invalid("unknown %s %q: use %s", name, value, strings.Join(allowed, ", "))
	}
	return nil
}

// checkSecretFile accepts one way to write a path, as two would be the same file.
func checkSecretFile(name string) error {
	if !path.IsAbs(name) || path.Clean(name) != name || name == "/" || strings.ContainsFunc(name, unicode.IsControl) {
		return invalid("invalid path %q for a secret: use an absolute path in the container, such as /run/secrets/db-password", name)
	}
	return nil
}

func checkContainer(s *instance.Spec) error {
	if s.Memory != 0 && s.Memory < minCtrMemory {
		return invalid("a container needs at least 6M of memory")
	}
	for _, err := range []error{
		oneOf("restart policy", s.Restart, "no", "always", "on-failure", "unless-stopped"),
		oneOf("pull policy", s.Pull, "missing", "always", "never"),
		oneOf("gpu", s.GPU, "dri", "nvidia"),
	} {
		if err != nil {
			return err
		}
	}
	for name := range s.Env {
		if name == "" || strings.ContainsAny(name, "=\x00") {
			return invalid("invalid environment variable name %q", name)
		}
	}
	targets := map[string]bool{}
	for _, m := range s.Mounts {
		if !path.IsAbs(m.Target) || path.Clean(m.Target) == "/" {
			return invalid("invalid volume target %q: use an absolute path in the container", m.Target)
		}
		if !path.IsAbs(m.Source) && !volumePattern.MatchString(m.Source) {
			return invalid("invalid volume source %q: use a volume name or an absolute host path", m.Source)
		}
		if targets[path.Clean(m.Target)] {
			return invalid("two volumes are mounted on %s", m.Target)
		}
		targets[path.Clean(m.Target)] = true
	}
	for _, list := range []map[string]string{s.FileSecrets, s.FileValues} {
		for name := range list {
			if err := checkSecretFile(name); err != nil {
				return err
			}
			if targets[name] {
				return invalid("a volume is mounted on %s, where a secret goes", name)
			}
		}
	}
	for name := range s.FileValues {
		targets[name] = true
	}
	if s.ShareNetwork != "" {
		if !volumePattern.MatchString(s.ShareNetwork) {
			return invalid("invalid container name %q", s.ShareNetwork)
		}
		for name, set := range map[string]bool{
			"network": s.Network != "", "ports": len(s.Ports) > 0, "hostname": s.Hostname != "", "dns": len(s.DNS) > 0, "ip": s.IP != "",
			"ip6": s.IP6 != "", "nics": len(s.NICs) > 0,
		} {
			if set {
				return invalid("a container that shares the network of %q cannot have its own %s: set it on %q", s.ShareNetwork, name, s.ShareNetwork)
			}
		}
	}
	if len(s.NICs) > 0 && (s.Network == noNetwork || s.Network == hostNetwork) {
		return invalid("a container on the network %q cannot be on others", s.Network)
	}
	for n, name := range s.NICs {
		if !volumePattern.MatchString(name) || name == noNetwork || name == hostNetwork {
			return invalid("invalid network %q", name)
		}
		if name == s.Network || s.Network == "" && name == bridgeNetwork || slices.Contains(s.NICs[:n], name) {
			return invalid("the network %q is given twice", name)
		}
	}
	if len(s.NICs) > maxNICs {
		return invalid("too many networks: %d more at most", maxNICs)
	}
	if s.IP != "" {
		if _, err := netip.ParseAddr(s.IP); err != nil {
			return invalid("invalid address %q", s.IP)
		}
	}
	if s.IP6 != "" {
		if ip, err := netip.ParseAddr(s.IP6); err != nil || !ip.Is6() {
			return invalid("invalid IPv6 address %q", s.IP6)
		}
	}
	if s.IP+s.IP6 != "" && s.Network == "" {
		return invalid("the default network gives its addresses itself: choose another network for a fixed address")
	}
	if s.User != "" && !ctrUserPattern.MatchString(s.User) {
		return invalid("invalid user %q: use a name or a number, and perhaps a group after a colon", s.User)
	}
	if s.Directory != "" && !path.IsAbs(s.Directory) {
		return invalid("invalid directory %q: use an absolute path in the container", s.Directory)
	}
	if s.Swap != nil && *s.Swap < 0 {
		return invalid("swap cannot be negative")
	}
	if s.Swap != nil && s.Memory == 0 {
		return invalid("swap needs a memory limit")
	}
	if len([]rune(s.BackupExport)) > maxExport {
		return invalid("the command of the export is too long: %d characters at most", maxExport)
	}
	if strings.ContainsRune(s.BackupExport, 0) {
		return invalid("the command of the export cannot hold a null character")
	}
	if s.BackupExportTimeout > maxExportTime {
		return invalid("backup_export_timeout must be at most %d seconds", maxExportTime)
	}
	if s.LogFiles > 1 && s.LogSize == 0 {
		return invalid("log_files needs log_size")
	}
	if h := s.Health; h != nil {
		if strings.TrimSpace(h.Command) == "" && len(h.Exec) == 0 {
			return invalid("the health check has no command")
		}
		if h.Interval < 0 || h.Retries < 0 || h.Timeout < 0 || h.StartPeriod < 0 {
			return invalid("the health check cannot have a negative number")
		}
	}
	if err := checkContainerExtras(s, targets); err != nil {
		return err
	}
	for _, c := range slices.Concat(s.Capabilities, s.DropCapabilities) {
		if !capPattern.MatchString(c) {
			return invalid("invalid capability %q: use a name such as NET_ADMIN", c)
		}
	}
	for _, d := range s.Devices {
		if !devicePattern.MatchString(d) || strings.Contains(d, "..") {
			return invalid("invalid device %q: use a path such as /dev/ttyUSB0", d)
		}
	}
	return nil
}

// checkContainerExtras checks what mostly comes from the files of Compose.
func checkContainerExtras(s *instance.Spec, targets map[string]bool) error {
	for _, m := range s.Mounts {
		if m.Subpath != "" && (path.IsAbs(m.Source) || !filepath.IsLocal(m.Subpath)) {
			return invalid("invalid path %q in the volume %s", m.Subpath, m.Source)
		}
	}
	for _, line := range s.Tmpfs {
		target, _, _ := strings.Cut(line, ":")
		if !path.IsAbs(target) || path.Clean(target) == "/" {
			return invalid("invalid temporary directory %q: use an absolute path in the container", target)
		}
		if targets[path.Clean(target)] {
			return invalid("two volumes are mounted on %s", target)
		}
		targets[path.Clean(target)] = true
	}
	for _, name := range s.Aliases {
		if !aliasPattern.MatchString(name) {
			return invalid("invalid network name %q", name)
		}
	}
	if len(s.Aliases) > 0 && (s.Network == "" || s.Network == noNetwork) {
		return invalid("a container only has other names on a network of its own: choose one")
	}
	for _, line := range s.Hosts {
		name, address, _ := strings.Cut(line, ":")
		if _, err := netip.ParseAddr(address); !aliasPattern.MatchString(name) || err != nil && address != "host-gateway" {
			return invalid("invalid host %q: use a name and an address, such as printer:192.168.1.20", line)
		}
	}
	for _, line := range s.Ulimits {
		if !ulimitPattern.MatchString(line) {
			return invalid("invalid limit %q: use one such as nofile=1024:4096", line)
		}
	}
	for name := range s.Sysctls {
		if !sysctlPattern.MatchString(name) {
			return invalid("invalid kernel setting %q", name)
		}
	}
	if s.StopSignal != "" && !signalPattern.MatchString(s.StopSignal) {
		return invalid("invalid signal %q: use one such as SIGINT", s.StopSignal)
	}
	return nil
}

func checkVM(s *instance.Spec) error {
	for _, err := range []error{
		oneOf("source", string(s.Source), "image", "iso", "disk", "network"),
		oneOf("os", s.OS, "linux", "windows", "other"),
		oneOf("cpu_model", s.CPUModel, "host", "x86-64-v2", "x86-64-v3"),
		oneOf("cpu_topology", s.CPUTopology, "sockets", "cores", "threads"),
		oneOf("cpu_priority", s.CPUPriority, "low", "normal", "high"),
		oneOf("disk_format", s.DiskFormat, "qcow2", "raw"),
		oneOf("disk_bus", s.DiskBus, "virtio", "scsi", "sata"),
		oneOf("disk_cache", s.DiskCache, "none", "writeback", "writethrough"),
		oneOf("nic_model", s.NICModel, "virtio", "e1000e"),
		oneOf("firmware", s.Firmware, "uefi", "bios"),
		oneOf("boot", s.Boot, "disk", "cdrom", "network"),
		oneOf("machine", s.Machine, "q35", "i440fx"),
		oneOf("video", s.Video, "virtio", "std", "none"),
		oneOf("on_crash", s.OnCrash, "restart", "stop", "dump"),
	} {
		if err != nil {
			return err
		}
	}
	if err := checkVMSource(s); err != nil {
		return err
	}
	if err := checkVMPower(s); err != nil {
		return err
	}
	if err := checkVMDisks(s); err != nil {
		return err
	}
	if err := checkVMNetwork(s); err != nil {
		return err
	}
	for _, address := range s.PCI {
		if !pciPattern.MatchString(address) {
			return invalid("invalid PCI address %q: use one such as 0000:01:00.0", address)
		}
	}
	for _, device := range s.USB {
		if !usbPattern.MatchString(device) {
			return invalid("invalid USB device %q: use its vendor and product, such as 1a86:55d4", device)
		}
	}
	if s.Video == "none" && instance.On(s.VNC) {
		return invalid("a screen needs a video card: turn vnc off, or choose a card")
	}
	return nil
}

// checkVMSource keeps what cloud-init does for the images that run it.
func checkVMSource(s *instance.Spec) error {
	if s.Source == instance.SourceNetwork && s.Image != "" {
		return invalid("a VM that starts from the network has no image")
	}
	if s.Source != "" {
		for name, set := range map[string]bool{
			"user": s.User != "", "ssh_keys": len(s.SSHKeys) > 0, "password": s.PasswordHash != "", "hostname": s.Hostname != "",
			"timezone": s.Timezone != "", "packages": len(s.Packages) > 0, "upgrade": s.Upgrade != nil, "cloud_config": s.CloudConfig != "",
			"ip": s.IP != "", "ip6": s.IP6 != "", "runner": s.Runner,
		} {
			if set {
				return invalid("%s only applies to a VM created from a ready-made image", name)
			}
		}
	}
	if s.User != "" && (!userPattern.MatchString(s.User) || s.User == "root") {
		return invalid("invalid user name %q", s.User)
	}
	for _, key := range s.SSHKeys {
		if !keyPattern.MatchString(key) {
			return invalid("invalid SSH public key: expected a line such as \"ssh-ed25519 AAAA... comment\"")
		}
	}
	if s.Timezone != "" {
		_, err := time.LoadLocation(s.Timezone)
		if err != nil || !timezonePattern.MatchString(s.Timezone) {
			return invalid("invalid time zone %q: use a name such as Europe/Paris", s.Timezone)
		}
	}
	for _, p := range s.Packages {
		if !packagePattern.MatchString(p) {
			return invalid("invalid package name %q", p)
		}
	}
	return checkCloudConfig(s.CloudConfig)
}

func checkVMPower(s *instance.Spec) error {
	if s.VCPU != math.Trunc(s.VCPU) || s.VCPU == 0 {
		return invalid("a VM needs a whole number of vcpu")
	}
	if s.CPUTopology == "threads" && int(s.VCPU)%2 != 0 {
		return invalid("two threads per core need an even number of vcpu")
	}
	if s.CPULimit > 100 {
		return invalid("cpu_limit is a percentage: 100 at most")
	}
	if s.Memory < minVMMemory {
		return invalid("a VM needs at least 128M of memory")
	}
	s.Memory &^= 1<<20 - 1 // libvirt rounds too, and it must not look like a drift
	s.MemoryMin &^= 1<<20 - 1
	if s.MemoryMin != 0 && (s.MemoryMin < minVMMemory || s.MemoryMin > s.Memory) {
		return invalid("memory_min must be between 128M and the memory of the VM")
	}
	if s.MemoryMin != 0 && !instance.On(s.Balloon) {
		return invalid("memory_min needs the adjustable memory: turn balloon on")
	}
	if s.SecureBoot && (s.Firmware != "uefi" || s.Machine != "") {
		return invalid("Secure Boot needs the UEFI firmware and a q35 machine")
	}
	if s.TPM && s.Firmware != "uefi" {
		return invalid("a TPM 2.0 needs the UEFI firmware")
	}
	return nil
}

func checkVMDisks(s *instance.Spec) error {
	if s.Source != instance.SourceDisk && s.Disk == 0 {
		return invalid("the size of the disk is missing")
	}
	if s.Source == instance.SourceDisk && s.DiskFormat != "" {
		return invalid("disk_format does not apply to an existing disk")
	}
	if s.Pool != "" && !volumePattern.MatchString(s.Pool) {
		return invalid("invalid pool %q", s.Pool)
	}
	if len(s.Disks) > maxDisks {
		return invalid("too many disks: %d more at most", maxDisks)
	}
	disks := make([]*instance.Disk, len(s.Disks))
	names := map[string]bool{}
	for i, d := range s.Disks {
		if d == nil || d.Size <= 0 {
			return invalid("the size of a disk is missing")
		}
		if d.Pool != "" && !volumePattern.MatchString(d.Pool) {
			return invalid("invalid pool %q", d.Pool)
		}
		if d.Name != "" && (checkName("disk", d.Name) != nil || len(d.Name) > 20 || names[d.Name]) {
			return invalid("invalid disk name %q: use lowercase letters, digits and dashes, 20 characters at most, once each", d.Name)
		}
		names[d.Name] = true
		disks[i] = new(*d)
	}
	for n, i := 2, 0; i < len(disks); i++ {
		for disks[i].Name == "" {
			if name := "disk" + strconv.Itoa(n); !names[name] {
				disks[i].Name, names[name] = name, true
			}
			n++
		}
	}
	if len(disks) > 0 {
		s.Disks = disks
	}
	return nil
}

func checkVMNetwork(s *instance.Spec) error {
	if err := checkFixed(s.IP, s.Gateway, "192.168.150.20/24"); err != nil {
		return err
	}
	if err := checkFixed(s.IP6, s.Gateway6, "2001:db8::20/64"); err != nil {
		return err
	}
	if err := checkReserved(s); err != nil {
		return err
	}
	if s.IP6 != "" && !strings.Contains(s.IP6, ":") {
		return invalid("%s is an IPv4 address: give it as ip", s.IP6)
	}
	var open []string
	for _, text := range s.Open {
		o, err := firewall.ParseOpening(text)
		if err != nil {
			return invalid("%s", err)
		}
		if !slices.Contains(open, o.String()) {
			open = append(open, o.String())
		}
	}
	if len(open) > maxOpen {
		return invalid("too many open ports: %d at most, and a range such as 8000-8010 counts once", maxOpen)
	}
	if s.Open = open; len(open) > 0 && !s.Guarded() {
		return invalid("open only counts with the firewall: turn it on")
	}
	if s.MAC != "" && !macPattern.MatchString(s.MAC) {
		return invalid("invalid MAC address %q: use one such as 52:54:00:12:34:56", s.MAC)
	}
	if s.MTU != 0 && (s.MTU < 576 || s.MTU > 9216) {
		return invalid("mtu must be between 576 and 9216")
	}
	if len(s.NICs) > maxNICs {
		return invalid("too many network cards: %d more at most", maxNICs)
	}
	if slices.Contains(s.NICs, "") {
		return invalid("a network card has no network")
	}
	return nil
}

// checkFixed checks an address with its mask, and a gateway.
func checkFixed(address, via, example string) error {
	if address == "" {
		if via != "" {
			return invalid("a gateway only goes with a fixed address")
		}
		return nil
	}
	prefix, err := netip.ParsePrefix(address)
	if err != nil || prefix.IsSingleIP() {
		return invalid("invalid address %q: use an address and its mask, such as %s", address, example)
	}
	if via == "" {
		return nil
	}
	gateway, err := netip.ParseAddr(via)
	if err != nil || !prefix.Contains(gateway) && !gateway.IsLinkLocalUnicast() {
		return invalid("invalid gateway %q: use an address of %s", via, prefix.Masked())
	}
	return nil
}
