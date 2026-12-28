//go:build integration

package integration

import (
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"

	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
)

// virsh is an independent witness: it does not share code with the driver.
func virsh(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("virsh", append([]string{"-c", "qemu:///system"}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("virsh %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// ownPool names the pool of VirtualFleet, which its directory tells from the others.
func ownPool(t *testing.T) string {
	t.Helper()
	for _, name := range strings.Fields(virsh(t, "", "pool-list", "--all", "--name")) {
		if strings.Contains(virsh(t, "", "pool-dumpxml", name), "<path>/var/lib/libvirt/images/virtualfleet</path>") {
			return name
		}
	}
	t.Fatal("libvirt does not have the pool of VirtualFleet")
	return ""
}

// externalDomain defines a VM that VirtualFleet did not create. It has no disk: the
// firmware starts and waits, which is enough to be "running".
func externalDomain(t *testing.T) string {
	t.Helper()
	name := fmt.Sprintf("vf-it-%d", time.Now().UnixNano())
	virsh(t, fmt.Sprintf(`<domain type="kvm"><name>%s</name><memory unit="MiB">64</memory>
		<vcpu>1</vcpu><os><type arch="x86_64">hvm</type></os></domain>`, name), "define", "/dev/stdin")
	t.Cleanup(func() {
		_ = exec.Command("virsh", "-c", "qemu:///system", "destroy", name).Run()
		_ = exec.Command("virsh", "-c", "qemu:///system", "undefine", name).Run()
	})
	return name
}

func TestLibvirtListsDomainsAndSendsEvents(t *testing.T) {
	alone(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	conn := libvirt.NewConn()
	t.Cleanup(func() { _ = conn.Close() })

	version, err := conn.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("libvirt %s", version)

	name := externalDomain(t)
	find := func() *libvirt.Domain {
		domains, err := conn.Domains(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range domains {
			if d.Name == name {
				return &d
			}
		}
		return nil
	}
	d := find()
	if d == nil {
		t.Fatalf("domain %s is not listed", name)
	}
	if d.State != golibvirt.DomainShutoff {
		t.Errorf("state = %v, want shut off", d.State)
	}
	if d.XML.VCPU == nil || d.XML.VCPU.Value != 1 {
		t.Errorf("vcpu = %+v, want 1", d.XML.VCPU)
	}
	if want := strings.TrimSpace(virsh(t, "", "domuuid", name)); d.UUID != want {
		t.Errorf("uuid = %s, want %s", d.UUID, want)
	}

	watchCtx, stopWatch := context.WithCancel(ctx)
	ready := make(chan struct{})
	started := make(chan struct{}, 1)
	watchDone := make(chan error, 1)
	go func() {
		watchDone <- conn.Watch(watchCtx, func() { close(ready) }, func(ev libvirt.LifecycleEvent) {
			if ev.UUID == d.UUID && ev.Type == golibvirt.DomainEventStarted {
				started <- struct{}{}
			}
		})
	}()
	select {
	case <-ready:
	case err := <-watchDone:
		t.Fatalf("Watch() = %v", err)
	}
	virsh(t, "", "start", name)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("no event for the start")
	}
	if got := find(); got == nil || got.State != golibvirt.DomainRunning {
		t.Errorf("after the start: %+v, want running", got)
	}
	stopWatch()
	if err := <-watchDone; err != nil {
		t.Errorf("Watch() = %v after a normal stop", err)
	}
}

// relay stands between the driver and the real socket, so that a test can cut
// the connection without restarting the daemon.
func relay(t *testing.T) (path string, cut func()) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "s")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var conns []net.Conn
	cut = func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
		conns = nil
	}
	t.Cleanup(func() { _ = listener.Close(); cut() })
	go func() {
		for {
			down, err := listener.Accept()
			if err != nil {
				return
			}
			var up net.Conn
			for _, socket := range libvirt.DefaultSockets {
				if up, err = net.Dial("unix", socket); err == nil {
					break
				}
			}
			if err != nil {
				_ = down.Close()
				continue
			}
			mu.Lock()
			conns = append(conns, down, up)
			mu.Unlock()
			go func() { _, _ = io.Copy(up, down); _ = up.Close() }()
			go func() { _, _ = io.Copy(down, up); _ = down.Close() }()
		}
	}()
	return path, cut
}

func TestLibvirtReconnectsAfterALoss(t *testing.T) {
	alone(t)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	path, cut := relay(t)
	conn := libvirt.NewConn(path)
	t.Cleanup(func() { _ = conn.Close() })

	ready := make(chan struct{})
	watchDone := make(chan error, 1)
	go func() {
		watchDone <- conn.Watch(ctx, func() { close(ready) }, func(libvirt.LifecycleEvent) {})
	}()
	select {
	case <-ready:
	case err := <-watchDone:
		t.Fatalf("Watch() = %v", err)
	}
	cut()
	if err := <-watchDone; err == nil || ctx.Err() != nil {
		t.Errorf("Watch() = %v (context: %v), want an error as soon as the connection is lost", err, ctx.Err())
	}
	if _, err := conn.Domains(ctx); err != nil {
		t.Errorf("Domains() = %v after the loss, want a new connection", err)
	}
}
