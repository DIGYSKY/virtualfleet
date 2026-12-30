package nodebridge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

const interfacesBefore = `source /etc/network/interfaces.d/*

auto lo
iface lo inet loopback

# The primary network interface
allow-hotplug enp1s0
iface enp1s0 inet dhcp
`

// box is a node with ifupdown, whose card enp1s0 has an address.
type box struct {
	t      *testing.T
	root   string
	mu     sync.Mutex
	holder string // the interface that has the address
	calls  []string
	// deaf is an interface that never gets the address, and stubborn one that ifup refuses.
	deaf, stubborn string
}

func newBox(t *testing.T) (*box, *Helper) {
	t.Helper()
	b := &box{t: t, root: t.TempDir(), holder: "enp1s0"}
	b.file("etc/network/interfaces", interfacesBefore)
	b.file("run/network/ifstate", "lo=lo\nenp1s0=enp1s0\n")
	b.file("sys/class/net/enp1s0/address", "52:54:00:00:00:01\n")
	b.file("sys/class/net/enp1s0/type", "1\n")
	b.file("sys/class/net/enp1s0/device/uevent", "")
	b.file("run/virtualfleet-network/x", "")
	b.file("var/lib/virtualfleet-network/x", "")
	return b, b.helper()
}

func (b *box) helper() *Helper {
	return &Helper{
		Node: Node{Root: b.root, Run: b.run, Nudge: func(string) {}}, Run: b.path(RunDir), State: b.path(StateDir),
		Patience: time.Minute, Settle: 100 * time.Millisecond, Log: slog.New(slog.DiscardHandler),
	}
}

func (b *box) path(name string) string { return filepath.Join(b.root, name) }

func (b *box) file(name, text string) {
	b.t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(b.path(name)), 0o755), os.WriteFile(b.path(name), []byte(text), 0o600)); err != nil {
		b.t.Fatal(err)
	}
}

func (b *box) read(name string) string {
	data, _ := os.ReadFile(b.path(name))
	return string(data)
}

func (b *box) set(change func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change()
}

func (b *box) holds() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.holder
}

func (b *box) run(_ context.Context, name string, args ...string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.calls = append(b.calls, name+" "+strings.Join(args, " "))
	last := args[len(args)-1]
	switch {
	case name == "ifup":
		return "ifup version 0.8.44\n", nil
	case name == "nmcli" || name == "networkctl":
		return "", errors.New("not found")
	case name == "systemd-run":
		command := args[slices.Index(args, "--")+1:]
		switch command[0] {
		case "ifdown":
			b.holder = ""
		case "ifup":
			if last == b.stubborn {
				return "", errors.New("ifup failed")
			}
			if strings.HasPrefix(last, "vfbr") {
				b.file("sys/class/net/"+last+"/address", "52:54:00:00:00:01\n")
			}
			b.file("run/network/ifstate", "lo=lo\n"+last+"="+last+"\n")
			if last != b.deaf {
				b.holder = last
			}
		}
		return "", nil
	case name == "ip" && slices.Contains(args, "-json"):
		text := strings.Join(args, " ")
		if !strings.Contains(text, "dev "+b.holder) || b.holder == "" {
			return "[]", nil
		}
		switch {
		case strings.Contains(text, "address"):
			return `[{"addr_info":[{"local":"192.0.2.7","prefixlen":24,"dynamic":true}]}]`, nil
		case strings.Contains(text, "-4 route"):
			return `[{"gateway":"192.0.2.1"}]`, nil
		case strings.Contains(text, "neigh"):
			return `[{"lladdr":"52:54:00:00:00:ff","state":["REACHABLE"]}]`, nil
		}
		return "[]", nil
	case name == "ip" && strings.HasPrefix(strings.Join(args, " "), "link delete"):
		return "", os.RemoveAll(b.path("sys/class/net/" + args[3]))
	}
	return "", nil
}

func (b *box) trial() *Trial {
	b.t.Helper()
	s, err := Read(b.path(RunDir), b.path(StateDir))
	if err != nil {
		b.t.Fatal(err)
	}
	return s.Trial
}

func (b *box) until(phase Phase) *Trial {
	b.t.Helper()
	for range 500 {
		if t := b.trial(); t != nil && t.Phase == phase {
			return t
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatalf("trial = %+v, want %s", b.trial(), phase)
	return nil
}

func (b *box) order(h *Helper, o Order) Answer {
	b.t.Helper()
	out := h.Handle(b.t.Context(), o)
	if out.Error != "" {
		b.t.Fatalf("%+v: %s", o, out.Error)
	}
	return out
}

func (b *box) asBefore() {
	b.t.Helper()
	if text := b.read("etc/network/interfaces"); text != interfacesBefore {
		b.t.Errorf("interfaces = %s", text)
	}
	if b.holds() != "enp1s0" {
		b.t.Errorf("%q has the address", b.holds())
	}
	for _, gone := range []string{"sys/class/net/vfbr0", "run/virtualfleet-network/plan.json", trialInterfaces} {
		if _, err := os.Stat(b.path(gone)); err == nil {
			b.t.Errorf("%s stays", gone)
		}
	}
}

func TestLifeOfABridge(t *testing.T) {
	b, h := newBox(t)
	if a := b.order(h, Order{Op: OpCheck, Card: "enp1s0"}); a.Bridge != "vfbr0" || a.Manager != "ifupdown" || b.trial() != nil {
		t.Errorf("check = %+v", a)
	}
	b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
	b.until(Waiting)
	if b.holds() != "vfbr0" || b.read("etc/network/interfaces") != interfacesBefore {
		t.Fatalf("a trial writes %s", b.read("etc/network/interfaces"))
	}
	if a := h.Handle(t.Context(), Order{Op: OpCreate, Card: "enp1s0"}); !strings.Contains(a.Error, "in progress") {
		t.Errorf("a second one = %+v", a)
	}
	b.order(h, Order{Op: OpKeep, Bridge: "vfbr0"})
	if text := b.read("etc/network/interfaces"); !strings.Contains(text, "auto vfbr0\niface vfbr0 inet dhcp\n") || strings.Contains(text, "iface enp1s0") {
		t.Errorf("interfaces = %s", text)
	}
	s, err := Read(b.path(RunDir), b.path(StateDir))
	if err != nil || s.Trial != nil || len(s.Bridges) != 1 || s.Bridges[0].Card != "enp1s0" {
		t.Fatalf("state = %+v %v", s, err)
	}

	h = b.helper() // another run
	b.order(h, Order{Op: OpRemove, Bridge: "vfbr0"})
	b.until(Waiting)
	b.order(h, Order{Op: OpUndo, Bridge: "vfbr0"})
	b.until(Undone)
	if b.holds() != "vfbr0" {
		t.Errorf("%q has the address", b.holds())
	}
	h.busy.Wait()
	b.order(h, Order{Op: OpRemove, Bridge: "vfbr0"})
	b.until(Waiting)
	b.order(h, Order{Op: OpKeep, Bridge: "vfbr0"})
	b.asBefore()
	if s, err = Read(b.path(RunDir), b.path(StateDir)); err != nil || len(s.Bridges) != 0 {
		t.Errorf("state = %+v %v", s, err)
	}
}

func TestATrialIsUndone(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(b *box, h *Helper)
		during  func(b *box, h *Helper)
		reason  string
		cause   Cause
	}{
		"nobody":         {func(_ *box, h *Helper) { h.Patience = 50 * time.Millisecond }, nil, "nobody confirmed in time", Expired},
		"someone":        {nil, func(b *box, h *Helper) { b.order(h, Order{Op: OpUndo, Bridge: "vfbr0"}) }, "someone canceled it", Canceled},
		"no address":     {func(b *box, _ *Helper) { b.deaf = "vfbr0" }, nil, "did not get its address 192.0.2.7 back", Failed},
		"the tool fails": {func(b *box, _ *Helper) { b.stubborn = "vfbr0" }, nil, "ifup failed", Failed},
	} {
		t.Run(name, func(t *testing.T) {
			b, h := newBox(t)
			if c.prepare != nil {
				c.prepare(b, h)
			}
			b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
			if c.during != nil {
				b.until(Waiting)
				c.during(b, h)
			}
			if got := b.until(Undone); !strings.Contains(got.Reason, c.reason) || got.Cause != c.cause {
				t.Errorf("reason = %q", got.Reason)
			}
			h.busy.Wait()
			b.asBefore()
			if a := h.Handle(t.Context(), Order{Op: OpKeep, Bridge: "vfbr0"}); a.Error == "" {
				t.Error("kept after the end")
			}
		})
	}
}

func TestAFileThatChangedDuringTheTrial(t *testing.T) {
	b, h := newBox(t)
	b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
	b.until(Waiting)
	b.file("etc/network/interfaces", interfacesBefore+"# mine\n")
	if a := h.Handle(t.Context(), Order{Op: OpKeep, Bridge: "vfbr0"}); !strings.Contains(a.Error, "changed during the trial") {
		t.Errorf("keep = %+v", a)
	}
	h.busy.Wait()
	if text := b.read("etc/network/interfaces"); text != interfacesBefore+"# mine\n" || b.holds() != "enp1s0" {
		t.Errorf("%s has the address, interfaces = %s", b.holds(), text)
	}
	if s, _ := Read(b.path(RunDir), b.path(StateDir)); len(s.Bridges) != 0 {
		t.Errorf("bridges = %+v", s.Bridges)
	}
}

func TestAHelperThatDied(t *testing.T) {
	b, h := newBox(t)
	b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
	b.until(Waiting)
	next := b.helper()
	if err := next.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := b.trial(); got.Phase != Undone || !strings.Contains(got.Reason, "interrupted") {
		t.Errorf("trial = %+v", got)
	}
	b.asBefore()
	if err := next.Recover(t.Context()); err != nil || b.trial().Phase != Undone { // nothing left
		t.Error(err)
	}
	h.decide <- false // the first one is only a test
	h.busy.Wait()
}

func TestTheLastResort(t *testing.T) {
	b, h := newBox(t)
	b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
	b.until(Waiting)
	b.set(func() { b.stubborn = "enp1s0" })
	b.order(h, Order{Op: OpUndo, Bridge: "vfbr0"})
	b.until(Broken)
	b.set(func() {
		for _, want := range []string{"ip address replace 192.0.2.7/24 dev enp1s0", "ip route replace default via 192.0.2.1 dev enp1s0"} {
			if !slices.Contains(b.calls, want) {
				t.Errorf("no %q in %q", want, b.calls)
			}
		}
	})
}

func TestCardsThatAreRefused(t *testing.T) {
	for words, prepare := range map[string]func(b *box){
		"Wi-Fi":                     func(b *box) { b.file("sys/class/net/enp1s0/wireless/x", "") },
		"already a bridge":          func(b *box) { b.file("sys/class/net/enp1s0/bridge/x", "") },
		"belongs to another":        func(b *box) { b.file("sys/class/net/enp1s0/master/x", "") },
		"in use by macvtap0":        func(b *box) { b.file("sys/class/net/enp1s0/upper_macvtap0/x", "") },
		"not an Ethernet card":      func(b *box) { b.file("sys/class/net/enp1s0/type", "772") },
		"disk of the node":          func(b *box) { b.file("proc/mounts", "nas:/root / nfs4 rw 0 0\n") },
		"a disk of the node is on":  func(b *box) { b.file("sys/class/iscsi_session/session1/x", "") },
		"on the network: it would":  func(b *box) { b.file("sys/block/nbd0/pid", "1") },
		"no address in IPv4":        func(b *box) { b.holder = "" },
		"this option":               func(b *box) { b.file("etc/network/interfaces", interfacesBefore+"    wpa-ssid home\n") },
		"line 9: the option":        func(b *box) { b.file("etc/network/interfaces", interfacesBefore+"    up ethtool -K enp1s0 gro off\n") },
		"cut with a backslash":      func(b *box) { b.file("etc/network/interfaces", interfacesBefore+"    up true \\\n    x\n") },
		"does not know how to move": func(b *box) { b.file("etc/network/interfaces", interfacesBefore+"iface enp1s0 inet6 v4tunnel\n") },
	} {
		b, h := newBox(t)
		prepare(b)
		for _, op := range []Op{OpCheck, OpCreate} {
			if a := h.Handle(t.Context(), Order{Op: op, Card: "enp1s0"}); !strings.Contains(a.Error, words) {
				t.Errorf("%s = %q, want %q", op, a.Error, words)
			}
		}
		if b.trial() != nil {
			t.Errorf("%s: a trial started", words)
		}
	}
	b, h := newBox(t)
	b.file("sys/class/net/vfbr0/address", "") // someone else's
	if a := b.order(h, Order{Op: OpCheck, Card: "enp1s0"}); a.Bridge != "vfbr1" {
		t.Errorf("bridge = %+v", a)
	}
	if a := h.Handle(t.Context(), Order{Op: OpRemove, Bridge: "vfbr0"}); !strings.Contains(a.Error, "did not make") {
		t.Errorf("remove = %+v", a)
	}
}

func TestOrders(t *testing.T) {
	_, h := newBox(t)
	for _, o := range []Order{
		{},
		{Op: "run", Card: "enp1s0"},
		{Op: OpCreate},
		{Op: OpCreate, Card: "../enp1s0"},
		{Op: OpCreate, Card: "a b"},
		{Op: OpCreate, Card: "-x"},
		{Op: OpCreate, Card: "enp1s0\n"},
		{Op: OpCreate, Card: "enp1s0", Bridge: "vfbr0"},
		{Op: OpCreate, Card: "sixteencharacter"},
		{Op: OpRemove, Bridge: "br0"},
		{Op: OpRemove, Bridge: "vfbr0/.."},
		{Op: OpKeep, Bridge: "vfbr"},
		{Op: OpKeep, Bridge: "vfbr0", Card: "enp1s0"},
	} {
		if a := h.Handle(t.Context(), o); a.Error != "unknown order" {
			t.Errorf("%+v = %+v", o, a)
		}
	}
}

func TestSocket(t *testing.T) {
	b, h := newBox(t)
	dir, err := os.MkdirTemp("", "vf") // short enough for macOS
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	socket := filepath.Join(dir, "s")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	allowed := true
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- h.Serve(ctx, l, func(*net.UnixConn) bool {
			mu.Lock()
			defer mu.Unlock()
			return allowed
		})
	}()
	if a, err := Ask(t.Context(), socket, Order{Op: OpCreate, Card: "enp1s0"}); err != nil || a.Bridge != "vfbr0" {
		t.Fatalf("answer = %+v %v", a, err)
	}
	b.until(Waiting)
	for _, text := range []string{`{"op":"check","card":"enp1s0","path":"/etc/shadow"}`, "x", fmt.Sprintf(`{"op":"check","card":"%s"}`, strings.Repeat("a", roothelper.MaxOrder))} {
		conn, err := net.Dial("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Write([]byte(text + "\n"))
		if n, err := conn.Read(make([]byte, 100)); err == nil {
			t.Errorf("%.40s: %d bytes of answer", text, n)
		}
		_ = conn.Close()
	}
	mu.Lock()
	allowed = false
	mu.Unlock()
	if a, err := Ask(t.Context(), socket, Order{Op: OpKeep, Bridge: "vfbr0"}); err == nil {
		t.Errorf("another account = %+v", a)
	}
	stop() // the end of the service undoes the trial
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := b.trial(); got.Phase != Undone {
		t.Errorf("trial = %+v", got)
	}
	b.asBefore()
}

// keepingAt is a helper that died while it kept a trial, after some of its steps: the
// files one by one, then what it remembers, then what the server reads.
func (b *box) keepingAt(h *Helper, steps int) {
	b.t.Helper()
	before, err := h.records()
	if err != nil {
		b.t.Fatal(err)
	}
	p := h.plan
	if err := roothelper.SaveJSON(filepath.Join(h.State, keepingFile), keeping{Plan: p, Records: before}, privateMode); err != nil {
		b.t.Fatal(err)
	}
	for i, f := range p.Kept {
		if i < steps {
			if err := h.Node.write([]File{f}); err != nil {
				b.t.Fatal(err)
			}
		}
	}
	if steps > len(p.Kept) {
		if err := h.Node.write(gone(p.Trial)); err != nil {
			b.t.Fatal(err)
		}
	}
	after := []Record{}
	if p.Action == Create {
		after = append(after, Record{Bridge: Bridge{Name: p.Bridge, Card: p.Card, Manager: p.Manager}, MAC: p.MAC, Kept: p.Kept})
	}
	if steps > len(p.Kept) {
		if err := roothelper.SaveJSON(filepath.Join(h.State, recordsFile), after, privateMode); err != nil {
			b.t.Fatal(err)
		}
	}
	if steps > len(p.Kept)+1 {
		if err := h.saveRecords(after); err != nil {
			b.t.Fatal(err)
		}
	}
}

const other = "iface enp1s0 inet6 auto\n"

// Whatever the moment when the helper dies, by itself or with the node, the files and
// what the server reads say the same.
func TestDyingWhileKeeping(t *testing.T) {
	for _, action := range []Action{Create, Remove} {
		for _, power := range []bool{false, true} {
			for steps := range 5 { // two files, and two more
				t.Run(fmt.Sprintf("%s/power cut %v/%d", action, power, steps), func(t *testing.T) {
					b, h := newBox(t)
					b.file("etc/network/interfaces.d/six", other)
					b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
					b.until(Waiting)
					if action == Remove {
						b.order(h, Order{Op: OpKeep, Bridge: "vfbr0"})
						h = b.helper()
						b.order(h, Order{Op: OpRemove, Bridge: "vfbr0"})
						b.until(Waiting)
					}
					if len(h.plan.Kept) != 2 {
						t.Fatalf("kept = %+v", h.plan.Kept)
					}
					main, six := b.read(interfacesFile), b.read("etc/network/interfaces.d/six")
					b.keepingAt(h, steps)
					b.set(func() { b.calls = nil })
					next := b.helper()
					if power {
						if err := os.RemoveAll(b.path(RunDir)); err != nil {
							t.Fatal(err)
						}
						b.file(RunDir+"/x", "")
						if err := next.Boot(t.Context()); err != nil {
							t.Fatal(err)
						}
					}
					if err := next.Recover(t.Context()); err != nil {
						t.Fatal(err)
					}
					if b.read(interfacesFile) != main || b.read("etc/network/interfaces.d/six") != six {
						t.Errorf("interfaces = %s%s", b.read(interfacesFile), b.read("etc/network/interfaces.d/six"))
					}
					s, err := Read(b.path(RunDir), b.path(StateDir))
					if err != nil || len(s.Bridges) != map[Action]int{Create: 0, Remove: 1}[action] || s.Trial.Active() {
						t.Errorf("state = %+v %v", s, err)
					}
					if _, err := os.Stat(b.path(StateDir + "/" + keepingFile)); err == nil {
						t.Error("the change is still being kept")
					}
					if want := map[Action]string{Create: "enp1s0", Remove: "vfbr0"}[action]; !power && b.holds() != want {
						t.Errorf("%q has the address", b.holds())
					}
					if flush := "ip address flush dev " + map[Action]string{Create: "vfbr0", Remove: "enp1s0"}[action] + " scope global"; !power && !slices.Contains(b.calls, flush) {
						t.Errorf("no %q in %q", flush, b.calls) // else two interfaces have the address
					}
					if !power && !slices.ContainsFunc(b.calls, func(c string) bool { return strings.Contains(c, "ifdown --force --interfaces=/"+trialInterfaces) }) {
						t.Errorf("the address is not given back in %q", b.calls)
					}
					h.decide <- false // the first one is only a test
					h.busy.Wait()
				})
			}
		}
	}
}

func TestDyingOnceItIsKept(t *testing.T) {
	b, h := newBox(t)
	b.order(h, Order{Op: OpCreate, Card: "enp1s0"})
	b.until(Waiting)
	trial, plan := b.read(RunDir+"/"+trialFile), b.read(RunDir+"/"+planFile)
	b.order(h, Order{Op: OpKeep, Bridge: "vfbr0"})
	b.file(RunDir+"/"+trialFile, trial) // it had no time to delete them
	b.file(RunDir+"/"+planFile, plan)
	if err := b.helper().Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s, err := Read(b.path(RunDir), b.path(StateDir)); err != nil || s.Trial != nil || len(s.Bridges) != 1 || b.holds() != "vfbr0" {
		t.Errorf("state = %+v %v, %s has the address", s, err, b.holds())
	}
}

// What someone else wrote in the files of the helper leads nowhere.
func TestForgedState(t *testing.T) {
	const victim = "etc/systemd/system/other.service"
	names := `"manager":"ifupdown","bridge":"vfbr0","card":"enp1s0","mac":"52:54:00:00:00:01"`
	for _, plan := range []string{
		`{"action":"create",` + names + `,"trial":[{"path":"` + victim + `"}]}`,
		`{"action":"create",` + names + `,"kept":[{"path":"etc/network/../systemd/system/other.service"}]}`,
		`{"action":"create","manager":"ifupdown","bridge":"vfbr0","card":"--all","mac":"52:54:00:00:00:01"}`,
		`{"action":"create","manager":"ifupdown","bridge":"docker0","card":"enp1s0","mac":"52:54:00:00:00:01"}`,
		`{"action":"create","manager":"NetworkManager","bridge":"vfbr0","card":"enp1s0","mac":"52:54:00:00:00:01","profiles":["a","b","c"]}`,
		`{"action":"create","manager":"systemd-networkd","bridge":"vfbr0","card":"enp1s0","mac":"x"}`,
	} {
		for _, file := range []string{RunDir + "/" + planFile, StateDir + "/" + keepingFile} {
			b, h := newBox(t)
			b.file(victim, "x")
			b.file(RunDir+"/"+trialFile, `{"action":"create","bridge":"vfbr0","card":"enp1s0","phase":"waiting"}`)
			text := plan
			if strings.HasSuffix(file, keepingFile) {
				text = `{"plan":` + plan + `}`
			}
			b.file(file, text)
			if err := h.Recover(t.Context()); err == nil || b.read(victim) != "x" || len(b.calls) != 0 {
				t.Errorf("%s in %s: %v, commands %q", plan, file, err, b.calls)
			}
		}
	}
	b, h := newBox(t)
	b.file(victim, "old")
	b.file("run/network/ifstate", "vfbr0=vfbr0\n")
	r := Record{Bridge: Bridge{Name: "vfbr0", Card: "enp1s0", Manager: "ifupdown"}, MAC: "52:54:00:00:00:01", Kept: []File{{Path: victim, Text: "old", Before: "new"}}}
	if err := h.saveRecords([]Record{r}); err != nil {
		t.Fatal(err)
	}
	if a := h.Handle(t.Context(), Order{Op: OpRemove, Bridge: "vfbr0"}); !strings.Contains(a.Error, "does not use") {
		t.Errorf("a forged record = %+v", a)
	}
}

func TestErrorsHoldNoValue(t *testing.T) {
	_, err := Run(t.Context(), "virtualfleet-no-such-program", "connection", "add", "save", "no", "password", "SECRET")
	if err == nil || strings.Contains(err.Error(), "SECRET") || !strings.Contains(err.Error(), "virtualfleet-no-such-program connection add") {
		t.Errorf("error = %v", err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "nmcli"), []byte("#!/bin/sh\necho \"Error: invalid value '$4'\" >&2\nexit 2\n"), 0o700); err != nil { //nolint:gosec // it must run
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if _, err := Run(t.Context(), "nmcli", "connection", "modify", "x", "SECRET"); err == nil || err.Error() != "nmcli connection modify: exit status 2" {
		t.Errorf("error = %v", err)
	}
	b, h := newBox(t)
	b.file(interfacesFile, interfacesBefore+"    up wpa SECRET enp1s0\n")
	if a := h.Handle(t.Context(), Order{Op: OpCheck, Card: "enp1s0"}); a.Error == "" || strings.Contains(a.Error, "SECRET") {
		t.Errorf("answer = %+v", a)
	}
}

func TestReadForgetsWhatWasUndone(t *testing.T) {
	run, state := t.TempDir(), t.TempDir()
	for _, c := range []struct {
		phase Phase
		ago   time.Duration
		told  bool
	}{{Undone, time.Minute, true}, {Undone, 2 * time.Hour, false}, {Broken, 2 * time.Hour, true}} {
		if err := roothelper.SaveJSON(filepath.Join(run, trialFile), Trial{Phase: c.phase, Started: time.Now().Add(-c.ago)}, publicMode); err != nil {
			t.Fatal(err)
		}
		if got, err := Read(run, state); err != nil || (got.Trial != nil) != c.told {
			t.Errorf("%s %s ago: %+v, %v", c.phase, c.ago, got.Trial, err)
		}
	}
}
