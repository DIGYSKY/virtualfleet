package nodewall

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// machine is a node with UFW and nft, which only tell what they are asked.
type machine struct {
	*testing.T
	h *Helper

	mu    sync.Mutex
	calls []string
	table string
	fail  func(call string) error
}

func newMachine(t *testing.T) *machine {
	t.Helper()
	m := &machine{T: t}
	root := t.TempDir()
	for _, path := range []string{"usr/sbin/ufw", "usr/sbin/nft"} {
		write(t, root, path, "")
	}
	write(t, root, ufwConf, "ENABLED=no\nLOGLEVEL=low\n")
	write(t, root, ufwDefaults, "IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\nDEFAULT_OUTPUT_POLICY=\"ACCEPT\"\nDEFAULT_FORWARD_POLICY=\"DROP\"\n")
	write(t, root, ufwRules, tupleMark+"allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in\n")
	write(t, root, ufwRules6, tupleMark+"allow tcp 22 ::/0 any ::/0 in\n")
	m.h = &Helper{Node: Node{Root: root, State: t.TempDir(), Run: m.run}, Run: t.TempDir(), Patience: time.Minute, Log: slog.New(slog.NewTextHandler(t.Output(), nil))}
	// A trial still writes to the log once it told its end: no test ends before it.
	quit := make(chan struct{})
	m.h.stop = quit
	t.Cleanup(func() {
		close(quit)
		m.h.busy.Wait()
	})
	return m
}

func (m *machine) run(_ context.Context, input, name string, args ...string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	call := name + " " + strings.Join(args, " ")
	if m.fail != nil {
		if err := m.fail(call); err != nil {
			return "", err
		}
	}
	switch {
	case call == "nft --file -":
		if m.table = input; input == nftEmpty {
			m.table = ""
			call = "nft empty"
		}
	case strings.HasPrefix(call, "nft --stateless --terse list table"):
		return m.table, nil
	case strings.HasPrefix(call, "nft --stateless"), strings.HasPrefix(call, "nft --check"):
		return "", nil
	}
	m.calls = append(m.calls, call)
	return "", nil
}

func (m *machine) told() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := strings.Join(m.calls, "; ")
	m.calls = nil
	return out
}

func (m *machine) do(o Order) State {
	m.Helper()
	a := m.h.Handle(m.Context(), o)
	if a.Error != "" {
		m.Fatal(a.Error)
	}
	return *a.State
}

func (m *machine) until(phase Phase) State {
	m.Helper()
	for range 500 {
		if s := m.do(Order{Op: OpRead}); s.Trial != nil && s.Trial.Phase == phase {
			return s
		}
		time.Sleep(5 * time.Millisecond)
	}
	m.Fatalf("never %s: %+v", phase, m.do(Order{Op: OpRead}).Trial)
	return State{}
}

func (m *machine) try(c Config) State {
	m.Helper()
	m.do(Order{Op: OpApply, Config: &c, Revision: m.do(Order{Op: OpRead}).Revision})
	return m.until(Waiting)
}

func (m *machine) files() string {
	m.Helper()
	var out strings.Builder
	for _, path := range (ufw{}).files() {
		text, err := m.h.Node.text(path)
		if err != nil {
			m.Fatal(err)
		}
		out.WriteString(text)
	}
	return out.String()
}

func TestHelperKeeps(t *testing.T) {
	m := newMachine(t)
	s := m.do(Order{Op: OpRead})
	if s.Driver != "ufw" || s.Enabled || s.Managed || len(s.Rules) != 1 || len(s.Drivers) != 2 || !s.Drivers[0].Installed || s.Drivers[0].Active {
		t.Fatalf("%+v", s)
	}
	c := s.Config
	c.Enabled = true
	c.Rules = append([]Rule{{Action: Allow, Direction: In, Protocol: "tcp", Ports: "443", Disabled: true, Comment: "later"}}, c.Rules...)
	c.Defaults.Published = Deny
	s = m.try(c)
	if len(s.Rules) != 2 || !s.Rules[0].Disabled || s.Defaults.Published != Deny {
		t.Errorf("the trial does not show what it tries: %+v", s.Config)
	}
	if got := m.told(); got != "ufw logging low; nft --file -; ufw reload" {
		t.Errorf("calls = %s", got)
	}
	if !strings.Contains(m.files(), "ENABLED=yes") {
		t.Error("UFW is off")
	}
	if a := m.h.Handle(t.Context(), Order{Op: OpApply, Config: &c, Revision: s.Revision}); !strings.Contains(a.Error, "in progress") {
		t.Errorf("two at once: %+v", a)
	}
	if a := m.h.Handle(t.Context(), Order{Op: OpKeep, Trial: "another"}); a.Error == "" {
		t.Error("kept another one")
	}
	s = m.do(Order{Op: OpKeep, Trial: s.Trial.ID})
	if s.Trial != nil || !s.Managed || len(s.Rules) != 2 || !s.Rules[0].Disabled || s.Defaults.Published != Deny || !s.Drivers[0].Active {
		t.Errorf("%+v", s)
	}
	if u, err := m.h.undo(); u != nil || err != nil {
		t.Errorf("it can still be undone: %+v %v", u, err)
	}
	// Someone else adds a rule: nothing applies to what was read before.
	text, _ := m.h.Node.text(ufwRules)
	write(t, m.h.Node.Root, ufwRules, text+tupleMark+"deny any any 0.0.0.0/0 any 9.9.9.9 in\n")
	if a := m.h.Handle(t.Context(), Order{Op: OpApply, Config: &c, Revision: s.Revision}); !a.Stale || a.Error == "" {
		t.Errorf("%+v", a)
	}
	if s = m.do(Order{Op: OpRead}); len(s.Rules) != 3 || !s.Rules[0].Disabled {
		t.Errorf("%+v", s.Rules)
	}
}

func TestHelperGoesBack(t *testing.T) {
	for name, one := range map[string]struct {
		prepare func(m *machine)
		end     func(m *machine, id string)
		cause   Cause
	}{
		"canceled": {end: func(m *machine, id string) { m.do(Order{Op: OpUndo, Trial: id}) }, cause: Canceled},
		"expired":  {prepare: func(m *machine) { m.h.Patience = 200 * time.Millisecond }, cause: Expired},
		"stopped": {prepare: func(m *machine) {
			ctx, cancel := context.WithCancel(m.Context())
			m.h.stop = ctx.Done()
			time.AfterFunc(200*time.Millisecond, cancel)
		}, cause: Failed},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine(t)
			before, state := m.files(), m.do(Order{Op: OpRead})
			if one.prepare != nil {
				one.prepare(m)
			}
			c, _, err := state.Translate("nftables")
			if err != nil {
				t.Fatal(err)
			}
			c.Enabled = true
			s := m.try(c)
			if one.end != nil {
				one.end(m, s.Trial.ID)
			}
			s = m.until(Undone)
			if s.Trial.Cause != one.cause || s.Revision != state.Revision || m.files() != before || m.table != "" {
				t.Errorf("%+v\n%s", s, m.files())
			}
			if u, _ := m.h.undo(); u != nil {
				t.Error("it would go back again")
			}
		})
	}
}

func TestHelperFails(t *testing.T) {
	m := newMachine(t)
	before := m.files()
	broken := true
	m.fail = func(call string) error {
		if broken && call == "ufw reload" {
			broken = false
			return errors.New("ufw: no such module")
		}
		return nil
	}
	c := m.do(Order{Op: OpRead}).Config
	c.Enabled = true
	m.do(Order{Op: OpApply, Config: &c, Revision: m.do(Order{Op: OpRead}).Revision})
	if s := m.until(Undone); s.Trial.Cause != Failed || !strings.Contains(s.Trial.Reason, "no such module") || m.files() != before {
		t.Errorf("%+v", s.Trial)
	}
	m.fail = func(call string) error {
		if strings.HasPrefix(call, "ufw") {
			return errors.New("ufw: broken")
		}
		return nil
	}
	m.do(Order{Op: OpApply, Config: &c, Revision: m.do(Order{Op: OpRead}).Revision})
	m.until(Broken)
	if u, _ := m.h.undo(); u == nil {
		t.Error("the next one could not go back")
	}
}

func TestHelperAfterAPowerCut(t *testing.T) {
	m := newMachine(t)
	before := m.files()
	c := m.do(Order{Op: OpRead}).Config
	c.Enabled = true
	m.try(c)
	m.told()
	next := &Helper{Node: m.h.Node, Run: t.TempDir(), Patience: time.Minute, Log: m.h.Log}
	if err := next.Boot(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := m.told(); got != "" || m.files() != before {
		t.Errorf("calls = %s, files = %s", got, m.files())
	}
	if s := next.Handle(t.Context(), Order{Op: OpRead}).State; s == nil || s.Trial == nil || s.Trial.Phase != Undone || s.Trial.Reason == "" {
		t.Errorf("nobody learns it: %+v", s)
	}
	m.told()
	if err := next.Load(t.Context()); err != nil || m.told() != "" {
		t.Errorf("it loads what does not count: %v", err)
	}
	// What is written there is not trusted.
	if err := next.putBack(undoing{Files: []File{{Path: "etc/passwd", Text: "x"}}}); err == nil {
		t.Error("it writes anywhere")
	}
	if _, err := os.Stat(filepath.Join(m.h.Node.Root, "etc/passwd")); err == nil {
		t.Error("it wrote")
	}
}

func TestHelperMends(t *testing.T) {
	m := newMachine(t)
	c, _, _ := m.do(Order{Op: OpRead}).Translate("nftables")
	c.Enabled = true
	s := m.try(c)
	m.do(Order{Op: OpKeep, Trial: s.Trial.ID})
	m.told()
	m.do(Order{Op: OpMend})
	if got := m.told(); got != "" {
		t.Errorf("nothing changed, and %s", got)
	}
	m.table = ""
	m.do(Order{Op: OpMend})
	if got := m.told(); got != "nft --file -" || m.table == "" {
		t.Errorf("calls = %s", got)
	}
}

func TestHelperRefuses(t *testing.T) {
	m := newMachine(t)
	c, _, _ := m.do(Order{Op: OpRead}).Translate("nftables")
	c.Redirects = []Redirect{{Protocol: "tcp", Port: 80, To: "10.0.0.1:80"}}
	revision := m.do(Order{Op: OpRead}).Revision
	if a := m.h.Handle(t.Context(), Order{Op: OpApply, Config: &c, Revision: revision}); !strings.Contains(a.Error, "ip_forward") {
		t.Errorf("%+v", a)
	}
	for _, o := range []Order{{Op: "flush"}, {Op: OpApply}, {Op: OpKeep}, {Op: OpUndo}} {
		if a := m.h.Handle(t.Context(), o); a.Error == "" {
			t.Errorf("%s: %+v", o.Op, a)
		}
	}
	write(t, m.h.Node.Root, "usr/sbin/firewalld", "")
	write(t, m.h.Node.Root, "run/firewalld/locked", "")
	c.Redirects = nil
	if a := m.h.Handle(t.Context(), Order{Op: OpApply, Config: &c, Revision: revision}); !strings.Contains(a.Error, "firewalld") || m.do(Order{Op: OpRead}).Blocker != "firewalld" {
		t.Errorf("%+v", a)
	}
}

func TestWithDisabled(t *testing.T) {
	a, b, c := Rule{Ports: "1"}, Rule{Ports: "2", Disabled: true}, Rule{Ports: "3"}
	for name, one := range map[string]struct{ now, want []Rule }{
		"as it was":       {[]Rule{a, c}, []Rule{a, b, c}},
		"the first left":  {[]Rule{c}, []Rule{b, c}},
		"another one now": {[]Rule{{Ports: "9"}, a, c}, []Rule{{Ports: "9"}, a, b, c}},
	} {
		if got := withDisabled(one.now, []Rule{a, b, c}); !slices.Equal(got, one.want) {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestComment(t *testing.T) {
	r := Rule{Action: Allow, Direction: In, Comment: "accès à distance"}
	if got := tuple(r, false); !strings.HasSuffix(got, hex.EncodeToString([]byte("accès à distance"))) {
		t.Error(got)
	}
}
