//go:build integration

package integration

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

// Apps deployed from Git on a real Docker. Those of a new project have a network of
// their own: they reach each other and the Internet, and are published, but another
// project does not reach them. A project of before gets there when someone asks.
func TestIsolatedProjects(t *testing.T) {
	alone(t)
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	c, vfctl := commands(ctx, t)
	f := sourcetest.New(t)
	shop, former := unique("shop"), unique("former")
	front, api, other := shop+"-front", shop+"-api", former+"-app"
	t.Cleanup(func() { // in case of a failure
		for _, name := range []string{front, api, other} {
			_ = exec.Command("docker", "rm", "-fv", name).Run()
		}
		for _, name := range []string{shop, former} {
			_ = exec.Command("docker", "network", "rm", "group-"+name).Run()
		}
	})
	const dockerfile = "FROM " + testImage + "\nCOPY . /www\nEXPOSE 8080\nCMD [\"httpd\", \"-f\", \"-p\", \"8080\", \"-h\", \"/www\"]\n"
	deploy := func(app, project string) {
		t.Helper()
		f.Repository(app, map[string]string{"Dockerfile": dockerfile, "index.html": app + " one\n"})
		vfctl("add", "app", app, "project="+project, "repo="+f.URL+"/"+app, "on=manual", "listen=8080", "init=on")
		awaitRelease(ctx, t, c, app, 1)
	}
	if out := vfctl("add", "project", shop); strings.Contains(out, "not isolated") {
		t.Errorf("a new project: %s", out)
	}
	vfctl("add", "project", former, "isolated=off")
	deploy(front, shop)
	deploy(api, shop)
	deploy(other, former)

	network := func(name string) string {
		return strings.TrimSpace(dockerCLI(t, "inspect", "-f", "{{range $n, $_ := .NetworkSettings.Networks}}{{$n}} {{end}}", name))
	}
	address := func(name string) string {
		return strings.TrimSpace(dockerCLI(t, "inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", name))
	}
	fetch := func(from, address string) string {
		page, err := exec.CommandContext(ctx, "docker", "exec", from, "wget", "-q", "-T", "3", "-O", "-", "http://"+address).Output()
		if err != nil {
			return "nothing"
		}
		return strings.TrimSpace(string(page))
	}
	apart := func() {
		t.Helper()
		if got := fetch(front, api+":8080"); got != api+" one" {
			t.Errorf("an app of the same project, by its name: %q", got)
		}
		for from, to := range map[string]string{other: front, front: other} {
			if got := fetch(from, address(to)+":8080"); got != "nothing" {
				t.Errorf("%s reaches %s of another project: %q", from, to, got)
			}
		}
		for _, name := range []string{front, other} {
			if err := exec.CommandContext(ctx, "docker", "exec", name, "nc", "-z", "-w", "5", "1.1.1.1", "443").Run(); err != nil {
				t.Errorf("%s does not reach the Internet: %v", name, err)
			}
		}
	}
	if got := network(front); got != "group-"+shop {
		t.Errorf("networks of %s: %q", front, got)
	}
	if got := network(other); got != "virtualfleet" {
		t.Errorf("networks of %s: %q", other, got)
	}
	apart()

	// A new version takes over behind the entrypoint without a lost request.
	inFront, inOther := freeAddress(t), freeAddress(t)
	vfctl("add", "entrypoint", front, "proto=http", "listen="+inFront, "host=site.test", "target="+front+":8080")
	vfctl("add", "entrypoint", other, "proto=http", "listen="+inOther, "host=site.test", "target="+other+":8080")
	reads(ctx, t, inFront, "/", front+" one")
	reads(ctx, t, inOther, "/", other+" one")
	stop, lost := make(chan struct{}), make(chan []string, 1)
	go func() {
		visitor := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		var failures []string
		for {
			select {
			case <-stop:
				lost <- failures
				return
			case <-time.After(20 * time.Millisecond):
			}
			req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+inFront, http.NoBody)
			req.Host = "site.test"
			resp, err := visitor.Do(req)
			if err != nil {
				failures = append(failures, time.Now().Format("05.000 ")+err.Error())
				continue
			}
			body, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil || resp.StatusCode != http.StatusOK {
				failures = append(failures, fmt.Sprintf("%s %s %q %v", time.Now().Format("05.000"), resp.Status, body, err))
			}
		}
	}()
	f.Commit(front, "second", map[string]string{"index.html": front + " two\n"})
	vfctl("deploy", front)
	awaitRelease(ctx, t, c, front, 2)
	reads(ctx, t, inFront, "/", front+" two")
	close(stop)
	if failures := <-lost; len(failures) > 0 {
		t.Errorf("%d requests were lost during the new version: %s", len(failures), strings.Join(failures, "\n"))
	}
	if got := network(front); got != "group-"+shop {
		t.Errorf("networks of the second version: %q", got)
	}

	// The project of before moves, with its app, once someone agrees to the stop.
	path := func(restart bool) *apiv1.ChangeGroupParams { return &apiv1.ChangeGroupParams{Restart: restart} }
	refused, err := c.ChangeGroupWithResponse(ctx, former, path(false), apiv1.GroupChange{Isolated: new(true)})
	if err != nil || refused.JSON202 != nil || network(other) != "virtualfleet" {
		t.Fatalf("moved without an agreement: %v %s", err, refused.Body)
	}
	vfctl("set", "group", former, "isolated=on", "--restart", "--yes")
	if got := network(other); got != "group-"+former {
		t.Errorf("networks of %s once isolated: %q", other, got)
	}
	apart()
	reads(ctx, t, inOther, "/", other+" one")
	f.Commit(other, "second", map[string]string{"index.html": other + " two\n"})
	vfctl("deploy", other)
	awaitRelease(ctx, t, c, other, 2)
	reads(ctx, t, inOther, "/", other+" two")
	if got := network(other); got != "group-"+former {
		t.Errorf("networks of its next version: %q", got)
	}

	// Nothing stays of them, not even the network.
	for _, name := range []string{front, other} {
		vfctl("delete", "entrypoint", name, "--yes")
	}
	for _, name := range []string{front, api, other} {
		vfctl("delete", "app", name, "--yes")
	}
	for _, name := range []string{shop, former} {
		vfctl("delete", "project", name, "--yes")
		if left := strings.TrimSpace(dockerCLI(t, "network", "ls", "-q", "--filter", "name=^group-"+name+"$")); left != "" {
			t.Errorf("the network of %s is left behind", name)
		}
		if gone, err := c.GetGroupWithResponse(ctx, name); err != nil || gone.JSON200 != nil {
			t.Errorf("the group of %s is left behind: %v", name, err)
		}
	}
}
