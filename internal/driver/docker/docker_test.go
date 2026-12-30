package docker

import (
	"cmp"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var _ driver.Driver = (*Driver)(nil)

// fakeDocker answers a fixed list of containers and records every write.
type fakeDocker struct {
	mu         sync.Mutex
	containers string
	inspected  string
	gone       string // a container that is deleted once it was listed
	writes     []string
	refused    string // the end of the path of a write that fails
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Api-Version", "1.52")
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		f.mu.Lock()
		write := r.Method + " " + r.URL.Path
		if r.URL.Query().Get("v") == "1" {
			write += " and its volumes"
		}
		f.writes = append(f.writes, write)
		f.mu.Unlock()
		if f.refused != "" && strings.HasSuffix(r.URL.Path, f.refused) {
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprint(w, `{"message":"no"}`)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/containers/create") {
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprint(w, `{"Id":"made"}`)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/containers/json"): // deliberately ignores the filters
		_, _ = fmt.Fprint(w, f.containers)
	case f.gone != "" && strings.HasSuffix(r.URL.Path, "/containers/"+f.gone+"/json"):
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"message":"no such container"}`)
	case strings.HasSuffix(r.URL.Path, "/json") && strings.Contains(r.URL.Path, "/containers/"):
		_, _ = fmt.Fprint(w, cmp.Or(f.inspected, `{}`))
	case strings.HasSuffix(r.URL.Path, "/volumes"):
		_, _ = fmt.Fprint(w, `{"Volumes":[{"Name":"data"},{"Name":"other","Labels":{"virtualfleet.managed":"true","virtualfleet.id":"other"}}]}`)
	case strings.HasSuffix(r.URL.Path, "/networks"):
		_, _ = fmt.Fprint(w, `[{"Name":"bridge"}]`)
	default:
		_, _ = fmt.Fprint(w, `{}`)
	}
}

func fake(t *testing.T, containers string) (*Driver, *fakeDocker) {
	t.Helper()
	f := &fakeDocker{containers: containers}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	d, err := New("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d, f
}

const mine = `"Labels":{"virtualfleet.managed":"true","virtualfleet.id":"id1","virtualfleet.group":"lab"}`

var web = instance.NewManaged(instance.Container, "id1", "web", "lab")

// The heart of ADR-0008: whatever the driver is asked, a container without the
// right marker receives no write, even when its name matches.
func TestNoWriteReachesAnExternalContainer(t *testing.T) {
	inventories := map[string]string{
		"no marker, same name":  `[{"Id":"c1","Names":["/web"],"State":"running"}]`,
		"marker of another":     `[{"Id":"c1","Names":["/web"],"Labels":{"virtualfleet.managed":"true","virtualfleet.id":"id2"}}]`,
		"id without the marker": `[{"Id":"c1","Names":["/web"],"Labels":{"virtualfleet.id":"id1"}}]`,
		"marker copied twice":   `[{"Id":"c1","Names":["/a"],` + mine + `},{"Id":"c2","Names":["/b"],` + mine + `}]`,
	}
	for name, inventory := range inventories {
		t.Run(name, func(t *testing.T) {
			d, f := fake(t, inventory)
			ctx := t.Context()
			for _, m := range []instance.Managed{web, {}} {
				if err := d.Start(ctx, m); err == nil {
					t.Error("Start() succeeded")
				}
				if err := d.Stop(ctx, m, time.Second); err == nil {
					t.Error("Stop() succeeded")
				}
				_ = d.Delete(ctx, m, false)
				_ = d.Delete(ctx, m, true)
			}
			if len(f.writes) != 0 {
				t.Errorf("writes reached docker: %v", f.writes)
			}
		})
	}
}

func TestWritesReachTheManagedContainer(t *testing.T) {
	// c2 was made with "docker commit": it inherited the labels.
	d, f := fake(t, `[{"Id":"c1","Names":["/web"],`+mine+`},{"Id":"c2","Names":["/copy"],`+mine+`}]`)
	if err := d.Start(t.Context(), web); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 1 || !strings.HasSuffix(f.writes[0], "/containers/c1/start") {
		t.Errorf("writes = %v, want one start of c1", f.writes)
	}
}

func TestOtherNetworksWithoutAnotherContainer(t *testing.T) {
	d, f := fake(t, `[{"Id":"c1","Names":["/web"],"State":"running",`+mine+`}]`)
	f.inspected = `{"Id":"c1","NetworkSettings":{"Networks":{"front":{},"old":{},"byhand":{}}}}`
	before := instance.Spec{Image: "nginx", Network: "front", NICs: []string{"old", "gone"}}
	after := before
	after.NICs = []string{"new", "byhand"}
	if err := d.Change(t.Context(), web, driver.Change{Before: before, After: after}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"/networks/new/connect", "/networks/old/disconnect"}; len(f.writes) != 2 || !strings.HasSuffix(f.writes[0], want[0]) || !strings.HasSuffix(f.writes[1], want[1]) {
		t.Errorf("writes = %v, want %v", f.writes, want)
	}

	// Refused by the second one, it leaves the first one.
	f.writes, f.refused = nil, "/networks/b/connect"
	after.NICs = []string{"old", "a", "b"}
	if err := d.Change(t.Context(), web, driver.Change{Before: before, After: after}); err == nil || !strings.Contains(err.Error(), `"b"`) {
		t.Errorf("a refused network: %v", err)
	}
	if len(f.writes) != 3 || !strings.HasSuffix(f.writes[2], "/networks/a/disconnect") {
		t.Errorf("writes = %v, want the network a left again", f.writes)
	}
}

// While one container replaces another, only one of them is the instance. It is the old
// one when the new one goes away.
func TestAnInstanceIsNeverLostWhileItIsReplaced(t *testing.T) {
	for gone, want := range map[string]string{"": "c2", "c2": "c1"} {
		d, f := fake(t, `[{"Id":"c1","Names":["/web-vf-old"],`+mine+`},{"Id":"c2","Names":["/web"],`+mine+`}]`)
		f.gone = gone
		list, err := d.List(t.Context())
		if err != nil || len(list) != 1 || list[0].EngineID != want {
			t.Errorf("without %q: %+v, %v, want %s", gone, list, err, want)
		}
	}
}

// The image of an instance may declare a volume. Docker makes it for the container that
// reads the data too, and only takes it back when asked.
func TestTheHelperLeavesNoVolume(t *testing.T) {
	d, f := fake(t, `[{"Id":"c1","Names":["/web"],`+mine+`}]`)
	id, remove, err := d.helper(t.Context(), web, copierSuffix, "postgres:18", nil)
	if err != nil || id != "made" {
		t.Fatalf("helper = %q, %v", id, err)
	}
	remove()
	if len(f.writes) != 2 || !strings.HasSuffix(f.writes[1], "/containers/made and its volumes") {
		t.Errorf("writes = %v, want the helper created, then removed with its volumes", f.writes)
	}
}

func TestCreateIsIdempotent(t *testing.T) {
	d, f := fake(t, `[{"Id":"c1","Names":["/web"],`+mine+`}]`)
	if err := d.Create(t.Context(), web, instance.Spec{Image: "nginx"}); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 0 {
		t.Errorf("an existing container was created again: %v", f.writes)
	}
}

func TestValidate(t *testing.T) {
	d, f := fake(t, `[]`)
	for _, tt := range []struct {
		spec instance.Spec
		ok   bool
	}{
		{instance.Spec{Image: "nginx:1.27"}, true},
		{instance.Spec{Image: "ghcr.io/a/b@sha256:" + strings.Repeat("a", 64)}, true},
		{instance.Spec{Image: "Not An Image"}, false},
		{instance.Spec{Image: "nginx", Network: "nowhere"}, false},
		{instance.Spec{Image: "nginx", Ports: []instance.Port{{HostIP: "home", Container: 80}}}, false},
	} {
		err := d.Validate(t.Context(), tt.spec, nil)
		if (err == nil) != tt.ok || (!tt.ok && instance.CodeOf(err) != instance.CodeInvalid) {
			t.Errorf("Validate(%+v) = %v, want ok = %t", tt.spec, err, tt.ok)
		}
	}
	if len(f.writes) != 0 {
		t.Errorf("Validate wrote: %v", f.writes)
	}
}

func TestUnavailable(t *testing.T) {
	d, err := New("unix:///nonexistent/docker.sock")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.List(t.Context()); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("List() = %v, want unavailable", err)
	}
	if s := d.Status(t.Context()); s.Available || s.Error == "" {
		t.Errorf("Status() = %+v", s)
	}
	if err := d.Watch(t.Context(), func() { t.Error("ready was called") }, nil); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("Watch() = %v, want unavailable", err)
	}
}

func TestNewContainer(t *testing.T) {
	b := newBlueprint()
	err := b.apply(instance.Spec{}, instance.Spec{
		Image: "nginx", VCPU: 0.5, Memory: 1 << 30, Env: map[string]string{"B": "2", "A": "1=1"},
		Ports: []instance.Port{
			{Host: 8080, Container: 80, Protocol: "tcp", HostIP: "127.0.0.1"},
			{Container: 80, Protocol: "tcp"},
		},
		Mounts: []instance.Mount{{Source: "data", Target: "/d"}, {Source: "/srv", Target: "/s", ReadOnly: true}},
	}, surroundings{}, everything)
	if err != nil {
		t.Fatal(err)
	}
	config, host := b.config, b.host
	if !reflect.DeepEqual(config.Env, []string{"A=1=1", "B=2"}) {
		t.Errorf("env = %v", config.Env)
	}
	if host.NanoCPUs != 500_000_000 || host.Memory != 1<<30 || host.RestartPolicy.Name != "unless-stopped" || host.NetworkMode != "bridge" {
		t.Errorf("host = %+v", host)
	}
	want := []network.PortBinding{{HostIP: netip.MustParseAddr("127.0.0.1"), HostPort: "8080"}, {}}
	if got := host.PortBindings[network.MustParsePort("80/tcp")]; !reflect.DeepEqual(got, want) {
		t.Errorf("ports = %+v, want %+v", got, want)
	}
	if host.Mounts[0].Type != "volume" || host.Mounts[1].Type != "bind" || !host.Mounts[1].ReadOnly {
		t.Errorf("mounts = %+v", host.Mounts)
	}
}

func TestPortsMergeIPv4AndIPv6(t *testing.T) {
	got := ports([]container.PortSummary{
		{IP: netip.MustParseAddr("0.0.0.0"), PublicPort: 80, PrivatePort: 80, Type: "tcp"},
		{IP: netip.MustParseAddr("::"), PublicPort: 80, PrivatePort: 80, Type: "tcp"},
		{PrivatePort: 53, Type: "udp"},
	})
	want := []instance.Port{{Container: 53, Protocol: "udp"}, {Host: 80, Container: 80, Protocol: "tcp"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ports() = %+v, want %+v", got, want)
	}
}

func TestLoad(t *testing.T) {
	stats := container.StatsResponse{
		Read:     time.Unix(1000, 0),
		CPUStats: container.CPUStats{CPUUsage: container.CPUUsage{TotalUsage: 2_500_000_000}},
		MemoryStats: container.MemoryStats{
			Usage: 1000, Stats: map[string]uint64{"inactive_file": 400},
		},
		BlkioStats: container.BlkioStats{IoServiceBytesRecursive: []container.BlkioStatEntry{
			{Op: "read", Value: 10}, {Op: "Write", Value: 20}, {Op: "write", Value: 1}, {Op: "Total", Value: 31},
		}},
	}
	load := toLoad(stats)
	if load.CPUSeconds != 2.5 || load.Memory != 600 || load.Time.Unix() != 1000 || load.Disk.In != 21 || load.Disk.Out != 10 {
		t.Errorf("load = %+v, disk = %+v", load, load.Disk)
	}
	if load.Network != nil {
		t.Errorf("the traffic of the host was given to the container: %+v", load.Network)
	}
	stats.Networks = map[string]container.NetworkStats{"eth0": {RxBytes: 1, TxBytes: 2}, "eth1": {RxBytes: 10, TxBytes: 20}}
	if n := toLoad(stats).Network; n.In != 11 || n.Out != 22 {
		t.Errorf("network = %+v", n)
	}
}

// What someone added to a container must survive the changes made in VirtualFleet.
func TestAChangeLeavesTheRest(t *testing.T) {
	before := instance.Spec{
		Image: "nginx:1", Env: map[string]string{"A": "1", "OLD": "x"}, Mounts: []instance.Mount{{Source: "data", Target: "/data"}},
		Capabilities: []string{"NET_ADMIN"}, Devices: []string{"/dev/a"}, Memory: 1 << 30,
	}
	b := newBlueprint()
	if err := b.apply(instance.Spec{}, before, surroundings{}, everything); err != nil {
		t.Fatal(err)
	}
	b.config.Env = append(b.config.Env, "THEIRS=1")
	b.config.Labels = map[string]string{"traefik.enable": "true"}
	b.host.Binds = []string{"/srv:/srv:ro", "/old:/data2"}
	b.host.CapAdd = append(b.host.CapAdd, "SYS_TIME")
	b.host.Sysctls = map[string]string{"net.ipv4.ip_forward": "1"}

	after := before
	after.Image, after.Env, after.Mounts = "nginx:2", map[string]string{"A": "2"}, []instance.Mount{{Source: "new", Target: "/data2"}}
	after.Capabilities, after.Devices, after.Swap = nil, []string{"/dev/b:/dev/c"}, new(int64(0))
	changes := instance.Compare(instance.Container, before, after)
	if err := b.apply(before, after, surroundings{}, func(s ...string) bool { return instance.Touches(changes, s...) }); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.config.Env, []string{"THEIRS=1", "A=2"}) || b.config.Image != "nginx:2" || b.config.Labels["traefik.enable"] == "" {
		t.Errorf("config = %+v", b.config)
	}
	h := b.host
	if len(h.Mounts) != 1 || h.Mounts[0].Source != "new" || !reflect.DeepEqual(h.Binds, []string{"/srv:/srv:ro"}) {
		t.Errorf("mounts = %+v %v", h.Mounts, h.Binds)
	}
	if !reflect.DeepEqual(h.CapAdd, []string{"SYS_TIME"}) || len(h.Devices) != 1 || h.Devices[0].PathInContainer != "/dev/c" ||
		h.Sysctls == nil || h.MemorySwap != 1<<30 {
		t.Errorf("host = %+v", h)
	}
}

func TestSharedNetwork(t *testing.T) {
	b := newBlueprint()
	port, _ := network.PortFrom(80, "tcp")
	b.config.ExposedPorts = network.PortSet{port: struct{}{}} // from the image
	spec := instance.Spec{Image: "jellyfin", ShareNetwork: "vpn", Capabilities: []string{"ALL"}, Health: &instance.HealthCheck{Command: "none"}}
	if err := b.apply(instance.Spec{}, spec, surroundings{holder: "abc"}, everything); err != nil {
		t.Fatal(err)
	}
	if b.host.NetworkMode != "container:abc" || len(b.networks) != 0 || len(b.config.ExposedPorts) != 0 ||
		b.host.CapAdd[0] != "ALL" || b.config.Healthcheck.Test[0] != "NONE" {
		t.Errorf("blueprint = %+v %v", b.host, b.networks)
	}
	own := instance.Spec{Image: "jellyfin", Network: "lan", IP: "10.0.0.9"}
	changes := instance.Compare(instance.Container, spec, own)
	if err := b.apply(spec, own, surroundings{}, func(s ...string) bool { return instance.Touches(changes, s...) }); err != nil {
		t.Fatal(err)
	}
	if e := b.networks["lan"]; b.host.NetworkMode != "lan" || e == nil || e.IPAMConfig.IPv4Address.String() != "10.0.0.9" {
		t.Errorf("blueprint = %+v %+v", b.host, b.networks["lan"])
	}
}

// The next image brings its own defaults: the ones of the last must not stay.
func TestForgetTheImage(t *testing.T) {
	image := imageConfig{}
	image.Env, image.Cmd, image.WorkingDir, image.Labels = []string{"PATH=/bin", "V=1"}, []string{"run"}, "/app", map[string]string{"by": "them", "x": "1"}
	c := container.Config{Env: []string{"PATH=/bin", "V=2"}, Cmd: []string{"run"}, WorkingDir: "/mine", Labels: map[string]string{"by": "them", "x": "2"}}
	forget(&c, image)
	if !reflect.DeepEqual(c.Env, []string{"V=2"}) || c.Cmd != nil || c.WorkingDir != "/mine" || !reflect.DeepEqual(c.Labels, map[string]string{"x": "2"}) {
		t.Errorf("config = %+v", c)
	}
}

func TestVersionsOfAnImage(t *testing.T) {
	digests := []string{"nginx@sha256:0123456789abcdef", "registry.lan:5000/nginx@sha256:aaaaaaaaaaaaaaaa", "nginx@sha256:fedcba9876543210"}
	if got := versionsOf("nginx:1.29", digests); !slices.Equal(got, []string{"0123456789ab", "fedcba987654"}) {
		t.Errorf("versions = %v", got)
	}
	if got := versionsOf("registry.lan:5000/nginx:1.29", digests); !slices.Equal(got, []string{"aaaaaaaaaaaa"}) {
		t.Errorf("versions = %v", got)
	}
}

// A plan of deletion lists all that goes away: Docker deletes the volumes
// without a name with their container.
func TestOwnedVolumes(t *testing.T) {
	d, f := fake(t, `[{"Id":"c1","Names":["/web"],`+mine+`}]`)
	f.inspected = `{"Id":"c1","Config":{"Labels":{"virtualfleet.volumes":"former"}},
		"HostConfig":{"Binds":["chosen:/chosen"],"Mounts":[{"Type":"volume","Source":"former","Target":"/former"},{"Type":"volume","Source":"named","Target":"/named"}]},
		"Mounts":[{"Type":"volume","Name":"former","Destination":"/former"},{"Type":"volume","Name":"named","Destination":"/named"},
			{"Type":"volume","Name":"chosen","Destination":"/chosen"},{"Type":"volume","Name":"nameless","Destination":"/cache"},
			{"Type":"bind","Source":"/srv","Destination":"/srv"}]}`
	got, err := d.Owned(t.Context(), web)
	if err != nil || !slices.Equal(got, []string{"former", "nameless"}) {
		t.Errorf("owned = %v %v", got, err)
	}
}

func TestNetworkInIPv6(t *testing.T) {
	for six, routed := range map[string]bool{"fd00:1::/64": false, "2001:db8:1::/64": true} {
		m := instance.NewManaged(instance.Container, "0b7a6b0e-3f0e-4d5b-9c61-3f1f5f0a0001", "labo", "")
		o, err := networkOptions(m, instance.NetworkSpec{Kind: instance.NAT, Range: "10.84.1.0/24", Range6: six})
		if err != nil || o.EnableIPv6 == nil || !*o.EnableIPv6 || len(o.IPAM.Config) != 2 || o.IPAM.Config[1].Subnet.String() != six {
			t.Errorf("%s: %+v %v", six, o, err)
		}
		if got := o.Options["com.docker.network.bridge.gateway_mode_ipv6"] == "routed"; got != routed {
			t.Errorf("%s: routed = %t", six, got)
		}
	}
}

func TestContainerWithBothAddresses(t *testing.T) {
	b := &blueprint{host: &container.HostConfig{}, config: &container.Config{}, networks: map[string]*network.EndpointSettings{}}
	for spec, want := range map[[2]string]string{{"10.84.1.9", "fd00::9"}: "10.84.1.9 fd00::9", {"", "fd00::9"}: "invalid IP fd00::9"} {
		if err := b.applyNetwork(instance.Spec{}, instance.Spec{Network: "labo", IP: spec[0], IP6: spec[1]}, surroundings{}, func(...string) bool { return true }); err != nil {
			t.Fatal(err)
		}
		c := b.networks["labo"].IPAMConfig
		if got := c.IPv4Address.String() + " " + c.IPv6Address.String(); got != want {
			t.Errorf("addresses = %s, want %s", got, want)
		}
	}
	e := &network.EndpointSettings{IPAddress: netip.MustParseAddr("172.17.0.2"), GlobalIPv6Address: netip.MustParseAddr("fd00::2")}
	if got := addresses(e); !slices.Equal(got, []string{"172.17.0.2", "fd00::2"}) {
		t.Errorf("addresses = %v", got)
	}
}

// Docker says that a container which was in pause fails its check, before the next one.
func TestHealthAfterAPause(t *testing.T) {
	good, bad := []*container.HealthcheckResult{{ExitCode: 1}, {ExitCode: 0}}, []*container.HealthcheckResult{{ExitCode: 0}, {ExitCode: 1}}
	for name, tt := range map[string]struct {
		health container.Health
		want   instance.Health
	}{
		"which was healthy":   {container.Health{Status: container.Unhealthy, Log: good}, instance.Healthy},
		"before any check":    {container.Health{Status: container.Unhealthy}, instance.Starting},
		"which failed before": {container.Health{Status: container.Unhealthy, FailingStreak: 3, Log: bad}, instance.Unhealthy},
		"which starts":        {container.Health{Status: container.Starting, Log: bad}, instance.Starting},
	} {
		var o instance.Observed
		complete(&o, container.InspectResponse{State: &container.State{Running: true, Health: &tt.health}})
		if o.Health != tt.want {
			t.Errorf("%s: %q, want %q", name, o.Health, tt.want)
		}
	}
}
