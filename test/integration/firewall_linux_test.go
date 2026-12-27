//go:build integration

package integration

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/firewall"
)

// The test starts itself again: in a container without network, where nothing of
// this machine can change and which brings nft, then as the machines around it.
const roleVariable = "VF_FIREWALL_ROLE"

const (
	guardedMAC = "52:54:00:0a:00:01"
	patient    = 700 * time.Millisecond
)

func TestFirewallOnARealKernel(t *testing.T) {
	switch os.Getenv(roleVariable) {
	case "node":
		firewallOfANode(t)
		return
	case "vm":
		answer()
		return
	case "dial":
		fmt.Println(dial(os.Getenv("AT")))
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const image = "vf-it-firewall"
	build := exec.CommandContext(t.Context(), "docker", "build", "-q", "-t", image, "-")
	build.Stdin = strings.NewReader("FROM debian:trixie-slim\nRUN apt-get update -q && apt-get install -yq --no-install-recommends iproute2 nftables\n")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the image of the test: %v %s", err, out)
	}
	name := unique("it-firewall")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	out, err := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--init", "--name", name, "--network", "none",
		"--cap-add", "NET_ADMIN", "--cap-add", "SYS_ADMIN", "--sysctl", "net.ipv4.ip_forward=1", "--sysctl", "net.ipv6.conf.all.forwarding=1",
		"-e", roleVariable+"=node", "-v", self+":/firewall.test:ro",
		image, "/firewall.test", "-test.v", "-test.run=^TestFirewallOnARealKernel$").CombinedOutput()
	if t.Log(string(out)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "--- SKIP") {
		if os.Getenv("CI") != "" { // nobody would notice
			t.Fatal("the CI must try the firewall: see above why it cannot")
		}
		t.Skip("see above")
	}
}

func again(role string) *exec.Cmd {
	cmd := exec.Command("/proc/self/exe", "-test.run=^TestFirewallOnARealKernel$")
	cmd.Env = append(os.Environ(), roleVariable+"="+role)
	return cmd
}

// answer is a VM: it listens on a few ports until its input ends.
func answer() {
	for _, port := range []string{":22", ":80"} {
		l, err := net.Listen("tcp", port)
		if err != nil {
			fmt.Println(err)
			return
		}
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				_, _ = c.Write([]byte("hello"))
				_ = c.Close()
			}
		}()
	}
	for _, port := range []string{":53", ":123"} {
		p, err := net.ListenPacket("udp", port)
		if err != nil {
			fmt.Println(err)
			return
		}
		go func() {
			buffer := make([]byte, 16)
			for {
				_, from, err := p.ReadFrom(buffer)
				if err != nil {
					return
				}
				_, _ = p.WriteTo([]byte("hello"), from)
			}
		}()
	}
	fmt.Println("ready")
	_, _ = io.Copy(io.Discard, os.Stdin)
}

// dial says whether something answers at an address such as tcp/192.0.2.1:22.
func dial(at string) string {
	network, address, _ := strings.Cut(at, "/")
	c, err := net.DialTimeout(network, address, patient)
	if err != nil {
		return "closed"
	}
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(patient))
	if network == "udp" {
		_, _ = c.Write([]byte("hi"))
	}
	if n, err := c.Read(make([]byte, 16)); err != nil || n == 0 {
		return "closed"
	}
	return "open"
}

type machine struct {
	name string
	pid  string // empty for the node
}

func (m machine) command(name string, args ...string) *exec.Cmd {
	if m.pid == "" {
		return exec.Command(name, args...)
	}
	return exec.Command("nsenter", append([]string{"-t", m.pid, "-n", name}, args...)...)
}

func firewallOfANode(t *testing.T) {
	run := func(m machine, line string) {
		t.Helper()
		words := strings.Fields(line)
		if out, err := m.command(words[0], words[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s: %v %s", m.name, line, err, out)
		}
	}
	node := machine{name: "node"}
	start := func(name string) machine {
		t.Helper()
		cmd := again("vm")
		cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWNET, Pdeathsig: syscall.SIGKILL}
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
		if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "ready\n" {
			t.Fatalf("%s: %q %v", name, line, err)
		}
		return machine{name, strconv.Itoa(cmd.Process.Pid)}
	}

	// Two VMs on a bridge of the node, and a machine beyond it.
	vm, neighbour, far := start("vm"), start("neighbour"), start("far")
	run(node, "ip link set lo up")
	run(node, "ip link add br0 type bridge")
	run(node, "ip addr add 10.9.0.1/24 dev br0")
	run(node, "ip addr add fd00:9::1/64 dev br0 nodad")
	run(node, "ip link set br0 up")
	plug := func(m machine, card, mac, four, six string) {
		run(node, "ip link add "+card+" type veth peer name eth0 address "+mac+" netns "+m.pid)
		run(m, "ip addr add "+four+" dev eth0")
		run(m, "ip addr add "+six+" dev eth0 nodad")
		run(m, "ip link set eth0 up")
		run(node, "ip link set "+card+" up")
	}
	plug(vm, "vnet0", guardedMAC, "10.9.0.2/24", "fd00:9::2/64")
	plug(neighbour, "vnet1", "52:54:00:0a:00:02", "10.9.0.3/24", "fd00:9::3/64")
	plug(far, "wan0", "52:54:00:0a:00:03", "10.8.0.2/24", "fd00:8::2/64")
	run(node, "ip link set vnet0 master br0")
	run(node, "ip link set vnet1 master br0")
	run(node, "ip addr add 10.8.0.1/24 dev wan0")
	run(node, "ip addr add fd00:8::1/64 dev wan0 nodad")
	for _, m := range []machine{vm, neighbour} {
		run(m, "ip route add default via 10.9.0.1")
		run(m, "ip route add default via fd00:9::1")
	}
	run(far, "ip route add default via 10.8.0.1")
	run(far, "ip route add default via fd00:8::1")
	// As Docker and libvirt do: what comes from elsewhere takes the address of the node.
	nft := exec.Command("nft", "-f", "-")
	nft.Stdin = strings.NewReader("table inet others {\n chain post { type nat hook postrouting priority 100; ip saddr 10.8.0.99 masquerade; ip saddr 10.9.0.0/24 oifname wan0 masquerade; }\n}\n")
	if out, err := nft.CombinedOutput(); err != nil {
		t.Skipf("this kernel has no nftables: %v %s", err, out)
	}
	run(far, "ip addr add 10.8.0.99/24 dev eth0")

	see := func(from machine, at, want string) {
		t.Helper()
		self, _ := os.Executable()
		cmd := from.command(self)
		cmd.Args = append(cmd.Args, "-test.run=^TestFirewallOnARealKernel$")
		cmd.Env = append(os.Environ(), roleVariable+"=dial", "AT="+at)
		out, _ := cmd.Output()
		if got, _, _ := strings.Cut(string(out), "\n"); got != want {
			t.Errorf("%s reaches %s: %s, want %s", from.name, at, got, want)
		}
	}
	every := func(from []machine, targets []string, want string) {
		t.Helper()
		for _, m := range from {
			for _, at := range targets {
				see(m, at, want)
			}
		}
	}
	shut := []string{"tcp/10.9.0.2:80", "tcp/[fd00:9::2]:80", "udp/10.9.0.2:123", "udp/[fd00:9::2]:123"}
	open := []string{"tcp/10.9.0.2:22", "tcp/[fd00:9::2]:22", "udp/10.9.0.2:53", "udp/[fd00:9::2]:53"}
	everyone, others := []machine{node, neighbour, far}, []machine{neighbour, far}
	every(everyone, slices.Concat(shut, open), "open")

	f := firewall.New()
	if err := f.Check(context.Background()); err != nil {
		t.Skipf("this kernel cannot: %v", err)
	}
	guard := firewall.Guard{ID: "vm", MACs: []string{guardedMAC}, Open: []string{"22", "53/udp"}}
	apply := func(guards ...firewall.Guard) {
		t.Helper()
		if err := f.Set(context.Background(), guards); err != nil {
			t.Fatal(err)
		}
	}
	apply(guard)
	run(vm, "ip neigh flush all") // it must find its neighbours again
	run(neighbour, "ip neigh flush all")
	run(node, "ip neigh flush all")
	every(others, shut, "closed")
	every(others, open, "open")
	every([]machine{node}, slices.Concat(shut, open), "open") // the entrypoints come from there
	// What it asks for comes back, through the node and through the bridge.
	every([]machine{vm}, []string{
		"tcp/10.8.0.2:80", "tcp/[fd00:8::2]:80", "udp/10.8.0.2:123", "udp/[fd00:8::2]:123",
		"tcp/10.9.0.3:80", "tcp/[fd00:9::3]:80", "udp/10.9.0.3:123", "udp/[fd00:9::3]:123",
	}, "open")
	every([]machine{far}, []string{"tcp/10.9.0.3:80", "tcp/[fd00:9::3]:80"}, "open") // nobody protects this one
	run(far, "ip route change default via 10.8.0.1 src 10.8.0.99")
	run(far, "ip addr del 10.8.0.2/24 dev eth0")
	see(far, "tcp/10.9.0.2:80", "closed") // with the address of the node, but not from it

	if out, _ := exec.Command("nft", "list", "table", "inet", "others").Output(); !strings.Contains(string(out), "masquerade") {
		t.Errorf("the rules of others changed: %s", out)
	}
	run(node, "nft flush ruleset")
	see(neighbour, "tcp/[fd00:9::2]:80", "open")
	apply(guard)
	see(neighbour, "tcp/[fd00:9::2]:80", "closed")
	apply()
	see(neighbour, "tcp/[fd00:9::2]:80", "open")
	if out, _ := exec.Command("nft", "list", "ruleset").Output(); strings.Contains(string(out), "virtualfleet") {
		t.Errorf("something stays: %s", out)
	}
}
