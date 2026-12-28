//go:build integration

package integration

import (
	"context"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

// A secret of a group on a real Docker: a container and an app of the project have its
// value. After a change, they keep the earlier one until they are relaunched.
func TestSharedSecrets(t *testing.T) {
	alone(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	c, vfctl := commands(ctx, t)
	f := sourcetest.New(t)
	shop := unique("shop")
	db, web := shop+"-db", shop+"-web"
	t.Cleanup(func() { // in case of a failure
		_ = exec.Command("docker", "rm", "-fv", db, web).Run()
		_ = exec.Command("docker", "network", "rm", "group-"+shop).Run()
	})
	has := func(name, variable string) string {
		t.Helper()
		for line := range strings.Lines(dockerCLI(t, "inspect", "-f", "{{range .Config.Env}}{{println .}}{{end}}", name)) {
			if value, ok := strings.CutPrefix(strings.TrimSpace(line), variable+"="); ok {
				return value
			}
		}
		return "nothing"
	}
	container := func(name string) string {
		return strings.TrimSpace(dockerCLI(t, "inspect", "-f", "{{.Id}}", name))
	}
	built := func() string { return strings.TrimSpace(dockerCLI(t, "exec", web, "cat", "/token")) }
	value := func() string {
		t.Helper()
		read, err := c.ReadSecretWithResponse(ctx, shop, "db-password")
		if err != nil || read.JSON200 == nil {
			t.Fatalf("the value: %v %s", err, read.Body)
		}
		return read.JSON200.Value
	}
	late := func() (names []string) {
		t.Helper()
		read, err := c.GetSecretWithResponse(ctx, shop, "db-password")
		if err != nil || read.JSON200 == nil {
			t.Fatalf("the secret: %v %s", err, read.Body)
		}
		for _, u := range read.JSON200.Uses {
			if u.Stale {
				names = append(names, u.Instance+u.App)
			}
		}
		slices.Sort(names)
		return names
	}

	vfctl("add", "project", shop)
	vfctl("add", "secret", shop+"/db-password", "generate=24")
	first := value()
	if len(first) != 24 {
		t.Errorf("the generated value has %d characters", len(first))
	}
	vfctl("add", "ctr", db, "image="+testImage, "group="+shop, "init=on", "env.MODE=test", "env-secret.PASSWORD=db-password", "--", "sleep", "3600")
	f.Repository(web, map[string]string{
		"Dockerfile": "FROM " + testImage + "\nRUN --mount=type=secret,id=token cp /run/secrets/token /token\nCMD [\"httpd\", \"-f\", \"-p\", \"8080\", \"-h\", \"/etc\"]\n",
	})
	vfctl("add", "app", web, "project="+shop, "repo="+f.URL+"/"+web, "on=manual", "listen=8080", "init=on", "env-secret.DB_PASSWORD=db-password", "shared-secret.token=db-password")
	awaitRelease(ctx, t, c, web, 1)
	if a, b := has(db, "PASSWORD"), has(web, "DB_PASSWORD"); a != first || b != first || built() != first {
		t.Fatalf("the containers have %q and %q instead of %q, and the image %q", a, b, first, built())
	}
	if out := vfctl("status", db) + vfctl("status", "app", web) + vfctl("status", "secret", shop+"/db-password"); strings.Contains(out, first) {
		t.Errorf("a command shows the value:\n%s", out)
	}

	// The app has it twice: its container, and the build of its image.
	// A change stops nothing, not even with another change of the container.
	vfctl("set", "secret", shop+"/db-password", "generate=32")
	second, before := value(), container(db)
	if second == first {
		t.Error("the value did not change")
	}
	if got := late(); !slices.Equal(got, []string{db, web, web}) {
		t.Errorf("those with an earlier value: %q", got)
	}
	vfctl("set", db, "desc=Base")
	if container(db) != before || has(db, "PASSWORD") != first {
		t.Error("the container did not stay as it was")
	}
	refused, err := c.RelaunchSecretWithResponse(ctx, shop, "db-password", &apiv1.RelaunchSecretParams{}, apiv1.RelaunchSecretJSONRequestBody{})
	if err != nil || refused.JSON202 != nil || container(db) != before {
		t.Fatalf("relaunched without an agreement: %v %s", err, refused.Body)
	}

	vfctl("relaunch", shop+"/db-password", "--yes")
	awaitRelease(ctx, t, c, web, 2)
	if a, b := has(db, "PASSWORD"), has(web, "DB_PASSWORD"); a != second || b != second || built() != second {
		t.Errorf("once relaunched, the containers have %q and %q instead of %q, and the image %q", a, b, second, built())
	}
	if got := late(); len(got) > 0 {
		t.Errorf("still with an earlier value: %q", got)
	}

	// A variable goes back to a value, or goes away. Then the secret may go.
	if gone, err := c.DeleteSecretWithResponse(ctx, shop, "db-password"); err != nil || gone.StatusCode() != 409 {
		t.Errorf("deleted a secret in use: %v %s", err, gone.Body)
	}
	vfctl("set", db, "env-secret.PASSWORD-=", "--restart", "--yes")
	if got, mode := has(db, "PASSWORD"), has(db, "MODE"); got != "nothing" || mode != "test" {
		t.Errorf("without its secret, the container has %q, and the mode %q", got, mode)
	}
	vfctl("delete", "app", web, "--yes")
	vfctl("delete", db, "--yes")
	vfctl("delete", "secret", shop+"/db-password", "--yes")
	vfctl("delete", "project", shop, "--yes")
}
