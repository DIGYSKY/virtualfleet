// Package nodebridgetest replaces the helper of the network in the tests.
package nodebridgetest

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
)

// Fake does at once what the helper takes seconds to do.
type Fake struct {
	mu     sync.Mutex
	state  nodebridge.State
	orders []nodebridge.Order
	fail   error
}

// Bridges tells the state.
func (f *Fake) Bridges() (nodebridge.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, nil
}

// ChangeBridge carries out an order.
func (f *Fake) ChangeBridge(_ context.Context, o nodebridge.Order) (nodebridge.Answer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.orders = append(f.orders, o)
	if f.fail != nil {
		return nodebridge.Answer{}, f.fail
	}
	t := f.state.Trial
	trial := func(action nodebridge.Action, bridge, card string, phase nodebridge.Phase) {
		f.state.Trial = &nodebridge.Trial{Action: action, Bridge: bridge, Card: card, Phase: phase}
	}
	switch o.Op {
	case nodebridge.OpCreate:
		trial(nodebridge.Create, "vfbr0", o.Card, nodebridge.Waiting)
		f.state.Trial.Deadline = time.Now().Add(time.Minute)
	case nodebridge.OpRemove:
		trial(nodebridge.Remove, o.Bridge, f.state.Bridges[0].Card, nodebridge.Waiting)
		f.state.Trial.Deadline = time.Now().Add(time.Minute)
	case nodebridge.OpKeep:
		f.state = nodebridge.State{}
		if t.Action == nodebridge.Create {
			f.state.Bridges = []nodebridge.Bridge{{Name: t.Bridge, Card: t.Card, Manager: "systemd-networkd"}}
		}
	case nodebridge.OpUndo:
		trial(t.Action, t.Bridge, t.Card, nodebridge.Undone)
		f.state.Trial.Cause, f.state.Trial.Reason = nodebridge.Canceled, "someone canceled it"
	}
	return nodebridge.Answer{Bridge: "vfbr0", Manager: "systemd-networkd"}, nil
}

// Set replaces the state.
func (f *Fake) Set(s nodebridge.State) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = s
}

// Fail makes the helper refuse everything, or work again if err is nil.
func (f *Fake) Fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}

// Orders gives what the helper was asked.
func (f *Fake) Orders() []nodebridge.Order {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.orders)
}
