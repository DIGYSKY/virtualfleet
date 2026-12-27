package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestNetworksFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	add := "add network lab for=ctr type=isolated range=10.84.7.0/24"
	if out := h.ok(add + " --dry-run"); !strings.Contains(out, "Nothing was changed") || !strings.Contains(out, "10.84.7.0/24") {
		t.Errorf("dry run = %s", out)
	}
	if out := h.ok(add); out != "lab created, with the addresses of 10.84.7.0/24\n" {
		t.Errorf("add = %s", out)
	}
	h.ok("add ctr web image=x network=lab")
	if out := h.ok("list network"); !strings.Contains(out, "isolated") || !strings.Contains(out, "web") {
		t.Errorf("list = %s", out)
	}
	if code, _, stderr := h.run("", "delete network lab --yes"); code != ExitError || !strings.Contains(stderr, "web") {
		t.Errorf("used: exit %d %s", code, stderr)
	}
	h.ok("delete web --yes")
	if code, _, _ := h.run("n\n", "delete network lab"); code != ExitError {
		t.Errorf("reply n: exit %d", code)
	}
	if out := h.ok("delete network ctr/lab --yes"); out != "ctr/lab deleted\n" {
		t.Errorf("delete = %s", out)
	}
}

func TestIPv6AndFirewallFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	if out := h.ok("add network six for=vm range=10.84.7.0/24 range6=2001:db8:7::/64"); !strings.Contains(out, "10.84.7.0/24") || !strings.Contains(out, "2001:db8:7::/64") {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("add vm web image=debian-13 disk=10G network=six ip6=2001:db8:7::9/64 open=22,8000-8010 --dry-run"); !strings.Contains(out, "except from the node and to the ports 22, 8000-8010") {
		t.Errorf("dry run = %s", out)
	}
	h.ok("add vm web image=debian-13 disk=10G network=six") // reachable by anyone: closed, unless someone says otherwise
	if out := h.ok("status web"); !strings.Contains(out, "open to others: nothing") {
		t.Errorf("status = %s", out)
	}
	h.ok("set web open=22,53/udp")
	if out := h.ok("status web"); !strings.Contains(out, "open to others: 22, 53/udp") {
		t.Errorf("status = %s", out)
	}
	h.ok("set web firewall=off open=")
	if out := h.ok("status web"); strings.Contains(out, "firewall") {
		t.Errorf("status = %s", out)
	}
	if code, _, stderr := h.run("", "set web firewall=on open=ssh"); code == ExitOK || !strings.Contains(stderr, "ssh") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestStorageFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	const dir = "/srv/vm" // the fake engine makes nothing
	if out := h.ok("add pool data path=" + dir); !strings.HasPrefix(out, "data created") {
		t.Errorf("add pool = %s", out)
	}
	if out := h.ok("list pool"); !strings.Contains(out, dir) {
		t.Errorf("list pool = %s", out)
	}
	if out := h.ok("add volume files pool=data"); !strings.HasPrefix(out, "files created in /srv/vm/virtualfleet-volumes/files") {
		t.Errorf("add volume = %s", out)
	}
	if code, _, stderr := h.run("", "delete pool data --yes"); code == 0 || !strings.Contains(stderr, "still has volumes") {
		t.Errorf("a pool with a volume: exit %d, %s", code, stderr)
	}
	if out := h.ok("delete volume data/files --dry-run"); !strings.Contains(out, "its files stay in /srv/vm/virtualfleet-volumes/files") {
		t.Errorf("plan = %s", out)
	}
	h.ok("delete volume files --yes")
	h.ok("delete pool data --yes")

	used := int64(2048)
	h.ctrs.SetVolumes(instance.Volume{Engine: instance.Docker, Name: "data", Kind: instance.VolumeData, Used: &used})
	if out := h.ok("list volume"); !strings.Contains(out, "external") || !strings.Contains(out, "2K") {
		t.Errorf("list volume = %s", out)
	}
	if code, _, stderr := h.run("", "delete volume data --yes"); code != ExitForbidden {
		t.Errorf("external volume: exit %d %s", code, stderr)
	}

	h.ctrs.Publish("nginx:latest", "abc")
	if out := h.ok("add image nginx for=ctr"); !strings.Contains(out, "being downloaded") {
		t.Errorf("add image = %s", out)
	}
	var out string
	for range 200 {
		if out = h.ok("list image --check"); strings.Contains(out, "current") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(out, "nginx:latest-abc") || !strings.Contains(out, "current") {
		t.Errorf("list image = %s", out)
	}
	h.ctrs.Publish("nginx:latest", "def")
	if out := h.ok("list image --check"); !strings.Contains(out, "newer available") {
		t.Errorf("after a new version = %s", out)
	}
	h.ctrs.SetStoredImages(
		instance.StoredImage{Kind: instance.Container, ID: "nginx:latest", Name: "nginx:latest", Version: "def"},
		instance.StoredImage{Kind: instance.Container, ID: "sha256:1", Title: "nginx", Version: "abc", Size: 1 << 20, Old: true})
	if out := h.ok("delete image --old --dry-run"); !strings.Contains(out, "delete the image nginx, version abc") || !strings.Contains(out, "free 1M at most") {
		t.Errorf("plan = %s", out)
	}
	h.ok("delete image --old --yes")
	if out := h.ok("list image"); strings.Contains(out, "abc") || !strings.Contains(out, "def") {
		t.Errorf("list image = %s", out)
	}
	h.ok("delete image nginx:latest --yes")
	if code, _, stderr := h.run("", "delete image nginx:latest --yes"); code == ExitOK || !strings.Contains(stderr, "no image") {
		t.Errorf("gone: exit %d %s", code, stderr)
	}
}

func TestWrongResourceCommands(t *testing.T) {
	h := newHost(t)
	for _, tt := range []struct {
		line string
		code int
		says string
	}{
		{"add network lab", ExitUsage, "for= is missing"},
		{"add network lab for=pod", ExitUsage, "for: "},
		{"add network lab for=vm type=wifi", ExitUsage, "wifi"},
		{"add network lab for=vm range=10.0.0.0", ExitUsage, "range"},
		{"add pool data", ExitUsage, "path= is missing"},
		{"add pool data path=here", ExitUsage, "path"},
		{"add image debian", ExitUsage, "for= is missing"},
		{"add image debian for=vm --dry-run", ExitUsage, "no plan"},
		{"add volume Data", ExitUsage, "name"},
		{"add volume data pool=nope", ExitNotFound, "nope"},
		{"add volume data size=2G", ExitUsage, "size"},
		{"delete network nope --yes", ExitNotFound, "nope"},
		{"delete network pod/nope --yes", ExitUsage, "pod"},
		{"delete volume virtualfleet/nope --yes", ExitNotFound, "nope"},
		{"list volume --check", ExitUsage, "--check"},
		{"delete image debian --old", ExitUsage, "--old"},
		{"delete web --old", ExitUsage, "--old"},
	} {
		code, stdout, stderr := h.run("", tt.line)
		if code != tt.code || !strings.Contains(stderr, tt.says) || stdout != "" {
			t.Errorf("vfctl %s: exit %d (want %d), stdout %q, stderr %q", tt.line, code, tt.code, stdout, stderr)
		}
	}
}

func TestRegistriesFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ctrs.Expect("hunter2")
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := h.ok("add registry ghcr.io user=dora password-file=" + token); out != "the images of ghcr.io are now downloaded as dora\n" {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("list registry"); !strings.Contains(out, "ghcr.io") || !strings.Contains(out, "dora") || strings.Contains(out, "hunter2") {
		t.Errorf("list = %s", out)
	}
	if code, _, stderr := h.run("", "add registry ghcr.io user=dora"); code != ExitUsage || !strings.Contains(stderr, "password-file=") {
		t.Errorf("without a password: exit %d %s", code, stderr)
	}
	if out := h.ok("delete registry ghcr.io --yes"); out != "ghcr.io deleted\n" {
		t.Errorf("delete = %s", out)
	}
}

func TestReserveAnAddressFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add vm web image=debian-13 disk=10G")
	h.vms.Plug("web", instance.Attachment{Network: "nat", Address: "10.0.0.9", MAC: "52:54:00:00:00:01"})
	for _, step := range []struct{ line, status string }{
		{"", "10.0.0.9  52:54:00:00:00:01  (given by the network)"},
		{"set web reserve=current", "(reserved)"},
		{"set web reserve=10.0.0.20", "(10.0.0.20 is reserved, and comes at its next start)"},
		{"set web reserve=", "(given by the network)"},
	} {
		if step.line != "" {
			h.ok(step.line)
		}
		if out := h.ok("status web"); !strings.Contains(out, step.status) {
			t.Errorf("after %q: %s", step.line, out)
		}
	}
}
