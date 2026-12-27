package instance

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func effects(list []Changed) map[string]Effect {
	out := map[string]Effect{}
	for _, c := range list {
		out[c.Setting] = c.Effect
	}
	return out
}

func TestCompare(t *testing.T) {
	before := Spec{Image: "a:1", VCPU: 1, Memory: 1 << 30, Env: map[string]string{"A": "1"}}
	after := Spec{Image: "a:2", VCPU: 2, Memory: 0, Description: "x", Restart: "no", Env: map[string]string{"A": "1"}}
	want := map[string]Effect{"image": Recreate, "vcpu": Live, "memory": Recreate, "description": Live, "restart": Live}
	got := Compare(Container, before, after)
	if !reflect.DeepEqual(effects(got), want) || Heaviest(got) != Recreate || OnlyKnown(Container, got) {
		t.Errorf("container: %v", effects(got))
	}
	want = map[string]Effect{"image": Fixed, "vcpu": Reboot, "memory": Reboot, "description": Live, "restart": Reboot}
	if got := Compare(VM, before, after); !reflect.DeepEqual(effects(got), want) || Heaviest(got) != Fixed {
		t.Errorf("VM: %v", effects(got))
	}
	if got := Compare(VM, before, before); got != nil || Heaviest(got) != Live || !OnlyKnown(VM, got) {
		t.Errorf("nothing changed: %v", got)
	}
	if got := Compare(VM, before, Spec{Image: "a:1", VCPU: 1, Memory: 1 << 30, Env: before.Env, Tags: []string{"b"}}); !OnlyKnown(VM, got) || !Touches(got, "tags") {
		t.Errorf("a tag: %v", got)
	}
}

// Within its bounds, the memory of a VM moves while it runs.
func TestMemoryOfARunningVM(t *testing.T) {
	big := Spec{Memory: 4 << 30, MemoryMin: 1 << 30}
	for memory, want := range map[int64]Effect{2 << 30: Live, 1 << 29: Reboot, 8 << 30: Reboot} {
		small := big
		small.Memory = memory
		if got := effects(Compare(VM, big, small)); got["memory"] != want {
			t.Errorf("%d: %v", memory, got)
		}
	}
}

// A setting that a VM only reads once must not make it look different.
func TestStartupLeavesOutWhatIsFixed(t *testing.T) {
	a := Startup(Spec{Image: "x", User: "u", Memory: 1, Description: "d", Disk: 3})
	if len(a) != 1 || a["memory"] == nil {
		t.Errorf("startup = %v", a)
	}
}

// Docker connects a container to another network, but its main one is part of it.
func TestNetworksOfARunningContainer(t *testing.T) {
	before := Spec{Network: "front", NICs: []string{"back"}}
	for want, after := range map[Effect]Spec{Live: {Network: "front", NICs: []string{"cache"}}, Recreate: {Network: "back"}} {
		if got := Compare(Container, before, after); Heaviest(got) != want || OnlyKnown(Container, got) {
			t.Errorf("%+v: %+v, want %s", after, got, want)
		}
	}
}

// Every list must name settings that exist.
func TestListsOfSettings(t *testing.T) {
	var names []string
	for f := range reflect.TypeFor[Spec]().Fields() {
		name := f.Tag.Get("json")
		if i := slices.Index([]byte(name), ','); i >= 0 {
			name = name[:i]
		}
		names = append(names, name)
	}
	for _, name := range slices.Concat(known, limits, order, liveInContainer, fixedInVM, liveInVM) {
		if !slices.Contains(names, name) {
			t.Errorf("no setting is called %q", name)
		}
	}
	if data, _ := json.Marshal(Spec{}); string(data) != "{}" {
		t.Errorf("an empty spec is %s", data)
	}
}

func TestOrder(t *testing.T) {
	after := Spec{After: []string{"db"}, Delay: 30}
	for kind, only := range map[Kind]bool{Container: true, VM: false} { // libvirt must stop starting it
		if got := Compare(kind, Spec{}, after); len(got) != 2 || Heaviest(got) != Live || OnlyKnown(kind, got) != only {
			t.Errorf("%s: %+v", kind, got)
		}
	}
	if !(Spec{}).SelfStarts() || after.SelfStarts() || (Spec{Autostart: new(false)}).SelfStarts() {
		t.Error("who starts the VMs")
	}
	if len(Startup(after)) != 0 {
		t.Error("a VM reads nothing of it")
	}
}
