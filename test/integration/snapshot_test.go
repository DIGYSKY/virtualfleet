//go:build integration

package integration

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSnapshotsOfAVM(t *testing.T) {
	together(t, needs{minutes: 5, memory: 1024})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	name := unique("snapvm")
	beside := name + "-beside"
	dropVM(t, name, beside)
	key := filepath.Join(t.TempDir(), "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	s.ok("add", "vm", name, "image=debian-13", "mem=512M", "disk=5G", "disk=data:1G", "user=lab", "ssh-key="+key+".pub")
	ssh := remote{t: t, d: newLibvirt(t), key: key, user: "lab"}
	holds := func(when, want string) {
		t.Helper()
		if got := ssh.run(ctx, name, "cat file; sudo head -c 9 /dev/disk/by-id/virtio-data"); got != want+"\nraw-"+want {
			t.Errorf("%s: %q, want %s", when, got, want)
		}
	}
	write := func(what string) { // five letters
		t.Helper()
		ssh.run(ctx, name, "echo "+what+" > file; echo raw-"+what+" | sudo dd of=/dev/disk/by-id/virtio-data conv=notrunc 2>/dev/null; sync")
	}
	ssh.run(ctx, name, "cloud-init status --wait >/dev/null || true")
	write("first")
	s.ok("snapshot", name, "name=one")
	t.Logf("snapshots: %s", s.ok("list", "snapshot"))
	holds("the VM goes on", "first")
	write("later")

	// Its disks can still grow, and be saved.
	s.ok("set", name, "disk+=data:2G")
	first := s.save(name)
	s.refused("snapshots", "restore", first, "--yes")
	s.refused("snapshots", "set", name, "disk-=data")
	base := ""
	for line := range strings.Lines(virsh(t, "", "vol-list", ownPool(t))) {
		if f := strings.Fields(line); len(f) == 2 && strings.HasSuffix(f[0], "-data.qcow2") && strings.Contains(f[0], name) {
			base = f[0]
		}
	}
	s.refused("used", "delete", "volume", ownPool(t)+"/"+base, "--yes")

	s.ok("revert", name+"/one", "--yes")
	holds("back to the snapshot", "first")
	safety := ""
	for _, word := range strings.Fields(s.ok("list", "snapshot")) {
		if strings.HasPrefix(word, name+"/before-") {
			safety = word
		}
	}
	if safety == "" {
		t.Fatal("what it held was not kept")
	}
	write("other")
	s.refused("delete them first", "delete", "snapshot", name+"/one", "--yes")
	s.ok("revert", safety, "safety=no", "--yes")
	holds("back to what it held", "later")
	s.ok("revert", name+"/one", "safety=no", "--yes")
	holds("back to the snapshot again", "first")
	write("final")

	// The files are merged while it runs.
	s.ok("delete", "snapshot", safety, "--yes")
	merged := s.merges(name + "/one")
	holds("without its snapshots", "final")
	s.ok("restart", name)
	holds("after a restart", "final")
	id := strings.TrimSpace(virsh(t, "", "domuuid", name))
	if !merged {
		s.ok("revert", name+"/one", "safety=no", "--yes")
		holds("back to the snapshot that stays", "first")
	} else if n := strings.Count(virsh(t, "", "vol-list", ownPool(t)), id); n != 2*3 { // a name and a path each: its disks, and the seed
		t.Errorf("files are left: %s", virsh(t, "", "vol-list", ownPool(t)))
	}

	// What was saved while it had a snapshot is whole.
	s.ok("restore", first, "as="+beside, "--yes")
	if got := ssh.run(ctx, beside, "cat file; sudo head -c 9 /dev/disk/by-id/virtio-data"); got != "later\nraw-later" {
		t.Errorf("the backup gave %q", got)
	}
	s.ok("delete", beside, "--yes")
	s.ok("snapshot", name, "name=last")
	s.ok("delete", name, "--yes")
	if left := virsh(t, "", "vol-list", ownPool(t)); strings.Contains(left, id) {
		t.Errorf("a disk is left: %s", left)
	}
}

// merges deletes a snapshot made before the VM last started. Until libvirt 12.1,
// AppArmor makes that impossible: VirtualFleet must refuse, and break nothing.
func (s *saver) merges(snapshot string) bool {
	s.t.Helper()
	var major, minor int
	_, version, _ := strings.Cut(virsh(s.t, "", "version", "--daemon"), "Running against daemon: ")
	if _, err := fmt.Sscanf(version, "%d.%d", &major, &minor); err != nil {
		s.t.Fatalf("the version of libvirt: %v in %q", err, version)
	}
	denied := (major < 12 || major == 12 && minor < 1) && strings.Contains(virsh(s.t, "", "capabilities"), "<model>apparmor</model>")
	if denied {
		s.refused("AppArmor does not let libvirt merge the files", "delete", "snapshot", snapshot, "--yes")
	} else {
		s.ok("delete", "snapshot", snapshot, "--yes")
	}
	s.t.Logf("libvirt %d.%d, %s: denied = %t", major, minor, snapshot, denied)
	return !denied
}

// Several snapshots share files. libvirt must not delete those that another one needs,
// which the start of the VM would show.
func TestSnapshotsOnBranches(t *testing.T) {
	together(t, needs{minutes: 4, memory: 512})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	name := unique("branch")
	dropVM(t, name)
	s.ok("add", "vm", name, "image=debian-13", "mem=512M", "disk=5G", "disk=data:1G", "user=lab")
	whole := func(when string) {
		t.Helper()
		if state := strings.TrimSpace(virsh(t, "", "domstate", name)); state != "running" {
			t.Fatalf("%s: the VM is %s", when, state)
		}
		if disks := virsh(t, "", "domblklist", name); !strings.Contains(disks, "-seed.iso") {
			t.Fatalf("%s: its seed is gone: %s", when, disks)
		}
		// AppArmor would only open these files, and libvirt more.
		if files := virsh(t, "", "dumpxml", "--inactive", "--xpath", "//disk[backingStore]", name); strings.TrimSpace(files) != "" {
			t.Fatalf("%s: its definition says which files are behind its disks: %s", when, files)
		}
	}
	kept := func() string {
		t.Helper()
		for _, word := range strings.Fields(s.ok("list", "snapshot")) {
			if strings.HasPrefix(word, name+"/before-") {
				return word
			}
		}
		t.Fatal("what it held was not kept")
		return ""
	}
	s.ok("snapshot", name, "name=one")
	s.ok("revert", name+"/one", "--yes")
	whole("the first time")
	before := kept()

	// The last snapshot of a branch goes away: the VM is on "one" again, whose first
	// files belong to the other branch.
	s.ok("snapshot", name, "name=two")
	s.ok("delete", "snapshot", name+"/two", "--yes")
	whole("without the second")
	s.ok("revert", name+"/one", "safety=no", "--yes")
	whole("back to the same one")
	s.ok("revert", before, "safety=no", "--yes")
	whole("on the other branch")
	s.ok("revert", name+"/one", "safety=no", "--yes")
	whole("back again")

	s.ok("snapshot", name, "name=three")
	s.ok("delete", "snapshot", before, "--yes")
	merged := s.merges(name + "/one")
	whole("with only the third")
	s.ok("revert", name+"/three", "safety=no", "--yes")
	whole("back to the third")
	merged = s.merges(name+"/three") && merged
	s.ok("restart", name)
	whole("without snapshots")
	id := strings.TrimSpace(virsh(t, "", "domuuid", name))
	if list := virsh(t, "", "vol-list", ownPool(t)); merged && strings.Count(list, id) != 2*3 {
		t.Errorf("files are left: %s", list)
	}
	s.ok("delete", name, "--yes")
}
