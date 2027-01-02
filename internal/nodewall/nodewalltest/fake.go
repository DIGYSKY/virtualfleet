// Package nodewalltest replaces the firewall of the node in the tests.
package nodewalltest

import (
	"fmt"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
)

// Fake is a node whose firewall is only told.
type Fake struct {
	mu     sync.Mutex
	state  nodewall.State
	before nodewall.Config
	log    []nodewall.Refusal
	fail   error
	count  int
}

// Set replaces the firewall.
func (f *Fake) Set(c nodewall.Config) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.count++
	f.state = nodewall.State{Config: c, Revision: fmt.Sprint(f.count), Drivers: []nodewall.Driver{
		{
			Name: "ufw", Installed: true, Active: c.Enabled && c.Driver == "ufw", Package: "ufw",
			Capabilities: nodewall.Capabilities{Protocols: []string{"tcp", "udp", "esp"}, Logging: []string{"off", "low", "medium", "high", "full"}, LogAll: true},
		},
		{
			Name: "nftables", Installed: true, Active: c.Enabled && c.Driver == "nftables", Package: "nftables",
			Capabilities: nodewall.Capabilities{Protocols: []string{"tcp", "udp", "icmp"}, Logging: []string{"off", "low", "medium"}, Redirects: true},
		},
	}}
}

// Fail makes every order fail.
func (f *Fake) Fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}

// Change changes the state as the test likes.
func (f *Fake) Change(change func(*nodewall.State)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(&f.state)
}

// SetLog replaces the journal.
func (f *Fake) SetLog(list []nodewall.Refusal) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = list
}

// Wall carries out an order.
func (f *Fake) Wall(o nodewall.Order) (nodewall.Answer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nodewall.Answer{}, f.fail
	}
	switch o.Op {
	case nodewall.OpLog:
		return nodewall.Answer{Log: f.log}, nil
	case nodewall.OpMend:
		if f.state.Driver == "" {
			return nodewall.Answer{}, nil
		}
	case nodewall.OpApply:
		now := time.Now().UTC()
		f.before, f.state.Config = f.state.Config, *o.Config
		f.count++
		f.state.Revision = fmt.Sprint(f.count)
		f.state.Trial = &nodewall.Trial{ID: fmt.Sprintf("trial%d", f.count), Phase: nodewall.Waiting, Started: now, Applied: now, Deadline: now.Add(nodewall.Patience)}
	case nodewall.OpKeep:
		f.state.Trial, f.state.Managed = nil, true
	case nodewall.OpUndo:
		f.state.Config = f.before
		t := *f.state.Trial
		t.Phase, t.Cause = nodewall.Undone, nodewall.Canceled
		f.state.Trial = &t
	case nodewall.OpRead:
	}
	out := f.state
	return nodewall.Answer{State: &out}, nil
}
