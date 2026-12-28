// Package setup adds to a node what VirtualFleet needs, and opens its interface to the
// local network (ADR-0044). Each function does one thing that someone agreed to.
package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/doctor"
)

const (
	// Environment holds what the administrator chose, which the service reads.
	Environment = "etc/virtualfleet/environment"
	listenKey   = "VF_LISTEN"
	// LocalListen is where the interface answers when nobody chose.
	LocalListen = "127.0.0.1:7443"
	// OpenListen leaves IPv6 out: at home, such an address is often one that the whole
	// Internet can reach.
	OpenListen = "0.0.0.0:7443"

	dockerSite    = "https://download.docker.com/linux/"
	dockerKey     = "etc/apt/keyrings/docker.asc"
	dockerSource  = "etc/apt/sources.list.d/docker.sources"
	fetchTimeout  = 30 * time.Second
	maxKey        = 64 << 10
	directoryMode = 0o755
	fileMode      = 0o644 // nothing here is a secret
)

// Installer changes the node.
type Installer struct {
	Root         string // "/", unless a test gives another one
	System       doctor.System
	Architecture string
	// Run calls a program, whose output goes to the administrator.
	Run func(ctx context.Context, name string, args ...string) error
	// Quiet calls a program whose output and failure do not matter to anyone.
	Quiet func(ctx context.Context, name string, args ...string) error
	// Fetch downloads a small file.
	Fetch func(ctx context.Context, url string) ([]byte, error)
}

// Fetch downloads a small file over HTTPS.
func Fetch(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answers %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxKey))
}

// DockerPackages are those that Docker names in its instructions.
func DockerPackages() []string {
	return []string{"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin"}
}

// VMPackages are libvirt, QEMU and what they need: the network of the VMs, the
// firmware and the TPM.
func (i *Installer) VMPackages() []string {
	qemu, firmware := "qemu-system-x86", "ovmf"
	if i.Architecture == "arm64" {
		qemu, firmware = "qemu-system-arm", "qemu-efi-aarch64"
	}
	return []string{
		"libvirt-daemon-system", "libvirt-clients", "dnsmasq-base", "iptables", "nftables",
		qemu, "qemu-utils", firmware, "swtpm", "swtpm-tools",
	}
}

// InstallDocker adds the packages of Docker itself: the distributions have older
// ones, which cannot build images safely.
func (i *Installer) InstallDocker(ctx context.Context) error {
	known, err := i.knowsDocker()
	if err != nil {
		return err
	}
	if !known {
		key, err := i.Fetch(ctx, dockerSite+i.System.ID+"/gpg")
		if err != nil {
			return fmt.Errorf("download the key of Docker: %w", err)
		}
		if !strings.HasPrefix(string(key), "-----BEGIN PGP PUBLIC KEY BLOCK-----") {
			return errors.New("what download.docker.com gives is not a key")
		}
		source := fmt.Sprintf("Types: deb\nURIs: %s%s\nSuites: %s\nComponents: stable\nArchitectures: %s\nSigned-By: /%s\n",
			dockerSite, i.System.ID, i.System.Codename, i.Architecture, dockerKey)
		if err := errors.Join(i.write(dockerKey, key), i.write(dockerSource, []byte(source))); err != nil {
			return err
		}
	}
	return i.install(ctx, DockerPackages())
}

// knowsDocker says whether the administrator already added the packages of Docker.
func (i *Installer) knowsDocker() (bool, error) {
	files, err := filepath.Glob(filepath.Join(i.Root, "etc/apt/sources.list.d/*"))
	if err != nil {
		return false, err
	}
	for _, file := range append(files, filepath.Join(i.Root, "etc/apt/sources.list")) {
		data, err := os.ReadFile(file) //nolint:gosec // the sources of apt
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		for line := range strings.Lines(string(data)) {
			if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "download.docker.com/") {
				return true, nil
			}
		}
	}
	return false, nil
}

// InstallVMs adds libvirt and QEMU, from the distribution, and starts the usual network
// of the VMs, which Debian leaves stopped.
func (i *Installer) InstallVMs(ctx context.Context) error {
	if err := i.install(ctx, i.VMPackages()); err != nil {
		return err
	}
	// While the package creates its accounts, the running service already tries libvirt,
	// which fails too often for systemd: it is started again here, once complete.
	units := []string{"libvirtd.service", "libvirtd.socket", "libvirtd-ro.socket", "libvirtd-admin.socket"}
	_ = i.Quiet(ctx, "systemctl", append([]string{"reset-failed"}, units...)...)
	if err := i.Run(ctx, "systemctl", "start", "libvirtd.service"); err != nil {
		return fmt.Errorf("start libvirt: %w", err)
	}
	for _, args := range [][]string{{"net-autostart", "default"}, {"net-start", "default"}} {
		// Ubuntu has already done it, which is an error for virsh. The doctor looks at the result.
		_ = i.Quiet(ctx, "virsh", append([]string{"--connect", "qemu:///system"}, args...)...)
	}
	return nil
}

func (i *Installer) install(ctx context.Context, packages []string) error {
	if err := i.Run(ctx, "apt-get", "update", "-qq"); err != nil {
		return fmt.Errorf("apt-get update: %w", err)
	}
	// Without the packages that would come along, such as a desktop for QEMU.
	args := append([]string{"install", "-qq", "--yes", "--no-install-recommends"}, packages...)
	if err := i.Run(ctx, "apt-get", args...); err != nil {
		return fmt.Errorf("apt-get install: %w", err)
	}
	return nil
}

func (i *Installer) write(name string, data []byte) error {
	path := filepath.Join(i.Root, name)
	if err := os.MkdirAll(filepath.Dir(path), directoryMode); err != nil { //nolint:gosec // apt reads it with another account
		return err
	}
	next := path + ".new"
	if err := os.WriteFile(next, data, fileMode); err != nil { //nolint:gosec // idem
		return err
	}
	return os.Rename(next, path)
}

// Listen returns where the interface answers.
func Listen(files fs.FS) string {
	data, _ := fs.ReadFile(files, Environment)
	if address, ok := chosenListen(data); ok {
		return address
	}
	return LocalListen
}

func chosenListen(data []byte) (address string, ok bool) {
	for line := range strings.Lines(string(data)) {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && key == listenKey {
			return strings.Trim(value, `"'`), true
		}
	}
	return "", false
}

// SetListen chooses where the interface answers, from the next start of the service.
// The other lines of the file stay.
func (i *Installer) SetListen(address string) error {
	data, err := os.ReadFile(filepath.Join(i.Root, Environment))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if chosen, ok := chosenListen(data); ok && chosen == address {
		return nil // the date of the file tells whether the service has read it
	}
	var kept strings.Builder
	for line := range strings.Lines(string(data)) {
		if key, _, _ := strings.Cut(strings.TrimSpace(line), "="); key != listenKey {
			kept.WriteString(strings.TrimSuffix(line, "\n") + "\n")
		}
	}
	if len(data) == 0 {
		kept.WriteString("# What the service VirtualFleet uses. \"sudo vfctl setup\" writes it.\n")
	}
	return i.write(Environment, []byte(kept.String()+listenKey+"="+address+"\n"))
}

// Card is an address of the node.
type Card struct {
	Name string
	IP   net.IP
}

// Reachable tells apart the addresses of the node in its local network, and those that
// the whole Internet may reach. The networks of the instances are left out.
func Reachable(cards []Card) (local, public []net.IP) {
	for _, c := range cards {
		ip := c.IP.To4()
		if ip == nil || !ip.IsGlobalUnicast() || inside(c.Name) {
			continue
		}
		if ip.IsPrivate() || tailscale.Contains(ip) {
			local = append(local, ip)
		} else {
			public = append(public, ip)
		}
	}
	return local, public
}

// tailscale is also what the providers put between them and their clients.
var tailscale = &net.IPNet{IP: net.IPv4(100, 64, 0, 0).To4(), Mask: net.CIDRMask(10, 32)}

func inside(name string) bool {
	for _, prefix := range []string{"docker", "br-", "virbr", "veth", "vnet"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// Cards returns the addresses of this node.
func Cards() []Card {
	var out []Card
	list, _ := net.Interfaces()
	for _, i := range list {
		addresses, _ := i.Addrs()
		for _, a := range addresses {
			if network, ok := a.(*net.IPNet); ok && i.Flags&net.FlagUp != 0 {
				out = append(out, Card{i.Name, network.IP})
			}
		}
	}
	return out
}
