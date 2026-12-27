package reconcile

import (
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestDrift(t *testing.T) {
	want := store.Instance{Name: "web", Kind: instance.Container, Wanted: instance.Running, Spec: instance.Spec{VCPU: 2, Memory: 1 << 30}}
	same := instance.Observed{Name: "web", State: instance.Running, VCPU: 2, Memory: 1 << 30}
	oneShot := want
	oneShot.Spec.Restart = "no"
	with := func(change func(*instance.Observed)) *instance.Observed {
		o := same
		change(&o)
		return &o
	}
	for _, tt := range []struct {
		want   store.Instance
		actual *instance.Observed
		drift  string
	}{
		{want, &same, ""},
		{want, nil, "missing from docker"},
		{want, with(func(o *instance.Observed) { o.State = instance.Stopped }), "stopped instead of running"},
		{want, with(func(o *instance.Observed) { o.State = instance.Paused }), "paused instead of running"},
		{want, with(func(o *instance.Observed) { o.State = instance.Restarting }), ""},
		{oneShot, with(func(o *instance.Observed) { o.State = instance.Stopped }), ""},
		{want, with(func(o *instance.Observed) { o.Name, o.Memory = "www", 2<<30 }), "renamed to www, memory is 2G instead of 1G"},
	} {
		if got := Drift(tt.want, tt.actual); got != tt.drift {
			t.Errorf("Drift(%+v) = %q, want %q", tt.actual, got, tt.drift)
		}
	}
}

func TestMatch(t *testing.T) {
	marker := &instance.Marker{ID: "i1"}
	managed := []store.Instance{{ID: "i1", Name: "web", Kind: instance.Container}}
	observed := []instance.Observed{
		{Name: "web", Kind: instance.Container},                 // same name, no marker
		{Name: "web", Kind: instance.VM, Marker: marker},        // wrong type
		{Name: "web", Kind: instance.Container, Marker: marker}, // the one
		{Name: "copy", Kind: instance.Container, Marker: marker},
		{Name: "lost", Kind: instance.Container, Marker: &instance.Marker{ID: "i2"}},
	}
	got := Match(managed, observed)
	if len(got) != 1 || got[2].ID != "i1" {
		t.Errorf("Match() = %+v, want only the third", got)
	}
}

func TestDriftOfTheSettings(t *testing.T) {
	want := store.Instance{Name: "web", Kind: instance.Container, Wanted: instance.Running, Spec: instance.Spec{
		Image: "nginx:1", Env: map[string]string{"TOKEN": "s3cret"}, Ports: []instance.Port{{Host: 80, Container: 80, Protocol: "tcp"}},
	}}
	actual := instance.Observed{Name: "web", State: instance.Running, Settings: &instance.Actual{
		Read: []string{"image", "env", "ports", "mounts", "network"},
		Spec: instance.Spec{
			Image: "nginx:2", Env: map[string]string{"TOKEN": "0ther", "B": "hidden"}, Network: "lan",
			Ports:  []instance.Port{{Host: 53, HostIP: "::1", Container: 53, Protocol: "udp"}, {HostIP: "10.0.0.1", Container: 80, Protocol: "tcp"}},
			Mounts: []instance.Mount{{Source: "/etc", Target: "/host", ReadOnly: true}},
		},
	}}
	got := Drift(want, &actual)
	if expected := "2 variables differ, image is nginx:2 instead of nginx:1, volumes is /etc:/host:ro instead of none, network is lan instead of default, " +
		"ports is [::1]:53:53/udp,10.0.0.1::80 instead of 80:80"; got != expected {
		t.Errorf("got  %s\nwant %s", got, expected)
	}
	for _, secret := range []string{"s3cret", "0ther", "hidden", "TOKEN"} {
		if strings.Contains(got, secret) {
			t.Errorf("everyone can read %q", secret)
		}
	}
	// A VM that waits for its next start keeps its limits, not its devices.
	vm := store.Instance{Name: "vm", Kind: instance.VM, Wanted: instance.Running, Spec: instance.Spec{VCPU: 2}}
	waits := instance.Observed{Name: "vm", State: instance.Running, VCPU: 1, Pending: true, Settings: &instance.Actual{Read: []string{"nics"}}}
	if got := Drift(vm, &waits); got != "" {
		t.Errorf("pending: %s", got)
	}
	waits.Settings.Spec.NICs = []string{"lan", "wan"}
	if got := Drift(vm, &waits); got != "nics is lan,wan instead of none" {
		t.Errorf("another card: %s", got)
	}
}
