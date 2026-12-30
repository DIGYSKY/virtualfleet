//go:build integration

package integration

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// publisher starts an open registry, and returns a name in it with what publishes
// a new image under that name. The node keeps the version that it had.
func publisher(t *testing.T) (string, func(dockerfile string)) {
	t.Helper()
	name := unique("vf-it-registry")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", name).Run() })
	// A port chosen here: Docker Desktop does not reach the ones that it chooses
	// itself from its daemon.
	free, err := net.Listen("tcp", ":0") //nolint:gosec // released at once
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(free.Addr().(*net.TCPAddr).Port)
	if err := free.Close(); err != nil {
		t.Fatal(err)
	}
	dockerCLI(t, "run", "-d", "--name", name, "-p", port+":5000", registryImage)
	host := "localhost:" + port
	image := host + "/team/" + unique("renewed") + ":1"
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "-f", image).Run() })
	dockerCLI(t, "pull", "-q", testImage)
	return image, func(dockerfile string) {
		t.Helper()
		had, _ := exec.Command("docker", "image", "inspect", "-f", "{{.Id}}", image).Output()
		// Built apart, then tagged: a build over a name loses the image that had it,
		// which a download does not.
		other := image + "-next"
		build := exec.Command("docker", "build", "-q", "-t", other, "-")
		build.Stdin = strings.NewReader("FROM " + testImage + "\n" + dockerfile)
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("docker build: %v\n%s", err, out)
		}
		dockerCLI(t, "tag", other, image)
		dockerCLI(t, "rmi", other)
		for try := 0; ; try++ { // the registry may not be listening yet
			out, err := exec.Command("docker", "push", "-q", image).CombinedOutput()
			if err == nil {
				break
			}
			if try == 50 {
				t.Fatalf("docker push: %v\n%s", err, out)
			}
			time.Sleep(200 * time.Millisecond)
		}
		if id := strings.TrimSpace(string(had)); id != "" {
			dockerCLI(t, "tag", id, image)
		}
	}
}

// A new publication of the same tag reaches a container only when it is asked for.
func TestDockerRenewsTheImage(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	d := newDocker(t)
	image, publish := publisher(t)
	publish("ENV VERSION=1")

	name := unique("vf-it")
	m := instance.NewManaged(instance.Container, unique("id"), name, "lab")
	t.Cleanup(func() {
		if err := d.Delete(context.Background(), m, false); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	spec := instance.Spec{
		Image: image, Command: []string{"sleep", "600"}, Env: map[string]string{"A": "1"},
		Mounts: []instance.Mount{{Source: name + "-data", Target: "/data"}},
	}
	if err := errors.Join(d.Create(ctx, m, spec), d.Start(ctx, m)); err != nil {
		t.Fatal(err)
	}
	dockerCLI(t, "exec", name, "sh", "-c", "echo kept > /data/file")
	inside := func() string {
		t.Helper()
		return dockerCLI(t, "exec", name, "sh", "-c", `echo "$VERSION $A $(cat /data/file)"`)
	}
	// local is what the node has under the name, and whether the container runs it.
	local := func() (string, bool) {
		t.Helper()
		list, err := d.StoredImages(ctx)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(list, func(i instance.StoredImage) bool { return i.Name == image })
		if at < 0 {
			t.Fatalf("the node does not list %s", image)
		}
		return list[at].Version, slices.Contains(list[at].UsedBy, name)
	}
	published := func() string {
		t.Helper()
		version, err := d.LatestImage(ctx, image)
		if err != nil {
			t.Fatal(err)
		}
		return version
	}
	had, runs := local()
	if latest := published(); latest != had || !runs {
		t.Fatalf("at first: the node has %s, the registry %s, run = %v", had, latest, runs)
	}

	publish("ENV VERSION=2")
	latest := published()
	if now, runs := local(); now != had || latest == had || !runs {
		t.Fatalf("after a publication: the node has %s, the registry %s, run = %v", now, latest, runs)
	}
	renew := driver.Change{Before: spec, After: spec, Renew: true, Restart: true, Timeout: time.Second, Drain: func(context.Context) {}}
	if err := d.Change(ctx, m, renew); err != nil {
		t.Fatal(err)
	}
	if got := inside(); got != "2 1 kept" {
		t.Errorf("after the update: %q", got)
	}
	if now, runs := local(); now != latest || !runs {
		t.Errorf("after the update: the node has %s, want %s, run = %v", now, latest, runs)
	}

	// An image that has been downloaded, and that the container does not run yet.
	publish("ENV VERSION=3")
	if err := d.FetchImage(ctx, image); err != nil {
		t.Fatal(err)
	}
	if now, runs := local(); now != published() || runs {
		t.Errorf("after a download: the node has %s, run = %v", now, runs)
	}
	if err := d.Change(ctx, m, renew); err != nil {
		t.Fatal(err)
	}
	if got := inside(); got != "3 1 kept" {
		t.Errorf("after the second update: %q", got)
	}

	// A version that does not start leaves the one before.
	publish(`ENTRYPOINT ["false"]`)
	if err := d.Change(ctx, m, renew); err == nil {
		t.Error("a version that stops at once was accepted")
	}
	if got := inside(); got != "3 1 kept" {
		t.Errorf("after a failure: %q", got)
	}
}
