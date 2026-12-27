package libvirt

import (
	"testing"

	"libvirt.org/go/libvirtxml"
)

func TestNewPoolName(t *testing.T) {
	for _, tt := range []struct {
		host  string
		taken []string
		want  string
	}{
		{"node-dev", nil, "node-dev"},
		{"NAS.example.org", []string{"default"}, "nas"},
		{"nas", []string{"nas"}, "virtualfleet"},
		{"localhost.localdomain", nil, "virtualfleet"},
		{"my_machine", nil, "virtualfleet"},
		{"", nil, "virtualfleet"},
	} {
		if got := newPoolName(tt.host, tt.taken); got != tt.want {
			t.Errorf("%q, with %q taken: got %q, want %q", tt.host, tt.taken, got, tt.want)
		}
	}
}

func TestIsOwnWhateverItsName(t *testing.T) {
	pool := func(name, path string) libvirtxml.StoragePool {
		return libvirtxml.StoragePool{Type: "dir", Name: name, Target: &libvirtxml.StoragePoolTarget{Path: path}}
	}
	if !isOwn(pool("virtualfleet", poolPath)) || !isOwn(pool("former-name", poolPath)) {
		t.Error("the pool is not recognized under another name")
	}
	if isOwn(pool("virtualfleet", "/srv/vm")) || isOwn(libvirtxml.StoragePool{Type: "logical", Name: "virtualfleet"}) {
		t.Error("the pool of someone else is taken for ours")
	}
}
