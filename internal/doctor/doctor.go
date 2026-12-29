// Package doctor says what a node misses to run VirtualFleet, and how to add it. It only
// looks: nothing changes on the node.
package doctor

import (
	"bufio"
	"context"
	"fmt"
	"io/fs"
	"net"
	"os/user"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/driver/docker"
	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Status is the result of a check.
type Status string

// The results, from the best to the worst. Unknown is for want of rights.
const (
	OK      Status = "ok"
	Unknown Status = "unknown"
	Warning Status = "warning" // something will not work, the rest does
	Problem Status = "problem" // VirtualFleet itself does not work
)

// Check is one thing that VirtualFleet needs.
type Check struct {
	ID     string   `json:"id"`
	Status Status   `json:"status"`
	Title  string   `json:"title"`
	Detail string   `json:"detail,omitempty"`
	Fix    []string `json:"fix,omitempty"` // commands, or a sentence
}

// Node is what the checks look at. The tests give another one.
type Node struct {
	Files        fs.FS // from the root of the node
	Architecture string
	Root         bool // whether this program may see everything
	// Run calls a program and gives what it writes, on both outputs. It gives up after a few
	// seconds, unless ctx says when.
	Run func(ctx context.Context, name string, args ...string) (string, error)
	// Docker and Libvirt ask the engines.
	Docker, Libvirt func(ctx context.Context) instance.EngineStatus
	CheckBuild      func(ctx context.Context) error
	CheckFirewall   func(ctx context.Context) error
	Listener        func(network string, port uint16) (name string, found bool)
	GroupsOf        func(account string) ([]string, error)
	FreeSpace       func(path string) (int64, error)
}

// Options is how VirtualFleet is installed.
type Options struct {
	Account  string // the one of the service
	Listen   string // the address of the interface
	StateDir string
}

// System is the distribution of the node.
type System struct{ ID, Version, Codename, Name string }

// Supported says whether VirtualFleet is tested on it.
func (s System) Supported() bool {
	return s.ID == "debian" && s.Version == "13" || s.ID == "ubuntu" && slices.Contains([]string{"24.04", "26.04"}, s.Version)
}

// ReadSystem reads which distribution the node has.
func ReadSystem(files fs.FS) System {
	values := map[string]string{}
	data, err := fs.ReadFile(files, "etc/os-release")
	if err != nil {
		data, _ = fs.ReadFile(files, "usr/lib/os-release") // the first is a link to it, sometimes absolute
	}
	lines := bufio.NewScanner(strings.NewReader(string(data)))
	for lines.Scan() {
		if key, value, ok := strings.Cut(lines.Text(), "="); ok {
			values[key] = strings.Trim(value, `"'`)
		}
	}
	return System{ID: values["ID"], Version: values["VERSION_ID"], Codename: values["VERSION_CODENAME"], Name: values["PRETTY_NAME"]}
}

// Has says whether the node has one of these files.
func (n Node) Has(names ...string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		_, err := fs.Stat(n.Files, strings.TrimPrefix(name, "/"))
		return err == nil
	})
}

func (n Node) text(name string) string {
	data, _ := fs.ReadFile(n.Files, name)
	return string(data)
}

// QEMU is the program that runs the VMs of this architecture.
func QEMU(architecture string) string {
	if architecture == "arm64" {
		return "/usr/bin/qemu-system-aarch64"
	}
	return "/usr/bin/qemu-system-x86_64"
}

// Run makes all the checks.
func Run(ctx context.Context, n Node, o Options) []Check {
	system := ReadSystem(n.Files)
	docker, libvirt := n.Docker(ctx), n.Libvirt(ctx)
	out := []Check{n.system(system), n.service(ctx)}
	if !docker.Available && !libvirt.Available && !n.mayNot(docker) && !n.mayNot(libvirt) {
		out = append(out, Check{ID: "engines", Status: Problem, Title: "Engines", Detail: "neither Docker nor libvirt answers: VirtualFleet has nothing to manage"})
	}
	out = append(out, n.docker(ctx, system, docker)...)
	out = append(out, n.libvirt(ctx, system, docker, libvirt)...)
	out = append(out, n.firewall(ctx), n.rights(o, docker, libvirt))
	out = append(out, n.ports(ctx, o)...)
	out = append(out, n.space(o))
	return slices.DeleteFunc(out, func(c Check) bool { return c.ID == "" })
}

func (n Node) system(s System) Check {
	c := Check{ID: "system", Status: OK, Title: "Operating system", Detail: s.Name}
	switch {
	case s.ID == "":
		c.Status, c.Detail = Unknown, "/etc/os-release does not say what it is"
	case !s.Supported():
		c.Status, c.Detail = Warning, s.Name+": VirtualFleet is tested on Debian 13, Ubuntu 24.04 and 26.04"
	}
	return c
}

func (n Node) service(ctx context.Context) Check {
	c := Check{ID: "service", Status: OK, Title: "Service"}
	if !n.Has("/run/systemd/system") {
		c.Status, c.Detail = Unknown, "this node does not use systemd"
		return c
	}
	state, _ := n.Run(ctx, "systemctl", "is-active", "virtualfleet.service")
	switch state = strings.TrimSpace(state); state {
	case "active":
		c.Detail = "VirtualFleet is running"
	case "activating":
		c.Status, c.Detail = Warning, "VirtualFleet is starting"
	default:
		c.Status, c.Detail = Problem, "VirtualFleet is not running"
		c.Fix = []string{"sudo systemctl start virtualfleet", "sudo journalctl -u virtualfleet -n 50"}
	}
	return c
}

// mayNot says that an engine refuses whoever asks, not VirtualFleet.
func (n Node) mayNot(s instance.EngineStatus) bool {
	return !n.Root && (strings.Contains(s.Error, "permission denied") || strings.Contains(s.Error, "authentication"))
}

func oneLine(text string) string { return strings.ReplaceAll(text, "\n", "; ") }

func (n Node) docker(ctx context.Context, s System, status instance.EngineStatus) []Check {
	c := Check{ID: "docker", Status: OK, Title: "Docker", Detail: "version " + status.Version}
	if !status.Available {
		c.Status = Warning
		switch {
		case !n.Has(docker.Programs...):
			c.Detail, c.Fix = "not installed: no containers", []string{"sudo vfctl setup"}
		case n.mayNot(status):
			c.Status, c.Detail, c.Fix = Unknown, "your account may not talk to Docker", []string{"sudo vfctl doctor"}
		default:
			c.Detail, c.Fix = "installed, but it does not answer: "+oneLine(status.Error), []string{"sudo systemctl start docker", "sudo journalctl -u docker -n 50"}
		}
		return []Check{c}
	}
	builds := Check{ID: "builds", Status: OK, Title: "Builds of images"}
	if err := n.CheckBuild(ctx); err != nil {
		builds.Status, builds.Detail = Warning, err.Error()
		builds.Fix = []string{"sudo apt install --only-upgrade docker-ce"}
		if n.Has("/usr/share/doc/docker.io") {
			builds.Detail += "; " + s.Name + " only has an older one"
			builds.Fix = []string{"replace the package docker.io by the one of Docker: https://docs.docker.com/engine/install/" + s.ID + "/"}
		}
	}
	return []Check{c, builds}
}

func (n Node) libvirt(ctx context.Context, s System, docker, status instance.EngineStatus) []Check {
	c := Check{ID: "libvirt", Status: OK, Title: "libvirt", Detail: "version " + status.Version}
	if !status.Available {
		c.Status = Warning
		switch {
		case !n.Has(libvirt.Programs...):
			c.Detail, c.Fix = "not installed: no VMs", []string{"sudo vfctl setup"}
		case n.mayNot(status):
			c.Status, c.Detail, c.Fix = Unknown, "your account may not talk to libvirt", []string{"sudo vfctl doctor"}
		default:
			c.Detail, c.Fix = "installed, but it does not answer: "+oneLine(status.Error), []string{"sudo systemctl start libvirtd", "sudo journalctl -u libvirtd -n 50"}
		}
		return []Check{c, n.virtualization()}
	}
	out := []Check{c, n.virtualization()}
	if !n.Has(QEMU(n.Architecture)) {
		out = append(out, Check{ID: "qemu", Status: Warning, Title: "QEMU", Detail: "not installed: libvirt cannot start a VM", Fix: []string{"sudo vfctl setup"}})
	}
	if !n.Has("/usr/share/OVMF", "/usr/share/AAVMF", "/usr/share/edk2") {
		out = append(out, Check{ID: "uefi", Status: Warning, Title: "UEFI", Detail: "no firmware: new VMs only start with firmware=bios", Fix: []string{"sudo vfctl setup"}})
	}
	return append(out, n.network(ctx, docker), n.snapshots(s, status.Version))
}

// network looks at the usual network of the VMs, and at a setting that Docker breaks.
func (n Node) network(ctx context.Context, docker instance.EngineStatus) Check {
	c := Check{ID: "network", Status: OK, Title: "Network of the VMs"}
	if docker.Available && nftables.MatchString(n.text("etc/libvirt/network.conf")) {
		c.Status, c.Detail = Warning, "libvirt writes its rules with nftables, and Docker then keeps the VMs from the Internet"
		c.Fix = []string{`put firewall_backend = "iptables" in /etc/libvirt/network.conf`, "sudo systemctl restart libvirtd"}
		return c
	}
	if !n.Root {
		c.Status, c.Detail, c.Fix = Unknown, "only root can look", []string{"sudo vfctl doctor"}
		return c
	}
	state, err := n.Run(ctx, "virsh", "--connect", "qemu:///system", "net-info", "default")
	switch {
	case err != nil:
		c.Status, c.Detail = Unknown, "no network named default, or no virsh to look"
	case !inactive.MatchString(state):
	default:
		c.Status, c.Detail = Warning, "the network default is stopped: a VM on it does not start"
		c.Fix = []string{"sudo virsh net-start default", "sudo virsh net-autostart default"}
	}
	return c
}

var (
	nftables = regexp.MustCompile(`(?m)^\s*firewall_backend\s*=\s*"nftables"`)
	inactive = regexp.MustCompile(`(?m)^Active:\s+no`)
)

// snapshots tells the limits of an old libvirt (ADR-0036).
func (n Node) snapshots(s System, version string) Check {
	c := Check{ID: "snapshots", Status: OK, Title: "Snapshots of VMs"}
	switch {
	case olderThan(version, 10, 0):
		c.Status, c.Detail = Warning, "they need libvirt 10 or later"
	case olderThan(version, 12, 1) && strings.HasPrefix(n.text("sys/module/apparmor/parameters/enabled"), "Y"):
		c.Status = Warning
		c.Detail = "libvirt " + version + " cannot delete a snapshot made before the last start of its VM, because of AppArmor: libvirt 12.1 can"
		if s.ID == "debian" && s.Codename != "" {
			c.Fix = []string{
				"add " + s.Codename + "-backports: https://backports.debian.org/Instructions/",
				"sudo apt install -t " + s.Codename + "-backports libvirt-daemon-system",
			}
		}
	}
	return c
}

func olderThan(version string, major, minor int) bool {
	first, rest, _ := strings.Cut(version, ".")
	second, _, _ := strings.Cut(rest, ".")
	a, err := strconv.Atoi(first)
	b, _ := strconv.Atoi(second)
	return err == nil && (a < major || a == major && b < minor)
}

func (n Node) virtualization() Check {
	c := Check{ID: "virtualization", Status: OK, Title: "Virtualization", Detail: "/dev/kvm is there"}
	if n.Has("/dev/kvm") {
		return c
	}
	c.Status = Warning
	flags := strings.Fields(n.text("proc/cpuinfo"))
	switch {
	case slices.Contains(flags, "svm"):
		c.Detail, c.Fix = "the processor can, but its module is not loaded: no VMs", []string{"sudo modprobe kvm_amd"}
	case slices.Contains(flags, "vmx"):
		c.Detail, c.Fix = "the processor can, but its module is not loaded: no VMs", []string{"sudo modprobe kvm_intel"}
	case slices.Contains(flags, "hypervisor"):
		c.Detail, c.Fix = "this node is a VM that may not run others: no VMs", []string{"turn nested virtualization on where this VM runs"}
	default:
		c.Detail, c.Fix = "no /dev/kvm: no VMs", []string{"turn virtualization on in the BIOS: AMD-V or SVM, Intel VT-x"}
	}
	return c
}

func (n Node) firewall(ctx context.Context) Check {
	c := Check{ID: "firewall", Status: OK, Title: "Firewall of the VMs"}
	switch {
	case !n.Has("/usr/sbin/nft", "/usr/bin/nft"):
		c.Status, c.Detail, c.Fix = Warning, "nftables is missing: a VM that others can reach does not start", []string{"sudo apt install nftables"}
	case !n.Root:
		c.Status, c.Detail, c.Fix = Unknown, "only root can try it", []string{"sudo vfctl doctor"}
	default:
		if err := n.CheckFirewall(ctx); err != nil {
			c.Status, c.Detail = Warning, oneLine(err.Error())
		}
	}
	return c
}

func (n Node) rights(o Options, docker, libvirt instance.EngineStatus) Check {
	c := Check{ID: "rights", Status: OK, Title: "Rights of the service"}
	groups, err := n.GroupsOf(o.Account)
	if err != nil {
		if _, missing := err.(user.UnknownUserError); missing { //nolint:errorlint // never wrapped
			return Check{} // VirtualFleet does not come from the package
		}
		c.Status, c.Detail = Unknown, err.Error()
		return c
	}
	var missing []string
	for group, needed := range map[string]bool{"docker": docker.Available, "libvirt": libvirt.Available} {
		if needed && !slices.Contains(groups, group) {
			missing = append(missing, group)
		}
	}
	if slices.Sort(missing); len(missing) > 0 {
		c.Status, c.Detail = Problem, fmt.Sprintf("the account %s is not in the group %s", o.Account, strings.Join(missing, " nor "))
		c.Fix = []string{"sudo systemctl restart virtualfleet"} // which adds it
	}
	return c
}

func (n Node) ports(ctx context.Context, o Options) []Check {
	c := Check{ID: "interface", Status: OK, Title: "Web interface", Detail: "https://" + o.Listen}
	host, text, err := net.SplitHostPort(o.Listen)
	port, err2 := strconv.ParseUint(text, 10, 16)
	if err != nil || err2 != nil {
		c.Status, c.Detail = Problem, fmt.Sprintf("%q is not an address and a port", o.Listen)
		return []Check{c}
	}
	ip := net.ParseIP(host)
	local := host == "localhost" || ip != nil && ip.IsLoopback()
	switch {
	case local:
		c.Detail += ", from this node only"
	case host == "" || ip != nil && ip.IsUnspecified():
		c.Detail = "open to the network, on the port " + text
	}
	if name, found := n.Listener("tcp", uint16(port)); found && name != "" && name != "vfctl" {
		c.Status, c.Detail = Problem, fmt.Sprintf("the program %s already uses the port %d", name, port)
		c.Fix = []string{"sudo vfctl setup --listen=ADDRESS:PORT"}
	} else if !local && n.Root && n.Has("/usr/sbin/ufw") {
		if state, err := n.Run(ctx, "ufw", "status"); err == nil && strings.Contains(state, "Status: active") && !allows(state, text) {
			c.Status, c.Detail = Warning, "ufw, the firewall of this node, does not let anyone in on the port "+text
			c.Fix = []string{"sudo ufw allow from NETWORK to any port " + text + " proto tcp, where NETWORK is such as 192.168.1.0/24"}
		}
	}
	out := []Check{c}
	for _, port := range []uint16{80, 443} {
		if name, found := n.Listener("tcp", port); found && name != "" && name != "vfctl" {
			out = append(out, Check{
				ID: "port-" + strconv.Itoa(int(port)), Status: Warning, Title: "Port " + strconv.Itoa(int(port)),
				Detail: name + " uses it: an entrypoint of VirtualFleet cannot",
			})
		}
	}
	return out
}

// allows reads what "ufw status" says of a port.
func allows(state, port string) bool {
	lines := bufio.NewScanner(strings.NewReader(state))
	for lines.Scan() {
		words := strings.Fields(lines.Text())
		if len(words) >= 2 && slices.Contains(words[1:], "ALLOW") && (words[0] == port || words[0] == port+"/tcp" || words[0] == "Anywhere") {
			return true
		}
	}
	return false
}

const enough = 2 << 30

func (n Node) space(o Options) Check {
	c := Check{ID: "space", Status: OK, Title: "Disk"}
	free, err := n.FreeSpace(o.StateDir)
	if err != nil {
		c.Status, c.Detail = Unknown, err.Error()
		return c
	}
	c.Detail = fmt.Sprintf("%.1f GB free in %s", float64(free)/(1<<30), path.Clean(o.StateDir))
	if free < enough {
		c.Status = Warning
	}
	return c
}

// Worst returns the worst result.
func Worst(list []Check) Status {
	order := []Status{OK, Unknown, Warning, Problem}
	worst := OK
	for _, c := range list {
		if slices.Index(order, c.Status) > slices.Index(order, worst) {
			worst = c.Status
		}
	}
	return worst
}
