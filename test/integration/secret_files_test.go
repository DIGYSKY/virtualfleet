//go:build integration

package integration

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

// A secret in a file, on a real Docker: only the file has the value, whatever the account
// and the rights of the container, and nothing stays behind.
func TestSecretFiles(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	c, vfctl := commands(ctx, t)
	f := sourcetest.New(t)
	shop := unique("files")
	db, web, stack := shop+"-db", shop+"-web", shop+"-stack"
	all := []string{db, web, stack + "-api", db + "-copy"}
	t.Cleanup(func() { // in case of a failure
		_ = exec.Command("docker", append([]string{"rm", "-fv"}, all...)...).Run()
		_ = exec.Command("docker", "network", "rm", "group-"+shop, stack).Run()
	})
	read := func(name, file string) string {
		t.Helper()
		return strings.TrimSpace(dockerCLI(t, "exec", name, "cat", file))
	}
	volumes := func(name string) []string {
		return strings.Fields(dockerCLI(t, "volume", "ls", "-q", "--filter", "label=virtualfleet.secrets", "--filter", "name="+name+".secrets-"))
	}
	value := func() string {
		t.Helper()
		read, err := c.ReadSecretWithResponse(ctx, shop, "db-password")
		if err != nil || read.JSON200 == nil {
			t.Fatalf("the value: %v %s", err, read.Body)
		}
		return read.JSON200.Value
	}
	hidden := func(name, value string) {
		t.Helper()
		if strings.Contains(dockerCLI(t, "inspect", name), value) {
			t.Errorf("docker inspect shows the value in %s", name)
		}
	}

	vfctl("add", "project", shop)
	vfctl("add", "secret", shop+"/db-password", "generate=24")
	first := value()
	vfctl("add", "ctr", db, "image="+testImage, "group="+shop, "init=on", "user=1234", "ro=on",
		"file-secret.db-password=db-password", "file-secret./etc/app/key=db-password", "--", "sleep", "3600")
	if a, b := read(db, "/run/secrets/db-password"), read(db, "/etc/app/key"); a != first || b != first {
		t.Fatalf("the files have %q and %q instead of %q", a, b, first)
	}
	hidden(db, first)
	if err := exec.CommandContext(ctx, "docker", "exec", "-u", "0", db, "sh", "-c", "echo x > /run/secrets/db-password").Run(); err == nil {
		t.Error("the file can be written")
	}
	if list := volumes(db); len(list) != 1 {
		t.Errorf("volumes = %q", list)
	}
	if out := vfctl("list", "volume") + vfctl("status", db); strings.Contains(out, ".secrets-") || strings.Contains(out, first) {
		t.Errorf("a command shows what is ours:\n%s", out)
	}
	if out := vfctl("list"); strings.Contains(out, "differ") {
		t.Errorf("a drift: %s", out)
	}

	// A new value waits for the relaunch, even when something else makes the container again.
	vfctl("set", "secret", shop+"/db-password", "generate=32")
	second := value()
	vfctl("set", db, "env.MODE=test", "--restart", "--yes")
	if got := read(db, "/etc/app/key"); got != first {
		t.Errorf("the file has %q before the relaunch", got)
	}
	vfctl("relaunch", shop+"/db-password", "--yes")
	if a, b := read(db, "/run/secrets/db-password"), read(db, "/etc/app/key"); a != second || b != second {
		t.Errorf("once relaunched, the files have %q and %q instead of %q", a, b, second)
	}
	if list := volumes(db); len(list) != 1 {
		t.Errorf("the former volume stays: %q", list)
	}
	dockerCLI(t, "restart", "-t", "1", db)
	if got := read(db, "/run/secrets/db-password"); got != second {
		t.Errorf("after a restart, the file has %q", got)
	}

	// A copy has files of its own.
	vfctl("stop", db)
	vfctl("clone", db, db+"-copy")
	vfctl("start", db)
	if got, list := read(db+"-copy", "/etc/app/key"), volumes(db+"-copy"); got != second || len(list) != 1 {
		t.Errorf("the copy has %q, in %q", got, list)
	}

	// An app of a Dockerfile, then one of a file of Compose.
	f.Repository(web, map[string]string{"Dockerfile": "FROM " + testImage + "\nCMD [\"httpd\", \"-f\", \"-p\", \"8080\", \"-h\", \"/etc\"]\n"})
	vfctl("add", "app", web, "project="+shop, "repo="+f.URL+"/"+web, "on=manual", "listen=8080", "init=on", "file-secret.db-password=db-password")
	awaitRelease(ctx, t, c, web, 1)
	f.Repository(stack, map[string]string{"compose.yaml": "services:\n  api:\n    image: " + testImage + "\n    init: true\n    command: sleep 3600\n    secrets: [password]\n" +
		"secrets:\n  password:\n    environment: DB_PASSWORD\n"})
	vfctl("add", "app", stack, "project="+shop, "repo="+f.URL+"/"+stack, "on=manual", "compose=compose.yaml", "shared-secret.DB_PASSWORD=db-password")
	awaitRelease(ctx, t, c, stack, 1)
	for name, file := range map[string]string{web: "/run/secrets/db-password", stack + "-api": "/run/secrets/password"} {
		if got := read(name, file); got != second {
			t.Errorf("%s has %q", name, got)
		}
		hidden(name, second)
	}
	vfctl("set", "secret", shop+"/db-password", "generate=40")
	third := value()
	vfctl("relaunch", shop+"/db-password", "--yes")
	awaitRelease(ctx, t, c, stack, 2)
	for name, file := range map[string]string{web: "/run/secrets/db-password", stack + "-api": "/run/secrets/password", db + "-copy": "/etc/app/key"} {
		if got := read(name, file); got != third {
			t.Errorf("once relaunched, %s has %q", name, got)
		}
	}

	vfctl("set", db, "file-secret./etc/app/key-=", "file-secret.db-password-=", "--restart", "--yes")
	if list := volumes(db + "."); len(list) != 0 {
		t.Errorf("volumes = %q", list)
	}
	vfctl("delete", "app", web, "--yes")
	vfctl("delete", "app", stack, "--yes")
	vfctl("delete", db, "--yes")
	vfctl("delete", db+"-copy", "--yes")
	if list := volumes(shop); len(list) != 0 {
		t.Errorf("volumes are left: %q", list)
	}
	vfctl("delete", "secret", shop+"/db-password", "--yes")
	vfctl("delete", "project", shop, "--yes")
}

// A backup says which files are secrets, and the instance gets their values of today.
func TestSecretFilesComeBack(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	s := newSaver(ctx, t)
	name := unique("kept")
	t.Cleanup(func() { // in case of a failure
		_ = exec.Command("docker", "rm", "-fv", name).Run()
		_ = exec.Command("docker", "volume", "rm", name+"-data").Run()
	})
	value := func() string {
		t.Helper()
		words := strings.Fields(s.ok("reveal", name+"/key"))
		return words[len(words)-1]
	}
	read := func() string {
		t.Helper()
		return dockerCLI(t, "exec", name, "sh", "-c", "cat /data/mark /run/secrets/key")
	}

	s.ok("add", "group", name)
	s.ok("add", "secret", name+"/key", "generate=24")
	s.ok("add", "ctr", name, "image="+testImage, "group="+name, "init=on", "volume="+name+"-data:/data", "file-secret.key=key", "--", "sleep", "3600")
	dockerCLI(t, "exec", name, "sh", "-c", "echo before > /data/mark")
	id := s.save(name)
	dockerCLI(t, "exec", name, "sh", "-c", "echo after > /data/mark")
	s.ok("set", "secret", name+"/key", "generate=32")
	s.ok("restore", id, "--yes")
	if got, want := read(), "before\n"+value(); strings.TrimSpace(got) != want {
		t.Errorf("in place: %q, want %q", got, want)
	}
	s.ok("delete", name, "--yes")
	s.ok("restore", id, "--yes")
	if got, want := read(), "before\n"+value(); strings.TrimSpace(got) != want {
		t.Errorf("once deleted: %q, want %q", got, want)
	}
	s.ok("delete", name, "--yes")
	if left := dockerCLI(t, "volume", "ls", "-q", "--filter", "name="+name+".secrets-"); left != "" {
		t.Errorf("volumes are left: %q", left)
	}
}
