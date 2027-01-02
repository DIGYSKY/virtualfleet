//go:build disposable && linux

// These tests change the real firewall of the machine that runs them: only run them in a
// machine that can be thrown away, with test/nodewall/run.

package nodewall

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if address := os.Getenv("VF_TEST_LISTEN"); address != "" {
		l, err := net.Listen("tcp", address)
		if err != nil {
			panic(err)
		}
		for {
			if conn, err := l.Accept(); err == nil {
				_, _ = conn.Write([]byte("hello"))
				_ = conn.Close()
			}
		}
	}
	if address := os.Getenv("VF_TEST_DIAL"); address != "" {
		conn, err := net.DialTimeout("tcp", address, 700*time.Millisecond)
		late, _ := errors.AsType[net.Error](err)
		switch {
		case late != nil && late.Timeout():
			os.Exit(4)
		case err != nil: // some kernels say that it is refused, others that it is prohibited
			os.Exit(3)
		}
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		if n, _ := conn.Read(make([]byte, 5)); n != 5 {
			os.Exit(5)
		}
		os.Exit(0)
	}
	if os.Getenv("VF_DISPOSABLE") != "yes" {
		fmt.Println("this is not a machine to throw away: nothing is run")
		os.Exit(1)
	}
	os.Exit(m.Run())
}

func sh(t *testing.T, script string) {
	t.Helper()
	if out, err := exec.Command("sh", "-ec", script).CombinedOutput(); err != nil {
		t.Fatalf("%s\n%v\n%s", script, err, out)
	}
}

// The node has a peer on its network, a container behind a published port, and another
// machine that it forwards to.
const network = `
for n in peer box away; do ip netns del $n 2>/dev/null || true; done
for l in wan0 vbox lan0 br-0123456789ab; do ip link del $l 2>/dev/null || true; done
nft delete table inet faux 2>/dev/null || true
sysctl -qw net.ipv4.ip_forward=1 net.ipv6.conf.all.forwarding=1
join() { # namespace, interface of the node, number
	ip netns add $1
	ip link add $2 type veth peer name eth0 netns $1
	ip -n $1 link set lo up; ip -n $1 link set eth0 up; ip link set $2 up
	ip -n $1 address add 10.9.$3.2/24 dev eth0; ip -n $1 address add fd09:$3::2/64 dev eth0 nodad
}
ip link add br-0123456789ab type bridge; ip link set br-0123456789ab up
join peer wan0 0; join box vbox 1; join away lan0 2
ip link set vbox master br-0123456789ab
n=0; for l in wan0 br-0123456789ab lan0; do
	ip address add 10.9.$n.1/24 dev $l; ip address add fd09:$n::1/64 dev $l nodad; n=$((n+1))
done
for i in iptables ip6tables; do # as docker does
	$i -P FORWARD DROP; $i -F FORWARD
	for w in -i -o; do $i -A FORWARD $w br-0123456789ab -j ACCEPT; done
done
for n in "peer 0" "box 1"; do set -- $n
	ip -n $1 route add default via 10.9.$2.1; ip -n $1 route add default via fd09:$2::1
done
nft -f - <<X
table inet faux {
	chain DOCKER {
		type nat hook prerouting priority dstnat;
		fib daddr type local tcp dport 8080 dnat ip to 10.9.1.2:80
		fib daddr type local tcp dport 8080 dnat ip6 to [fd09:1::2]:80
	}
}
X
`

func listen(t *testing.T, where, address string) {
	t.Helper()
	args := []string{os.Args[0]}
	if where != "" {
		args = append([]string{"ip", "netns", "exec", where}, args...)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "VF_TEST_LISTEN="+address)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
}

func dial(where, address string) string {
	cmd := exec.Command("ip", "netns", "exec", where, os.Args[0])
	cmd.Env = append(os.Environ(), "VF_TEST_DIAL="+address)
	_ = cmd.Run()
	return map[int]string{0: "open", 3: "refused", 4: "silent", 5: "cut"}[cmd.ProcessState.ExitCode()]
}

type bench struct {
	*testing.T
	h *Helper
}

func newBench(t *testing.T) *bench {
	t.Helper()
	sh(t, "ufw --force reset >/dev/null; rm -f /etc/ufw/*.20*; nft delete table inet virtualfleet_node 2>/dev/null || true")
	sh(t, network)
	h := &Helper{Node: Node{Root: "/", State: t.TempDir(), Run: run}, Run: t.TempDir(), Patience: 20 * time.Second, Log: slog.New(slog.NewTextHandler(t.Output(), nil))}
	for _, port := range []string{"22", "7443", "2222"} {
		listen(t, "", ":"+port)
	}
	listen(t, "box", ":80")
	listen(t, "away", ":81")
	for range 50 { // the neighbours of IPv6 take a moment
		if dial("peer", "[fd09:0::1]:8080") == "open" && dial("peer", "10.9.0.1:8080") == "open" {
			break
		}
	}
	return &bench{t, h}
}

func (b *bench) state() State {
	b.Helper()
	a := b.h.Handle(b.Context(), Order{Op: OpRead})
	if a.Error != "" {
		b.Fatal(a.Error)
	}
	return *a.State
}

func (b *bench) start(c Config) *Trial {
	b.Helper()
	a := b.h.Handle(b.Context(), Order{Op: OpApply, Config: &c, Revision: b.state().Revision})
	if a.Error != "" {
		b.Fatal(a.Error)
	}
	for range 200 {
		if t := b.state().Trial; t.Phase != Applying {
			if t.Phase != Waiting {
				b.Fatalf("%+v", t)
			}
			return t
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.Fatal("too long")
	return nil
}

func (b *bench) keep(c Config) {
	b.Helper()
	t := b.start(c)
	if a := b.h.Handle(b.Context(), Order{Op: OpKeep, Trial: t.ID}); a.Error != "" {
		b.Fatal(a.Error)
	}
	want, err := c.Tidy()
	if err != nil {
		b.Fatal(err)
	}
	if now := b.state(); !reflect.DeepEqual(now.Config.Rules, want.Rules) && len(want.Rules)+len(now.Config.Rules) > 0 || now.Enabled != c.Enabled || now.Driver != c.Driver || now.Defaults != c.Defaults {
		b.Fatalf("got  %+v\nwant %+v", now.Config, want)
	}
}

// expect checks what a peer gets, in both versions of the protocol.
func (b *bench) expect(port, v4, v6 string) {
	b.Helper()
	if got := dial("peer", "10.9.0.1:"+port); got != v4 {
		b.Errorf("port %s in IPv4: %s, want %s", port, got, v4)
	}
	if got := dial("peer", "[fd09:0::1]:"+port); got != v6 {
		b.Errorf("port %s in IPv6: %s, want %s", port, got, v6)
	}
}

func base(driver string, rules ...Rule) Config {
	return Config{Driver: driver, Enabled: true, Logging: "low", Defaults: Defaults{In: Deny, Out: Allow, Forward: Deny, Published: Allow}, Rules: rules}
}

var ssh = Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "22"}

func each(t *testing.T, test func(b *bench, driver string)) {
	for _, d := range drivers() {
		t.Run(d.name(), func(t *testing.T) { test(newBench(t), d.name()) })
	}
}

func TestRulesApply(t *testing.T) {
	each(t, func(b *bench, driver string) {
		faux := func() string {
			text, _ := run(b.Context(), "", "nft", "list", "table", "inet", "faux")
			return text
		}
		before := faux()
		b.expect("22", "open", "open")
		b.expect("8080", "open", "open")
		b.keep(base(driver, ssh))
		b.expect("22", "open", "open")
		b.expect("7443", "silent", "silent")
		b.expect("8080", "open", "open") // nothing names it

		web := Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "8080,9000:9010", From: "10.9.0.0/24", Comment: "é, only IPv4", Log: LogNew}
		off := Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "7443", Disabled: true}
		b.keep(base(driver, ssh, off, web))
		b.expect("8080", "open", "open") // the rule only speaks of IPv4

		web.From = "10.9.0.77"
		b.keep(base(driver, ssh, off, web))
		b.expect("8080", "silent", "open")
		b.expect("7443", "silent", "silent")

		web.From = ""
		b.keep(base(driver, Rule{Action: Reject, Direction: In, From: "fd09:0::/64"}, ssh, web))
		if got := dial("peer", "[fd09:0::1]:22"); got == "open" { // what UFW sends back does not always arrive
			b.Error("a rule that comes first is ignored")
		}
		b.expect("8080", "open", "refused")

		c := base(driver, ssh, Rule{Action: Deny, Direction: In, Ports: "8080"})
		c.Defaults.In = Allow
		b.keep(c)
		b.expect("7443", "open", "open")
		b.expect("8080", "silent", "silent")

		c = base(driver, ssh)
		c.Defaults.Published = Deny
		b.keep(c)
		b.expect("8080", "silent", "silent")

		c.Rules = append(c.Rules, Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "7443", Enter: "wan0"}, Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "2222", Enter: "lan0"})
		b.keep(c)
		b.expect("7443", "open", "open")
		b.expect("2222", "silent", "silent")

		c.Enabled = false
		b.keep(c)
		b.expect("2222", "open", "open")
		b.expect("8080", "open", "open")
		if after := faux(); after != before {
			b.Errorf("the rules of another program changed:\n%s", after)
		}
	})
}

func TestLimit(t *testing.T) {
	each(t, func(b *bench, driver string) {
		limited := ssh
		limited.Action = Limit
		b.keep(base(driver, limited))
		for i := range 5 {
			if got := dial("peer", "10.9.0.1:22"); got != "open" {
				b.Errorf("try %d: %s", i+1, got)
			}
		}
		for range 4 {
			_ = dial("peer", "10.9.0.1:22")
		}
		if got := dial("peer", "10.9.0.1:22"); got == "open" {
			b.Error("nothing limits")
		}
	})
}

func TestForwardAndOut(t *testing.T) {
	each(t, func(b *bench, driver string) {
		sh(b.T, "iptables -P FORWARD ACCEPT; ip -n away route add 10.9.0.0/24 via 10.9.2.1")
		if got := dial("peer", "10.9.2.2:81"); got != "open" {
			b.Fatal(got)
		}
		b.keep(base(driver, ssh))
		if got := dial("peer", "10.9.2.2:81"); got == "open" {
			b.Error("forwarded")
		}
		b.keep(base(driver, ssh, Rule{Action: Allow, Direction: Forward, Protocol: "tcp", Ports: "81", Enter: "wan0", Leave: "lan0"}))
		if got := dial("peer", "10.9.2.2:81"); got != "open" {
			b.Errorf("not forwarded: %s", got)
		}
		b.keep(base(driver, ssh, Rule{Action: Reject, Direction: Out, Protocol: "tcp", Ports: "81", To: "10.9.2.2"}))
		if _, err := net.DialTimeout("tcp", "10.9.2.2:81", time.Second); !errors.Is(err, syscall.ECONNREFUSED) {
			b.Errorf("went out: %v", err)
		}
	})
}

func TestRedirects(t *testing.T) {
	b := newBench(t)
	c := base("nftables", ssh)
	c.Redirects = []Redirect{{Protocol: "tcp", Port: 2200, To: "22"}, {Protocol: "tcp", Port: 8100, To: "10.9.2.2:81"}, {Protocol: "tcp", Port: 8100, To: "[fd09:2::2]:81"}, {Protocol: "tcp", Port: 8101, To: "10.9.2.2:81", From: "10.9.0.99"}}
	b.keep(c)
	b.expect("2200", "open", "open")
	b.expect("8100", "open", "open")
	b.expect("8101", "silent", "silent")
}

func TestTrialGoesBack(t *testing.T) {
	each(t, func(b *bench, driver string) {
		b.h.Patience = 2 * time.Second
		before := b.state().Revision
		b.start(base(driver)) // nobody can come any more
		b.expect("22", "silent", "silent")
		time.Sleep(2 * time.Second)
		b.expect("22", "open", "open")
		for range 40 {
			if b.state().Trial.Phase == Undone {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		if s := b.state(); s.Trial.Cause != Expired || s.Revision != before || s.Enabled {
			b.Errorf("%+v", s)
		}

		// The helper dies: the next one goes back.
		b.h.Patience = time.Minute
		b.start(base(driver))
		b.expect("22", "silent", "silent")
		next := &Helper{Node: b.h.Node, Run: b.h.Run, Patience: time.Second, Log: b.h.Log}
		if err := next.Recover(context.Background()); err != nil {
			b.Fatal(err)
		}
		b.expect("22", "open", "open")
	})
}

func TestSwitch(t *testing.T) {
	b := newBench(t)
	b.keep(base("ufw", ssh, Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "80,443", App: "WWW Full"}, Rule{Action: Allow, Direction: In, Protocol: "ipv6", Family: IPv4}))
	next, lost, err := b.state().Translate("nftables")
	if err != nil || len(lost) != 1 {
		t.Fatal(lost, err)
	}
	b.start(next)
	if text, _ := run(t.Context(), "", "ufw", "status"); !strings.Contains(text, "inactive") {
		t.Error(text)
	}
	b.expect("22", "open", "open")
	b.expect("7443", "silent", "silent")
	if a := b.h.Handle(t.Context(), Order{Op: OpUndo, Trial: b.state().Trial.ID}); a.Error != "" {
		t.Fatal(a.Error)
	}
	if text, _ := run(t.Context(), "", "ufw", "status"); !strings.Contains(text, "WWW Full") {
		t.Error(text)
	}
	b.expect("7443", "silent", "silent")
	b.keep(next)
	b.expect("7443", "silent", "silent")
	// Another program empties everything.
	sh(t, "nft flush ruleset")
	b.expect("7443", "open", "open")
	if a := b.h.Handle(t.Context(), Order{Op: OpMend}); a.Error != "" {
		t.Fatal(a.Error)
	}
	b.expect("7443", "silent", "silent")
}
