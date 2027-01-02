package proxy

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"time"
)

// accept shares the connections of a port.
func (p *Proxy) accept(open *port) {
	for {
		conn, err := open.listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // too many open files, for instance
			p.log.Warn("cannot accept a connection", "error", err)
			time.Sleep(drainInterval)
			continue
		}
		go func() {
			defer func() { _ = conn.Close() }()
			if r, _, _ := open.route("", conn.RemoteAddr().String()); r != nil {
				r.relay(conn)
			}
		}()
	}
}

// relay joins a client to an instance until both are done.
func (r *route) relay(client net.Conn) {
	began := time.Now()
	host, _, _ := net.SplitHostPort(client.RemoteAddr().String())
	var tally *tally
	if from, err := netip.ParseAddrPort(client.RemoteAddr().String()); err == nil {
		tally = r.guests.enter(r.watch.Load(), from.Addr())
		defer tally.end()
	}
	var tried []*backend
	for {
		chosen, err := r.pool.acquire(context.Background(), addressKey+host, tried)
		if err != nil {
			r.pool.refused(outcome{failed: true, rejected: errors.Is(err, errFull)})
			return
		}
		server, err := r.dial(context.Background(), chosen.In, chosen.Address)
		if err != nil {
			r.pool.abandon(chosen)
			r.pool.failed(chosen, err)
			tried = append(tried, chosen)
			continue
		}
		latency := time.Since(began)
		counted := &countedConn{Conn: client, meters: []*meter{&r.pool.meter, &chosen.meter}, tally: tally}
		done := make(chan struct{})
		go func() {
			defer close(done)
			pipe(server, counted)
		}()
		pipe(counted, server)
		<-done
		_ = server.Close()
		r.pool.release(chosen, outcome{latency: latency})
		return
	}
}

// pipe copies one way, then says that nothing more will come.
func pipe(to, from net.Conn) {
	_, err := io.Copy(to, from)
	if half, ok := to.(interface{ CloseWrite() error }); ok && err == nil {
		_ = half.CloseWrite()
		return
	}
	_ = to.Close()
	_ = from.Close()
}

// countedConn counts what goes through the connection of a client.
type countedConn struct {
	net.Conn
	meters []*meter
	tally  *tally
}

func (c *countedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	for _, m := range c.meters {
		m.in.Add(uint64(n)) //nolint:gosec // never negative
	}
	c.tally.add(n, 0)
	return n, err
}

func (c *countedConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	for _, m := range c.meters {
		m.out.Add(uint64(n)) //nolint:gosec // never negative
	}
	c.tally.add(0, n)
	return n, err
}

// CloseWrite says that the instance has nothing more to send.
func (c *countedConn) CloseWrite() error {
	if half, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return c.Close()
}
