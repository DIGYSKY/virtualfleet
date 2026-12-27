package accounts

import (
	"context"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	codeWithin = 5 * time.Minute // how long someone has to type their code
	maxHalfway = 1000
)

// halfway keeps the logins that wait for the code of the double authentication.
// One that never gets it says that someone else may know the password: the audit
// log must have it.
type halfway struct {
	mu     sync.Mutex
	timers map[string]*time.Timer
	within time.Duration
}

func halfwayKey(ctx context.Context, a store.Account) string {
	return a.ID + " " + network(access.OriginOf(ctx).Address)
}

// halfway waits for the code of a login whose password is right.
func (k *Keeper) halfway(ctx context.Context, a store.Account) {
	h, key := &k.half, halfwayKey(ctx, a)
	ctx = context.WithoutCancel(ctx)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.timers[key] != nil {
		return
	}
	record := func() {
		k.Record(ctx, store.AuditEntry{
			Action: "openSession", Target: a.Name, Result: store.AuditRefused, Code: string(instance.CodeCodeRequired),
			Message: "the password was right, but no code followed",
		})
	}
	if len(h.timers) >= maxHalfway {
		record()
		return
	}
	h.timers[key] = time.AfterFunc(h.within, func() {
		h.mu.Lock()
		delete(h.timers, key)
		h.mu.Unlock()
		record()
	})
}

// finished says that a code came, right or wrong: the log has it.
func (k *Keeper) finished(ctx context.Context, a store.Account) {
	h, key := &k.half, halfwayKey(ctx, a)
	h.mu.Lock()
	defer h.mu.Unlock()
	if timer := h.timers[key]; timer != nil {
		timer.Stop()
		delete(h.timers, key)
	}
}
