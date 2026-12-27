package instance

import (
	"reflect"
	"testing"
)

func readAll(kind Kind, spec Spec) *Actual {
	if kind == VM {
		return &Actual{Read: []string{"disks", "network", "nics", "pci", "usb"}, Spec: spec}
	}
	return &Actual{Read: []string{"image", "network", "ports", "env", "mounts", "restart", "cpuset", "pids"}, Spec: spec}
}

// A drift that is not one would teach people to ignore them.
func TestTheSameInOtherWords(t *testing.T) {
	for name, tt := range map[string]struct {
		kind Kind
		want Spec
		now  *Actual
	}{
		"unknown": {Container, Spec{Image: "nginx", Ports: []Port{{Container: 80}}}, nil},
		"unread":  {Container, Spec{Image: "nginx"}, &Actual{Spec: Spec{Image: "other"}}},
		"defaults": {
			Container,
			Spec{Image: "nginx", Network: "bridge"},
			readAll(Container, Spec{Image: "nginx", Restart: "unless-stopped"}),
		},
		"ports": {
			Container,
			Spec{Ports: []Port{{Host: 443, Container: 443, Protocol: "tcp"}, {Host: 80, Container: 80, HostIP: "0.0.0.0"}, {Host: 81, Container: 81, HostIP: "0:0::1"}}, Restart: "no"},
			readAll(Container, Spec{Ports: []Port{{Host: 80, Container: 80, Protocol: "tcp"}, {Host: 81, Container: 81, Protocol: "tcp", HostIP: "::1"}, {Host: 443, Container: 443, Protocol: "tcp"}}, Restart: "no"}),
		},
		"variables of the image": {
			Container,
			Spec{Env: map[string]string{"A": "1", "LANG": "C"}, Restart: "no"},
			&Actual{Read: []string{"env"}, Spec: Spec{Env: map[string]string{"A": "1", "PATH": "/bin", "LANG": "C"}}, FromImage: []string{"PATH", "LANG"}},
		},
		"volumes": {
			Container,
			Spec{Mounts: []Mount{{Source: "z", Target: "/z/", Subpath: "a/"}, {Source: "/srv/", Target: "/a", ReadOnly: true}, {Target: "/cache"}}, Restart: "no"},
			&Actual{Read: []string{"mounts"}, Spec: Spec{Mounts: []Mount{{Source: "/srv", Target: "/a", ReadOnly: true}, {Source: "f00", Target: "/cache"}, {Source: "bar", Target: "/image"}, {Source: "z", Target: "/z", Subpath: "a"}}}, OwnVolumes: []string{"f00", "bar"}},
		},
		"processors":     {Container, Spec{CPUSet: "0-2,5", Restart: "no"}, readAll(Container, Spec{CPUSet: "0,1,2,5", Restart: "no"})},
		"shared network": {Container, Spec{ShareNetwork: "vpn", Restart: "no"}, readAll(Container, Spec{ShareNetwork: "0123", Restart: "no"})},
		"vm": {
			VM,
			Spec{Network: "default", NICs: []string{"a", "b"}, USB: []string{"1:2", "3:4"}, Disks: []*Disk{{Name: "data", Size: 5}}},
			readAll(VM, Spec{NICs: []string{"b", "a"}, USB: []string{"3:4", "1:2"}, Disks: []*Disk{{Name: "data"}}}),
		},
	} {
		if got := Compare(tt.kind, tt.want, tt.now.Over(tt.kind, tt.want)); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestWhatChangedWithoutVirtualFleet(t *testing.T) {
	want := Spec{
		Image: "nginx:1", Network: "lan", IP: "10.0.0.5", Restart: "always", Memory: 5,
		Ports: []Port{{Host: 80, Container: 80, Protocol: "tcp"}}, Env: map[string]string{"A": "1", "GONE": "x"},
		Mounts: []Mount{{Source: "data", Target: "/data"}, {Source: "gone", Target: "/gone"}, {Source: "same", Target: "/same"}},
	}
	now := readAll(Container, Spec{
		Image: "nginx:2", Restart: "no", CPUSet: "0", Pids: 9,
		Ports: []Port{{Host: 8080, Container: 80, Protocol: "tcp"}}, Env: map[string]string{"A": "2", "NEW": "y"},
		Mounts: []Mount{{Source: "data", Target: "/data", ReadOnly: true}, {Source: "same", Target: "/same"}, {Source: "/etc", Target: "/etc"}},
	})
	got := now.Over(Container, want)
	expected := Spec{
		Image: "nginx:2", Restart: "no", CPUSet: "0", Pids: 9, Memory: 5,
		Ports: []Port{{Host: 8080, Container: 80, Protocol: "tcp"}}, Env: map[string]string{"A": "2", "NEW": "y"},
		Mounts: []Mount{{Source: "data", Target: "/data", ReadOnly: true}, {Source: "same", Target: "/same"}, {Source: "/etc", Target: "/etc"}},
	}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("got  %+v\nwant %+v", got, expected)
	}
	if again := now.Over(Container, got); !reflect.DeepEqual(again, got) {
		t.Errorf("once accepted, it still drifts: %+v", again)
	}
	if want.Mounts[0].ReadOnly || want.Env["A"] != "1" {
		t.Error("what was asked changed")
	}

	vm := Spec{NICs: []string{"a"}, PCI: []string{"0000:01:00.0"}, Disks: []*Disk{{Name: "data", Size: 5}, {Name: "logs", Size: 6}}}
	left := readAll(VM, Spec{Network: "lan", NICs: []string{"a", "b"}, USB: []string{"1:2"}, Disks: []*Disk{{Name: "logs"}}}).Over(VM, vm)
	if left.Network != "lan" || len(left.NICs) != 2 || len(left.PCI) != 0 || len(left.USB) != 1 || len(left.Disks) != 1 || left.Disks[0].Size != 6 {
		t.Errorf("vm = %+v", left)
	}
}
