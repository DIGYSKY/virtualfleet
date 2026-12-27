package core

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Why the server ends a console.
var (
	ErrIdle     = errors.New("nobody used it for too long")
	ErrTaken    = errors.New("it was opened elsewhere")
	ErrStopping = errors.New("the server stops")
)

// maxNotice is how long before the end of an idle console its user is told.
const maxNotice = time.Minute

const maxConsoleText = 256

// ConsoleRequest chooses a console of one instance.
type ConsoleRequest struct {
	Name string
	Kind instance.Kind
	instance.ConsoleOptions
}

// Console is an open console, which ends by itself when nobody uses it. The
// caller must close it.
type Console struct {
	Mode instance.ConsoleMode // never empty
	// Idle receives the time left when nobody has used the console for a while.
	Idle <-chan time.Duration

	link  instance.Console
	ctx   context.Context //nolint:containedctx // its life is the one of the console
	end   context.CancelCauseFunc
	limit time.Duration
	warn  *time.Timer
	stop  *time.Timer
	close func() error
}

// Read gives what the console shows. It returns io.EOF once it has ended.
func (c *Console) Read(p []byte) (int, error) { return c.link.Read(p) }

// Write types something, which counts as using the console.
func (c *Console) Write(p []byte) (int, error) {
	c.Touch()
	return c.link.Write(p)
}

// Pass writes something that nobody typed: the protocol of a screen.
func (c *Console) Pass(p []byte) (int, error) { return c.link.Write(p) }

// Resize says how many characters the terminal of the user shows.
func (c *Console) Resize(columns, rows int) error { return c.link.Resize(columns, rows) }

// Touch says that someone is using the console.
func (c *Console) Touch() {
	if c.ctx.Err() == nil {
		c.warn.Reset(c.limit - notice(c.limit))
		c.stop.Reset(c.limit)
	}
}

// Ended is closed when the server ends the console: Cause then says why.
func (c *Console) Ended() <-chan struct{} { return c.ctx.Done() }

// Cause says why the console has ended.
func (c *Console) Cause() error { return context.Cause(c.ctx) }

// Close hangs up. It may be called more than once.
func (c *Console) Close() error { return c.close() }

func notice(limit time.Duration) time.Duration { return min(maxNotice, limit/2) }

// Console opens a console on a managed instance, until ctx ends (EF-12).
func (s *Service) Console(ctx context.Context, req ConsoleRequest) (*Console, error) {
	if len(req.Shell) > maxConsoleText || len(req.User) > maxConsoleText {
		return nil, invalid("the shell and the user must hold %d characters at most", maxConsoleText)
	}
	i, err := s.checkAction(ctx, ActionRequest{Name: req.Name, Kind: req.Kind})
	if err != nil {
		return nil, err
	}
	if !mayEnter(ctx, i.Spec) {
		return nil, instance.Errorf(instance.CodeForbidden, "%q has every right on the node: only an administrator may open its console", i.Name)
	}
	opts := req.ConsoleOptions
	if opts.Mode == "" {
		opts.Mode = instance.Shell
		if i.Kind == instance.VM {
			opts.Mode = instance.Serial
		}
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return nil, err
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	only := "" // a serial console only has room for one
	if opts.Mode == instance.Serial {
		only = i.ID
		s.consoles.free(only)
	}
	link, err := s.agent.Console(ctx, target, opts)
	if err != nil {
		return nil, err
	}
	c := s.consoles.open(ctx, link, time.Duration(settings.ConsoleIdleMinutes)*time.Minute, only)
	c.Mode = opts.Mode
	return c, nil
}

// mayEnter says whether who asks may open a terminal in an instance. In a
// privileged container, this is worth the rights of an administrator.
func mayEnter(ctx context.Context, spec instance.Spec) bool {
	actor, known := access.Of(ctx)
	return !spec.Privileged || !known || actor.Role.Allows(access.Admin)
}

// consoles knows the open consoles.
type consoles struct {
	mu      sync.Mutex
	stopped bool
	all     map[*Console]string // with what only one of them may hold, if anything
	left    sync.Cond           // when one closes
}

func (l *consoles) open(ctx context.Context, link instance.Console, limit time.Duration, only string) *Console {
	idle := make(chan time.Duration, 1)
	c := &Console{Idle: idle, link: link, limit: limit}
	c.ctx, c.end = context.WithCancelCause(ctx)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.all == nil {
		l.all, l.left.L = map[*Console]string{}, &l.mu
	}
	if l.stopped {
		c.end(ErrStopping)
	}
	l.release(only) // opened at the same time
	l.all[c] = only
	c.warn = time.AfterFunc(limit-notice(limit), func() {
		select {
		case idle <- notice(limit):
		default: // told already
		}
	})
	c.stop = time.AfterFunc(limit, func() { c.end(ErrIdle) })
	c.close = sync.OnceValue(func() error {
		c.end(nil)
		c.warn.Stop()
		c.stop.Stop()
		err := link.Close()
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.all, c)
		l.left.Broadcast()
		return err
	})
	return c
}

// free ends the console that holds something only one may hold.
func (l *consoles) free(only string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.release(only)
}

// release must be called with the lock held.
func (l *consoles) release(only string) {
	for other, held := range l.all {
		if only != "" && held == only {
			other.end(ErrTaken)
		}
	}
}

// end tells every console that the server stops.
func (l *consoles) end() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stopped = true
	for c := range l.all {
		c.end(ErrStopping)
	}
}

// close ends every console and waits until they are closed.
func (l *consoles) close() {
	l.end()
	l.mu.Lock()
	defer l.mu.Unlock()
	for len(l.all) > 0 {
		l.left.Wait()
	}
}
