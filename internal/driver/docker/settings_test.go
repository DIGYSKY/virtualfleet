package docker

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// imageDocker answers for one image, which brings two variables.
func imageDocker(t *testing.T) (*Driver, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.52")
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/images/sha256:1/json") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"no such image"}`))
			return
		}
		asked.Add(1)
		_, _ = w.Write([]byte(`{"Id":"sha256:1","Config":{"Env":["PATH=/bin","LANG=C"]}}`))
	}))
	t.Cleanup(srv.Close)
	d, err := New("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d, &asked
}

// made is a container as Docker describes it once VirtualFleet has made it.
func made(t *testing.T, spec instance.Spec) container.InspectResponse {
	t.Helper()
	b := newBlueprint()
	if err := b.apply(instance.Spec{}, spec, surroundings{}, everything); err != nil {
		t.Fatal(err)
	}
	b.config.Env = append([]string{"PATH=/bin", "LANG=C"}, b.config.Env...)
	return container.InspectResponse{
		ID: strings.Repeat("a", 64), Image: "sha256:1", Config: b.config, HostConfig: b.host,
		NetworkSettings: &container.NetworkSettings{Networks: b.networks},
	}
}

var asked = instance.Spec{
	Image: "nginx", Network: "lan", Env: map[string]string{"A": "1"}, CPUSet: "0-1", Pids: 50,
	Ports:  []instance.Port{{Host: 443, Container: 443, Protocol: "tcp"}, {Container: 80, Protocol: "tcp"}},
	Mounts: []instance.Mount{{Source: "z", Target: "/z"}, {Source: "/srv", Target: "/a", ReadOnly: true}},
}

func TestAContainerAsItWasMade(t *testing.T) {
	d, images := imageDocker(t)
	for name, spec := range map[string]instance.Spec{
		"nothing": {Image: "nginx"}, "all": asked, "host": {Image: "nginx", Network: "host", Restart: "on-failure"},
		"shared": {Image: "nginx", ShareNetwork: "vpn"},
	} {
		c := made(t, spec)
		c.Config.Labels = map[string]string{labelVolumes: "f00"}
		c.HostConfig.Binds = append(c.HostConfig.Binds, "f00:/cache") // from the image
		now, err := d.settings(t.Context(), c)
		if err != nil {
			t.Fatal(err)
		}
		if got := instance.Compare(instance.Container, spec, now.Over(instance.Container, spec)); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if n := images.Load(); n != 1 {
		t.Errorf("the image was read %d times", n)
	}
	lost := made(t, asked)
	lost.Image = "sha256:2"
	if now, err := d.settings(t.Context(), lost); err != nil || slices.Contains(now.Read, "env") {
		t.Errorf("without its image: %+v %v", now, err)
	}
}

func TestAnotherNetwork(t *testing.T) {
	c := made(t, asked)
	read := func(want string) {
		t.Helper()
		if name, known := attached(c); !known || name != want {
			t.Errorf("attached = %q %v, want %q", name, known, want)
		}
	}
	read("lan")
	c.NetworkSettings.Networks["a"] = &network.EndpointSettings{} // one more
	read("lan")
	delete(c.NetworkSettings.Networks, "lan")
	read("a")
	delete(c.NetworkSettings.Networks, "a")
	read("none")
	c.HostConfig.NetworkMode = "0123456789abcdef"
	c.NetworkSettings.Networks["lan"] = &network.EndpointSettings{NetworkID: "0123456789abcdef00"}
	read("0123456789abcdef")
	c.NetworkSettings = nil
	if _, known := attached(c); known {
		t.Error("nobody knows its networks")
	}
}

// To restore a container, what someone added must go, but not what its image
// brings, nor what a spec cannot say.
func TestRestoreWhatWasAsked(t *testing.T) {
	d, _ := imageDocker(t)
	altered := asked
	altered.Env = map[string]string{"A": "2", "THEIRS": "x"}
	altered.Mounts = []instance.Mount{{Source: "/etc", Target: "/etc"}}
	altered.Network, altered.Pids = "other", 0
	c := made(t, altered)
	c.HostConfig.Sysctls = map[string]string{"net.ipv4.ip_forward": "1"}
	b, err := d.blueprintOf(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	now, err := d.settings(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.apply(now.Over(instance.Container, asked), asked, surroundings{}, everything); err != nil {
		t.Fatal(err)
	}
	want := newBlueprint()
	if err := want.apply(instance.Spec{}, asked, surroundings{}, everything); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(b.spec())
	expected, _ := json.Marshal(want.spec())
	if string(got) != string(expected) || b.host.Sysctls == nil || !reflect.DeepEqual(slices.Collect(maps.Keys(b.networks)), []string{"lan"}) {
		t.Errorf("restored:\n got %s %v\nwant %s", got, b.networks, expected)
	}
}

// Accepted, a network must stay when another change makes the container again.
func TestKeepTheAcceptedNetwork(t *testing.T) {
	d, _ := imageDocker(t)
	c := made(t, asked)
	c.NetworkSettings.Networks = map[string]*network.EndpointSettings{"other": {}}
	b, err := d.blueprintOf(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if b.host.NetworkMode != "other" || len(b.networks) != 1 {
		t.Errorf("network = %s %v", b.host.NetworkMode, b.networks)
	}
}
