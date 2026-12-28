//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver/docker"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const testImage = "busybox:1.37"

// dockerCLI is an independent witness: it does not share code with the driver.
func dockerCLI(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func unique(prefix string) string { return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano()) }

// dropGroupNetwork removes the network of an isolated group or project after a test. To
// call before what cleans its instances, as the last one goes first.
func dropGroupNetwork(t *testing.T, group string) {
	t.Helper()
	t.Cleanup(func() {
		_ = exec.Command("docker", "network", "rm", "group-"+group).Run()
		virshFails("net-destroy", "group-"+group)
		virshFails("net-undefine", "group-"+group)
	})
}

func newDocker(t *testing.T) *docker.Driver {
	t.Helper()
	d, err := docker.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func findByName(t *testing.T, list []instance.Observed, name string) *instance.Observed {
	t.Helper()
	i := slices.IndexFunc(list, func(o instance.Observed) bool { return o.Name == name })
	if i < 0 {
		return nil
	}
	return &list[i]
}

func TestDockerContainerLifecycle(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	d := newDocker(t)
	name, volume := unique("vf-it"), unique("vf-it-vol")
	m := instance.NewManaged(instance.Container, unique("id"), name, "lab")
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", name).Run()
		_ = exec.Command("docker", "volume", "rm", volume).Run()
	})

	seen := make(chan string, 100)
	ready := make(chan struct{})
	watchCtx, stopWatch := context.WithCancel(ctx)
	watchDone := make(chan error, 1)
	go func() {
		watchDone <- d.Watch(watchCtx, func() { close(ready) }, func(e instance.Event) {
			if e.Name == name {
				seen <- e.Action
			}
		})
	}()
	select {
	case <-ready:
	case err := <-watchDone:
		t.Fatalf("Watch() = %v", err)
	}

	spec := instance.Spec{
		Image: testImage, VCPU: 0.5, Memory: 64 << 20,
		Command: []string{"sh", "-c", `echo "$HELLO" > /data/index.html; exec httpd -f -p 80 -h /data`},
		Env:     map[string]string{"HELLO": "hello from VirtualFleet"},
		Ports:   []instance.Port{{HostIP: "127.0.0.1", Container: 80, Protocol: "tcp"}},
		Mounts:  []instance.Mount{{Source: volume, Target: "/data"}},
	}
	if err := d.Validate(ctx, spec, nil); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second call must be harmless
		if err := d.Create(ctx, m, spec); err != nil {
			t.Fatal(err)
		}
	}
	other := instance.NewManaged(instance.Container, unique("id"), name, "lab")
	if err := d.Create(ctx, other, spec); instance.CodeOf(err) != instance.CodeNameTaken {
		t.Errorf("creating the same name again = %v, want name_taken", err)
	}
	for range 2 {
		if err := d.Start(ctx, m); err != nil {
			t.Fatal(err)
		}
	}

	list, err := d.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := findByName(t, list, name)
	if got == nil {
		t.Fatal("the container is not listed")
	}
	if got.State != instance.Running || got.VCPU != 0.5 || got.Memory != 64<<20 || got.Marker == nil || *got.Marker != m.Marker() {
		t.Errorf("listed as %+v", got)
	}
	if len(got.Ports) != 1 || got.Ports[0].Host == 0 || got.Ports[0].HostIP != "127.0.0.1" || len(got.Addresses) != 1 {
		t.Fatalf("network = %+v %v", got.Ports, got.Addresses)
	}

	// The environment, the volume and the published port all have to work.
	var body string
	for range 50 {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/", got.Ports[0].Host))
		if err == nil {
			data := make([]byte, 100)
			n, _ := resp.Body.Read(data)
			_ = resp.Body.Close()
			body = strings.TrimSpace(string(data[:n]))
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if body != "hello from VirtualFleet" {
		t.Errorf("the container answered %q", body)
	}

	details, err := d.Describe(ctx, got.EngineID)
	if err != nil {
		t.Fatal(err)
	}
	if details.Restart != "unless-stopped" || details.StartedAt.IsZero() || details.Usage == nil || details.Usage.Memory == 0 ||
		len(details.Mounts) != 1 || details.Mounts[0].Source != volume || details.Networks[0].Network != "bridge" {
		t.Errorf("details = %+v, usage = %+v", details, details.Usage)
	}

	for range 2 {
		if err := d.Stop(ctx, m, time.Second); err != nil {
			t.Fatal(err)
		}
	}
	if s := dockerCLI(t, "inspect", "-f", "{{.State.Status}}", name); s != "exited" {
		t.Errorf("after the stop docker says %q", s)
	}
	if err := d.Delete(ctx, m, true); err != nil {
		t.Fatal(err)
	}
	if v := dockerCLI(t, "volume", "ls", "-q", "-f", "name="+volume); v != volume {
		t.Error("the volume was lost although it had to be kept")
	}
	for range 2 {
		if err := d.Delete(ctx, m, false); err != nil {
			t.Fatal(err)
		}
	}
	if v := dockerCLI(t, "volume", "ls", "-q", "-f", "name="+volume); v != "" {
		t.Error("the volume is still there")
	}

	stopWatch()
	if err := <-watchDone; err != nil {
		t.Errorf("Watch() = %v after a normal stop", err)
	}
	close(seen)
	var actions []string
	for a := range seen {
		actions = append(actions, a)
	}
	for _, want := range []string{"create", "start", "die", "destroy"} {
		if !slices.Contains(actions, want) {
			t.Errorf("events = %v, %q is missing", actions, want)
		}
	}
}

func TestDockerLeavesExternalContainersAlone(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	d := newDocker(t)
	name := unique("vf-it-ext")
	dockerCLI(t, "run", "-d", "--name", name, "--label", "com.docker.compose.project=demo", "-v", name+":/data", testImage, "sleep", "600")
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", name).Run()
		_ = exec.Command("docker", "volume", "rm", name).Run()
	})
	before := dockerCLI(t, "inspect", name)

	list, err := d.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := findByName(t, list, name)
	if got == nil || got.Marker != nil || got.Project != "demo" {
		t.Fatalf("listed as %+v, want an external container of project demo", got)
	}

	// Even an order that names the container must not reach it.
	forged := instance.NewManaged(instance.Container, got.EngineID, name, "default")
	if err := d.Stop(ctx, forged, 0); err == nil {
		t.Error("Stop() succeeded")
	}
	if err := d.Start(ctx, forged); err == nil {
		t.Error("Start() succeeded")
	}
	if err := d.Delete(ctx, forged, false); err != nil {
		t.Errorf("Delete() = %v: nothing carries the marker, so nothing is left to delete", err)
	}
	if err := d.Create(ctx, forged, instance.Spec{Image: testImage}); instance.CodeOf(err) != instance.CodeNameTaken {
		t.Errorf("Create() = %v, want name_taken", err)
	}
	if after := dockerCLI(t, "inspect", name); after != before {
		t.Errorf("the container changed:\n%s\n%s", before, after)
	}

	networks, err := d.Networks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(networks, func(n instance.Network) bool { return n.Name == "bridge" && len(n.Subnets) > 0 }) {
		t.Errorf("networks = %+v", networks)
	}
	volumes, err := d.Volumes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(volumes, func(v instance.Volume) bool { return v.Name == name }) {
		t.Errorf("volumes = %+v, want %s", volumes, name)
	}
}

func TestDockerReportsAnImageThatDoesNotExist(t *testing.T) {
	together(t, needs{})
	d := newDocker(t)
	m := instance.NewManaged(instance.Container, unique("id"), unique("vf-it"), "default")
	err := d.Create(t.Context(), m, instance.Spec{Image: "localhost:1/nope:1"})
	if err == nil {
		t.Fatal("Create() succeeded")
	}
	t.Log(err)
}
