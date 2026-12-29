package proxy

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	firstRetry   = 200 * time.Millisecond // an instance that starts is used as soon as it answers
	checkTimeout = 5 * time.Second
	// One slow answer is no failure.
	failuresAllowed = 2
	maxPage         = 64 << 10
)

// watch checks an instance until it leaves the entrypoint. The lock of the pool
// must be held.
func (p *Proxy) watch(r *route, b *backend) {
	ctx, cancel := context.WithCancel(context.Background())
	b.stop = cancel
	check, to, host := r.spec.Rules.Check, b.Backend, r.spec.Host
	go func() {
		failures, wait := 0, firstRetry
		for {
			err := p.Probe(ctx, check, to.In, to.Address, host)
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				failures, wait = 0, firstRetry
				r.pool.setHealth(b, traffic.Ready, "")
			} else if failures++; failures >= failuresAllowed || r.pool.healthOf(b) != traffic.Ready {
				r.pool.setHealth(b, traffic.Failing, err.Error())
			}
			pause := check.Every
			if r.pool.healthOf(b) != traffic.Ready || failures > 0 {
				pause = min(wait, check.Every)
				wait *= 2
			}
			select {
			case <-ctx.Done():
				return
			case <-b.recheck:
				wait = firstRetry
				select { // not at once: it has just refused a connection
				case <-ctx.Done():
					return
				case <-time.After(firstRetry):
				}
			case <-time.After(pause):
			}
		}
	}()
}

// Probe says why a program does not work, or nil. It may run inside an instance.
func (p *Proxy) Probe(ctx context.Context, check traffic.Check, in instance.Managed, address, host string) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	if check.Kind == traffic.CheckUDP {
		return p.ask(ctx, in, address)
	}
	if check.Kind != traffic.CheckHTTP {
		conn, err := p.dial(ctx, in, address)
		if err != nil {
			return err
		}
		return conn.Close()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+check.Path, nil)
	if err != nil {
		return err
	}
	if host != "" {
		req.Host = host
	}
	req.Header.Set("User-Agent", "virtualfleet-health-check")
	probe := &http.Client{
		// It keeps no connection: a check must see what a new client would.
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return p.dial(ctx, in, address)
		}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := probe.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.CopyN(io.Discard, resp.Body, maxPage)
	if resp.StatusCode >= http.StatusBadRequest {
		return fmt.Errorf("%s answers %s", check.Path, resp.Status)
	}
	return nil
}
