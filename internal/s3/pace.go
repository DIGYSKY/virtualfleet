package s3

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"
)

var errStalled = errors.New("nothing moves any more")

// watcher ends a request when nothing moves for too long.
type watcher struct {
	limit time.Duration
	timer *time.Timer
	stop  func()
}

func watch(ctx context.Context, limit time.Duration) (context.Context, *watcher) {
	ctx, cancel := context.WithCancelCause(ctx)
	w := &watcher{limit: limit}
	w.timer = time.AfterFunc(limit, func() { cancel(errStalled) })
	w.stop = func() { w.timer.Stop(); cancel(nil) }
	return ctx, w
}

// moving is a body that a watcher looks at.
type moving struct {
	from  io.Reader
	w     *watcher
	close io.Closer // the end of the request, for the body of an answer
}

func (m *moving) Read(p []byte) (int, error) {
	n, err := m.from.Read(p)
	if n > 0 {
		m.w.timer.Reset(m.w.limit)
	}
	return n, err
}

func (m *moving) Close() error {
	if m.close == nil {
		return nil // the answer is still to come
	}
	defer m.w.stop()
	return m.close.Close()
}

// pacers holds back what goes to each bucket, whoever sends it.
var pacers sync.Map

type pacer struct {
	mu   sync.Mutex
	next time.Time // when the line is free again
}

const paceStep = 16 << 10 // bytes between two waits

// paced reads no faster than the bucket allows.
func paced(ctx context.Context, b Bucket, from io.Reader) io.Reader {
	if b.UploadLimit <= 0 {
		return from
	}
	one, _ := pacers.LoadOrStore(b.String(), &pacer{})
	return &pacedReader{ctx: ctx, from: from, pacer: one.(*pacer), each: float64(b.UploadLimit) * 1e6 / 8} //nolint:forcetypeassert // only these are in it
}

type pacedReader struct {
	ctx   context.Context //nolint:containedctx // an io.Reader has no other way
	from  io.Reader
	pacer *pacer
	each  float64 // bytes each second
}

func (r *pacedReader) Read(p []byte) (int, error) {
	n, err := r.from.Read(p[:min(len(p), paceStep)])
	if n == 0 {
		return n, err
	}
	r.pacer.mu.Lock()
	now := time.Now()
	if r.pacer.next.Before(now) {
		r.pacer.next = now
	}
	wait := r.pacer.next.Sub(now)
	r.pacer.next = r.pacer.next.Add(time.Duration(float64(n) / r.each * float64(time.Second)))
	r.pacer.mu.Unlock()
	if wait > 0 {
		select {
		case <-r.ctx.Done():
			return 0, r.ctx.Err()
		case <-time.After(wait):
		}
	}
	return n, err
}
