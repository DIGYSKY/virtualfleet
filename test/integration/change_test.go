//go:build integration

package integration

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func modify(before, after instance.Spec) driver.Change {
	return driver.Change{Before: before, After: after, Restart: true, Timeout: 30 * time.Second, Drain: func(context.Context) {}}
}

// differing names the settings that someone changed without VirtualFleet.
func differing(t *testing.T, list []instance.Observed, err error, name string, spec instance.Spec) string {
	t.Helper()
	o := findByName(t, list, name)
	if err != nil || o == nil || o.Settings == nil {
		t.Fatalf("the settings of %s are not read: %+v %v", name, o, err)
	}
	var out []string
	for _, c := range instance.Compare(o.Kind, spec, o.Settings.Over(o.Kind, spec)) {
		out = append(out, c.Setting)
	}
	return strings.Join(out, " ")
}

func TestDockerSettingsChangedByHand(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	d := newDocker(t)
	name := unique("vf-it-drift")
	lan, other := name+"-lan", name+"-other"
	m := instance.NewManaged(instance.Container, unique("id"), name, "lab")
	for _, network := range []string{lan, other} {
		dockerCLI(t, "network", "create", network)
		t.Cleanup(func() { dockerCLI(t, "network", "rm", network) }) // after the container
	}
	t.Cleanup(func() {
		if err := d.Delete(context.Background(), m, false); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	spec := instance.Spec{
		Image: testImage, Command: []string{"sleep", "600"}, Env: map[string]string{"A": "1"}, Network: lan, CPUSet: "0",
		Mounts: []instance.Mount{{Source: name + "-data", Target: "/data"}}, Ports: []instance.Port{{HostIP: "127.0.0.1", Container: 80, Protocol: "tcp"}},
	}
	look := func(want string) {
		t.Helper()
		list, err := d.List(ctx)
		if got := differing(t, list, err, name, spec); got != want {
			t.Errorf("differs: %q, want %q", got, want)
		}
	}
	if err := d.Create(ctx, m, spec); err != nil {
		t.Fatal(err)
	}
	look("")
	if err := d.Start(ctx, m); err != nil {
		t.Fatal(err)
	}
	look("")
	dockerCLI(t, "network", "connect", other, name)
	look("")
	dockerCLI(t, "network", "disconnect", lan, name)
	dockerCLI(t, "update", "--restart", "no", "--pids-limit", "99", name)
	look("network pids restart")

	// Accepted, the network stays when another setting changes.
	kept := spec
	kept.Network, kept.Pids, kept.Restart = other, 99, "no"
	after := kept
	after.Env = map[string]string{"A": "2"}
	if err := d.Change(ctx, m, modify(kept, after)); err != nil {
		t.Fatal(err)
	}
	look("env network pids restart")
	if got := dockerCLI(t, "inspect", "-f", "{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}", name); got != other {
		t.Errorf("networks: %s", got)
	}

	restore := modify(spec, spec)
	restore.Force = true
	if err := d.Change(ctx, m, restore); err != nil {
		t.Fatal(err)
	}
	look("")
	if got := dockerCLI(t, "inspect", "-f", "{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}", name); got != lan {
		t.Errorf("networks once restored: %s", got)
	}
}

func TestDockerChangesAndCopies(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	d := newDocker(t)
	name := unique("vf-it")
	copied := name + "-copy"
	m, twin := instance.NewManaged(instance.Container, unique("id"), name, "lab"), instance.NewManaged(instance.Container, unique("copy"), copied, "lab")
	aside := name + "-a"
	dockerCLI(t, "network", "create", aside)
	t.Cleanup(func() { dockerCLI(t, "network", "rm", aside) }) // after the containers
	t.Cleanup(func() {
		for _, m := range []instance.Managed{m, twin} {
			if err := d.Delete(context.Background(), m, false); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if left := dockerCLI(t, "ps", "-aq", "--filter", "name="+name) + dockerCLI(t, "volume", "ls", "-q", "--filter", "name="+name); left != "" {
			t.Errorf("something is left: %s", left)
		}
	})
	inspect := func(name, format string) string {
		t.Helper()
		return dockerCLI(t, "inspect", "-f", format, name)
	}

	spec := instance.Spec{
		Image: testImage, Memory: 64 << 20, Command: []string{"sleep", "600"}, Env: map[string]string{"A": "1"},
		Mounts: []instance.Mount{{Source: name + "-data", Target: "/data"}}, NoNewPrivileges: new(true), LogSize: 1 << 20, LogFiles: 2,
	}
	if err := errors.Join(d.Create(ctx, m, spec), d.Start(ctx, m)); err != nil {
		t.Fatal(err)
	}
	dockerCLI(t, "exec", name, "sh", "-c", "echo kept > /data/file && chown 123:456 /data/file")
	first := inspect(name, "{{.Id}}")

	// A limit changes at once.
	after := spec
	after.Memory, after.VCPU, after.Restart = 128<<20, 0.5, "no"
	if err := d.Change(ctx, m, modify(spec, after)); err != nil {
		t.Fatal(err)
	}
	if got := inspect(name, "{{.Id}} {{.HostConfig.Memory}} {{.HostConfig.NanoCpus}} {{.HostConfig.RestartPolicy.Name}}"); got != first+" 134217728 500000000 no" {
		t.Errorf("limits: %s", got)
	}

	// Other networks too, and the first one stays its way out.
	spec = after
	// BusyBox shows every route, whatever it is asked for.
	route := func() string { return dockerCLI(t, "exec", name, "sh", "-c", "ip route | grep ^default") }
	way := route()
	after.NICs = []string{aside}
	for _, c := range []driver.Change{modify(spec, after), modify(after, spec), modify(spec, after)} {
		c.Restart = false
		if err := d.Change(ctx, m, c); err != nil {
			t.Fatal(err)
		}
		on := strings.Contains(inspect(name, "{{range $name, $_ := .NetworkSettings.Networks}}{{$name}} {{end}}"), aside)
		if on != (len(c.After.NICs) > 0) || inspect(name, "{{.Id}}") != first || route() != way {
			t.Errorf("networks %v: connected %v, by %q instead of %q", c.After.NICs, on, route(), way)
		}
	}

	// The rest takes another container, with the same volumes.
	spec = after
	after.Env, after.Hostname, after.ReadOnly, after.Init = map[string]string{"A": "2"}, "inside", true, true
	after.Health = &instance.HealthCheck{Command: "true", Interval: 2}
	after.Ports = []instance.Port{{HostIP: "127.0.0.1", Container: 80, Protocol: "tcp"}}
	if err := d.Change(ctx, m, modify(spec, after)); err != nil {
		t.Fatal(err)
	}
	if got := inspect(name, "{{.State.Running}} {{.HostConfig.Memory}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.SecurityOpt}}"); got != "true 134217728 true [no-new-privileges:true]" {
		t.Errorf("recreated: %s", got)
	}
	if inspect(name, "{{.Id}}") == first {
		t.Error("the container was not replaced")
	}
	if got := dockerCLI(t, "exec", name, "sh", "-c", `echo "$A $(hostname) $(cat /data/file) $(stat -c %u:%g /data/file)"`); got != "2 inside kept 123:456" {
		t.Errorf("inside: %s", got)
	}

	// A program that cannot start gives its place back to the last one.
	spec = after
	working := inspect(name, "{{.Id}}")
	after.Command = []string{"sh", "-c", "exit 3"}
	if err := d.Change(ctx, m, modify(spec, after)); err == nil || !strings.Contains(err.Error(), "code 3") {
		t.Errorf("a broken command: %v", err)
	}
	if got := inspect(name, "{{.Id}} {{.State.Running}}"); got != working+" true" {
		t.Errorf("after the failure: %s", got)
	}
	after.Command, after.Image = spec.Command, testImage+"-nope"
	if err := d.Change(ctx, m, modify(spec, after)); err == nil {
		t.Error("an unknown image was accepted")
	}
	if got := inspect(name, "{{.Id}} {{.State.Running}}"); got != working+" true" {
		t.Errorf("after the unknown image: %s", got)
	}

	// A container that Docker could not remove does not hide the next change.
	dockerCLI(t, "create", "--name", name+"-vf-old", "--label", "virtualfleet.managed=true", "--label", "virtualfleet.id="+m.ID(), testImage)
	after = spec
	after.Directory = "/data"
	if err := d.Change(ctx, m, modify(spec, after)); err != nil {
		t.Fatal(err)
	}
	if got := inspect(name, "{{.Config.WorkingDir}}"); got != "/data" {
		t.Errorf("the change was lost: %q", got)
	}
	spec = after

	// The copy has its own files.
	after = spec
	after.Mounts = []instance.Mount{{Source: copied + "-data", Target: "/data"}}
	if err := d.Clone(ctx, twin, m, driver.Change{Before: spec, After: after}); err == nil {
		t.Error("a running container was copied")
	}
	if err := d.Stop(ctx, m, time.Second); err != nil {
		t.Fatal(err)
	}
	taken := after
	taken.Mounts = []instance.Mount{{Source: name + "-other", Target: "/data"}}
	dockerCLI(t, "volume", "create", name+"-other")
	if err := d.Clone(ctx, twin, m, driver.Change{Before: spec, After: taken}); instance.CodeOf(err) != instance.CodeNameTaken {
		t.Errorf("copied into the volume of someone else: %v", err)
	}
	dockerCLI(t, "volume", "rm", name+"-other")
	for range 2 {
		if err := d.Clone(ctx, twin, m, driver.Change{Before: spec, After: after}); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(d.Start(ctx, twin), d.Start(ctx, m)); err != nil {
		t.Fatal(err)
	}
	dockerCLI(t, "exec", copied, "sh", "-c", `[ "$(cat /data/file) $(stat -c %u:%g /data/file)" = "kept 123:456" ] && echo other > /data/file`)
	if got := dockerCLI(t, "exec", name, "cat", "/data/file"); got != "kept" {
		t.Errorf("the copy writes in the original: %s", got)
	}
}

// remote runs commands in a VM, with a key.
type remote struct {
	t    *testing.T
	d    *libvirt.Driver
	key  string
	user string
}

func (r remote) run(ctx context.Context, name, command string) string {
	r.t.Helper()
	last := "no address"
	for ctx.Err() == nil {
		time.Sleep(time.Second)
		list, err := r.d.List(ctx)
		i := slices.IndexFunc(list, func(o instance.Observed) bool { return o.Name == name })
		if err != nil || i < 0 || len(list[i].Addresses) == 0 {
			continue
		}
		out, err := exec.CommandContext(ctx, "ssh", "-i", r.key, "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
			"-o", "ConnectTimeout=3", "-o", "BatchMode=yes", r.user+"@"+list[i].Addresses[0], command).CombinedOutput()
		if last = strings.TrimSpace(string(out)); err == nil {
			return last
		}
	}
	r.t.Fatalf("%s in %s: %s", command, name, last)
	return ""
}

func TestVMChangesAndCopies(t *testing.T) {
	together(t, needs{minutes: 4, memory: 1024})
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	d := newLibvirt(t)
	name := unique("vm")
	copied, id := name+"-copy", name[len(name)-12:]
	m, twin := instance.NewManaged(instance.VM, vmID+id, name, "lab"), instance.NewManaged(instance.VM, "7b0f0f0e-1c1d-4e1f-8a12-"+id, copied, "lab")
	key := filepath.Join(t.TempDir(), "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	public, err := exec.Command("ssh-keygen", "-y", "-f", key).Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, m := range []instance.Managed{twin, m} {
			if err := d.Delete(context.Background(), m, false); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if left := virsh(t, "", "vol-list", ownPool(t)); strings.Contains(left, id) {
			t.Errorf("a disk is left: %s", left)
		}
	})
	spec := instance.Spec{
		Image: "debian-13", VCPU: 1, Memory: 512 << 20, Disk: 5 << 30, User: "lab", SSHKeys: []string{strings.TrimSpace(string(public))},
		Firmware: "uefi", CPUTopology: "cores", CPUModel: "x86-64-v2", Hostname: "inside.example.org", Timezone: "Europe/Paris", Agent: new(false),
		Disks: []*instance.Disk{{Name: "disk2", Size: 1 << 30}}, DiskIOPS: 5000, CPUPriority: "low", Rate: 1000, Watchdog: true,
	}
	if err := errors.Join(d.Validate(ctx, spec, nil), d.Create(ctx, m, spec), d.Start(ctx, m)); err != nil {
		t.Fatal(err)
	}
	ssh := remote{t: t, d: d, key: key, user: "lab"}
	got := ssh.run(ctx, name, `cloud-init status --wait >/dev/null; [ -d /sys/firmware/efi ] && echo uefi; hostname -f; cat /etc/timezone; lsblk -bdno SIZE /dev/disk/by-id/virtio-disk2; nproc`)
	if got != "uefi\ninside.example.org\nEurope/Paris\n1073741824\n1" {
		t.Errorf("inside: %s", got)
	}
	ssh.run(ctx, name, "echo kept > file; echo raw | sudo dd of=/dev/disk/by-id/virtio-disk2 conv=notrunc 2>/dev/null; sync")
	machine, address := ssh.run(ctx, name, "cat /etc/machine-id"), ssh.run(ctx, name, "cat /sys/class/net/e*/address")

	// Without a restart, the settings wait.
	after := spec
	after.VCPU, after.Memory = 2, 768<<20
	waiting := modify(spec, after)
	waiting.Restart = false
	if err := d.Change(ctx, m, waiting); err != nil {
		t.Fatal(err)
	}
	find := func(name string) instance.Observed {
		t.Helper()
		list, err := d.List(ctx)
		i := slices.IndexFunc(list, func(o instance.Observed) bool { return o.Name == name })
		if err != nil || i < 0 {
			t.Fatalf("%s is not listed: %v", name, err)
		}
		return list[i]
	}
	if o := find(name); !o.Pending || o.VCPU != 1 {
		t.Errorf("waiting: %+v", o)
	}
	same := func(name string, spec instance.Spec, want string) {
		t.Helper()
		list, err := d.List(ctx)
		if got := differing(t, list, err, name, spec); got != want {
			t.Errorf("%s differs: %q, want %q", name, got, want)
		}
	}
	same(name, after, "")

	// A disk that waits for the next start can grow too.
	for _, size := range []int64{512 << 20, 768 << 20} {
		spec = after
		after.Disks = []*instance.Disk{{Name: "disk2", Size: 1 << 30}, {Name: "data", Size: size}}
		waiting = modify(spec, after)
		waiting.Restart = false
		if err := d.Change(ctx, m, waiting); err != nil {
			t.Fatal(err)
		}
	}

	spec = after
	after.Disk, after.Disks = 6<<30, []*instance.Disk{{Name: "disk2", Size: 2 << 30}, {Name: "data", Size: 1 << 30}}
	after.CPUModel, after.MTU, after.DiskCache = "", 1400, "writeback"
	if err := d.Change(ctx, m, modify(spec, after)); err != nil {
		t.Fatal(err)
	}
	if o := find(name); o.Pending || o.VCPU != 2 || o.Memory != 768<<20 {
		t.Errorf("restarted: %+v", o)
	}
	same(name, after, "")
	const disks = "for d in disk2 data; do lsblk -bdno SIZE /dev/disk/by-id/virtio-$d; done"
	if got := ssh.run(ctx, name, "nproc; cat file; "+disks+"; sudo head -c3 /dev/disk/by-id/virtio-disk2; cat /sys/class/net/e*/address"); got != "2\nkept\n2147483648\n1073741824\nraw"+address {
		t.Errorf("after the change: %s", got)
	}

	// The copy boots with another identity, and the same files.
	spec = after
	after.Hostname = ""
	if err := d.Clone(ctx, twin, m, driver.Change{Before: spec, After: after}); err == nil {
		t.Error("a running VM was copied")
	}
	if err := d.Stop(ctx, m, time.Minute); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := d.Clone(ctx, twin, m, driver.Change{Before: spec, After: after}); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(d.Start(ctx, m), d.Start(ctx, twin)); err != nil {
		t.Fatal(err)
	}
	if got := ssh.run(ctx, copied, "hostname; cat file; sudo head -c3 /dev/disk/by-id/virtio-disk2"); got != copied+"\nkept\nraw" {
		t.Errorf("copy: %s", got)
	}
	if got := ssh.run(ctx, copied, "cat /etc/machine-id"); got == machine {
		t.Error("the copy has the machine-id of the original")
	}
	ssh.run(ctx, name, "true")
	// Neither the image nor the disk of a VM can go to another one.
	for _, line := range strings.Split(virsh(t, "", "vol-list", ownPool(t)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasPrefix(fields[0], "debian-13") && !strings.Contains(fields[0], id) {
			continue
		}
		if err := d.Validate(ctx, instance.Spec{Source: instance.SourceDisk, Image: ownPool(t) + "/" + fields[0], VCPU: 1, Memory: 1 << 30}, nil); err == nil {
			t.Errorf("%s was accepted", fields[0])
		}
	}
	if a, b := find(name).Addresses, find(copied).Addresses; slices.Equal(a, b) {
		t.Errorf("both have the same address: %v", a)
	}

	// A VM that libvirt lost comes back around its disks.
	if err := d.Stop(ctx, twin, time.Minute); err != nil {
		t.Fatal(err)
	}
	virsh(t, "", "undefine", "--nvram", copied)
	restore := modify(after, after)
	restore.Force = true
	if err := errors.Join(d.Change(ctx, twin, restore), d.Start(ctx, twin)); err != nil {
		t.Fatal(err)
	}
	if got := ssh.run(ctx, copied, "cat file; sudo head -c3 /dev/disk/by-id/virtio-disk2"); got != "kept\nraw" {
		t.Errorf("restored: %s", got)
	}
	same(copied, after, "")

	// What someone adds goes away when the VM is restored.
	virsh(t, "", "attach-interface", copied, "network", "default", "--model", "virtio", "--config")
	same(copied, after, "nics")
	restore.Restart = true
	if err := d.Change(ctx, twin, restore); err != nil {
		t.Fatal(err)
	}
	same(copied, after, "")
}
