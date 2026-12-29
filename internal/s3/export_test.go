package s3

import (
	"context"
	"time"
)

// Fast tries again without waiting.
func Fast(b Bucket) *Client {
	c := New(b)
	c.wait = time.Millisecond
	return c
}

// Impatient gives up at once when nothing moves.
func Impatient(b Bucket, limit time.Duration) *Client {
	c := New(b).Once()
	c.stall = limit
	return c
}

// CreateInPieces is Create with small pieces.
func CreateInPieces(ctx context.Context, c *Client, name string, size int) *Upload {
	u := c.Create(ctx, name)
	u.size = size
	return u
}
