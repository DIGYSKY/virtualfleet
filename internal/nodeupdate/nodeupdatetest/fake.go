// Package nodeupdatetest replaces the helper of the updates in the tests.
package nodeupdatetest

import (
	"context"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
)

// Fake is a node that begins updates and never ends them by itself.
type Fake struct {
	mu    sync.Mutex
	state nodeupdate.State
	fail  error
}

// Update tells the state.
func (f *Fake) Update() (nodeupdate.State, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, nil
}

// InstallUpdate begins one.
func (f *Fake) InstallUpdate(_ context.Context, version string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	now := time.Now().UTC()
	f.state.Attempt = &nodeupdate.Attempt{
		ID: now.Format("20060102T150405Z"), From: "1.0.0", To: version, Phase: nodeupdate.Downloading, Started: now, Until: now.Add(time.Hour),
	}
	return nil
}

// SetUpdate replaces the state.
func (f *Fake) SetUpdate(s nodeupdate.State) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state = s
}

// FailUpdates makes the helper refuse every order.
func (f *Fake) FailUpdates(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}
