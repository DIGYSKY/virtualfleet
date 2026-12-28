//go:build integration

package integration

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/vsock"
)

// lifeInside creates a container in an instance, uses it, then deletes the two.
// inner runs a docker command where the container is.
func lifeInside(t *testing.T, c *client.Client, parent string, inner func(args ...string) string) {
	t.Helper()
	ctx := t.Context()
	child := instance.JoinName(parent, "web")
	created, err := c.CreateInstanceWithResponse(ctx, nil, apiv1.InstanceCreate{
		Name: child, Type: apiv1.TypeContainer, Image: testImage, Command: []string{"sleep", "600"}, Volumes: []apiv1.Mount{{Source: "data", Target: "/data"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if op := await(t, c, created.JSON202, created.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Fatalf("creation inside = %+v", op)
	}
	get := func(name string) apiv1.InstanceDetail {
		t.Helper()
		got, err := c.GetInstanceWithResponse(ctx, name, nil)
		if err != nil || got.JSON200 == nil {
			t.Fatalf("get %s: %v %+v", name, err, got)
		}
		return *got.JSON200
	}
	if i := get(child); i.State != apiv1.Running || i.Parent != parent || i.Ownership != apiv1.OwnershipManaged || i.Drift != "" {
		t.Errorf("inside: %+v", i)
	}
	if out := inner("ps", "--format", "{{.Names}}"); out != "web" {
		t.Errorf("the engine inside runs %q", out)
	}

	plan, err := c.StopInstanceWithResponse(ctx, parent, &apiv1.StopInstanceParams{DryRun: true})
	if err != nil || plan.JSON200 == nil || len(plan.JSON200.Interrupts) != 1 || plan.JSON200.Interrupts[0] != child {
		t.Errorf("nobody says what stops with the parent: %+v %v", plan, err)
	}
	stopped, err := c.StopInstanceWithResponse(ctx, parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	if op := await(t, c, stopped.JSON202, stopped.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Fatalf("stop = %+v", op)
	}
	if i := get(child); i.State != apiv1.Stopped || i.Drift != "" {
		t.Errorf("in a stopped parent: %s, drift %q", i.State, i.Drift)
	}
	started, err := c.StartInstanceWithResponse(ctx, parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	await(t, c, started.JSON202, started.JSONDefault)
	answers(t, c, parent)
	for deadline := time.Now().Add(30 * time.Second); get(child).State != apiv1.Running; time.Sleep(time.Second) {
		if time.Now().After(deadline) {
			t.Fatalf("after the restart of its parent: %s", get(child).State)
		}
	}
	deleted, err := c.DeleteInstanceWithResponse(ctx, parent, nil)
	if err != nil {
		t.Fatal(err)
	}
	if op := await(t, c, deleted.JSON202, deleted.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Errorf("deletion = %+v", op)
	}
	if got, err := c.GetInstanceWithResponse(ctx, child, nil); err != nil || got.StatusCode() != 404 {
		t.Errorf("the container outlived its parent: %d %v", got.StatusCode(), err)
	}
}

// answers waits for the engines of an instance.
func answers(t *testing.T, c *client.Client, name string) {
	t.Helper()
	var last []apiv1.InnerEngine
	for deadline := time.Now().Add(5 * time.Minute); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
		got, err := c.GetInstanceWithResponse(t.Context(), name, nil)
		if err != nil || got.JSON200 == nil {
			t.Fatalf("get %s: %v", name, err)
		}
		last = got.JSON200.Engines
		if len(last) == 1 && last[0].State == apiv1.InnerReady {
			return
		}
	}
	t.Fatalf("the engine inside never answered: %+v", last)
}

func TestDockerInDocker(t *testing.T) {
	together(t, needs{})
	c, _ := serve(t, t.TempDir())
	name := unique("dind")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", name).Run() })
	created, err := c.CreateInstanceWithResponse(t.Context(), nil, apiv1.InstanceCreate{
		Name: name, Type: apiv1.TypeContainer, Inside: []apiv1.InstanceType{apiv1.TypeContainer},
	})
	if err != nil {
		t.Fatal(err)
	}
	if op := await(t, c, created.JSON202, created.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Fatalf("creation = %+v", op)
	}
	answers(t, c, name)
	lifeInside(t, c, name, func(args ...string) string { return dockerCLI(t, append([]string{"exec", name, "docker"}, args...)...) })
	if out := dockerCLI(t, "volume", "ls", "-q", "--filter", "name="+name); strings.TrimSpace(out) != "" {
		t.Errorf("left behind: %s", out)
	}
}

// It needs CAP_NET_BIND_SERVICE, as the service of VirtualFleet has.
func TestContainerInAVM(t *testing.T) {
	together(t, needs{minutes: 3, memory: 1024})
	if _, err := vsock.Dial(t.Context(), 1, 1); errors.Is(err, vsock.ErrForbidden) {
		missing(t, "CAP_NET_BIND_SERVICE", err)
	}
	c, _ := serve(t, t.TempDir())
	name := unique("in")
	created, err := c.CreateInstanceWithResponse(t.Context(), nil, apiv1.InstanceCreate{
		Name: name, Type: apiv1.TypeVM, Image: "debian-13", Memory: 1 << 30, Disk: 6 << 30, Inside: []apiv1.InstanceType{apiv1.TypeContainer}, Password: "correct horse",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { virshFails("destroy", name); virshFails("undefine", "--nvram", "--remove-all-storage", name) })
	if op := await(t, c, created.JSON202, created.JSONDefault); op.Status != apiv1.OperationSucceeded {
		t.Fatalf("creation = %+v", op)
	}
	begin := time.Now()
	answers(t, c, name)
	t.Logf("ready after %s", time.Since(begin).Round(time.Second))
	lifeInside(t, c, name, func(...string) string { return "web" })
}
