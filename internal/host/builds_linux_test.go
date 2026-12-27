package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLimitBuilds(t *testing.T) {
	root := t.TempDir()
	if _, err := limitBuilds(root, 1, 1); err == nil {
		t.Error("the first version of the control groups is accepted")
	}
	if err := os.WriteFile(filepath.Join(root, "cgroup.controllers"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, want := range []map[string]string{
		{"memory.max": "1048576", "memory.swap.max": "0", "cpu.max": "150000 100000"},
		{"memory.max": "max", "memory.swap.max": "max", "cpu.max": "max"}, // the limits go away
	} {
		memory, vcpu := int64(1<<20), 1.5
		if want["memory.max"] == "max" {
			memory, vcpu = 0, 0
		}
		group, err := limitBuilds(root, memory, vcpu)
		if err != nil || group != "/virtualfleet-build" {
			t.Fatalf("group = %q %v", group, err)
		}
		for name, value := range want {
			if got, err := os.ReadFile(filepath.Join(root, group, name)); err != nil || string(got) != value {
				t.Errorf("%s = %q %v, want %q", name, got, err, value)
			}
		}
	}
}
