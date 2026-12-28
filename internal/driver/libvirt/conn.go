// Package libvirt drives KVM virtual machines through libvirt's RPC protocol,
// without cgo (ADR-0005).
package libvirt

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
)

// DefaultSockets are tried in order: the modular daemon, then the monolithic one.
var DefaultSockets = []string{"/run/libvirt/virtqemud-sock", "/run/libvirt/libvirt-sock"}

// Programs are the daemons themselves: a node that has none was never meant to run VMs.
var Programs = []string{"/usr/sbin/libvirtd", "/usr/sbin/virtqemud"}

const dialTimeout = 5 * time.Second

// ErrUnavailable means no libvirt daemon could be reached.
var ErrUnavailable = errors.New("libvirt is not available")

// Conn is a connection to qemu:///system. It opens on the first call and
// reopens after libvirt has gone away. It is safe for concurrent use.
type Conn struct {
	dials []dialer // tried in order
	paths []string // of the sockets of this node
	// patience is how long a daemon that nobody vouches for has to open a session:
	// it may never answer. Without it, the daemon is trusted.
	patience time.Duration

	mu     sync.Mutex
	client *golibvirt.Libvirt
	raw    net.Conn // under the client

	opening     net.Conn // on which a session opens: a daemon that waits for another may take long
	closes      int      // calls of Close: a session that began to open before the last one must not go on
	openingLock sync.Mutex
}

// NewConn prepares a connection. Without sockets, DefaultSockets are used.
func NewConn(sockets ...string) *Conn {
	if len(sockets) == 0 {
		sockets = DefaultSockets
	}
	c := &Conn{paths: sockets}
	for _, path := range sockets {
		c.dials = append(c.dials, func(ctx context.Context) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		})
	}
	return c
}

// dialer reaches a libvirt daemon.
type dialer func(ctx context.Context) (net.Conn, error)

// Dial is what the library wants.
func (d dialer) Dial() (net.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	return d(ctx)
}

// Close disconnects from libvirt. A later call would connect again.
func (c *Conn) Close() error {
	c.openingLock.Lock()
	c.closes++
	if c.opening != nil {
		_ = c.opening.Close() // whoever waits for it holds the other lock
	}
	c.openingLock.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	client := c.client
	c.client = nil
	if client == nil || !client.IsConnected() {
		return nil
	}
	if c.patience > 0 {
		return c.raw.Close()
	}
	return client.Disconnect()
}

// setOpening tells Close about conn, or closes it when Close came since closes was read.
func (c *Conn) setOpening(conn net.Conn, closes int) {
	c.openingLock.Lock()
	defer c.openingLock.Unlock()
	c.opening = conn
	if conn != nil && c.closes != closes {
		_ = conn.Close()
	}
}

func (c *Conn) connect(ctx context.Context) (*golibvirt.Libvirt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil { // nobody waits for it anymore
		return nil, err
	}
	c.openingLock.Lock()
	closes := c.closes
	c.openingLock.Unlock()
	defer c.setOpening(nil, closes)
	if c.client != nil && c.client.IsConnected() {
		return c.client, nil
	}
	c.client = nil

	var errs []error
	for _, dial := range c.dials {
		var raw net.Conn
		var hurry *time.Timer // the library reads again after a deadline: only the end of the connection stops it
		client := golibvirt.NewWithDialer(dialer(func(ctx context.Context) (conn net.Conn, err error) {
			if conn, err = dial(ctx); err == nil && c.patience > 0 {
				hurry = time.AfterFunc(c.patience, func() { _ = conn.Close() })
			}
			raw = conn
			c.setOpening(conn, closes)
			return conn, err
		}))
		if err := client.ConnectToURI(golibvirt.QEMUSystem); err != nil {
			errs = append(errs, err)
			if raw != nil {
				_ = raw.Close()
			}
			continue
		}
		if hurry != nil {
			hurry.Stop()
		}
		c.client, c.raw = client, raw
		return client, nil
	}
	return nil, fmt.Errorf("%w: %w", ErrUnavailable, errors.Join(errs...))
}

// call runs one libvirt request. The library knows nothing about contexts: when
// ctx ends first, the request goes on in the background and its result is lost.
func call[T any](ctx context.Context, c *Conn, fn func(*golibvirt.Libvirt) (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	done := make(chan result, 1)
	go func() {
		client, err := c.connect(ctx)
		if err != nil {
			done <- result{err: err}
			return
		}
		value, err := fn(client)
		if err != nil && !client.IsConnected() {
			err = fmt.Errorf("%w: connection lost: %w", ErrUnavailable, err)
		}
		done <- result{value, err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		if c.patience > 0 && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			go func() { _ = c.Close() }() // or the request would wait forever
		}
		return zero, ctx.Err()
	}
}

// Version returns the version of the libvirt daemon.
func (c *Conn) Version(ctx context.Context) (string, error) {
	v, err := call(ctx, c, (*golibvirt.Libvirt).ConnectGetLibVersion)
	if err != nil {
		return "", fmt.Errorf("get libvirt version: %w", err)
	}
	return fmt.Sprintf("%d.%d.%d", v/1_000_000, v/1000%1000, v%1000), nil
}
