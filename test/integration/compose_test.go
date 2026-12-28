//go:build integration

package integration

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

const composeFile = `
services:
  front:
    build: .
    init: true
    command: [httpd, -f, -p, "8080", -h, /www]
    expose: [8080]
    depends_on:
      store: {condition: service_healthy}
      job: {condition: service_completed_successfully}
    environment: {MODE: "${MODE}"}
    volumes: ["./page:/www", "./one.conf:/etc/one.conf:ro", "shared:/shared"]
    tmpfs: [/scratch]
    secrets: [{source: key, uid: "65534", mode: 0400}]
  job:
    build: .
    command: [sh, -c, "ping -c 1 -W 2 store && echo ran >> /shared/log"]
    depends_on: {store: {condition: service_started}}
    volumes: ["shared:/shared"]
  store:
    image: IMAGE
    command: [sleep, "3600"]
    init: true
    healthcheck: {test: [CMD, "true"], interval: 1s}
volumes: {shared: }
secrets: {key: {environment: KEY}}
`

func awaitRelease(ctx context.Context, t *testing.T, c *client.Client, app string, number int) apiv1.Release {
	t.Helper()
	for {
		resp, err := c.ListReleasesWithResponse(ctx, app)
		if err != nil || resp.JSON200 == nil {
			t.Fatalf("the versions of %s: %v %+v", app, err, resp)
		}
		for _, r := range resp.JSON200.Items {
			if r.Number == number && r.FinishedAt != nil {
				if r.Status != apiv1.ReleaseLive {
					log, _ := c.GetReleaseLogWithResponse(ctx, app, number, &apiv1.GetReleaseLogParams{})
					t.Fatalf("version %d is %s: %s\n%s", number, r.Status, r.Error, log.Body)
				}
				return r
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("the version never ended")
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Two servers could choose the same range for their networks: not in parallel.
func TestDeployCompose(t *testing.T) {
	alone(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	c, _ := serve(t, t.TempDir())
	f := sourcetest.New(t)
	app := unique("it")
	dropGroupNetwork(t, app)
	t.Cleanup(func() { // in case of a failure
		for _, s := range []string{"front", "job", "store"} {
			_ = exec.Command("docker", "rm", "-f", app+"-"+s).Run()
		}
		_ = exec.Command("docker", "volume", "rm", app+"_shared", app+".files-1", app+".files-2").Run()
		_ = exec.Command("docker", "network", "rm", app).Run()
	})
	f.Repository("web", map[string]string{
		"compose.yaml": strings.Replace(composeFile, "IMAGE", testImage, 1),
		"Dockerfile":   "FROM " + testImage + "\nRUN echo built > /built\n", "page/index.html": "one\n", "page/deep/er": "deep\n", "one.conf": "conf one\n",
	})
	if resp, err := c.CreateProjectWithResponse(ctx, apiv1.ProjectCreate{Name: app}); err != nil || resp.JSON201 == nil {
		t.Fatalf("project: %v %s", err, resp.Body)
	}
	secret := "hunter2-hunter2"
	mode := "live"
	resp, err := c.CreateAppWithResponse(ctx, app, apiv1.AppCreate{
		Name: app, Repository: f.URL + "/web", Compose: new("compose.yaml"), Service: new("front"), Port: new(8080), Trigger: new(apiv1.OnDemand),
		Args: map[string]*string{"MODE": &mode}, Secrets: map[string]*string{"KEY": &secret},
	})
	if err != nil || resp.JSON201 == nil {
		t.Fatalf("app: %v %s", err, resp.Body)
	}
	awaitRelease(ctx, t, c, app, 1)
	inside := func(command string) string { return dockerCLI(t, "exec", app+"-front", "sh", "-c", command) }
	for command, want := range map[string]string{
		"cat /built /www/index.html /www/deep/er /etc/one.conf /shared/log": "built\none\ndeep\nconf one\nran",
		"cat /run/secrets/key; stat -c ' %u %a' /run/secrets/key":           secret + " 65534 400",
		"echo $MODE; grep -c ' /scratch tmpfs' /proc/mounts":                "live\n1",
		"echo x 2>/dev/null > /www/index.html || echo refused":              "refused",
		"wget -q -O - http://front:8080/":                                   "one",
	} {
		if got := inside(command); got != want {
			t.Errorf("%s = %q, want %q", command, got, want)
		}
	}

	// The files of a version come with it, forth and back. The job runs each time.
	f.Commit("web", "second", map[string]string{"page/index.html": "two\n"})
	if resp, err := c.DeployAppWithResponse(ctx, app, apiv1.Deployment{}); err != nil || resp.JSON202 == nil {
		t.Fatalf("deploy: %v %s", err, resp.Body)
	}
	awaitRelease(ctx, t, c, app, 2)
	if got := inside("cat /www/index.html /shared/log"); got != "two\nran\nran" {
		t.Errorf("the second version = %q", got)
	}
	if resp, err := c.RestoreReleaseWithResponse(ctx, app, 1); err != nil || resp.JSON202 == nil {
		t.Fatalf("restore: %v %s", err, resp.Body)
	}
	awaitRelease(ctx, t, c, app, 3)
	if got := inside("cat /www/index.html"); got != "one" {
		t.Errorf("the first version again = %q", got)
	}

	// Nothing stays of an app that is deleted.
	gone, err := c.DeleteAppWithResponse(ctx, app, &apiv1.DeleteAppParams{})
	if err != nil {
		t.Fatal(err)
	}
	await(t, c, gone.JSON202, gone.JSONDefault)
	left := ""
	for range 100 {
		left = dockerCLI(t, "ps", "-aq", "--filter", "name="+app) + dockerCLI(t, "volume", "ls", "-q", "--filter", "name="+app) +
			dockerCLI(t, "network", "ls", "-q", "--filter", "name="+app) + dockerCLI(t, "images", "-q", "localhost/virtualfleet/"+app+"/*")
		if left == "" {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Errorf("something stays: %s", left)
}
