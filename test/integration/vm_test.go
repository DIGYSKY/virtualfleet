//go:build integration

package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const vmID = "7b0f0f0e-1c1d-4e1f-8a11-"

func newLibvirt(t *testing.T) *libvirt.Driver {
	t.Helper()
	d := libvirt.New(t.TempDir())
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func virshFails(args ...string) bool {
	return exec.Command("virsh", append([]string{"-c", "qemu:///system"}, args...)...).Run() != nil
}

// login opens a session with a password only, and says who it is there.
func login(ctx context.Context, t *testing.T, target, password string) (string, error) {
	t.Helper()
	ask := filepath.Join(t.TempDir(), "ask")
	if err := os.WriteFile(ask, []byte("#!/bin/sh\necho '"+password+"'\n"), 0o700); err != nil { //nolint:gosec // ssh runs it
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, "ssh", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
		"-o", "ConnectTimeout=3", "-o", "PreferredAuthentications=password", "-o", "PubkeyAuthentication=no", "-o", "NumberOfPasswordPrompts=1",
		target, "id -un")
	cmd.Env = append(os.Environ(), "SSH_ASKPASS="+ask, "SSH_ASKPASS_REQUIRE=force")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// Downloads several gigabytes: run it by hand when the catalog changes, with
// VF_TEST_IMAGES="rocky" for some of the images, "all", or the address of an image.
func TestEveryImageStarts(t *testing.T) {
	together(t, needs{})
	query, ok := os.LookupEnv("VF_TEST_IMAGES")
	if !ok {
		t.Skip("VF_TEST_IMAGES is not set")
	}
	const password = "correct horse"
	d := newLibvirt(t)
	list, err := d.Images(t.Context(), strings.TrimPrefix(query, "all"))
	account := ""
	if strings.Contains(query, "://") {
		account = "lab"
		list = []instance.Image{{Name: query, User: account}}
	}
	if err != nil || len(list) == 0 {
		t.Fatalf("Images() = %v %v", list, err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, image := range list {
		t.Run(image.Name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
			defer cancel()
			name := unique("vm")
			id := vmID + name[len(name)-12:]
			m := instance.NewManaged(instance.VM, id, name, "lab")
			t.Cleanup(func() {
				if err := d.Delete(context.Background(), m, false); err != nil {
					t.Errorf("cleanup: %v", err)
				}
			})
			spec := instance.Spec{Image: image.Name, VCPU: 2, Memory: 1 << 30, Disk: 10 << 30, User: account, PasswordHash: string(hash), Firmware: "uefi", CPUTopology: "cores"}
			begin := time.Now()
			if err := d.Create(ctx, m, spec); err != nil {
				t.Fatal(err)
			}
			created := time.Now()
			if err := d.Start(ctx, m); err != nil {
				t.Fatal(err)
			}
			last := "no address"
			for ctx.Err() == nil {
				time.Sleep(time.Second)
				list, err := d.List(ctx)
				i := slices.IndexFunc(list, func(o instance.Observed) bool { return o.Name == name })
				if err != nil || i < 0 || len(list[i].Addresses) == 0 {
					continue
				}
				if last, err = login(ctx, t, image.User+"@"+list[i].Addresses[0], password); err == nil && last == image.User {
					t.Logf("created in %s, open %s later", created.Sub(begin).Round(time.Second), time.Since(created).Round(time.Second))
					return
				}
			}
			t.Errorf("nobody could log in as %s: %s", image.User, last)
		})
	}
}

// changeAccess replaces the key and the password of a VM that runs.
func changeAccess(ctx context.Context, t *testing.T, d *libvirt.Driver, m instance.Managed, before instance.Spec, address, oldKey string) {
	t.Helper()
	begin := time.Now()
	for { // the first boot installs the agent
		details, err := d.Describe(ctx, m.ID())
		if err == nil && details.Agent == instance.AgentReady {
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("the guest agent never answered: %s %v", details.Agent, err)
		}
		time.Sleep(time.Second)
	}
	t.Logf("guest agent ready %s later", time.Since(begin).Round(time.Second))
	key := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "other", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	public, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	const password = "another horse"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	after := before.Clone()
	after.SSHKeys, after.PasswordHash = []string{strings.TrimSpace(string(public))}, string(hash)
	for range 2 { // the second one has nothing more to do
		if err := d.Change(ctx, m, driver.Change{Before: before, After: after}); err != nil {
			t.Fatal(err)
		}
	}
	enter := func(key string) error {
		return exec.CommandContext(ctx, "ssh", "-i", key, "-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null",
			"-o", "ConnectTimeout=5", "-o", "BatchMode=yes", "lab@"+address, "true").Run()
	}
	if err := enter(key); err != nil {
		t.Errorf("the new key: %v", err)
	}
	if enter(oldKey) == nil {
		t.Error("the old key still works")
	}
	if out, err := login(ctx, t, "lab@"+address, password); err != nil || out != "lab" {
		t.Errorf("login with the new password: %q %v", out, err)
	}
}

// keepAddress reserves the address that a VM has, gives it back, then reserves it again.
func keepAddress(ctx context.Context, t *testing.T, d *libvirt.Driver, m instance.Managed, spec instance.Spec, card instance.Attachment) {
	t.Helper()
	kept := spec.Clone()
	kept.ReservedIP, kept.MAC = card.Address, card.MAC
	if err := d.Validate(ctx, kept, &spec); err != nil {
		t.Errorf("its own address: %v", err)
	}
	other := kept.Clone()
	other.MAC = "52:54:00:00:00:01"
	if err := d.Validate(ctx, other, nil); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("the address of another VM: %v", err)
	}
	kept.MAC = ""
	for _, c := range []driver.Change{{Before: spec, After: kept}, {Before: spec, After: kept}, {Before: kept, After: spec}, {Before: spec, After: kept}} {
		if err := d.Change(ctx, m, c); err != nil {
			t.Fatal(err)
		}
		details, err := d.Describe(ctx, m.ID())
		if err != nil || details.Networks[0].Reserved != c.After.ReservedIP || details.Pending {
			t.Errorf("after the change to %q: %+v %v", c.After.ReservedIP, details.Networks, err)
		}
		for _, version := range [][]string{{"net-dumpxml", "default"}, {"net-dumpxml", "--inactive", "default"}} {
			if out := virsh(t, "", version...); strings.Contains(out, card.MAC) != (c.After.ReservedIP != "") {
				t.Errorf("%v after the change to %q: %s", version, c.After.ReservedIP, out)
			}
		}
	}
}

// From the image of the distribution to an SSH login over the NAT network.
func TestVMLifecycle(t *testing.T) {
	together(t, needs{minutes: 2, memory: 512})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute) // the first run downloads the image
	defer cancel()
	d := newLibvirt(t)

	name := unique("vm")
	id := vmID + name[len(name)-12:]
	m := instance.NewManaged(instance.VM, id, name, "lab")
	key := filepath.Join(t.TempDir(), "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	public, err := exec.Command("ssh-keygen", "-y", "-f", key).Output()
	if err != nil {
		t.Fatal(err)
	}
	const password = "correct horse"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	spec := instance.Spec{
		Image: "debian-13", VCPU: 1, Memory: 512 << 20, Disk: 5 << 30, User: "lab", SSHKeys: []string{strings.TrimSpace(string(public))},
		PasswordHash: string(hash),
	}
	t.Cleanup(func() {
		if err := d.Delete(context.Background(), m, false); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	if err := d.Validate(ctx, spec, nil); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second one has nothing to do
		if err := d.Create(ctx, m, spec); err != nil {
			t.Fatal(err)
		}
	}
	find := func() instance.Observed {
		t.Helper()
		list, err := d.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list, func(o instance.Observed) bool { return o.Name == name })
		if i < 0 {
			t.Fatalf("%s is not listed", name)
		}
		return list[i]
	}
	if o := find(); o.State != instance.Stopped || o.Marker == nil || o.Marker.ID != id || o.Image != "debian-13" || o.VCPU != 1 || o.Memory != 512<<20 {
		t.Errorf("after the creation: %+v", o)
	}
	begin := time.Now()
	for range 2 {
		if err := d.Start(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	address := ""
	for address == "" {
		if ctx.Err() != nil {
			t.Fatal("the VM never got an address")
		}
		time.Sleep(time.Second)
		if o := find(); len(o.Addresses) > 0 {
			address = o.Addresses[0]
		}
	}
	t.Logf("address %s after %s", address, time.Since(begin).Round(time.Second))
	var out []byte
	for {
		cmd := exec.CommandContext(ctx, "ssh", "-i", key, "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null", "-o", "LogLevel=ERROR",
			"-o", "ConnectTimeout=3", "-o", "BatchMode=yes", "lab@"+address, "hostname; sudo id -u; df --output=size -BG / | tail -1")
		if out, err = cmd.CombinedOutput(); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("ssh never worked: %s", out)
		}
		time.Sleep(time.Second)
	}
	t.Logf("ssh after %s: %q", time.Since(begin).Round(time.Second), out)
	if lines := strings.Fields(string(out)); len(lines) != 3 || lines[0] != name || lines[1] != "0" || lines[2] != "5G" {
		t.Errorf("inside the VM: %q, want its name, root through sudo and a 5G disk", out)
	}
	// The same account, with its password only.
	if out, err := login(ctx, t, "lab@"+address, password); err != nil || out != "lab" {
		t.Errorf("login with the password: %q %v", out, err)
	}
	checkConsoles(ctx, t, d, m, "lab", password)
	checkSerialLog(ctx, t, d, id)
	changeAccess(ctx, t, d, m, spec, address, key)
	details, err := d.Describe(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(details.Networks) != 1 || details.Networks[0].Address != address || details.Usage == nil || details.Usage.Memory == 0 || details.Usage.Disk == 0 {
		t.Errorf("details = %+v usage = %+v", details, details.Usage)
	}
	keepAddress(ctx, t, d, m, spec, details.Networks[0])

	// The guest tells its memory, which is less than what it occupies on the node.
	var load *instance.Load
	for load == nil || load.Memory == load.Resident {
		if ctx.Err() != nil {
			t.Fatalf("the guest never told its memory: %+v", load)
		}
		time.Sleep(time.Second)
		all, err := d.Measure(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(all, func(o instance.Measured) bool { return o.Name == name })
		if i < 0 {
			t.Fatalf("%s is not measured", name)
		}
		load = all[i].Load
	}
	if load.CPUSeconds == 0 || load.Memory <= 0 || load.Memory > 512<<20 || load.Network == nil || load.Network.In == 0 || load.Disk == nil || load.Disk.Out == 0 {
		t.Errorf("load = %+v, network = %+v, disk = %+v", load, load.Network, load.Disk)
	}

	begin = time.Now()
	if err := d.Stop(ctx, m, time.Minute); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(begin); took > 55*time.Second {
		t.Errorf("the stop was forced, it took %s", took)
	}
	if s := strings.TrimSpace(virsh(t, "", "domstate", name)); s != "shut off" {
		t.Errorf("after the stop, virsh says %q", s)
	}

	owned, err := d.Owned(ctx, m)
	if err != nil || len(owned) != 1 {
		t.Fatalf("Owned() = %v %v", owned, err)
	}
	if err := d.Delete(ctx, m, true); err != nil {
		t.Fatal(err)
	}
	if !virshFails("dominfo", name) || virshFails("vol-info", owned[0], ownPool(t)) {
		t.Error("deleting with the volumes kept must remove the VM and keep its disk")
	}
	for range 2 {
		if err := d.Delete(ctx, m, false); err != nil {
			t.Fatal(err)
		}
	}
	if out := virsh(t, "", "net-dumpxml", "default"); strings.Contains(out, details.Networks[0].MAC) {
		t.Errorf("the network still keeps the address of the VM: %s", out)
	}
	if !virshFails("vol-info", owned[0], ownPool(t)) {
		t.Error("the disk is still there")
	}
	if out := virsh(t, "", "vol-list", ownPool(t)); strings.Contains(out, id) || !strings.Contains(out, "debian-13-") {
		t.Errorf("volumes left: %s", out)
	}
}

// ADR-0008: the second guard, against a domain that took over the identifier.
func TestVMWithoutMarkerIsNeverTouched(t *testing.T) {
	together(t, needs{})
	ctx := t.Context()
	d := newLibvirt(t)
	name := externalDomain(t)
	virsh(t, "", "start", name)
	id := strings.TrimSpace(virsh(t, "", "domuuid", name))
	before := virsh(t, "", "dumpxml", name)
	m := instance.NewManaged(instance.VM, id, name, "default")
	for action, err := range map[string]error{
		"create": d.Create(ctx, m, instance.Spec{Image: "debian-13"}),
		"start":  d.Start(ctx, m),
		"stop":   d.Stop(ctx, m, 0),
		"delete": d.Delete(ctx, m, false),
	} {
		if instance.CodeOf(err) != instance.CodeReadOnly {
			t.Errorf("%s = %v, want read_only", action, err)
		}
	}
	if after := virsh(t, "", "dumpxml", name); after != before {
		t.Error("the external VM has changed")
	}
}

func TestVMValidation(t *testing.T) {
	together(t, needs{})
	d := newLibvirt(t)
	for _, spec := range []instance.Spec{{Image: "nope"}, {Image: "debian-13", Network: "nope"}} {
		if err := d.Validate(t.Context(), spec, nil); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("Validate(%+v) = %v", spec, err)
		}
	}
	networks, err := d.Networks(t.Context())
	if err != nil || !slices.ContainsFunc(networks, func(n instance.Network) bool {
		return n.Name == "default" && n.Driver == "nat" && len(n.Subnets) == 1
	}) {
		t.Errorf("networks = %+v %v", networks, err)
	}
	if status := d.Status(t.Context()); !status.Available {
		t.Errorf("status = %+v", status)
	}
}

// checkSerialLog looks for the boot of the VM in what libvirt wrote down.
func checkSerialLog(ctx context.Context, t *testing.T, d driver.Driver, id string) {
	t.Helper()
	lines, err := d.Logs(ctx, id, instance.LogOptions{Tail: instance.AllLines})
	if err != nil {
		if strings.Contains(err.Error(), "as root") { // recorded, but only root reads it
			t.Logf("the serial log is not checked: %v", err)
			return
		}
		t.Errorf("serial log: %v", err)
		return
	}
	count, booted := 0, false
	for line, err := range lines {
		if err != nil {
			t.Fatal(err)
		}
		count, booted = count+1, booted || strings.Contains(line.Text, "Linux version") || strings.Contains(line.Text, "login:")
	}
	if !booted {
		t.Errorf("the serial log has %d lines, and none of the boot", count)
	}
}
