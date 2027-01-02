package proxy

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	idlePerInstance = 128
	statusCanceled  = 499 // the client left first, as nginx says it
)

// dialError is a failure that comes before anything was sent: the request can
// go to another instance.
type dialError struct{ error }

func (e dialError) Unwrap() error { return e.error }

// serve finds the entrypoint of a domain.
func (p *port) serve(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	r.RemoteAddr = p.visitor(host, r)
	route, at, to := p.route(host, r.RemoteAddr)
	if to != nil {
		redirect(w, r, host, *to)
		return
	}
	if route == nil {
		http.Error(w, "404 No site has this name here", http.StatusNotFound)
		return
	}
	if limit := route.limit.Load(); limit != nil {
		if wait := limit.take(placeOf(r.RemoteAddr), time.Now()); wait > 0 {
			tellToWait(w, r, wait)
			return
		}
	}
	if notice := route.notice.Load(); notice != nil {
		tellMaintenance(w, r, *notice)
		return
	}
	if at.hash != "" && !at.pass(w, r, p.tries) {
		return
	}
	if watched := route.watch.Load(); watched != nil && route.guests.answer(watched, w, r) {
		return
	}
	route.handler.ServeHTTP(w, r)
}

// visitor is the address that a request comes from, with its port. Behind a relay that
// the entrypoint trusts, it is the one that the relay speaks for. Anyone else could
// write what they want there: it is then ignored.
func (p *port) visitor(host string, r *http.Request) string {
	p.mu.RLock()
	relays := p.relays[host]
	if p.routes[host] == nil {
		relays = p.relays[""]
	}
	p.mu.RUnlock()
	if len(relays) == 0 || !relays.admits(r.RemoteAddr) {
		return r.RemoteAddr
	}
	_, port, _ := net.SplitHostPort(r.RemoteAddr)
	out := r.RemoteAddr
	// Each relay adds at the end who it heard: what comes before the last one that is
	// not a relay was written by the visitor.
	said := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, one := range slices.Backward(said) {
		one = strings.TrimSpace(one)
		address, err := netip.ParseAddr(strings.Trim(one, "[]"))
		if err != nil {
			from, err := netip.ParseAddrPort(one)
			if err != nil {
				break
			}
			address = from.Addr()
		}
		out = net.JoinHostPort(address.Unmap().WithZone("").String(), port)
		if !relays.admits(out) {
			break
		}
	}
	return out
}

// redirect sends to the same page in HTTPS.
func redirect(w http.ResponseWriter, r *http.Request, host string, to traffic.Route) {
	if to.Host != "" {
		host = to.Host
	}
	if host == "" {
		http.Error(w, "400 This site needs HTTPS", http.StatusBadRequest)
		return
	}
	host = strings.Trim(host, "[]")
	if to.Port != 443 {
		host = addressOf(host, to.Port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	page := r.URL.RequestURI()
	if !strings.HasPrefix(page, "/") {
		page = "/"
	}
	http.Redirect(w, r, "https://"+host+page, http.StatusPermanentRedirect) //nolint:gosec // the site that the visitor asked for
}

// exchange is a request on its way.
type exchange struct {
	began time.Time
	// backend is read while the request is still being sent.
	backend atomic.Pointer[backend]
	latency time.Duration
	err     error
}

type (
	exchangeKey struct{}
	backendKey  struct{}
)

// hostOf names an instance for the connections that the transport keeps. Two VMs may
// use the same addresses inside.
func hostOf(b *backend) string {
	if b.In.ID() == "" {
		return b.Address
	}
	return tokenOf(b.In.ID() + b.Address)
}

func (p *Proxy) newHandler(r *route) http.Handler {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			to, _ := ctx.Value(backendKey{}).(*backend) // these two never change
			conn, err := p.dial(ctx, to.In, to.Address)
			if err != nil {
				return nil, dialError{err}
			}
			return conn, nil
		},
		MaxIdleConnsPerHost: idlePerInstance, IdleConnTimeout: idleTimeout, DisableCompression: true,
	}
	forward := &httputil.ReverseProxy{
		Rewrite: func(out *httputil.ProxyRequest) {
			out.Out.URL.Scheme = "http"
			out.Out.URL.Host = "instance" // chosen by balancer
			out.Out.Host = out.In.Host
			out.SetXForwarded()
			hidePasses(out.Out.Header)
		},
		Transport:    &balancer{route: r, next: transport},
		ErrorHandler: r.fail,
		ErrorLog:     slog.NewLogLogger(p.log.Handler(), slog.LevelDebug),
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		x := &exchange{began: time.Now()}
		out := &countedWriter{ResponseWriter: w, x: x, total: &r.pool.meter}
		req = req.WithContext(context.WithValue(req.Context(), exchangeKey{}, x))
		req.Body = &countedBody{ReadCloser: req.Body, x: x, total: &r.pool.meter}
		defer func() {
			interrupted := recover() // the copy of an answer ends this way when it is cut
			o := outcome{
				latency: x.latency, rejected: errors.Is(x.err, errFull),
				failed: out.status >= http.StatusInternalServerError || interrupted != nil && req.Context().Err() == nil,
			}
			if b := x.backend.Load(); b != nil {
				r.pool.release(b, o)
			} else {
				r.pool.refused(o)
			}
			if w := r.watch.Load(); w != nil {
				r.guests.request(w, req, out.Header(), out.status, x.began)
			}
			if interrupted != nil {
				panic(interrupted)
			}
		}()
		forward.ServeHTTP(out, req)
	})
}

// fail answers when no instance did.
func (r *route) fail(w http.ResponseWriter, req *http.Request, err error) {
	x, _ := req.Context().Value(exchangeKey{}).(*exchange)
	x.err = err
	switch {
	case req.Context().Err() != nil:
		w.WriteHeader(statusCanceled) // nobody will read it
	case errors.Is(err, errNobody), errors.Is(err, errFull):
		w.Header().Set("Retry-After", "5")
		tellUnavailable(w, req, http.StatusServiceUnavailable, "503 This site is not available right now, please try again later")
	default:
		tellUnavailable(w, req, http.StatusBadGateway, "502 This site did not answer properly")
	}
}

// balancer chooses the instance of each request.
type balancer struct {
	route *route
	next  http.RoundTripper
}

// RoundTrip implements http.RoundTripper.
func (b *balancer) RoundTrip(req *http.Request) (*http.Response, error) {
	x, _ := req.Context().Value(exchangeKey{}).(*exchange)
	pool := &b.route.pool
	body := req.Body
	if body != nil && body != http.NoBody {
		defer func() { _ = body.Close() }()
	}
	key := ""
	if cookie, err := req.Cookie(b.route.cookie); err == nil {
		key = cookie.Value
	}
	var tried []*backend
	var failure error
	for {
		chosen, err := pool.acquire(req.Context(), key, tried)
		if err != nil {
			if failure != nil && errors.Is(err, errNobody) {
				err = errors.Join(err, failure)
			}
			return nil, err
		}
		out := *req.WithContext(context.WithValue(req.Context(), backendKey{}, chosen))
		url := *req.URL
		url.Host = hostOf(chosen)
		out.URL = &url
		if body != nil && body != http.NoBody {
			out.Body = io.NopCloser(body) // for a second try
		}
		x.backend.Store(chosen) // released once the answer is complete
		resp, err := b.next.RoundTrip(&out)
		var refused dialError
		if errors.As(err, &refused) && req.Context().Err() == nil {
			x.backend.Store(nil)
			pool.abandon(chosen)
			pool.failed(chosen, refused.error)
			tried, failure = append(tried, chosen), refused
			continue
		}
		if err != nil {
			return nil, err
		}
		x.latency = time.Since(x.began)
		if b.route.sticky() && key != chosen.token {
			cookie := http.Cookie{ //nolint:gosec // Secure would lose it over plain HTTP
				Name: b.route.cookie, Value: chosen.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
				Secure: req.Header.Get("X-Forwarded-Proto") == "https",
			}
			resp.Header.Add("Set-Cookie", cookie.String())
		}
		return resp, nil
	}
}

func (r *route) sticky() bool {
	r.pool.mu.Lock()
	defer r.pool.mu.Unlock()
	return r.pool.rules.Algorithm == traffic.Sticky
}

// countedWriter counts what goes to the client.
type countedWriter struct {
	http.ResponseWriter
	x      *exchange
	total  *meter
	status int
}

func (w *countedWriter) count(n int) {
	w.total.out.Add(uint64(n)) //nolint:gosec // never negative
	if b := w.x.backend.Load(); b != nil {
		b.meter.out.Add(uint64(n)) //nolint:gosec // idem
	}
}

func (w *countedWriter) WriteHeader(status int) {
	if status >= http.StatusOK || status == http.StatusSwitchingProtocols {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *countedWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.count(n)
	return n, err
}

// Unwrap lets http.ResponseController reach Flush.
func (w *countedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Hijack gives the connection of a WebSocket.
func (w *countedWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err != nil {
		return nil, nil, err
	}
	return &countedConn{Conn: conn, meters: []*meter{w.total, &w.x.backend.Load().meter}}, rw, nil
}

// countedBody counts what comes from the client.
type countedBody struct {
	io.ReadCloser
	x     *exchange
	total *meter
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.total.in.Add(uint64(n)) //nolint:gosec // never negative
	if chosen := b.x.backend.Load(); chosen != nil {
		chosen.meter.in.Add(uint64(n)) //nolint:gosec // idem
	}
	return n, err
}
