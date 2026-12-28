//go:build integration

package integration

import (
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

// Two isolated groups on a real Docker: what crosses from one to the other, the
// order of a start, and what the copies of a group find.
func TestDockerIsolatedGroups(t *testing.T) {
	together(t, needs{minutes: 1, range4: true})
	c, _ := serve(t, t.TempDir())
	ctx := t.Context()
	lab, other, copied := unique("lab"), unique("other"), unique("copy")
	db, web, out := lab+"-db", lab+"-web", other+"-out"
	t.Cleanup(func() {
		for _, name := range []string{db, web, out, copied + "-db", copied + "-web"} {
			_ = exec.Command("docker", "rm", "-fv", name).Run()
		}
		for _, group := range []string{lab, other, copied} {
			_ = exec.Command("docker", "network", "rm", "group-"+group).Run()
		}
	})
	yes := true
	for _, name := range []string{lab, other} {
		made, err := c.CreateGroupWithResponse(ctx, apiv1.GroupCreate{Name: name, Isolated: &yes})
		if err != nil || made.JSON201 == nil {
			t.Fatalf("group %s: %v %+v", name, err, made)
		}
	}
	serves := []string{"sh", "-c", "sleep 2; hostname > /tmp/index.html; exec httpd -f -p 80 -h /tmp"}
	ready := &apiv1.ContainerCheck{Command: "wget -q -O /dev/null http://127.0.0.1", Interval: 1}
	waits := []string{"sh", "-c", "trap 'exit 0' TERM; sleep 600 & wait"}
	for _, i := range []apiv1.InstanceCreate{
		{Name: db, Group: lab, Command: serves, HealthCheck: ready},
		{Name: web, Group: lab, Command: waits, After: []string{db}},
		{Name: out, Group: other, Command: waits},
	} {
		i.Type, i.Image, i.StopTimeout = apiv1.TypeContainer, testImage, 1
		created, err := c.CreateInstanceWithResponse(ctx, nil, i)
		if err != nil {
			t.Fatal(err)
		}
		if op := await(t, c, created.JSON202, created.JSONDefault); op.Status != apiv1.OperationSucceeded {
			t.Fatalf("creation of %s = %+v", i.Name, op)
		}
	}
	inspect := func(name, field string) string {
		return strings.TrimSpace(dockerCLI(t, "inspect", "-f", "{{range .NetworkSettings.Networks}}{{."+field+"}}{{end}}", name))
	}
	// fetch asks for a page from inside a container.
	fetch := func(from, address string) (string, error) {
		page, err := exec.CommandContext(ctx, "docker", "exec", from, "wget", "-q", "-T", "3", "-O", "-", "http://"+address).Output()
		return strings.TrimSpace(string(page)), err
	}
	eventually := func(from, address string) string {
		t.Helper()
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
			page, err := fetch(from, address)
			if err == nil {
				return page
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s never reached %s: %v", from, address, err)
			}
		}
	}

	host := eventually(web, db)
	address := inspect(db, "IPAddress")
	if page, err := fetch(out, address); err == nil {
		t.Errorf("a container of another group reaches it: %q", page)
	}

	// An entrypoint is the only way in, and only for whom it names.
	_, port, _ := net.SplitHostPort(freeAddress(t))
	n, _ := strconv.Atoi(port)
	tcp, eighty := apiv1.EntrypointProtocolTcp, 80
	from := []string{other}
	made, err := c.CreateEntrypointWithResponse(ctx, nil, apiv1.EntrypointCreate{
		Name: unique("in"), Entrypoint: apiv1.EntrypointChange{Protocol: &tcp, Port: &n, Target: &db, TargetPort: &eighty, From: &from},
	})
	if err != nil || made.JSON201 == nil {
		t.Fatalf("entrypoint: %v %+v", err, made)
	}
	if page := eventually(out, net.JoinHostPort(inspect(out, "Gateway"), port)); page != host {
		t.Errorf("through the entrypoint: %q instead of %q", page, host)
	}
	if page, err := fetch(web, net.JoinHostPort(inspect(web, "Gateway"), port)); err == nil {
		t.Errorf("a group that the entrypoint does not name gets %q", page)
	}

	act := func(list *apiv1.OperationList, failure *apiv1.Error) {
		t.Helper()
		if list == nil || len(list.Items) != 2 {
			t.Fatalf("operations: %+v %+v", list, failure)
		}
		for _, op := range list.Items {
			if done := await(t, c, &op, nil); done.Status != apiv1.OperationSucceeded {
				t.Fatalf("%s of %s = %+v", done.Action, done.Instance, done)
			}
		}
	}
	stopped, err := c.StopGroupWithResponse(ctx, lab, nil)
	if err != nil {
		t.Fatal(err)
	}
	act(stopped.JSON202, stopped.JSONDefault)

	// The copy is made of stopped instances, and finds its own database.
	copies, err := c.CopyGroupWithResponse(ctx, lab, nil, apiv1.GroupCopy{Name: copied})
	if err != nil {
		t.Fatal(err)
	}
	if copies.JSON202 == nil {
		t.Fatalf("copy: %+v", copies.JSONDefault)
	}
	act(&apiv1.OperationList{Items: copies.JSON202.Operations}, nil)
	if page := eventually(copied+"-web", db); page == host {
		t.Error("the copy reaches the original")
	}

	started, err := c.StartGroupWithResponse(ctx, lab, nil)
	if err != nil {
		t.Fatal(err)
	}
	act(started.JSON202, started.JSONDefault)
	when := func(name string) time.Time {
		at, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(dockerCLI(t, "inspect", "-f", "{{.State.StartedAt}}", name)))
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	if gap := when(web).Sub(when(db)); gap < 2*time.Second {
		t.Errorf("%s started %s after %s, which was not ready", web, gap, db)
	}

	for _, name := range []string{out, db, web, copied + "-db", copied + "-web"} {
		if name == db {
			if gone, err := c.DeleteEntrypointWithResponse(ctx, made.JSON201.Name, nil); err != nil || gone.JSONDefault != nil {
				t.Fatalf("delete the entrypoint: %v %+v", err, gone)
			}
		}
		deleted, err := c.DeleteInstanceWithResponse(ctx, name, nil)
		if err != nil {
			t.Fatal(err)
		}
		if op := await(t, c, deleted.JSON202, deleted.JSONDefault); op.Status != apiv1.OperationSucceeded {
			t.Fatalf("deletion of %s = %+v", name, op)
		}
	}
	for _, name := range []string{lab, other, copied} {
		gone, err := c.DeleteGroupWithResponse(ctx, name)
		if err != nil || gone.JSONDefault != nil {
			t.Errorf("delete the group %s: %v %+v", name, err, gone)
		}
		if left := dockerCLI(t, "network", "ls", "-q", "--filter", fmt.Sprintf("name=^group-%s$", name)); strings.TrimSpace(left) != "" {
			t.Errorf("the network of %s is left behind", name)
		}
	}
}
