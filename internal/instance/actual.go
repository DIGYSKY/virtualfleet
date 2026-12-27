package instance

import (
	"cmp"
	"encoding/json"
	"maps"
	"net/netip"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Actual is what an engine says of the settings that someone may change without
// VirtualFleet. What a driver cannot tell for sure stays out of Read: a drift that is
// not one would teach people to ignore them.
type Actual struct {
	// Read names the settings of Spec that were read, as in JSON.
	Read []string `json:"read"`
	Spec Spec     `json:"spec"`
	// FromImage names the variables that the image of a container brings, and
	// OwnVolumes the volumes that Docker made because the image wants them.
	FromImage  []string `json:"from_image,omitempty"`
	OwnVolumes []string `json:"own_volumes,omitempty"`
}

// Clone copies a spec, with its lists.
func (s Spec) Clone() Spec {
	var out Spec
	data, err := json.Marshal(s)
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err != nil {
		panic(err) // plain data
	}
	return out
}

// Over gives the spec that was asked, with the settings that are not so in
// reality. Two ways to write the same thing are no difference.
func (a *Actual) Over(kind Kind, want Spec) Spec {
	out := want.Clone()
	if a == nil {
		return out
	}
	shares := want.ShareNetwork != "" || a.Spec.ShareNetwork != ""
	for _, name := range a.Read {
		switch name {
		case "image":
			out.Image = a.Spec.Image
		case "network":
			if !shares && usualNetwork(kind, want.Network) != usualNetwork(kind, a.Spec.Network) {
				out.Network, out.IP, out.IP6 = a.Spec.Network, "", "" // addresses of the network that it left
			}
		case "ports":
			if !shares && !slices.Equal(usualPorts(want.Ports), usualPorts(a.Spec.Ports)) {
				out.Ports = usualPorts(a.Spec.Ports)
			}
		case "env":
			out.Env = a.env(want.Env)
		case "mounts":
			out.Mounts = a.mounts(want.Mounts)
		case "restart":
			if cmp.Or(want.Restart, usualRestart) != a.Spec.Restart {
				out.Restart = a.Spec.Restart
			}
		case "cpuset":
			if !maps.Equal(processors(want.CPUSet), processors(a.Spec.CPUSet)) {
				out.CPUSet = a.Spec.CPUSet
			}
		case "pids":
			out.Pids = a.Spec.Pids
		case "disks": // their sizes are not known here
			out.Disks = slices.DeleteFunc(out.Disks, func(d *Disk) bool {
				return !slices.ContainsFunc(a.Spec.Disks, func(there *Disk) bool { return there.Name == d.Name })
			})
		case "nics":
			if kind == Container { // someone may have connected it to others, which takes nothing away
				out.NICs = slices.DeleteFunc(out.NICs, func(name string) bool { return !slices.Contains(a.Spec.NICs, name) })
			} else {
				out.NICs = unlessSame(want.NICs, a.Spec.NICs)
			}
		case "pci":
			out.PCI = unlessSame(want.PCI, a.Spec.PCI)
		case "usb":
			out.USB = unlessSame(want.USB, a.Spec.USB)
		}
	}
	return out
}

// usualRestart is the policy of a container for which nobody chose one.
const usualRestart = "unless-stopped"

func usualNetwork(kind Kind, name string) string {
	if name == "default" || kind == Container && name == "bridge" {
		return ""
	}
	return name
}

func usualPorts(list []Port) []Port {
	var out []Port
	for _, p := range list {
		p.Protocol = cmp.Or(p.Protocol, "tcp")
		if ip, err := netip.ParseAddr(p.HostIP); err == nil {
			p.HostIP = ip.String()
			if ip.IsUnspecified() {
				p.HostIP = ""
			}
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b Port) int {
		return cmp.Or(cmp.Compare(a.Container, b.Container), cmp.Compare(a.Protocol, b.Protocol), cmp.Compare(a.Host, b.Host), cmp.Compare(a.HostIP, b.HostIP))
	})
	return out
}

func (a *Actual) env(want map[string]string) map[string]string {
	out := maps.Clone(a.Spec.Env)
	maps.DeleteFunc(out, func(name, _ string) bool {
		_, asked := want[name]
		return !asked && slices.Contains(a.FromImage, name)
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

// mounts keeps the order and the words of those that are as they were asked.
func (a *Actual) mounts(want []Mount) []Mount {
	there := map[string]Mount{}
	for _, m := range a.Spec.Mounts {
		there[path.Clean(m.Target)] = m
	}
	var out []Mount
	for _, m := range want {
		target := path.Clean(m.Target)
		now, found := there[target]
		delete(there, target)
		switch {
		case m.Source == "" || found && now.ReadOnly == m.ReadOnly && usualSource(now.Source) == usualSource(m.Source) && path.Clean(now.Subpath) == path.Clean(m.Subpath):
			out = append(out, m)
		case found:
			out = append(out, now)
		}
	}
	for _, target := range slices.Sorted(maps.Keys(there)) {
		if m := there[target]; !slices.Contains(a.OwnVolumes, m.Source) {
			out = append(out, m)
		}
	}
	return out
}

func usualSource(source string) string {
	if path.IsAbs(source) {
		return path.Clean(source)
	}
	return source
}

// processors reads a list such as 0-3,6.
func processors(text string) map[int]bool {
	out := map[int]bool{}
	for part := range strings.SplitSeq(text, ",") {
		from, to, found := strings.Cut(strings.TrimSpace(part), "-")
		if !found {
			to = from
		}
		first, err := strconv.Atoi(from)
		last, err2 := strconv.Atoi(to)
		if err != nil || err2 != nil {
			continue
		}
		for n := first; n <= min(last, first+maxProcessors); n++ {
			out[n] = true
		}
	}
	return out
}

const maxProcessors = 4096

// unlessSame returns want when now has the same items, in any order.
func unlessSame(want, now []string) []string {
	sorted := func(list []string) []string {
		return slices.Sorted(slices.Values(list))
	}
	if slices.Equal(sorted(want), sorted(now)) {
		return want
	}
	return now
}
