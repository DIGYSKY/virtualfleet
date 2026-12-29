//go:build integration

package integration

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

// Someone restarts, with Docker, the container that holds the network of others.
func TestContainersGetTheirNetworkBack(t *testing.T) {
	together(t, needs{})
	ctx := t.Context()
	holder, running, asleep, failed := unique("vf-it-vpn"), unique("vf-it-media"), unique("vf-it-asleep"), unique("vf-it-failed")
	names := []string{holder, running, asleep, failed}
	t.Cleanup(func() { _ = exec.Command("docker", append([]string{"rm", "-f"}, names...)...).Run() })
	c, _ := serve(t, t.TempDir())
	for _, name := range names {
		body := apiv1.InstanceCreate{Name: name, Type: apiv1.TypeContainer, Image: testImage, Command: []string{"sleep", "600"}, StopTimeout: 1}
		if name != holder {
			body.ShareNetwork = holder
		}
		made, err := c.CreateInstanceWithResponse(ctx, nil, body)
		if err != nil {
			t.Fatal(err)
		}
		if op := await(t, c, made.JSON202, made.JSONDefault); op.Status != "succeeded" {
			t.Fatalf("create %s: %+v", name, op)
		}
	}
	state := func(name string) string { return dockerCLI(t, "inspect", "-f", "{{.State.Status}}", name) }
	connected := func(name string) bool {
		out, err := exec.Command("docker", "exec", name, "ip", "-o", "addr").Output()
		return err == nil && strings.Contains(string(out), "eth0")
	}
	eventually := func(what string, check func() bool) {
		t.Helper()
		for range 160 {
			if check() {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatalf("never happened: %s", what)
	}

	dockerCLI(t, "stop", asleep, failed, holder)
	if out, err := exec.Command("docker", "start", failed).CombinedOutput(); err == nil {
		t.Fatalf("it started without its network: %s", out)
	}
	if connected(running) {
		t.Fatal("it still has the network of a container that stopped")
	}
	dockerCLI(t, "start", holder)
	eventually("the one that ran has its network back", func() bool { return connected(running) })
	eventually("the one that could not start runs", func() bool { return state(failed) == "running" && connected(failed) })

	before := dockerCLI(t, "inspect", "-f", "{{.State.StartedAt}}", running)
	dockerCLI(t, "restart", holder)
	eventually("it follows again", func() bool { return connected(running) && connected(failed) })
	if after := dockerCLI(t, "inspect", "-f", "{{.State.StartedAt}}", running); after == before {
		t.Error("it did not restart")
	}
	time.Sleep(3 * time.Second)
	once := dockerCLI(t, "inspect", "-f", "{{.State.StartedAt}}", running)
	time.Sleep(5 * time.Second)
	if now := dockerCLI(t, "inspect", "-f", "{{.State.StartedAt}}", running); now != once {
		t.Error("it restarts again and again")
	}
	if got := state(asleep); got != "exited" {
		t.Errorf("the one that was stopped is %s", got)
	}
}
