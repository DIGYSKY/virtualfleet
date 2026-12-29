//go:build integration

package integration

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// adopt starts an adoption and follows it until it ends or stops on a failure.
func adopt(t *testing.T, c *client.Client, body apiv1.AdoptionCreate) apiv1.Adoption {
	t.Helper()
	started, err := c.AdoptInstancesWithResponse(t.Context(), body)
	if err != nil || started.JSON202 == nil {
		t.Fatalf("adopt: %v %+v", err, started)
	}
	return followAdoption(t, c, started.JSON202.Id)
}

func followAdoption(t *testing.T, c *client.Client, id string) apiv1.Adoption {
	t.Helper()
	for range 480 {
		got, err := c.GetAdoptionWithResponse(t.Context(), id)
		if err != nil || got.JSON200 == nil {
			t.Fatalf("follow the adoption: %v", err)
		}
		if got.JSON200.Status != "running" {
			return *got.JSON200
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("the adoption never ended")
	return apiv1.Adoption{}
}

// Two containers of a Compose project, one behind the network of the other: they
// come back identical, with their data. When a copy fails, everything is put back.
func TestAdoptContainers(t *testing.T) {
	together(t, needs{})
	ctx := t.Context()
	holder, sharer, once := unique("vf-it-vpn"), unique("vf-it-media"), unique("vf-it-once")
	project := "--label=com.docker.compose.project=" + holder
	t.Cleanup(func() {
		for _, name := range []string{sharer, holder, once} {
			_ = exec.Command("docker", "rm", "-f", name, name+"-vf-old").Run()
			_ = exec.Command("docker", "volume", "rm", name).Run()
			_ = exec.Command("docker", "image", "rm", name).Run()
		}
	})
	dockerCLI(t, "run", "-d", "--stop-timeout", "1", "--name", holder, project, "--cap-add", "NET_ADMIN", "--env", "TOKEN=abc", "--restart", "unless-stopped",
		testImage, "sleep", "600")
	// An image that exposes a port, which Docker refuses next to such a network.
	dockerCLI(t, "commit", "--change", "EXPOSE 8080", holder, sharer)
	dockerCLI(t, "run", "-d", "--stop-timeout", "1", "--name", sharer, project, "--network", "container:"+holder, "--log-driver", "local", "-v", sharer+":/data",
		sharer, "sh", "-c", "date +%N > /data/start; exec sleep 600")
	// The second start of this one fails.
	dockerCLI(t, "run", "-d", "--stop-timeout", "1", "--name", once, "-v", once+":/data", testImage,
		"sh", "-c", "[ -e /data/seen ] && exit 1; touch /data/seen; exec sleep 600")
	former := dockerCLI(t, "inspect", "-f", "{{.Id}}", once)
	dockerCLI(t, "exec", sharer, "sh", "-c", "echo kept > /data/file")

	c, _ := serve(t, t.TempDir())
	choice := func(name string) apiv1.AdoptionChoice {
		return apiv1.AdoptionChoice{Name: name, Type: apiv1.TypeContainer}
	}
	alone, err := c.CheckAdoptionWithResponse(ctx, apiv1.AdoptionCreate{Instances: []apiv1.AdoptionChoice{choice(sharer)}})
	if err != nil || alone.JSON200 == nil {
		t.Fatalf("plan: %v %+v", err, alone)
	}
	if p := alone.JSON200.Problems; len(p) != 1 || p[0].Code != "needs_holder" || p[0].Other != holder {
		t.Errorf("without the container that holds its network: %+v", p)
	}

	if made, err := c.CreateGroupWithResponse(ctx, apiv1.GroupCreate{Name: "maison"}); err != nil || made.JSON201 == nil {
		t.Fatalf("group: %v %+v", err, made)
	}
	both := apiv1.AdoptionCreate{Instances: []apiv1.AdoptionChoice{choice(sharer), choice(holder)}, Group: "maison"}
	refused, err := c.AdoptInstancesWithResponse(ctx, both)
	if err != nil || refused.JSON202 != nil {
		t.Fatalf("adopted without an agreement to stop: %v %+v", err, refused)
	}
	both.Restart = true
	if a := adopt(t, c, both); a.Status != "done" {
		t.Fatalf("adoption = %+v", a)
	}
	if got := dockerCLI(t, "inspect", "-f", "{{.HostConfig.CapAdd}} {{.HostConfig.RestartPolicy.Name}} {{.Config.Env}}", holder); !strings.Contains(got, "NET_ADMIN") ||
		!strings.Contains(got, "unless-stopped") || !strings.Contains(got, "TOKEN=abc") {
		t.Errorf("the copy lost settings: %s", got)
	}
	if got, want := dockerCLI(t, "inspect", "-f", "{{.HostConfig.NetworkMode}}", sharer), "container:"+dockerCLI(t, "inspect", "-f", "{{.Id}}", holder); got != want {
		t.Errorf("network of the second one = %s, want %s", got, want)
	}
	if got := dockerCLI(t, "exec", sharer, "cat", "/data/file"); got != "kept" {
		t.Errorf("its volume holds %q", got)
	}
	if out, err := exec.Command("docker", "inspect", holder+"-vf-old").CombinedOutput(); err == nil {
		t.Errorf("the former container is still there: %s", out)
	}
	got, err := c.GetInstanceWithResponse(ctx, sharer, nil)
	if err != nil || got.JSON200 == nil || got.JSON200.Ownership != apiv1.OwnershipManaged || got.JSON200.Group != "maison" || got.JSON200.Drift != "" {
		t.Errorf("adopted as %+v (%v)", got.JSON200, err)
	}

	// The second one follows when the first is replaced, and keeps what VirtualFleet
	// cannot express.
	changed, err := c.ChangeInstanceWithResponse(ctx, holder, &apiv1.ChangeInstanceParams{Restart: true}, apiv1.InstanceChange{Env: map[string]string{"TOKEN": "def"}})
	if err != nil {
		t.Fatal(err)
	}
	await(t, c, changed.JSON202, changed.JSONDefault)
	want := "container:" + dockerCLI(t, "inspect", "-f", "{{.Id}}", holder) + " local running"
	var network string
	for range 240 { // its own operation comes after, and removes it for a moment
		out, _ := exec.Command("docker", "inspect", "-f", "{{.HostConfig.NetworkMode}} {{.HostConfig.LogConfig.Type}} {{.State.Status}}", sharer).Output()
		if network = strings.TrimSpace(string(out)); network == want {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if network != want {
		t.Errorf("after a change of the first one, the second one has %s, want %s", network, want)
	}

	keepsAll(t, c, sharer)

	broken := adopt(t, c, apiv1.AdoptionCreate{Instances: []apiv1.AdoptionChoice{choice(once)}, Restart: true})
	if broken.Status != "paused" || !broken.CanUndo || broken.Items[0].Failure == "" {
		t.Fatalf("adoption of a container that cannot start again = %+v", broken)
	}
	undone, err := c.UndoAdoptionWithResponse(ctx, broken.Id)
	if err != nil || undone.JSON202 == nil {
		t.Fatalf("undo: %v %+v", err, undone)
	}
	if a := followAdoption(t, c, broken.Id); a.Status != "undone" {
		t.Fatalf("undone = %+v", a)
	}
	if id := dockerCLI(t, "inspect", "-f", "{{.Id}}", once); id != former {
		t.Errorf("the former container did not come back: %s, want %s", id, former)
	}
}

// A program that is slow to work again, such as a VPN whose first server does not
// answer: Docker calls it unhealthy, then healthy.
func TestAdoptAContainerThatRecovers(t *testing.T) {
	together(t, needs{})
	slow := unique("vf-it-slow")
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", slow, slow+"-vf-old").Run()
		_ = exec.Command("docker", "volume", "rm", slow).Run()
	})
	dockerCLI(t, "run", "-d", "--stop-timeout", "1", "--name", slow, "-v", slow+":/data",
		"--health-cmd", "test -e /tmp/ready", "--health-interval", "1s", "--health-retries", "1", testImage,
		"sh", "-c", "[ -e /data/seen ] && sleep 8; touch /data/seen /tmp/ready; exec sleep 600")
	health := func() string { return dockerCLI(t, "inspect", "-f", "{{.State.Health.Status}}", slow) }
	for range 120 {
		if health() == "healthy" {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	c, _ := serve(t, t.TempDir())
	a := adopt(t, c, apiv1.AdoptionCreate{Instances: []apiv1.AdoptionChoice{{Name: slow, Type: apiv1.TypeContainer}}, Restart: true})
	if a.Status != "done" || health() != "healthy" {
		t.Errorf("adoption = %+v, and it is %s", a, health())
	}
}

// A VM is taken over as it is: same UUID, same definition, and no stop.
func TestAdoptVM(t *testing.T) {
	together(t, needs{})
	ctx := t.Context()
	name := externalDomain(t)
	virsh(t, "", "start", name)
	uuid, run := strings.TrimSpace(virsh(t, "", "domuuid", name)), strings.TrimSpace(virsh(t, "", "domid", name))

	c, _ := serve(t, t.TempDir())
	body := apiv1.AdoptionCreate{Instances: []apiv1.AdoptionChoice{{Name: name, Type: apiv1.TypeVM}}}
	plan, err := c.CheckAdoptionWithResponse(ctx, body)
	if err != nil || plan.JSON200 == nil || plan.JSON200.Pause != 0 || len(plan.JSON200.Problems) != 0 {
		t.Fatalf("plan: %v %+v", err, plan)
	}
	if a := adopt(t, c, body); a.Status != "done" {
		t.Fatalf("adoption = %+v", a)
	}
	if now := strings.TrimSpace(virsh(t, "", "domid", name)); now != run {
		t.Errorf("the VM restarted: domain %s, then %s", run, now)
	}
	if now := strings.TrimSpace(virsh(t, "", "domuuid", name)); now != uuid {
		t.Errorf("UUID %s, then %s", uuid, now)
	}
	if xml := virsh(t, "", "dumpxml", "--inactive", name); !strings.Contains(xml, fmt.Sprintf("<name>%s</name>", name)) || !strings.Contains(xml, "virtualfleet") {
		t.Errorf("no marker in the definition:\n%s", xml)
	}
	got, err := c.GetInstanceWithResponse(ctx, name, nil)
	if err != nil || got.JSON200 == nil || got.JSON200.Ownership != apiv1.OwnershipManaged {
		t.Errorf("adopted as %+v (%v)", got.JSON200, err)
	}
	keepsAll(t, c, name)
}

// keepsAll checks the plan of a deletion: nothing that was there before goes away.
func keepsAll(t *testing.T, c *client.Client, name string) {
	t.Helper()
	resp, err := c.DeleteInstanceWithResponse(t.Context(), name, &apiv1.DeleteInstanceParams{DryRun: true})
	if err != nil || resp.JSON200 == nil || len(resp.JSON200.Volumes) != 0 {
		t.Errorf("the deletion of %s: %v %s", name, err, resp.Body)
	}
}
