//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/cli"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/vsock"
)

// commands runs a server, and returns what runs a command there that must succeed.
func commands(ctx context.Context, t *testing.T) (c *client.Client, vfctl func(args ...string) string) {
	t.Helper()
	dir := t.TempDir()
	c, _ = serve(t, dir)
	return c, func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if code := cli.Execute(ctx, append([]string{"--socket", filepath.Join(dir, "a.sock")}, args...), strings.NewReader(""), &out, &out); code != cli.ExitOK {
			t.Fatalf("vfctl %s exited with %d: %s", strings.Join(args, " "), code, out.String())
		}
		return out.String()
	}
}

// reads waits for an entrypoint to answer with this text.
func reads(ctx context.Context, t *testing.T, address, path, want string) {
	t.Helper()
	visitor := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	try := func() (string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+path, http.NoBody)
		if err != nil {
			return "", err
		}
		req.Host = "site.test"
		resp, err := visitor.Do(req)
		if err != nil {
			return "", err
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		return strings.TrimSpace(string(body)), err
	}
	got, err := "", error(nil)
	for range 60 {
		if got, err = try(); err == nil && got == want {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
	t.Fatalf("the visitors read %q %v, want %q", got, err, want)
}

// dropVM deletes VMs at the end of a test that failed, with all their files. VirtualFleet may
// no longer answer then.
func dropVM(t *testing.T, names ...string) {
	t.Cleanup(func() {
		for _, name := range names {
			id, err := exec.Command("virsh", "-c", "qemu:///system", "domuuid", name).Output()
			if err != nil {
				continue // already deleted
			}
			virshFails("destroy", name)
			virshFails("pool-refresh", ownPool(t)) // snapshots add files that it does not know
			if virshFails("undefine", "--remove-all-storage", "--nvram", "--managed-save", "--snapshots-metadata", "--checkpoints-metadata", name) {
				t.Errorf("the VM %s is left", name)
				continue
			}
			for _, file := range strings.Fields(virsh(t, "", "vol-list", ownPool(t))) {
				if strings.Contains(file, strings.TrimSpace(string(id))) && !strings.Contains(file, "/") && virshFails("vol-delete", "--pool", ownPool(t), file) {
					t.Errorf("the file %s is left", file)
				}
			}
		}
	})
}

// Built, run and visited inside the VM of its project. It needs
// CAP_NET_BIND_SERVICE, as the service of VirtualFleet has.
func TestProjectInItsOwnVM(t *testing.T) {
	together(t, needs{minutes: 3, memory: 1536, range4: true})
	if _, err := vsock.Dial(t.Context(), 1, 1); errors.Is(err, vsock.ErrForbidden) {
		missing(t, "CAP_NET_BIND_SERVICE", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 9*time.Minute)
	defer cancel()
	c, vfctl := commands(ctx, t)
	f := sourcetest.New(t)
	project := unique("own")
	vm, app := project+"-vm", project+"-web"
	dropGroupNetwork(t, project)
	dropVM(t, vm)
	f.Repository("web", map[string]string{
		"Dockerfile": "FROM " + testImage + "\nCOPY page /www\nCMD [\"httpd\", \"-f\", \"-p\", \"8080\", \"-h\", \"/www\"]\n", "page/index.html": "one\n",
	})
	vfctl("add", "project", project, "vm.mem=1536M", "vm.disk=6G")
	begin := time.Now()
	vfctl("add", "app", app, "project="+project, "repo="+f.URL+"/web", "on=manual", "listen=8080", "--no-wait")
	awaitRelease(ctx, t, c, app, 1)
	t.Logf("online after %s", time.Since(begin).Round(time.Second))
	if out, _ := exec.Command("docker", "ps", "-aq", "--filter", "name="+app).Output(); len(out) != 0 {
		t.Error("the container is on the node")
	}

	address := freeAddress(t)
	vfctl("add", "entrypoint", app, "listen="+address, "proto=http", "host=site.test", "target="+vm+"/"+app+":8080", "every=1s")
	reads(ctx, t, address, "/", "one")
	f.Commit("web", "second", map[string]string{"page/index.html": "two\n"})
	vfctl("deploy", app)
	reads(ctx, t, address, "/", "two")

	vfctl("delete", "app", app, "--yes")
	vfctl("delete", "project", project, "--yes")
	for !virshFails("dominfo", vm) {
		select {
		case <-ctx.Done():
			t.Fatal("the VM outlived its project")
		case <-time.After(500 * time.Millisecond):
		}
	}
}

const deployScript = `#!/bin/sh
# vf: image=debian-13 mem=1G disk=6G port=8080 data=1G
set -eu
echo "version $VF_VERSION with $TOKEN"
echo "$VF_VERSION" >> /data/versions
systemd-run --unit=web --working-directory=/data python3 -m http.server 8080
`

// A script in a new VM for each version, with a disk that they share.
func TestDeployScript(t *testing.T) {
	together(t, needs{minutes: 2, memory: 2048, range4: true})
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	c, vfctl := commands(ctx, t)
	f := sourcetest.New(t)
	project := unique("script")
	app := project + "-web"
	dropGroupNetwork(t, project)
	dropVM(t, app+"-v1", app+"-v2")
	f.Repository("web", map[string]string{"deploy-vm.sh": deployScript})
	secret := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(secret, []byte("hunter2-hunter2"), 0o600); err != nil {
		t.Fatal(err)
	}
	vfctl("add", "project", project)
	vfctl("add", "app", app, "project="+project, "repo="+f.URL+"/web", "script=deploy-vm.sh", "on=manual", "secret-file.TOKEN="+secret, "--no-wait")
	awaitRelease(ctx, t, c, app, 1)
	if out := vfctl("deploy-log", app, "1"); !strings.Contains(out, "version 1 with") || strings.Contains(out, "hunter2") {
		t.Errorf("log = %s", out)
	}
	vfctl("deploy", app, "--no-wait")
	awaitRelease(ctx, t, c, app, 2)

	address := freeAddress(t)
	vfctl("add", "entrypoint", app, "listen="+address, "proto=http", "host=site.test", "target="+app+"-v2:8080", "health=/versions", "every=1s")
	reads(ctx, t, address, "/versions", "1\n2")
	vfctl("delete", "app", app, "--yes")
	vfctl("delete", "project", project, "--yes")
	if !virshFails("dominfo", app+"-v1") || !virshFails("dominfo", app+"-v2") {
		t.Error("a VM outlived its app")
	}
}
