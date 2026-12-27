package reconcile

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// Match finds each managed instance among what the engines report, by marker.
// The result is keyed by position in observed; the rest is not managed. What runs
// inside an instance cannot pass itself off as one of the node, nor of another.
func Match(managed []store.Instance, observed []instance.Observed) map[int]store.Instance {
	byID := make(map[string]store.Instance, len(managed))
	for _, i := range managed {
		byID[i.ID] = i
	}
	chosen := map[string]int{} // instance ID → position
	for pos, o := range observed {
		if o.Marker == nil {
			continue
		}
		i, known := byID[o.Marker.ID]
		if !known || i.Kind != o.Kind || i.ParentID != o.Parent {
			continue
		}
		// Copies of a container keep its labels: the right name wins.
		if previous, twice := chosen[i.ID]; twice && observed[previous].Name == i.Name {
			continue
		}
		chosen[i.ID] = pos
	}
	out := make(map[int]store.Instance, len(chosen))
	for id, pos := range chosen {
		out[pos] = byID[id]
	}
	return out
}

// Drift says how reality differs from what was asked, or "". actual is nil when
// the engine answered but does not have the instance.
func Drift(want store.Instance, actual *instance.Observed) string {
	if actual == nil {
		return "missing from " + string(instance.EngineOf(want.Kind))
	}
	var out []string
	if actual.Name != want.Name {
		out = append(out, fmt.Sprintf("renamed to %s", actual.Name))
	}
	if StateDrifts(want, actual.State) {
		out = append(out, fmt.Sprintf("%s instead of %s", actual.State, want.Wanted))
	}
	return strings.Join(append(out, settings(want, *actual)...), ", ")
}

// SettingsDrift says whether an instance has another name or other settings, not
// only another state.
func SettingsDrift(want store.Instance, actual instance.Observed) bool {
	return actual.Name != want.Name || len(settings(want, actual)) > 0
}

func settings(want store.Instance, actual instance.Observed) []string {
	now := Actual(want, actual)
	var out []string
	for _, c := range instance.Compare(want.Kind, want.Spec, now) {
		if c.Setting == "env" { // everyone may read this, and their values may be secret
			n := len(DifferentVariables(want.Spec, now))
			out = append(out, fmt.Sprintf("%d %s", n, map[bool]string{true: "variable differs", false: "variables differ"}[n == 1]))
			continue
		}
		name := c.Setting
		if name == "mounts" {
			name = "volumes" // as people know them
		}
		out = append(out, fmt.Sprintf("%s is %s instead of %s", name, Describe(now, c.Setting), Describe(want.Spec, c.Setting)))
	}
	return out
}

// Actual is the spec that would ask for an instance as it is now.
func Actual(want store.Instance, actual instance.Observed) instance.Spec {
	out := actual.Settings.Over(want.Kind, want.Spec)
	if actual.Pending { // it runs with the limits it had: a restart gives it the new ones
		return out
	}
	if want.Spec.VCPU > 0 && math.Abs(actual.VCPU-want.Spec.VCPU) > 0.001 {
		out.VCPU = actual.VCPU
	}
	if want.Spec.Memory > 0 && actual.Memory != want.Spec.Memory {
		out.Memory = actual.Memory
	}
	return out
}

// DifferentVariables names the variables that two specs do not share.
func DifferentVariables(a, b instance.Spec) []string {
	var out []string
	for name, value := range a.Env {
		if other, found := b.Env[name]; !found || other != value {
			out = append(out, name)
		}
	}
	for name := range b.Env {
		if _, found := a.Env[name]; !found {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// Describe writes a setting that may drift in one line, without a comma followed
// by a space, which separates the drifts.
func Describe(spec instance.Spec, setting string) string {
	var items []string
	switch setting {
	case "vcpu":
		return fmt.Sprintf("%g", spec.VCPU)
	case "memory":
		return units.FormatSize(spec.Memory)
	case "image":
		items = []string{spec.Image}
	case "network":
		return cmp.Or(spec.Network, "default")
	case "ip":
		return cmp.Or(spec.IP, "default")
	case "ip6":
		return cmp.Or(spec.IP6, "default")
	case "restart":
		return cmp.Or(spec.Restart, "default")
	case "cpuset":
		items = []string{spec.CPUSet}
	case "pids":
		if spec.Pids > 0 {
			items = []string{strconv.FormatInt(spec.Pids, 10)}
		}
	case "ports":
		for _, p := range spec.Ports {
			items = append(items, portText(p))
		}
	case "mounts":
		for _, m := range spec.Mounts {
			text := m.Source + ":" + m.Target
			if m.ReadOnly {
				text += ":ro"
			}
			items = append(items, text)
		}
	case "disks":
		for _, d := range spec.Disks {
			items = append(items, d.Name)
		}
	case "nics":
		items = spec.NICs
	case "pci":
		items = spec.PCI
	case "usb":
		items = spec.USB
	}
	return cmp.Or(strings.Join(items, ","), "none")
}

func portText(p instance.Port) string {
	out := strconv.Itoa(int(p.Container))
	if p.Host > 0 {
		out = strconv.Itoa(int(p.Host)) + ":" + out
	}
	if p.HostIP != "" {
		if p.Host == 0 {
			out = ":" + out
		}
		if strings.Contains(p.HostIP, ":") {
			out = "[" + p.HostIP + "]:" + out
		} else {
			out = p.HostIP + ":" + out
		}
	}
	if p.Protocol == "udp" {
		out += "/udp"
	}
	return out
}

// StateDrifts says whether an instance is not in the state that was asked.
func StateDrifts(want store.Instance, actual instance.State) bool {
	switch actual {
	case instance.Unknown, instance.Restarting, instance.Stopping:
		return false // on its way to something else
	case instance.Stopped:
		// Without a restart policy, a container may end once its work is done.
		oneShot := want.Spec.Restart == "no" || want.Spec.Restart == "on-failure"
		return want.Wanted == instance.Running && !oneShot
	default:
		return actual != want.Wanted
	}
}
