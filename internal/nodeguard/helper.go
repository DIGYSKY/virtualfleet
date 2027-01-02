package nodeguard

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

const (
	idle     = 20 * time.Second
	patience = time.Minute
	// maxState is far more than what a node with thousands of ports says.
	maxState = 4 << 20
)

// Helper answers the server. It is the only part that runs as root.
type Helper struct {
	Machine Machine
	Log     *slog.Logger
}

// NewHelper returns the helper of this node.
func NewHelper(log *slog.Logger) *Helper { return &Helper{Machine: NewMachine(), Log: log} }

// Handle carries out one order.
func (h *Helper) Handle(ctx context.Context, o Order) Answer {
	if o.Op != OpLook {
		return Answer{Error: "unknown order"}
	}
	state, err := h.Machine.Look(ctx)
	if err != nil {
		h.Log.Error("cannot look at the node", "error", err)
		return Answer{Error: err.Error()}
	}
	return Answer{State: state}
}

// Serve answers on the socket until nobody asks anything.
func (h *Helper) Serve(ctx context.Context, l *net.UnixListener, allowed roothelper.Allowed) error {
	defer context.AfterFunc(ctx, func() { _ = l.SetDeadline(time.Now()) })()
	var busy sync.WaitGroup
	defer busy.Wait()
	for ctx.Err() == nil {
		_ = l.SetDeadline(time.Now().Add(idle))
		conn, err := l.AcceptUnix()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return nil
		}
		if err != nil {
			return err
		}
		busy.Go(func() { h.answer(ctx, conn, allowed) })
	}
	return nil
}

func (h *Helper) answer(ctx context.Context, conn *net.UnixConn, allowed roothelper.Allowed) {
	defer func() { _ = conn.Close() }()
	if !allowed(conn) {
		h.Log.Warn("an account that may not ask tried")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	roothelper.Answer(conn, func(o Order) Answer { return h.Handle(ctx, o) })
}

// Ask asks the helper of this node what it is exposed to.
func Ask(ctx context.Context, socket string) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	return roothelper.AskLong[Answer](ctx, socket, Order{Op: OpLook}, maxState)
}
