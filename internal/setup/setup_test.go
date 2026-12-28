package setup

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/doctor"
)

type calls struct{ ran []string }

func installer(t *testing.T, c *calls) *Installer {
	t.Helper()
	return &Installer{
		Root: t.TempDir(), System: doctor.System{ID: "ubuntu", Version: "26.04", Codename: "resolute"}, Architecture: "amd64",
		Run: func(_ context.Context, name string, args ...string) error {
			c.ran = append(c.ran, name+" "+strings.Join(args, " "))
			return nil
		},
		Quiet: func(_ context.Context, name string, args ...string) error {
			c.ran = append(c.ran, name+" "+strings.Join(args, " "))
			return errors.New("already active")
		},
		Fetch: func(_ context.Context, url string) ([]byte, error) {
			c.ran = append(c.ran, "fetch "+url)
			return []byte("-----BEGIN PGP PUBLIC KEY BLOCK-----\n"), nil
		},
	}
}

func TestInstallDocker(t *testing.T) {
	var c calls
	i := installer(t, &c)
	if err := i.InstallDocker(t.Context()); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(i.Root, dockerSource))
	if err != nil {
		t.Fatal(err)
	}
	want := "Types: deb\nURIs: https://download.docker.com/linux/ubuntu\nSuites: resolute\nComponents: stable\nArchitectures: amd64\nSigned-By: /etc/apt/keyrings/docker.asc\n"
	if string(source) != want {
		t.Errorf("%s", source)
	}
	if len(c.ran) != 3 || c.ran[0] != "fetch https://download.docker.com/linux/ubuntu/gpg" || c.ran[1] != "apt-get update -qq" ||
		!strings.HasPrefix(c.ran[2], "apt-get install -qq --yes --no-install-recommends docker-ce ") {
		t.Error(c.ran)
	}
	c.ran = nil // the source is there: only apt works
	if err := i.InstallDocker(t.Context()); err != nil || len(c.ran) != 2 {
		t.Error(err, c.ran)
	}
}

func TestInstallVMs(t *testing.T) {
	var c calls
	if err := installer(t, &c).InstallVMs(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(c.ran) != 6 || !strings.Contains(c.ran[1], " qemu-system-x86 ") || !strings.HasPrefix(c.ran[2], "systemctl reset-failed libvirtd.service ") ||
		c.ran[3] != "systemctl start libvirtd.service" || c.ran[5] != "virsh --connect qemu:///system net-start default" {
		t.Error(c.ran)
	}
}

func TestInstallDockerWithoutKey(t *testing.T) {
	var c calls
	i := installer(t, &c)
	i.Fetch = func(context.Context, string) ([]byte, error) { return []byte("<html>"), nil }
	if err := i.InstallDocker(t.Context()); err == nil || len(c.ran) > 0 {
		t.Error(err, c.ran)
	}
	if _, err := os.Stat(filepath.Join(i.Root, dockerSource)); err == nil {
		t.Error("the source is there without its key")
	}
}

func TestListen(t *testing.T) {
	i := installer(t, &calls{})
	if got := Listen(os.DirFS(i.Root)); got != LocalListen {
		t.Error(got)
	}
	file := filepath.Join(i.Root, Environment)
	if err := i.SetListen(OpenListen); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, append([]byte("OTHER=1\n"), read(t, file)...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := i.SetListen("192.168.1.10:8443"); err != nil {
		t.Fatal(err)
	}
	if text := string(read(t, file)); strings.Count(text, listenKey) != 1 || !strings.Contains(text, "OTHER=1\n") {
		t.Error(text)
	}
	if got := Listen(os.DirFS(i.Root)); got != "192.168.1.10:8443" {
		t.Error(got)
	}
	long := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(file, long, long); err != nil {
		t.Fatal(err)
	}
	if err := i.SetListen("192.168.1.10:8443"); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(file); err != nil || !info.ModTime().Equal(long) {
		t.Errorf("the same address makes another file: %v %v", info, err)
	}
}

func read(t *testing.T, file string) []byte {
	t.Helper()
	data, err := os.ReadFile(file) //nolint:gosec // a file of this test
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReachable(t *testing.T) {
	var cards []Card
	for address, name := range map[string]string{
		"127.0.0.1": "lo", "192.168.1.10": "enp1s0", "172.17.0.1": "docker0", "192.168.122.1": "virbr0",
		"100.90.1.2": "tailscale0", "203.0.113.4": "eth1", "fe80::1": "enp1s0", "2001:db8::1": "enp1s0",
	} {
		cards = append(cards, Card{name, net.ParseIP(address)})
	}
	local, public := Reachable(cards)
	if len(local) != 2 || len(public) != 1 || public[0].String() != "203.0.113.4" {
		t.Error(local, public)
	}
}
