package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func (n *node) network(req NetworkRequest) Network {
	n.t.Helper()
	out, err := n.CreateNetwork(n.t.Context(), req)
	if err != nil {
		n.t.Fatal(err)
	}
	return out
}

func refused(t *testing.T, err error, code instance.Code, words string) {
	t.Helper()
	if instance.CodeOf(err) != code || !strings.Contains(err.Error(), words) {
		t.Errorf("error = %s %v, want %s with %q", instance.CodeOf(err), err, code, words)
	}
}

func TestLifeOfANetwork(t *testing.T) {
	n := newNode(t)
	list, err := n.Networks(t.Context())
	if err != nil || list.FreeRange != "10.84.1.0/24" || len(list.Links) != 3 || len(list.Items) != 2 || list.Items[0].Ownership != External {
		t.Fatalf("networks = %+v %v", list, err)
	}
	made := n.network(NetworkRequest{Name: "labo", Kind: instance.Container, Spec: instance.NetworkSpec{Kind: instance.Isolated}})
	if made.Ownership != Managed || made.Engine != instance.Docker || !slices.Equal(made.Subnets, []string{"10.84.1.0/24"}) {
		t.Errorf("network = %+v", made)
	}
	// Each engine has its own names, but they share the addresses.
	if vms := n.network(NetworkRequest{Name: "labo", Kind: instance.VM, Spec: instance.NetworkSpec{Kind: instance.NAT}}); vms.Subnets[0] != "10.84.2.0/24" {
		t.Errorf("network = %+v", vms)
	}
	_, err = n.PlanDeleteNetwork(t.Context(), "labo", "")
	refused(t, err, instance.CodeAmbiguous, "give the type")

	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx", Network: "labo"}}))
	n.act(instance.Stop, "web")
	refused(t, n.DeleteNetwork(t.Context(), "labo", instance.Container), instance.CodeInUse, "used by web")
	n.act(instance.Delete, "web")
	if err := n.DeleteNetwork(t.Context(), "labo", instance.Container); err != nil {
		t.Fatal(err)
	}
	refused(t, n.DeleteNetwork(t.Context(), "nat", instance.VM), instance.CodeReadOnly, "read-only")
	refused(t, n.DeleteNetwork(t.Context(), "nope", ""), instance.CodeNotFound, "no network")
}

func TestNetworkThatTheEngineRefusesIsForgotten(t *testing.T) {
	n := newNode(t)
	n.ctrs.Fail("add network", errors.New("no"))
	req := NetworkRequest{Name: "labo", Kind: instance.Container, Spec: instance.NetworkSpec{Kind: instance.NAT}}
	if _, err := n.CreateNetwork(t.Context(), req); err == nil {
		t.Fatal("no error")
	}
	if list, err := n.state.Networks(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("state = %+v %v", list, err)
	}
	n.ctrs.Fail("add network", nil)
	n.network(req)
}

func TestResourcesOfAClientThatLeaves(t *testing.T) {
	n := newNode(t)
	release := n.ctrs.Block()
	ctx, leave := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := n.CreateNetwork(ctx, NetworkRequest{Name: "labo", Kind: instance.Container, Spec: instance.NetworkSpec{Kind: instance.NAT}})
		done <- err
	}()
	n.eventually("docker makes it", func() bool { return slices.Contains(n.ctrs.Calls(), "add network labo") })
	leave()
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if made, err := n.Service.network(t.Context(), "labo", ""); err != nil || made.Ownership != Managed {
		t.Errorf("network = %+v %v", made, err)
	}
}

func TestVPNRoutesLeaveRangesFree(t *testing.T) {
	if got := freeRange(instance.Links{Ranges: []string{"0.0.0.0/1", "128.0.0.0/1", "10.84.0.0/24"}}, nil, usualRangeBits); got != "10.84.1.0/24" {
		t.Errorf("free range = %q", got)
	}
}

func TestNetworksThatAreRefused(t *testing.T) {
	n := newNode(t)
	n.vms.SetNetworks(instance.Network{Engine: instance.Libvirt, Name: "default", ID: "x", Subnets: []string{"192.168.122.0/24"}})
	for _, c := range []struct {
		name  string
		kind  instance.Kind
		spec  instance.NetworkSpec
		code  instance.Code
		words string
	}{
		{"Labo", instance.VM, instance.NetworkSpec{Kind: instance.NAT}, instance.CodeInvalid, "invalid name"},
		{"default", instance.VM, instance.NetworkSpec{Kind: instance.NAT}, instance.CodeNameTaken, "already"},
		{"default", instance.Container, instance.NetworkSpec{Kind: instance.NAT}, instance.CodeInvalid, "keeps the name"},
		{"labo", "pod", instance.NetworkSpec{Kind: instance.NAT}, instance.CodeInvalid, "unknown type"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: "host"}, instance.CodeInvalid, "unknown kind"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.NAT, Range: "10.0.0.5/24"}, instance.CodeInvalid, "starts at 10.0.0.0/24"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.NAT, Range: "10.0.0.0/30"}, instance.CodeInvalid, "between"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.NAT, Range: "8.8.8.0/24"}, instance.CodeInvalid, "not private"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.NAT, Range: "192.168.0.0/16"}, instance.CodeRangeInUse, "local network"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.NAT, Range: "192.168.122.0/25"}, instance.CodeRangeInUse, `"default"`},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.NAT, Range: "10.84.0.0/24"}, instance.CodeRangeInUse, "the node reaches"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.Isolated, Interface: "enp3s0"}, instance.CodeInvalid, "only counts for a bridge"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.Bridge}, instance.CodeInvalid, "name the network card"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.Bridge, Interface: "eth9"}, instance.CodeInvalid, "no network card"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.Bridge, Interface: "wlp2s0"}, instance.CodeInvalid, "Wi-Fi"},
		{"labo", instance.VM, instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0", Range: "192.168.1.200/29"}, instance.CodeInvalid, "leave the range out"},
		{"labo", instance.Container, instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0"}, instance.CodeInvalid, "outside those"},
		{"labo", instance.Container, instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0", Range: "192.168.1.16/28"}, instance.CodeInvalid, "holds the address"},
		{"labo", instance.Container, instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0", Range: "192.168.1.0/24"}, instance.CodeInvalid, "must be a part"},
		{"labo", instance.Container, instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0", Range: "192.168.9.0/28"}, instance.CodeInvalid, "not a part"},
	} {
		_, err := n.PlanNetwork(t.Context(), NetworkRequest{Name: c.name, Kind: c.kind, Spec: c.spec})
		refused(t, err, c.code, c.words)
	}
	for _, c := range []struct {
		kind  instance.Kind
		spec  instance.NetworkSpec
		words string
		lines int
	}{
		{instance.VM, instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0"}, "through enp3s0", 2},
		{instance.VM, instance.NetworkSpec{Kind: instance.Bridge, Interface: "br0"}, "through br0", 1},
		{instance.Container, instance.NetworkSpec{Kind: instance.Bridge, Interface: "enp3s0", Range: "192.168.1.200/29"}, "192.168.1.200/29", 2},
	} {
		plan, err := n.PlanNetwork(t.Context(), NetworkRequest{Name: "labo", Kind: c.kind, Spec: c.spec})
		if err != nil || len(plan.Actions) != c.lines || !strings.Contains(plan.Actions[0], c.words) {
			t.Errorf("%+v: %v %v", c.spec, plan, err)
		}
	}
}

func TestDeletingAVolume(t *testing.T) {
	n := newNode(t)
	n.create("web")
	id := n.get("web").ID
	used := int64(2048)
	volume := func(name, owner string, by ...string) instance.Volume {
		return instance.Volume{Engine: instance.Docker, Name: name, Kind: instance.VolumeData, Owner: owner, UsedBy: by, Used: &used}
	}
	n.ctrs.SetVolumes(volume("free", id), volume("busy", id, "web"), volume("foreign", ""), volume("orphan", "someone"))
	n.vms.SetVolumes(instance.Volume{Engine: instance.Libvirt, Pool: "virtualfleet", Name: "debian-13-95353a3ba848.qcow2", Kind: instance.VolumeImage},
		instance.Volume{Engine: instance.Libvirt, Pool: "virtualfleet", Name: "x-" + id + ".qcow2", Kind: instance.VolumeDisk, Owner: id})

	list, _, err := n.Volumes(t.Context())
	if err != nil || len(list) != 6 {
		t.Fatalf("volumes = %+v %v", list, err)
	}
	got := map[string]string{}
	for _, v := range list {
		got[v.Name] = string(v.Ownership) + " " + v.MadeFor
	}
	// A disk cannot belong to a container, whatever its name says.
	if got["free"] != "managed web" || got["foreign"] != "external " || got["orphan"] != "orphan " || got["x-"+id+".qcow2"] != "external " {
		t.Errorf("volumes = %v", got)
	}
	for name, code := range map[string]instance.Code{
		"busy": instance.CodeInUse, "foreign": instance.CodeReadOnly, "orphan": instance.CodeReadOnly, "none": instance.CodeNotFound,
	} {
		refused(t, n.DeleteVolume(t.Context(), VolumeRequest{Name: name}), code, "")
	}
	refused(t, n.DeleteVolume(t.Context(), VolumeRequest{Name: "debian-13-95353a3ba848.qcow2", Pool: "virtualfleet"}), instance.CodeInvalid, "as an image")

	n.act(instance.Delete, "web") // its volume is still known
	if plan, err := n.PlanDeleteVolume(t.Context(), VolumeRequest{Name: "free"}); err != nil || !strings.Contains(plan.Actions[0], "(2K)") {
		t.Errorf("plan = %v %v", plan, err)
	}
	if err := n.DeleteVolume(t.Context(), VolumeRequest{Name: "free"}); err != nil {
		t.Fatal(err)
	}
	if list, _, _ := n.Volumes(t.Context()); len(list) != 5 {
		t.Errorf("volumes = %+v", list)
	}
}

func TestLifeOfASharedVolume(t *testing.T) {
	n := newNode(t)
	n.vms.SetPools(instance.Pool{Name: "nas", Path: "/mnt/nas", Active: true}, instance.Pool{Name: "off", Path: "/mnt/off"}, instance.Pool{Name: "lvm", Active: true})
	n.ctrs.SetVolumes(instance.Volume{Engine: instance.Docker, Name: "foreign"})
	for _, c := range []struct {
		req  VolumeRequest
		code instance.Code
		says string
	}{
		{VolumeRequest{Name: "../x"}, instance.CodeInvalid, "name"},
		{VolumeRequest{Name: "foreign"}, instance.CodeNameTaken, "already"},
		{VolumeRequest{Name: "data", Pool: "nope"}, instance.CodeNotFound, "nope"},
		{VolumeRequest{Name: "data", Pool: "off"}, instance.CodeUnavailable, "stopped"},
		{VolumeRequest{Name: "data", Pool: "lvm"}, instance.CodeInvalid, "not a directory"},
	} {
		_, err := n.CreateVolume(t.Context(), c.req)
		refused(t, err, c.code, c.says)
	}
	n.ctrs.Fail("add volume", errors.New("no such directory"))
	if _, err := n.CreateVolume(t.Context(), VolumeRequest{Name: "data", Pool: "nas"}); err == nil {
		t.Fatal("created")
	}
	n.ctrs.Fail("add volume", nil)
	made, err := n.CreateVolume(t.Context(), VolumeRequest{Name: "data", Pool: "nas"}) // the failure left nothing
	if err != nil || made.Path != "/mnt/nas/virtualfleet-volumes/data" || made.Ownership != Managed {
		t.Fatalf("volume = %+v %v", made, err)
	}
	find := func() Volume {
		t.Helper()
		list, _, err := n.Volumes(t.Context())
		i := slices.IndexFunc(list, func(v Volume) bool { return v.Name == "data" })
		if err != nil || i < 0 {
			t.Fatalf("volumes = %+v %v", list, err)
		}
		return list[i]
	}

	spec := instance.Spec{Image: "nginx", Mounts: []instance.Mount{{Source: "data", Target: "/data"}}}
	for _, name := range []string{"one", "two"} {
		n.wait(n.Create(t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: spec}))
	}
	if v := find(); v.Ownership != Managed || v.Pool != "nas" || v.MadeFor != "" || !slices.Equal(v.UsedBy, []string{"one", "two"}) {
		t.Errorf("volume = %+v", v)
	}
	refused(t, n.DeleteVolume(t.Context(), VolumeRequest{Name: "data"}), instance.CodeInUse, "one, two")
	n.act(instance.Delete, "one")
	n.act(instance.Delete, "two")

	// Docker forgets it, for instance with "docker volume prune -a": the next
	// container must find its files again, and not an empty volume elsewhere.
	n.ctrs.SetVolumes()
	if v := find(); v.Ownership != Managed || v.Path != made.Path {
		t.Errorf("volume = %+v", v)
	}
	before := len(n.ctrs.Calls())
	n.wait(n.Create(t.Context(), CreateRequest{Name: "three", Kind: instance.Container, Spec: spec}))
	if calls := n.ctrs.Calls()[before:]; len(calls) < 2 || !strings.HasPrefix(calls[0], "add volume") {
		t.Errorf("calls = %q", calls)
	}
	n.act(instance.Delete, "three")

	if pools, err := n.Pools(t.Context()); err != nil || pools[slices.IndexFunc(pools, func(p Pool) bool { return p.Name == "nas" })].Volumes != 1 {
		t.Errorf("pools = %+v %v", pools, err)
	}
	if plan, err := n.PlanDeleteVolume(t.Context(), VolumeRequest{Name: "data", Pool: "nas"}); err != nil || !strings.Contains(plan.Actions[0], "its files stay in "+made.Path) {
		t.Errorf("plan = %v %v", plan, err)
	}
	if err := n.DeleteVolume(t.Context(), VolumeRequest{Name: "data"}); err != nil {
		t.Fatal(err)
	}
	if left, err := n.state.Volumes(t.Context()); err != nil || len(left) != 0 {
		t.Errorf("state = %+v %v", left, err)
	}
}

func TestVolumeOfAnInstanceThatItsEngineLost(t *testing.T) {
	n := newNode(t)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "db", Kind: instance.Container, Spec: instance.Spec{
		Image: "postgres", Mounts: []instance.Mount{{Source: "data", Target: "/data"}},
	}}))
	n.ctrs.SetVolumes(instance.Volume{Engine: instance.Docker, Name: "data", Owner: n.get("db").ID})
	n.ctrs.Remove("db")
	refused(t, n.DeleteVolume(t.Context(), VolumeRequest{Name: "data"}), instance.CodeInUse, "db")

	n.wait(n.Create(t.Context(), CreateRequest{Name: "vm", Kind: instance.VM, Spec: instance.Spec{Image: "debian-13"}}))
	disk := instance.Volume{Engine: instance.Libvirt, Pool: "virtualfleet", Name: "vm.qcow2", Owner: n.get("vm").ID}
	n.vms.SetVolumes(disk)
	n.vms.Remove("vm")
	req := VolumeRequest{Pool: "virtualfleet", Name: "vm.qcow2"}
	refused(t, n.DeleteVolume(t.Context(), req), instance.CodeInUse, "vm")
	n.act(instance.Delete, "vm") // once it is forgotten, its disk is free
	if err := n.DeleteVolume(t.Context(), req); err != nil {
		t.Error(err)
	}
}

func TestLifeOfAPool(t *testing.T) {
	n := newNode(t)
	n.vms.SetPools(instance.Pool{Name: "virtualfleet", Path: "/var/lib/libvirt/images/virtualfleet", Default: true, Active: true, Available: 20 * gib},
		instance.Pool{Name: "nas", ID: "x", Path: "/mnt/nas", Active: true, Available: 100 * gib})
	for dir, words := range map[string]string{
		"srv": "full path", "/": "full path", "/srv/../etc": "full path", "/etc/virtualfleet": "the system uses", "/mnt": `"nas" already`, "/mnt/nas/x": `"nas" already`,
	} {
		if _, err := n.PlanPool(t.Context(), "data", dir); err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%s: %v", dir, err)
		}
	}
	_, err := n.PlanPool(t.Context(), "nas", "/srv/vm")
	refused(t, err, instance.CodeNameTaken, "already")
	p, err := n.CreatePool(t.Context(), "data", "/srv/vm")
	if err != nil || p.Ownership != Managed || p.Path != "/srv/vm" {
		t.Fatalf("pool = %+v %v", p, err)
	}
	refused(t, n.DeletePool(t.Context(), "virtualfleet"), instance.CodeInvalid, "cannot go")
	refused(t, n.DeletePool(t.Context(), "nas"), instance.CodeReadOnly, "read-only")

	n.wait(n.Create(t.Context(), CreateRequest{Name: "vm", Kind: instance.VM, Spec: instance.Spec{Image: "debian-13", Pool: "data"}}))
	refused(t, n.DeletePool(t.Context(), "data"), instance.CodeInUse, `"vm"`)
	n.act(instance.Delete, "vm")
	n.vms.SetPools(instance.Pool{Name: "data", ID: p.ID, Path: p.Path})
	refused(t, n.DeletePool(t.Context(), "data"), instance.CodeInUse, "stopped")
	p.Active = true
	n.vms.SetPools(p.Pool)
	if err := n.DeletePool(t.Context(), "data"); err != nil {
		t.Fatal(err)
	}
	if list, err := n.state.Pools(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("state = %+v %v", list, err)
	}
}

func TestDisksThatDoNotFit(t *testing.T) {
	n := newNode(t)
	n.vms.SetPools(instance.Pool{Name: "virtualfleet", Default: true, Active: true, Available: 20 * gib}, instance.Pool{Name: "nas", Active: true, Available: 5 * gib})
	create := func(spec instance.Spec) error {
		_, err := n.PlanCreate(t.Context(), CreateRequest{Name: "vm", Kind: instance.VM, Spec: spec})
		return err
	}
	refused(t, create(instance.Spec{Image: "debian-13", Disk: 21 * gib}), instance.CodeNoSpace, `"virtualfleet" only has`)
	refused(t, create(instance.Spec{Image: "debian-13", Disk: 15 * gib, Disks: []*instance.Disk{{Size: 6 * gib}}}), instance.CodeNoSpace, `"virtualfleet"`)
	refused(t, create(instance.Spec{Image: "debian-13", Disk: 15 * gib, Disks: []*instance.Disk{{Size: 6 * gib, Pool: "nas"}}}), instance.CodeNoSpace, `"nas"`)
	n.wait(n.Create(t.Context(), CreateRequest{Name: "vm", Kind: instance.VM, Spec: instance.Spec{Image: "debian-13", Disk: 15 * gib}}))
	grow := func(size int64) error {
		_, err := n.PlanChange(t.Context(), ChangeRequest{Name: "vm", Edit: func(s instance.Spec) (instance.Spec, error) {
			s.Disk = size
			return s, nil
		}})
		return err
	}
	if err := grow(34 * gib); err != nil { // only what it adds counts
		t.Error(err)
	}
	refused(t, grow(36*gib), instance.CodeNoSpace, `"virtualfleet"`)

	// An existing disk is already there, in its own pool, but its copy is not.
	n.vms.SetVolumes(instance.Volume{Engine: instance.Libvirt, Pool: "nas", Name: "old.qcow2", Kind: instance.VolumeDisk, Capacity: 100 * gib})
	old := instance.Spec{Source: instance.SourceDisk, Image: "nas/old.qcow2"}
	n.wait(n.Create(t.Context(), CreateRequest{Name: "old", Kind: instance.VM, Spec: old}))
	resize := func(size int64) error {
		_, err := n.PlanChange(t.Context(), ChangeRequest{Name: "old", Edit: func(s instance.Spec) (instance.Spec, error) {
			s.Memory, s.Disk = 2*gib, size
			return s, nil
		}})
		return err
	}
	if err := errors.Join(resize(0), resize(104*gib)); err != nil {
		t.Error(err)
	}
	refused(t, resize(106*gib), instance.CodeNoSpace, `"nas"`)
	n.act(instance.Stop, "old")
	_, err := n.PlanClone(t.Context(), CloneRequest{Name: "copy", Source: "old"})
	refused(t, err, instance.CodeNoSpace, `"nas"`)
}

func (n *node) image(name string) *StoredImage {
	n.t.Helper()
	list, _, err := n.StoredImages(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	for _, i := range list {
		if i.Name == name {
			return &i
		}
	}
	return nil
}

func TestLifeOfAnImage(t *testing.T) {
	n := newNode(t)
	req := ImageRequest{Kind: instance.Container, Name: "nginx"}
	refused(t, n.FetchImage(t.Context(), req), instance.CodeInvalid, "nginx")
	n.ctrs.Publish("nginx:latest", "v1")
	release := n.ctrs.Block()
	if err := errors.Join(n.FetchImage(t.Context(), req), n.FetchImage(t.Context(), req)); err != nil { // twice, for one download
		t.Fatal(err)
	}
	if i := n.image("nginx:latest"); i == nil || i.State != ImageDownloading {
		t.Fatalf("image = %+v", i)
	}
	refused(t, n.DeleteImage(t.Context(), ImageRequest{Kind: instance.Container, Name: "nginx:latest"}), instance.CodeBusy, "being downloaded")
	release()
	n.eventually("the image is there", func() bool { return n.image("nginx:latest").State == ImageReady })
	if i := n.image("nginx:latest"); i.Update != ImageCurrent || i.Version != "v1" {
		t.Errorf("image = %+v", i)
	}

	n.ctrs.Publish("nginx:latest", "v2")
	n.vms.SetStoredImages(instance.StoredImage{Kind: instance.VM, ID: "own-1.qcow2", Version: "1"}, instance.StoredImage{Kind: instance.VM, ID: "gone.qcow2", Name: "gone", Version: "1"})
	if _, warnings, err := n.CheckImages(t.Context()); err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "for gone") {
		t.Errorf("check = %v %v", warnings, err)
	}
	if i := n.image("nginx:latest"); i.Update != ImageAvailable {
		t.Errorf("image = %+v", i)
	}
	n.ctrs.SetStoredImages(instance.StoredImage{Kind: instance.Container, ID: "nginx:latest-v1", Name: "nginx:latest", Version: "v1", Also: []string{"v2"}})
	if i := n.image("nginx:latest"); i.Update != ImageCurrent || i.Version != "v2" { // only another platform changed
		t.Errorf("image = %+v", i)
	}
	n.ctrs.SetStoredImages(instance.StoredImage{Kind: instance.Container, ID: "nginx:latest-v1", Name: "nginx:latest", Version: "v1"})
	n.ctrs.Fail("fetch image", errors.New("cut"))
	if err := n.FetchImage(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	n.eventually("the download fails", func() bool { return n.image("nginx:latest").State == ImageFailed })
	if i := n.image("nginx:latest"); i.Error != "cut" || i.Update != ImageAvailable {
		t.Errorf("image = %+v", i)
	}

	n.wait(n.Create(t.Context(), CreateRequest{Name: "web", Kind: instance.Container, Spec: instance.Spec{Image: "nginx"}}))
	id := ImageRequest{Kind: instance.Container, Name: n.image("nginx:latest").ID}
	refused(t, n.DeleteImage(t.Context(), id), instance.CodeInUse, "web")
	n.act(instance.Delete, "web")
	if err := n.DeleteImage(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if i := n.image("nginx:latest"); i != nil {
		t.Errorf("image = %+v", i)
	}
}

func TestOldVersionsOfImages(t *testing.T) {
	n := newNode(t)
	vm := func(id, version string, old bool, users ...string) instance.StoredImage {
		return instance.StoredImage{Kind: instance.VM, ID: id, Name: "debian-13", Version: version, Size: 1 << 30, Old: old, UsedBy: users}
	}
	n.vms.SetStoredImages(vm("new", "3", false), vm("old", "2", true), vm("used", "1", true, "web"))
	n.ctrs.SetStoredImages(
		instance.StoredImage{Kind: instance.Container, ID: "nginx:latest", Name: "nginx:latest", Version: "b"},
		instance.StoredImage{Kind: instance.Container, ID: "sha256:a", Title: "nginx", Version: "a", Size: 1 << 20, Old: true})
	plan, err := n.PlanDeleteOldImages(t.Context())
	if err != nil || len(plan.Actions) != 3 || !strings.Contains(plan.Actions[2], "free 1G") {
		t.Fatalf("plan = %q %v", plan.Actions, err)
	}
	if err := n.DeleteOldImages(t.Context()); err != nil {
		t.Fatal(err)
	}
	list, _, err := n.StoredImages(t.Context())
	var left []string
	for _, i := range list {
		left = append(left, i.ID)
	}
	slices.Sort(left)
	if want := []string{"new", "nginx:latest", "used"}; err != nil || !slices.Equal(left, want) {
		t.Errorf("left = %q %v, want %q", left, err, want)
	}
	if plan, err := n.PlanDeleteOldImages(t.Context()); err != nil || len(plan.Actions) != 1 || !strings.HasPrefix(plan.Actions[0], "nothing") {
		t.Errorf("then = %q %v", plan.Actions, err)
	}

	// The version that its publisher gives is never an old one, whatever its date.
	n.vms.Publish("debian-13", "1")
	n.vms.SetStoredImages(vm("back", "1", true), vm("gone", "2", false))
	if _, _, err := n.CheckImages(t.Context()); err != nil {
		t.Fatal(err)
	}
	if plan, err := n.PlanDeleteOldImages(t.Context()); err != nil || len(plan.Actions) != 2 || !strings.Contains(plan.Actions[0], "version 2") {
		t.Errorf("after a check = %q %v", plan.Actions, err)
	}
}
