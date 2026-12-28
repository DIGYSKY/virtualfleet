//go:build integration

package integration

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// A new version takes over without a single refused connection, and one that
// does not hold leaves the other in place.
func TestDockerRollout(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
	defer cancel()
	d := newDocker(t)
	name := unique("vf-it")
	m := instance.NewManaged(instance.Container, unique("id"), name, "lab")
	t.Cleanup(func() {
		if err := d.Delete(context.Background(), m, false); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	version := func(script string) instance.Spec {
		return instance.Spec{Image: testImage, Command: []string{"sh", "-c", script}}
	}
	serves := "trap 'exit 0' TERM; sleep 2; httpd -f -p 8080 & wait"
	spec := version("echo one; " + serves)
	if err := d.Create(ctx, m, spec); err != nil {
		t.Fatal(err)
	}
	if err := d.Start(ctx, m); err != nil {
		t.Fatal(err)
	}
	rollout := instance.Rollout{Port: 8080, Wait: 30}
	if err := d.Await(ctx, m, rollout); err != nil {
		t.Fatal(err)
	}
	seen := func() instance.Observed {
		list, err := d.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// As the server does: for an instant, neither version has the name.
		for at := range reconcile.Match([]store.Instance{{ID: m.ID(), Kind: instance.Container, Name: name}}, list) {
			if len(list[at].Addresses) > 0 {
				return list[at]
			}
		}
		t.Fatalf("the instance is lost: %+v", list)
		return instance.Observed{}
	}
	roll := func(after instance.Spec, wait int) error {
		change := modify(spec, after)
		change.Rollout = &instance.Rollout{Port: 8080, Wait: wait}
		return d.Change(ctx, m, change)
	}

	first := seen()
	after := version("echo two; " + serves)
	done := make(chan error, 1)
	go func() { done <- roll(after, 30) }()
	tries, refused := 0, 0
	for ended := false; !ended; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			ended = true
		case <-time.After(50 * time.Millisecond):
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(seen().Addresses[0], "8080"), time.Second)
		tries++
		if err != nil {
			refused++
			continue
		}
		_ = conn.Close()
	}
	if tries < 10 || refused > 0 {
		t.Errorf("%d connections refused out of %d", refused, tries)
	}
	second := seen()
	if second.EngineID == first.EngineID || second.State != instance.Running {
		t.Errorf("after = %+v", second)
	}
	spec = after

	for script, want := range map[string]string{
		"echo no config; exit 3": "with the code 3\nno config",
		"echo idle; sleep 600":   "nothing answers on the port 8080 of the program after 5s\nidle",
	} {
		err := roll(version(script), 5)
		if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", script, err)
		}
		if now := seen(); now.EngineID != second.EngineID || now.State != instance.Running {
			t.Errorf("%s: the version that worked must stay: %+v", script, now)
		}
	}
	if left := dockerCLI(t, "ps", "-aq", "--no-trunc", "--filter", "name="+name); left != second.EngineID {
		t.Errorf("containers left behind: %s", left)
	}

	// Two versions cannot write to the same volume: one stops first.
	after = version("echo three; " + serves)
	after.Mounts = []instance.Mount{{Source: name + "-data", Target: "/data"}}
	if err := roll(after, 30); err != nil {
		t.Fatal(err)
	}
	spec = after
	third := seen()
	after = version("exit 4")
	after.Mounts = spec.Mounts
	if err := roll(after, 5); err == nil || !strings.Contains(err.Error(), "code 4") {
		t.Errorf("with a volume: %v", err)
	}
	if now := seen(); now.EngineID != third.EngineID || now.State != instance.Running {
		t.Errorf("the version that worked must come back: %+v", now)
	}
}
