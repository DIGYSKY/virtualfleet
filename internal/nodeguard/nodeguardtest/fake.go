// Package nodeguardtest replaces the look at the node in the tests.
package nodeguardtest

import (
	"context"
	"sync"

	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
)

// Fake is a node that is exposed to what the test says.
type Fake struct {
	mu    sync.Mutex
	state nodeguard.State
	fail  error
}

// Exposure tells it.
func (f *Fake) Exposure(context.Context) (nodeguard.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.fail
}

// SetExposure replaces it.
func (f *Fake) SetExposure(s nodeguard.State, fail error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state, f.fail = s, fail
}
