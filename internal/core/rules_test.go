package core

import (
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestNames(t *testing.T) {
	for _, name := range []string{"a", "web", "web-2", "a1", strings.Repeat("a", 50)} {
		if err := checkName("name", name); err != nil {
			t.Errorf("%q refused: %v", name, err)
		}
	}
	for _, name := range []string{
		"", "Web", "1web", "-web", "web-", "we_b", "we.b", "wéb", "web ", "web\n", "../x", strings.Repeat("a", 51), "web-replica-0",
	} {
		if instance.CodeOf(checkName("name", name)) != instance.CodeInvalid {
			t.Errorf("%q accepted", name)
		}
	}
}

func TestVideoCard(t *testing.T) {
	for _, c := range []struct{ name, os, asked, want string }{
		{"a", "", "", "virtio"},
		{"a", "", "std", ""},
		{"a", "windows", "", ""},
		{"outer/a", "", "", ""}, // its screen cannot be seen
		{"outer/a", "", "virtio", "virtio"},
	} {
		got, err := normalize(CreateRequest{Name: c.name, Kind: instance.VM, Spec: instance.Spec{Image: "debian-13", OS: c.os, Video: c.asked}})
		if err != nil || got.Spec.Video != c.want {
			t.Errorf("%+v: got %q, %v", c, got.Spec.Video, err)
		}
	}
	old := instance.Spec{Image: "debian-13", VCPU: 1, Memory: 1 << 30, Disk: 10 << 30}
	if err := checkSpec(instance.VM, &old); err != nil || old.Video != "" {
		t.Errorf("an older VM changed: %q, %v", old.Video, err)
	}
}

func TestNormalize(t *testing.T) {
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIB camille@laptop"
	ctr := func(change func(*instance.Spec)) CreateRequest {
		r := CreateRequest{Name: "a", Kind: instance.Container, Spec: instance.Spec{Image: "x"}}
		change(&r.Spec)
		return r
	}
	vm := func(change func(*instance.Spec)) CreateRequest {
		r := CreateRequest{Name: "a", Kind: instance.VM, Spec: instance.Spec{Image: "debian-13"}}
		change(&r.Spec)
		return r
	}
	tests := []struct {
		name string
		req  CreateRequest
		ok   bool
	}{
		{"container", ctr(func(*instance.Spec) {}), true},
		{"half a vcpu", ctr(func(s *instance.Spec) { s.VCPU = 0.5 }), true},
		{"same port in tcp and udp", ctr(func(s *instance.Spec) {
			s.Ports = []instance.Port{{Host: 53, Container: 53}, {Host: 53, Container: 53, Protocol: "udp"}}
		}), true},
		{"no image", ctr(func(s *instance.Spec) { s.Image = "" }), false},
		{"negative vcpu", ctr(func(s *instance.Spec) { s.VCPU = -1 }), false},
		{"tiny memory", ctr(func(s *instance.Spec) { s.Memory = 100 }), false},
		{"disk", ctr(func(s *instance.Spec) { s.Disk = 1 }), false},
		{"restart", ctr(func(s *instance.Spec) { s.Restart = "maybe" }), false},
		{"env name", ctr(func(s *instance.Spec) { s.Env = map[string]string{"A=B": ""} }), false},
		{"port twice", ctr(func(s *instance.Spec) {
			s.Ports = []instance.Port{{Host: 80, Container: 80}, {Host: 80, Container: 81}}
		}), false},
		{"relative target", ctr(func(s *instance.Spec) { s.Mounts = []instance.Mount{{Source: "v", Target: "data"}} }), false},
		{"mount on the root", ctr(func(s *instance.Spec) { s.Mounts = []instance.Mount{{Source: "v", Target: "/a/.."}} }), false},
		{"relative source", ctr(func(s *instance.Spec) { s.Mounts = []instance.Mount{{Source: "../v", Target: "/a"}} }), false},
		{"vm", vm(func(*instance.Spec) {}), true},
		{"vm with a key", vm(func(s *instance.Spec) { s.SSHKeys = []string{key} }), true},
		{"vm with a broken key", vm(func(s *instance.Spec) { s.SSHKeys = []string{key + "\nroot: true"} }), false},
		{"vm with half a vcpu", vm(func(s *instance.Spec) { s.VCPU = 1.5 }), false},
		{"vm with ports", vm(func(s *instance.Spec) { s.Ports = []instance.Port{{Container: 80}} }), false},
		{"vm for root", vm(func(s *instance.Spec) { s.User = "root" }), false},
		{"vm with a password", CreateRequest{Name: "a", Kind: instance.VM, Password: "été 12", Spec: instance.Spec{Image: "x"}}, true},
		{"vm with a short password", CreateRequest{Name: "a", Kind: instance.VM, Password: "1234567", Spec: instance.Spec{Image: "x"}}, false},
		{"vm with a long password", CreateRequest{Name: "a", Kind: instance.VM, Password: strings.Repeat("a", 73), Spec: instance.Spec{Image: "x"}}, false},
		{"vm with a password on two lines", CreateRequest{Name: "a", Kind: instance.VM, Password: "12345678\n9", Spec: instance.Spec{Image: "x"}}, false},
		{"container with a password", CreateRequest{Name: "a", Kind: instance.Container, Password: "12345678", Spec: instance.Spec{Image: "x"}}, false},
		{"unknown type", CreateRequest{Name: "a", Kind: "pod", Spec: instance.Spec{Image: "x"}}, false},
		{"bad group", CreateRequest{Name: "a", Group: "Lab", Kind: instance.VM, Spec: instance.Spec{Image: "x"}}, false},
	}
	for _, tt := range tests {
		_, err := normalize(tt.req)
		if (err == nil) != tt.ok || err != nil && instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%s: %v, want ok = %t", tt.name, err, tt.ok)
		}
	}
	got, _ := normalize(vm(func(s *instance.Spec) { s.Memory = 512<<20 + 5 }))
	if got.Group != "default" || got.Spec.VCPU != 1 || got.Spec.Memory != 512<<20 || got.Spec.Disk != 10<<30 {
		t.Errorf("defaults = %+v", got)
	}
}
