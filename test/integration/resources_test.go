//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func networkNamed(t *testing.T, list []instance.Network, err error, name string) *instance.Network {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(n instance.Network) bool { return n.Name == name })
	if i < 0 {
		return nil
	}
	return &list[i]
}

// uplink is a network card of the machine that a bridge can use.
func uplink(t *testing.T) string {
	t.Helper()
	links, err := host.Machine{}.Links()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(links.Links, func(l instance.Link) bool { return l.Gateway != "" && !l.Wireless })
	if i < 0 {
		t.Fatalf("no card leads outside: %+v", links)
	}
	return links.Links[i].Name
}

func TestDockerNetworks(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	d := newDocker(t)
	for _, c := range []struct {
		spec     instance.NetworkSpec
		internet bool
	}{
		{instance.NetworkSpec{Kind: instance.NAT, Range: "10.84.201.0/24"}, true},
		{instance.NetworkSpec{Kind: instance.Isolated, Range: "10.84.202.0/24"}, false},
		// Not the addresses of the real local network: its machines must not notice.
		{instance.NetworkSpec{Kind: instance.Bridge, Range: "10.84.203.128/25", Subnet: "10.84.203.0/24", Gateway: "10.84.203.1", Interface: uplink(t)}, false},
	} {
		t.Run(string(c.spec.Kind), func(t *testing.T) {
			m := instance.NewManaged(instance.Container, unique("id"), unique("vf-it-net"), "")
			first, second := m.Name()+"-a", m.Name()+"-b"
			t.Cleanup(func() {
				_ = exec.Command("docker", "rm", "-f", first, second).Run()
				_ = exec.Command("docker", "network", "rm", m.Name()).Run()
			})
			if err := d.AddNetwork(ctx, m, c.spec); err != nil {
				t.Fatal(err)
			}
			if err := d.AddNetwork(ctx, m, c.spec); err != nil {
				t.Errorf("the same one again: %v", err)
			}
			if err := d.AddNetwork(ctx, instance.NewManaged(instance.Container, unique("id"), m.Name(), ""), c.spec); err == nil {
				t.Error("a second network took the same name")
			}
			if err := d.Validate(ctx, instance.Spec{Image: testImage, Network: m.Name(), Ports: []instance.Port{{Host: 18080, Container: 80, Protocol: "tcp"}}}, nil); (err == nil) != (c.spec.Kind == instance.NAT) {
				t.Errorf("publishing a port = %v", err)
			}
			dockerCLI(t, "run", "-d", "--name", first, "--network", m.Name(), testImage, "sleep", "300")
			dockerCLI(t, "run", "-d", "--name", second, "--network", m.Name(), testImage, "sleep", "300")
			dockerCLI(t, "exec", first, "ping", "-c1", "-W3", second) // by name
			hasRoute := strings.Contains(dockerCLI(t, "exec", first, "ip", "route"), "default")
			if want := c.spec.Kind != instance.Isolated; hasRoute != want {
				t.Errorf("default route = %t, want %t", hasRoute, want)
			}
			if c.internet {
				dockerCLI(t, "exec", first, "nc", "-z", "-w5", "registry-1.docker.io", "443")
			}

			list, err := d.Networks(ctx)
			got := networkNamed(t, list, err, m.Name())
			if got == nil || got.Kind != c.spec.Kind || got.ID != m.ID() || got.Interface != c.spec.Interface || len(got.Members) != 2 ||
				got.Members[0].Name != first || !strings.HasPrefix(got.Members[0].Address, "10.84.20") {
				t.Fatalf("listed as %+v", got)
			}

			dockerCLI(t, "rm", "-f", second)
			dockerCLI(t, "stop", "-t0", first)
			if err := d.DeleteNetwork(ctx, m); err == nil || !strings.Contains(err.Error(), first) {
				t.Errorf("a stopped container is on it, and the deletion = %v", err)
			}
			dockerCLI(t, "rm", first)
			for range 2 {
				if err := d.DeleteNetwork(ctx, m); err != nil {
					t.Fatal(err)
				}
			}
			if list, err := d.Networks(ctx); networkNamed(t, list, err, m.Name()) != nil {
				t.Error("the network is still there")
			}
		})
	}
}

func TestDockerVolumesAndImages(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	d := newDocker(t)
	m := instance.NewManaged(instance.Container, unique("id"), unique("vf-it"), "")
	volume, foreign := m.Name()+"-data", m.Name()+"-foreign"
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", m.Name()).Run()
		_ = exec.Command("docker", "volume", "rm", volume, foreign).Run()
	})
	spec := instance.Spec{
		Image: testImage, Command: []string{"sh", "-c", "head -c 3000000 /dev/zero > /data/f"},
		Mounts: []instance.Mount{{Source: volume, Target: "/data"}},
	}
	if err := d.Create(ctx, m, spec); err != nil {
		t.Fatal(err)
	}
	if err := d.Start(ctx, m); err != nil {
		t.Fatal(err)
	}
	dockerCLI(t, "wait", m.Name())
	dockerCLI(t, "volume", "create", foreign)

	find := func() *instance.Volume {
		t.Helper()
		list, err := d.Volumes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(list, func(v instance.Volume) bool { return v.Name == volume })
		if i < 0 {
			return nil
		}
		return &list[i]
	}
	got := find()
	if got == nil || got.Owner != m.ID() || !slices.Equal(got.UsedBy, []string{m.Name()}) || got.Used == nil || *got.Used < 3000000 {
		t.Fatalf("listed as %+v", got)
	}
	if err := d.DeleteVolume(ctx, m, "", volume); err == nil {
		t.Error("a volume in use was deleted")
	}
	if err := d.DeleteVolume(ctx, m, "", foreign); instance.CodeOf(err) != instance.CodeReadOnly {
		t.Errorf("deleting the volume of someone else = %v", err)
	}
	if err := d.Delete(ctx, m, true); err != nil {
		t.Fatal(err)
	}
	if got := find(); got == nil || len(got.UsedBy) != 0 {
		t.Fatalf("kept volume = %+v", got)
	}
	for range 2 {
		if err := d.DeleteVolume(ctx, m, "", volume); err != nil {
			t.Fatal(err)
		}
	}
	if find() != nil {
		t.Error("the volume is still there")
	}

	// A small image that no other test uses.
	const image = "hello-world:linux"
	latest, err := d.LatestImage(ctx, image)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.FetchImage(ctx, image); err != nil {
		t.Fatal(err)
	}
	list, err := d.StoredImages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(i instance.StoredImage) bool { return i.Name == image })
	if i < 0 || list[i].Version != latest || list[i].Size == 0 {
		t.Fatalf("images = %+v, want the version %s", list, latest)
	}
	if err := d.DeleteImage(ctx, list[i].ID); err != nil {
		t.Fatal(err)
	}
	if exec.Command("docker", "image", "inspect", image).Run() == nil {
		t.Error("the image is still there")
	}
}

// forwards6 skips what would make this machine pass IPv6 on, unless it does already:
// it could lose its own way to the Internet.
func forwards6(t *testing.T) {
	t.Helper()
	if links, err := (host.Machine{}).Links(); err != nil || !links.Forwards6 {
		t.Skipf("this machine does not pass IPv6 on: %v", err)
	}
}

func TestDockerNetworksInIPv6(t *testing.T) {
	together(t, needs{})
	forwards6(t)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	d := newDocker(t)
	for name, c := range map[string]struct {
		spec instance.NetworkSpec
		mode string
	}{
		"hidden":   {instance.NetworkSpec{Kind: instance.NAT, Range: "10.84.204.0/24", Range6: "fd84:204::/64"}, "nat"},
		"routed":   {instance.NetworkSpec{Kind: instance.NAT, Range: "10.84.205.0/24", Range6: "2001:db8:84:205::/64"}, "routed"},
		"isolated": {instance.NetworkSpec{Kind: instance.Isolated, Range: "10.84.206.0/24", Range6: "fd84:206::/64"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			m := instance.NewManaged(instance.Container, unique("id"), unique("vf-it-six"), "")
			first, second := m.Name()+"-a", m.Name()+"-b"
			t.Cleanup(func() {
				_ = exec.Command("docker", "rm", "-f", first, second).Run()
				_ = exec.Command("docker", "network", "rm", m.Name()).Run()
			})
			if err := d.AddNetwork(ctx, m, c.spec); err != nil {
				t.Fatal(err)
			}
			base := strings.TrimSuffix(c.spec.Range6, "/64")
			dockerCLI(t, "run", "-d", "--name", first, "--network", m.Name(), "--ip6", base+"9", testImage, "sleep", "300")
			dockerCLI(t, "run", "-d", "--name", second, "--network", m.Name(), testImage, "sleep", "300")
			dockerCLI(t, "exec", second, "ping", "-6", "-c1", "-W3", base+"9")
			leaves := strings.Contains(dockerCLI(t, "exec", first, "ip", "-6", "route"), "default")
			if want := c.spec.Kind == instance.NAT; leaves != want {
				t.Errorf("default route = %t, want %t", leaves, want)
			}
			if mode := strings.TrimSpace(dockerCLI(t, "network", "inspect", "-f", `{{index .Options "com.docker.network.bridge.gateway_mode_ipv6"}}`, m.Name())); (mode == "routed") != (c.mode == "routed") {
				t.Errorf("mode = %q, want %q", mode, c.mode)
			}
			list, err := d.Networks(ctx)
			got := networkNamed(t, list, err, m.Name())
			if got == nil || !slices.Equal(got.Subnets, []string{c.spec.Range, c.spec.Range6}) || got.Direct() != (c.mode == "routed") ||
				len(got.Members) != 2 || !strings.HasSuffix(got.Members[0].Address, ", "+base+"9") {
				t.Errorf("listed as %+v", got)
			}
			dockerCLI(t, "rm", "-f", first, second)
			if err := d.DeleteNetwork(ctx, m); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLibvirtNetworks(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	d := newLibvirt(t)
	for _, c := range []struct {
		spec instance.NetworkSpec
		xml  string
	}{
		{instance.NetworkSpec{Kind: instance.NAT, Range: "10.84.211.0/24"}, "<range start='10.84.211.2' end='10.84.211.191'/>"},
		{instance.NetworkSpec{Kind: instance.Isolated, Range: "10.84.212.0/28", Range6: "fd84:212::/64"}, "<range start='fd84:212::1000' end='fd84:212::ffff'/>"},
		{instance.NetworkSpec{Kind: instance.Bridge, Interface: uplink(t)}, "<forward dev='" + uplink(t) + "' mode='bridge'>"},
	} {
		t.Run(string(c.spec.Kind), func(t *testing.T) {
			name := unique("n")
			m := instance.NewManaged(instance.VM, vmID+name[len(name)-12:], name, "")
			t.Cleanup(func() {
				_ = exec.Command("virsh", "-c", "qemu:///system", "destroy", name+"-vm").Run()
				_ = exec.Command("virsh", "-c", "qemu:///system", "net-destroy", name).Run()
				_ = exec.Command("virsh", "-c", "qemu:///system", "net-undefine", name).Run()
			})
			if err := d.AddNetwork(ctx, m, c.spec); err != nil {
				t.Fatal(err)
			}
			if xml := virsh(t, "", "net-dumpxml", name); !strings.Contains(xml, c.xml) || !strings.Contains(xml, m.ID()) {
				t.Errorf("network = %s", xml)
			}
			if info := virsh(t, "", "net-info", name); strings.Count(info, "yes") < 3 { // active, persistent, autostart
				t.Errorf("network = %s", info)
			}
			err := d.Validate(ctx, instance.Spec{Image: "debian-13", Network: name, Ports: []instance.Port{{Host: 18081, Container: 80, Protocol: "tcp"}}}, nil)
			if (err == nil) == (c.spec.Kind == instance.Bridge) {
				t.Errorf("publishing a port = %v", err)
			}
			// Without a system: only its card matters here.
			virsh(t, `<domain type='kvm'><name>`+name+`-vm</name><memory unit='MiB'>64</memory><os><type arch='x86_64'>hvm</type></os>
				<devices><interface type='network'><source network='`+name+`'/><model type='virtio'/></interface></devices></domain>`, "create", "/dev/stdin")
			list, err := d.Networks(ctx)
			got := networkNamed(t, list, err, name)
			if got == nil || got.Kind != c.spec.Kind || got.ID != m.ID() || got.Interface != c.spec.Interface ||
				!slices.Equal(got.Members, []instance.Member{{Kind: instance.VM, Name: name + "-vm"}}) {
				t.Errorf("listed as %+v", got)
			}
			if err := d.DeleteNetwork(ctx, m); err == nil || !strings.Contains(err.Error(), name+"-vm") {
				t.Errorf("a VM is on it, and the deletion = %v", err)
			}
			virsh(t, "", "destroy", name+"-vm")
			for range 2 {
				if err := d.DeleteNetwork(ctx, m); err != nil {
					t.Fatal(err)
				}
			}
			if !virshFails("net-info", name) {
				t.Error("the network is still there")
			}
		})
	}
}

func TestLibvirtNetworksInIPv6(t *testing.T) {
	together(t, needs{})
	forwards6(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	d := newLibvirt(t)
	for name, spec := range map[string]instance.NetworkSpec{
		"hidden": {Kind: instance.NAT, Range: "10.84.213.0/24", Range6: "fd84:213::/64"},
		"routed": {Kind: instance.NAT, Range: "10.84.214.0/24", Range6: "2001:db8:84:214::/64"},
	} {
		t.Run(name, func(t *testing.T) {
			name := unique("n")
			m := instance.NewManaged(instance.VM, vmID+name[len(name)-12:], name, "")
			t.Cleanup(func() {
				_ = exec.Command("virsh", "-c", "qemu:///system", "net-destroy", name).Run()
				_ = exec.Command("virsh", "-c", "qemu:///system", "net-undefine", name).Run()
			})
			if err := d.AddNetwork(ctx, m, spec); err != nil {
				t.Fatal(err)
			}
			base := strings.TrimSuffix(spec.Range6, "/64")
			xml := virsh(t, "", "net-dumpxml", name)
			if !strings.Contains(xml, "<range start='"+base+"1000' end='"+base+"ffff'/>") || strings.Contains(xml, "<nat ipv6='yes'") == strings.HasPrefix(base, "2001") {
				t.Errorf("network = %s", xml)
			}
			list, err := d.Networks(ctx)
			got := networkNamed(t, list, err, name)
			if got == nil || !slices.Equal(got.Subnets, []string{spec.Range, spec.Range6}) || got.Direct() != strings.HasPrefix(base, "2001") {
				t.Errorf("listed as %+v", got)
			}
			if err := d.DeleteNetwork(ctx, m); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLibvirtPoolsAndVolumes(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	d := newLibvirt(t)
	name := unique("p")
	id := vmID + name[len(name)-12:]
	pool, owner := instance.NewManaged(instance.VM, id, name, ""), instance.NewManaged(instance.VM, strings.Replace(id, "7b0f", "7b0e", 1), "gone", "")
	dir := filepath.Join("/var/lib/libvirt", name) // qemu must be able to go there
	disk, child := "gone-"+owner.ID()+".qcow2", "other.qcow2"
	t.Cleanup(func() {
		for _, v := range []string{child, disk} {
			_ = exec.Command("virsh", "-c", "qemu:///system", "vol-delete", v, name).Run()
		}
		_ = exec.Command("virsh", "-c", "qemu:///system", "pool-destroy", name).Run()
		_ = exec.Command("virsh", "-c", "qemu:///system", "pool-delete", name).Run()
		_ = exec.Command("virsh", "-c", "qemu:///system", "pool-undefine", name).Run()
	})
	if err := d.AddPool(ctx, pool, dir); err != nil {
		t.Fatal(err)
	}
	volumes := func() int {
		t.Helper()
		pools, err := d.Pools(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(pools, func(p instance.Pool) bool { return p.Name == name })
		if i < 0 || pools[i].ID != id || pools[i].Path != dir || !pools[i].Active || pools[i].Available == 0 {
			t.Fatalf("pools = %+v", pools)
		}
		return pools[i].Volumes
	}
	if n := volumes(); n != 0 {
		t.Errorf("%d volumes in a new pool", n)
	}
	virsh(t, "", "vol-create-as", name, disk, "1G", "--format", "qcow2")
	virsh(t, "", "vol-create-as", name, child, "1G", "--format", "qcow2", "--backing-vol", disk, "--backing-vol-format", "qcow2")

	list, err := d.Volumes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(v instance.Volume) bool { return v.Name == disk })
	if i < 0 || list[i].Owner != owner.ID() || list[i].Pool != name || !list[i].Base || list[i].Capacity != 1<<30 || len(list[i].UsedBy) != 0 {
		data, _ := json.Marshal(list)
		t.Fatalf("volumes = %s", data)
	}
	if err := d.DeleteVolume(ctx, owner, name, disk); err == nil || !strings.Contains(err.Error(), child) {
		t.Errorf("deleting the base of a disk = %v", err)
	}
	if err := d.DeleteVolume(ctx, owner, name, child); instance.CodeOf(err) != instance.CodeReadOnly {
		t.Errorf("deleting the volume of someone else = %v", err)
	}
	if err := d.DeletePool(ctx, pool); err == nil {
		t.Error("a pool with volumes was deleted")
	}
	virsh(t, "", "vol-delete", child, name)
	for range 2 {
		if err := d.DeleteVolume(ctx, owner, name, disk); err != nil {
			t.Fatal(err)
		}
	}
	if n := volumes(); n != 0 {
		t.Errorf("%d volumes left", n)
	}
	for range 2 {
		if err := d.DeletePool(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	if !virshFails("pool-info", name) {
		t.Error("the pool is still there")
	}
	_ = exec.Command("sudo", "-n", "rmdir", dir).Run()
}

func TestSharedVolumeInAPool(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	name := unique("shared")
	dir := filepath.Join("/var/lib/libvirt", name)
	one, two, back := name+"-one", name+"-two", name+"-back"
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", one, two, back).Run()
		_ = exec.Command("docker", "volume", "rm", name).Run()
		_ = exec.Command("docker", "run", "--rm", "-v", dir+":/pool", testImage, "sh", "-c", "rm -rf /pool/*").Run()
		_ = exec.Command("virsh", "-c", "qemu:///system", "pool-destroy", name).Run()
		_ = exec.Command("virsh", "-c", "qemu:///system", "pool-delete", name).Run()
		_ = exec.Command("virsh", "-c", "qemu:///system", "pool-undefine", name).Run()
	})
	s.ok("add", "pool", name, "path="+dir)
	// The tests may not run as root, as the server does.
	dockerCLI(t, "run", "--rm", "-v", dir+":/pool", testImage, "chown", strconv.Itoa(os.Getuid()), "/pool")
	made := s.ok("add", "volume", name, "pool="+name)
	files := filepath.Join(dir, instance.VolumesDir, name)
	if !strings.Contains(made, files) {
		t.Errorf("add volume = %s", made)
	}
	run := func(who, script string) {
		t.Helper()
		s.ok("add", "ctr", who, "image="+testImage, "volume="+name+":/data", "--", "sh", "-c", "trap 'exit 0' TERM; "+script+"; while :; do sleep 0.2; done")
	}
	run(one, "echo hello > /data/file")
	run(two, "true")
	until := func(what string, done func() bool) {
		t.Helper()
		for !done() {
			if ctx.Err() != nil {
				t.Fatalf("never %s", what)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	until("written", func() bool { _, err := os.Stat(filepath.Join(files, "file")); return err == nil })
	if got := dockerCLI(t, "exec", two, "cat", "/data/file"); got != "hello" {
		t.Errorf("the other container reads %q", got)
	}
	if info, err := os.Stat(filepath.Dir(files)); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("everyone can read the volumes: %v %v", info, err)
	}
	if list := s.ok("list", "volume"); strings.Contains(list, instance.VolumesDir) {
		t.Errorf("the directory of the volumes is shown as a disk: %s", list)
	}
	s.refused("is used by", "delete", "volume", name, "--yes")
	s.refused("still has volumes: 1", "delete", "pool", name, "--yes")

	// A backup has it. It goes back beside, and never over what others use.
	saved := s.save(one)
	s.refused("beside", "restore", saved, "--yes")
	s.ok("restore", saved, "as="+back, "--yes")
	if got := dockerCLI(t, "exec", back, "cat", "/data/file"); got != "hello" {
		t.Errorf("the backup gave %q", got)
	}
	if source := dockerCLI(t, "inspect", "-f", "{{range .Mounts}}{{.Name}}{{end}}", back); source == name {
		t.Error("the copy uses the volume of the others")
	}
	s.ok("delete", back, "--yes")
	s.ok("delete", one, "--yes")
	s.ok("delete", two, "--yes")

	// Docker forgets the volume, or its disk is not there.
	dockerCLI(t, "volume", "rm", name)
	run(one, "true")
	if got := dockerCLI(t, "exec", one, "cat", "/data/file"); got != "hello" {
		t.Errorf("after docker lost the volume: %q", got)
	}
	s.ok("stop", one)
	if err := os.Rename(files, files+".away"); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("docker", "start", one).CombinedOutput(); err == nil {
		t.Errorf("it started without its files: %s", out)
	}
	if err := os.Rename(files+".away", files); err != nil {
		t.Fatal(err)
	}
	s.ok("delete", one, "--yes")

	s.ok("delete", "volume", name, "--yes")
	if left := dockerCLI(t, "volume", "ls", "-q", "--filter", "name="+name); left != "" {
		t.Errorf("volumes are left: %s", left)
	}
	if text, err := os.ReadFile(filepath.Join(files, "file")); err != nil || string(text) != "hello\n" {
		t.Errorf("its files are gone: %q %v", text, err)
	}
	s.ok("delete", "pool", name, "--yes")
}
