package access

import (
	"context"
	"time"
)

type openingKey struct{}

// WithOpening returns a context that tells when something opened the connection that it
// belongs to. It is asked only when it matters.
func WithOpening(ctx context.Context, at func() time.Time) context.Context {
	return context.WithValue(ctx, openingKey{}, at)
}

// OpenedAt tells when the connection opened, or nothing when it is not known. For the
// socket of the node, it is the session of whoever asks.
func OpenedAt(ctx context.Context) time.Time {
	if at, ok := ctx.Value(openingKey{}).(func() time.Time); ok {
		return at()
	}
	return time.Time{}
}

// OpeningNow is for a connection that has just been accepted.
func OpeningNow(ctx context.Context) context.Context {
	now := time.Now()
	return WithOpening(ctx, func() time.Time { return now })
}
