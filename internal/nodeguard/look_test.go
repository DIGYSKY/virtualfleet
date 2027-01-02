package nodeguard

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// socket is a line of /proc/net/tcp, for a program that listens.
func socket(address string, port uint16, inode string) string {
	a := netip.MustParseAddr(address).AsSlice()
	for i := 0; i < len(a); i += 4 {
		slices.Reverse(a[i : i+4])
	}
	zeros := strings.Repeat("00", len(a))
	return fmt.Sprintf("   0: %X:%04X %s:0000 %%s 00000000:00000000 00:00000000 00000000     0        0 %s 1 0000 100 0 0 10 0\n", a, port, zeros, inode)
}

func fakeNode(t *testing.T) Machine {
	t.Helper()
	root := t.TempDir()
	write := func(name, text string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	header := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
	tcp := socket("0.0.0.0", 22, "1") + socket("127.0.0.1", 6379, "2") + socket("192.168.122.1", 53, "3") +
		socket("0.0.0.0", 5432, "4") + socket("0.0.0.0", 8080, "5") + socket("192.168.1.20", 9000, "6")
	write("proc/net/tcp", header+strings.ReplaceAll(tcp, "%s", "0A")+strings.ReplaceAll(socket("192.168.1.20", 44444, "99"), "%s", "01"))
	write("proc/net/tcp6", header+strings.ReplaceAll(socket("::", 22, "7")+socket("::", 9100, "8"), "%s", "0A"))
	write("proc/net/udp", header+strings.ReplaceAll(socket("0.0.0.0", 67, "9"), "%s", "07"))
	write("etc/ufw/ufw.conf", "ENABLED=yes\n")
	process := func(pid, name, group string, inodes ...string) {
		write("proc/"+pid+"/comm", name+"\n")
		write("proc/"+pid+"/cgroup", "0::"+group+"\n")
		if err := os.MkdirAll(filepath.Join(root, "proc", pid, "fd"), 0o750); err != nil {
			t.Fatal(err)
		}
		for i, inode := range inodes {
			if err := os.Symlink("socket:["+inode+"]", filepath.Join(root, "proc", pid, "fd", fmt.Sprint(i))); err != nil {
				t.Fatal(err)
			}
		}
	}
	process("1", "systemd", "/init.scope", "1", "7")
	process("700", "sshd", "/system.slice/ssh.service", "1", "7")
	process("800", "redis-server", "/system.slice/docker-"+strings.Repeat("ab", 32)+".scope", "2")
	process("900", "postgres", "/system.slice/system-postgresql.slice/postgresql@17-main.service", "4")
	process("901", "docker-proxy", "/system.slice/docker.service", "5")
	return Machine{
		Root: root,
		Run: func(_ context.Context, name string, _ ...string) (string, error) {
			switch name {
			case "iptables-save":
				return file(t, "ufw-ip.txt"), nil
			case "ip6tables-save":
				return file(t, "ufw-ip6.txt"), nil
			case "nft":
				return `{"nftables":[{"table":{"family":"ip","name":"filter"}},{"chain":{"family":"ip","table":"filter","name":"INPUT","hook":"input","type":"filter","policy":"drop"}}]}`, nil
			}
			return "", exec.ErrNotFound
		},
		Links: func() ([]Link, error) {
			range4 := netip.MustParsePrefix
			return []Link{
				{Name: "eth0", Kind: Card, index: 2, Addresses: []netip.Prefix{range4("192.168.1.20/24"), range4("2001:db8:9::20/64")}},
				{Name: "virbr0", Kind: Inner, index: 3, Addresses: []netip.Prefix{range4("192.168.122.1/24")}},
				{Name: "docker0", Kind: Inner, index: 4, Addresses: []netip.Prefix{range4("172.18.0.1/16")}},
			}, nil
		},
		Bound: func() map[string]bound { return map[string]bound{"9": {link: 3}} },
	}
}

func TestLook(t *testing.T) {
	m := fakeNode(t)
	state, err := m.Look(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := (Firewall{Manager: UFW, V4: Closed, V6: Closed}); state.Firewall != want || state.Nameless {
		t.Errorf("firewall = %+v", state.Firewall)
	}
	var got []string
	for _, p := range state.Ports {
		line := fmt.Sprintf("%s %d/%s %s", p.Zone, p.Port, p.Protocol, strings.Join(p.Addresses, ","))
		for _, more := range []string{p.Link, p.Program, p.Unit, p.To} {
			if more != "" {
				line += " " + more
			}
		}
		line += fmt.Sprintf(" %s/%s", p.In4, p.In6)
		if p.Container != "" {
			line += " in " + p.Container[:4]
		}
		if p.Partly {
			line += " partly"
		}
		if p.Filtered {
			line += " filtered"
		}
		got = append(got, line)
	}
	want := []string{
		"internet 22/tcp 0.0.0.0,:: sshd ssh.service here/here",
		"local 8080/tcp 0.0.0.0 docker-proxy docker.service 172.18.0.2:80 sent/",
		"local 9000/tcp 192.168.1.20 here/",
		"node 53/tcp 192.168.122.1 /",
		"node 67/udp 0.0.0.0 virbr0 /",
		"node 5432/tcp 0.0.0.0 postgres postgresql@17-main.service here/ filtered",
		"node 6379/tcp 127.0.0.1 redis-server / in abab",
		"node 9100/tcp :: here/here filtered",
	}
	if !slices.Equal(got, want) {
		t.Errorf("ports:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestLookWithoutRules(t *testing.T) {
	m := fakeNode(t)
	m.Run = func(context.Context, string, ...string) (string, error) { return "", exec.ErrNotFound }
	state, err := m.Look(t.Context())
	if err != nil || state.Firewall.Problem == "" {
		t.Fatalf("%+v %v", state.Firewall, err)
	}
	for _, p := range state.Ports {
		if p.Zone != Node && !p.Partly {
			t.Errorf("%+v is told as sure", p)
		}
	}
}

func TestHelper(t *testing.T) {
	dir, err := os.MkdirTemp("", "vf") // the path of a socket must be short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	h := &Helper{Machine: fakeNode(t), Log: slog.New(slog.DiscardHandler)}
	if out := h.Handle(t.Context(), Order{Op: "flush"}); out.Error == "" {
		t.Error("it takes any order")
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	var closed atomic.Bool
	go func() { done <- h.Serve(ctx, l, func(*net.UnixConn) bool { return !closed.Load() }) }()
	out, err := Ask(t.Context(), path)
	if err != nil || out.Error != "" || len(out.State.Ports) != 8 {
		t.Errorf("answer = %+v %v", out, err)
	}
	closed.Store(true)
	if _, err := Ask(t.Context(), path); err == nil {
		t.Error("it answers anybody")
	}
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestDefaultRoutes(t *testing.T) {
	const table = "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"wg0\t00000000\t0100000A\t0003\t0\t0\t0\t00000080\t0\t0\t0\n" + // the half of the Internet
		"enp3s0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"enp3s0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"
	const none = "00000000000000000000000000000000"
	const table6 = "fe800000000000000000000000000000 40 " + none + " 00 " + none + " 00000100 00000001 00000000 00000001 enp3s0\n" +
		none + " 00 " + none + " 00 fe800000000000000000000000000001 00000400 00000001 00000000 00000003 br0\n" +
		none + " 00 " + none + " 00 " + none + " ffffffff 00000001 00000000 00200200 lo\n"
	if got := defaults(table, table6); !slices.Equal(got, []string{"enp3s0", "br0"}) {
		t.Errorf("got %q", got)
	}
}
