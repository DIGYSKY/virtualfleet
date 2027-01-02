package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/credentials"
	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func start(t *testing.T) *Proxy {
	t.Helper()
	p := New(slog.New(slog.DiscardHandler))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		p.Close(ctx)
	})
	return p
}

// freePort returns a port that nobody uses.
func freePort(t *testing.T) uint16 {
	t.Helper()
	return porttest.Free(t)
}

// site is an instance that answers its name.
func site(t *testing.T, name string, handler http.HandlerFunc) traffic.Backend {
	t.Helper()
	if handler == nil {
		handler = func(http.ResponseWriter, *http.Request) {}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Instance", name)
		if r.URL.Path != "/health" {
			handler(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return traffic.Backend{ID: name, Address: srv.Listener.Addr().String(), Weight: 1}
}

func webRoute(port uint16, backends ...traffic.Backend) traffic.Route {
	return traffic.Route{
		ID: "r1", Name: "web-in", Protocol: traffic.HTTP, Address: "127.0.0.1", Port: port, Backends: backends,
		Rules: traffic.Rules{
			Algorithm: traffic.LeastConn, Over: traffic.Queue, Queue: 100,
			Check: traffic.Check{Kind: traffic.CheckHTTP, Path: "/health", Every: 50 * time.Millisecond},
		},
	}
}

func address(r traffic.Route) string { return fmt.Sprintf("127.0.0.1:%d", r.Port) }

// until waits for a condition.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("still waiting: %s", what)
}

func reading(p *Proxy, id string) traffic.Reading {
	for _, r := range p.Read() {
		if r.ID == id {
			return r
		}
	}
	return traffic.Reading{}
}

func ready(t *testing.T, p *Proxy, n int) {
	t.Helper()
	until(t, fmt.Sprintf("%d instances ready", n), func() bool {
		count := 0
		for _, b := range reading(p, "r1").Backends {
			if b.Health == traffic.Ready {
				count++
			}
		}
		return count == n
	})
}

func get(t *testing.T, client *http.Client, url string) (instance string, status int) {
	t.Helper()
	resp, err := client.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Header.Get("X-Instance"), resp.StatusCode
}

func TestAlgorithms(t *testing.T) {
	a, b, c := site(t, "a", nil), site(t, "b", nil), site(t, "c", nil)
	for _, tc := range []struct {
		algorithm traffic.Algorithm
		weight    int
		want      map[string]int
	}{
		{traffic.RoundRobin, 1, map[string]int{"a": 10, "b": 10, "c": 10}},
		{traffic.LeastConn, 1, map[string]int{"a": 10, "b": 10, "c": 10}},
		{traffic.Weighted, 4, map[string]int{"a": 20, "b": 5, "c": 5}},
	} {
		t.Run(string(tc.algorithm), func(t *testing.T) {
			p := start(t)
			a.Weight = tc.weight
			r := webRoute(freePort(t), a, b, c)
			r.Rules.Algorithm = tc.algorithm
			p.Set([]traffic.Route{r})
			ready(t, p, 3)
			got := map[string]int{}
			for range 30 {
				name, _ := get(t, http.DefaultClient, "http://"+address(r))
				got[name]++
			}
			for name, want := range tc.want {
				if got[name] != want {
					t.Errorf("%s got %d requests, want %d (%v)", name, got[name], want, got)
				}
			}
		})
	}
}

func TestSticky(t *testing.T) {
	p := start(t)
	r := webRoute(freePort(t), site(t, "a", nil), site(t, "b", nil), site(t, "c", nil))
	r.Rules.Algorithm = traffic.Sticky
	p.Set([]traffic.Route{r})
	ready(t, p, 3)
	seen := map[string]bool{}
	for range 3 {
		jar := &jar{}
		visitor := &http.Client{Jar: jar}
		first, _ := get(t, visitor, "http://"+address(r))
		seen[first] = true
		for range 5 {
			if again, _ := get(t, visitor, "http://"+address(r)); again != first {
				t.Fatalf("a visitor of %s was sent to %s", first, again)
			}
		}
		if !jar.cookies[0].HttpOnly || jar.cookies[0].Secure {
			t.Errorf("cookie = %+v", jar.cookies[0])
		}
	}
	if len(seen) != 3 {
		t.Errorf("three visitors went to %v", seen)
	}
}

type jar struct{ cookies []*http.Cookie }

func (j *jar) SetCookies(_ *neturl, c []*http.Cookie) { j.cookies = c }
func (j *jar) Cookies(*neturl) []*http.Cookie         { return j.cookies }

func TestDomains(t *testing.T) {
	p := start(t)
	port := freePort(t)
	shop, blog := webRoute(port, site(t, "shop", nil)), webRoute(port, site(t, "blog", nil))
	shop.Host = "shop.test"
	blog.ID, blog.Host = "r2", "blog.test"
	p.Set([]traffic.Route{shop, blog})
	ready(t, p, 1)
	until(t, "the blog", func() bool { return reading(p, "r2").Backends[0].Health == traffic.Ready })
	ask := func(host string) (string, int) {
		req, _ := http.NewRequest(http.MethodGet, "http://"+address(shop), nil)
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.Header.Get("X-Instance"), resp.StatusCode
	}
	for host, want := range map[string]string{"shop.test": "shop", "BLOG.test:80": "blog", "blog.test.": "blog"} {
		if got, _ := ask(host); got != want {
			t.Errorf("%s leads to %q, want %q", host, got, want)
		}
	}
	if _, status := ask("other.test"); status != http.StatusNotFound {
		t.Errorf("an unknown domain gives %d", status)
	}
	// Without a domain, an entrypoint gets the rest.
	shop.Host = ""
	p.Set([]traffic.Route{shop, blog})
	if got, _ := ask("other.test"); got != "shop" {
		t.Errorf("an unknown domain leads to %q", got)
	}
}

func TestForwardedHeaders(t *testing.T) {
	p := start(t)
	var got http.Header
	var host string
	r := webRoute(freePort(t), site(t, "a", func(_ http.ResponseWriter, r *http.Request) { got, host = r.Header, r.Host }))
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	req, _ := http.NewRequest(http.MethodGet, "http://"+address(r), nil)
	req.Host = "shop.test"
	req.Header.Set("X-Forwarded-For", "6.6.6.6") // a lie
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if got.Get("X-Forwarded-For") != "127.0.0.1" || got.Get("X-Forwarded-Proto") != "http" || host != "shop.test" {
		t.Errorf("headers = %v, host = %s", got, host)
	}
}

func TestBothFamilies(t *testing.T) {
	l, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 here: %v", err)
	}
	from := make(chan string, 2)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			from <- r.Header.Get("X-Forwarded-For")
		}
	}))
	_ = srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	defer srv.Close()
	p := start(t)
	r := webRoute(freePort(t), traffic.Backend{ID: "a", Address: l.Addr().String(), Weight: 1})
	r.Address = "" // every address of the node
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	for _, host := range []string{"127.0.0.1", "::1"} {
		if _, status := get(t, http.DefaultClient, "http://"+addressOf(host, r.Port)); status != http.StatusOK {
			t.Fatalf("%s: %d", host, status)
		}
		if got := <-from; got != host {
			t.Errorf("the instance sees %s, not %s", got, host)
		}
	}
}

// TestRoom checks the limit of each instance, the queue and the refusals.
func TestRoom(t *testing.T) {
	p := start(t)
	hold := make(chan struct{})
	var inside, most atomic.Int32
	slow := func(http.ResponseWriter, *http.Request) {
		if n := inside.Add(1); n > most.Load() {
			most.Store(n)
		}
		<-hold
		inside.Add(-1)
	}
	r := webRoute(freePort(t), site(t, "a", slow), site(t, "b", slow))
	r.Rules.MaxActive, r.Rules.Queue = 2, 3
	p.Set([]traffic.Route{r})
	ready(t, p, 2)

	statuses := make(chan int, 7)
	for range 7 {
		go func() {
			resp, err := http.Get("http://" + address(r))
			if err != nil {
				statuses <- 0
				return
			}
			_ = resp.Body.Close()
			statuses <- resp.StatusCode
		}()
	}
	until(t, "a full queue", func() bool { now := reading(p, "r1"); return now.Active == 4 && now.Waiting == 3 })
	resp, err := http.Get("http://" + address(r)) // the eighth finds no room
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") == "" {
		t.Errorf("one too many: %d", resp.StatusCode)
	}
	close(hold)
	for range 7 {
		if status := <-statuses; status != http.StatusOK {
			t.Errorf("status = %d", status)
		}
	}
	if most.Load() > 4 {
		t.Errorf("%d requests at once", most.Load())
	}
	now := reading(p, "r1").Counters
	if now.Requests != 8 || now.Errors != 1 || now.Rejected != 1 || now.WaitingSeconds == 0 || now.ActiveSeconds == 0 {
		t.Errorf("counters = %+v", now)
	}
}

// TestFailover checks that a request which finds nobody goes to another
// instance, and that an instance is used again once it answers.
func TestFailover(t *testing.T) {
	p := start(t)
	a, b := site(t, "a", nil), site(t, "b", nil)
	var lc net.ListenConfig
	gone, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	c := traffic.Backend{ID: "c", Address: gone.Addr().String(), Weight: 1}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Instance", "c")
	})}
	go func() { _ = server.Serve(gone) }()
	r := webRoute(freePort(t), a, b, c)
	r.Rules.Check.Every = time.Hour // only the requests can notice
	r.Rules.Algorithm = traffic.RoundRobin
	p.Set([]traffic.Route{r})
	ready(t, p, 3)
	_ = server.Close()
	for range 10 {
		resp, err := http.Post("http://"+address(r), "text/plain", strings.NewReader("hello"))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("status = %d", resp.StatusCode)
		}
	}
	ready(t, p, 2)
	if gone, err = lc.Listen(t.Context(), "tcp", c.Address); err != nil {
		t.Fatal(err)
	}
	server = &http.Server{ReadHeaderTimeout: time.Second, Handler: server.Handler}
	defer func() { _ = server.Close() }()
	go func() { _ = server.Serve(gone) }()
	ready(t, p, 3)
}

func TestNobody(t *testing.T) {
	p := start(t)
	r := webRoute(freePort(t))
	p.Set([]traffic.Route{r})
	if _, status := get(t, http.DefaultClient, "http://"+address(r)); status != http.StatusServiceUnavailable {
		t.Errorf("status = %d", status)
	}
	if c := reading(p, "r1").Counters; c.Errors != 1 || c.Rejected != 0 {
		t.Errorf("counters = %+v", c)
	}
}

// TestDrain checks that an instance gets nothing new and finishes its work.
func TestDrain(t *testing.T) {
	p := start(t)
	hold, busy := make(chan struct{}), make(chan struct{}, 1)
	r := webRoute(freePort(t), site(t, "a", func(http.ResponseWriter, *http.Request) {
		busy <- struct{}{}
		<-hold
	}))
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	status := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + address(r))
		if err != nil {
			status <- 0
			return
		}
		_ = resp.Body.Close()
		status <- resp.StatusCode
	}()
	<-busy
	r.Backends = append(r.Backends, site(t, "b", nil))
	p.Set([]traffic.Route{r})
	ready(t, p, 2)
	drained := make(chan struct{})
	go func() {
		p.Drain(context.Background(), "a", time.Minute)
		close(drained)
	}()
	until(t, "the drain", func() bool { return reading(p, "r1").Backends[0].Draining })
	for range 5 {
		if name, _ := get(t, http.DefaultClient, "http://"+address(r)); name != "b" {
			t.Errorf("sent to %s", name)
		}
	}
	select {
	case <-drained:
		t.Error("drained too early")
	default:
	}
	close(hold)
	<-drained
	if got := <-status; got != http.StatusOK {
		t.Errorf("the request in progress ended with %d", got)
	}
	p.Resume("a")
	ready(t, p, 2)
}

// A new version that runs beside the old one takes over at another address: nobody
// waits for its first health check, nor for the one after the operation.
func TestTakeover(t *testing.T) {
	p := start(t)
	slow := func(name string) traffic.Backend {
		b := site(t, name, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				time.Sleep(300 * time.Millisecond)
			}
			_, _ = io.WriteString(w, name)
		})
		b.ID = "app"
		return b
	}
	r := webRoute(freePort(t), slow("one"))
	r.Rules.Check = traffic.Check{Kind: traffic.CheckHTTP, Path: "/health", Every: time.Minute}
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	r.Backends = []traffic.Backend{slow("two")}
	p.Set([]traffic.Route{r})
	if name, _ := get(t, http.DefaultClient, "http://"+address(r)); name != "two" {
		t.Errorf("after the switch: %q", name)
	}
	p.Resume("app")
	if name, _ := get(t, http.DefaultClient, "http://"+address(r)); name != "two" {
		t.Errorf("after the operation: %q", name)
	}
}

// TestSwitch changes the instances under load, as a scaling does.
func TestSwitch(t *testing.T) {
	p := start(t)
	work := func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Millisecond)
		_, _ = io.WriteString(w, "done")
	}
	sites := []traffic.Backend{site(t, "a", work), site(t, "b", work), site(t, "c", work)}
	r := webRoute(freePort(t), sites...)
	r.Rules.MaxActive = 4
	p.Set([]traffic.Route{r})
	ready(t, p, 3)
	ctx, stop := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	var served, lost atomic.Int32
	client, url := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 20}}, "http://"+address(r)
	for range 16 {
		wg.Go(func() {
			for ctx.Err() == nil {
				resp, err := client.Get(url)
				if err != nil {
					lost.Add(1)
					continue
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					served.Add(1)
				} else {
					lost.Add(1)
				}
			}
		})
	}
	for range 10 {
		p.Drain(ctx, "c", time.Second)
		r.Backends = sites[:2]
		p.Set([]traffic.Route{r})
		time.Sleep(10 * time.Millisecond)
		r.Backends = sites
		p.Set([]traffic.Route{r})
		ready(t, p, 3)
	}
	stop()
	wg.Wait()
	if lost.Load() > 0 || served.Load() == 0 {
		t.Errorf("%d requests lost, %d served", lost.Load(), served.Load())
	}
}

func TestTLS(t *testing.T) {
	dir := t.TempDir()
	own, err := credentials.Certificate(dir)
	if err != nil {
		t.Fatal(err)
	}
	pair := pem(t, own)
	p := start(t)
	r := webRoute(freePort(t), site(t, "a", nil))
	r.Protocol, r.Host = traffic.HTTPS, "localhost"
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	roots := x509.NewCertPool()
	roots.AddCert(own.Leaf)
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots}, ForceAttemptHTTP2: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", address(r))
		},
	}}
	if resp, err := client.Get("https://localhost"); err == nil {
		_ = resp.Body.Close()
		t.Error("answered without a certificate")
	}
	r.Certificate = &pair
	p.Set([]traffic.Route{r})
	resp, err := client.Get("https://localhost")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ProtoMajor != 2 {
		t.Errorf("answer = %s %d", resp.Proto, resp.StatusCode)
	}
	config := &tls.Config{ServerName: "localhost", NextProtos: []string{"acme-tls/1"}, InsecureSkipVerify: true} //nolint:gosec // looks at the certificate
	if _, err := tls.Dial("tcp", address(r), config); err == nil {
		t.Error("answered a challenge that nobody set")
	}
	r.Challenge = &pair
	p.Set([]traffic.Route{r})
	conn, err := tls.Dial("tcp", address(r), config)
	if err != nil {
		t.Fatal(err)
	}
	if conn.ConnectionState().NegotiatedProtocol != "acme-tls/1" {
		t.Error("the challenge was not negotiated")
	}
	_ = conn.Close()
}

// TestUpgrade goes through a connection that leaves HTTP, as a WebSocket does.
func TestUpgrade(t *testing.T) {
	p := start(t)
	r := webRoute(freePort(t), site(t, "a", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Connection", "Upgrade")
		w.Header().Set("Upgrade", "echo")
		w.WriteHeader(http.StatusSwitchingProtocols)
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = io.Copy(conn, rw)
		_ = conn.Close()
	}))
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	conn, err := net.Dial("tcp", address(r))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
	in := bufio.NewReader(conn)
	resp, err := http.ReadResponse(in, nil)
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("answer = %v, %v", resp, err)
	}
	_ = resp.Body.Close()
	_, _ = io.WriteString(conn, "hello\n")
	if line, _ := in.ReadString('\n'); line != "hello\n" {
		t.Errorf("echo = %q", line)
	}
	until(t, "the bytes are counted", func() bool { // just after they are sent
		now := reading(p, "r1")
		return now.Active == 1 && now.Backends[0].Counters.In >= 6 && now.Backends[0].Counters.Out >= 6
	})
	_ = conn.Close()
	until(t, "the end", func() bool { return reading(p, "r1").Active == 0 })
}

func TestTCP(t *testing.T) {
	echo := func(name string) traffic.Backend {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		go func() {
			for {
				conn, err := l.Accept()
				if err != nil {
					return
				}
				go func() {
					data, _ := io.ReadAll(conn) // until the client has nothing more to say
					_, _ = fmt.Fprintf(conn, "%s:%s", name, data)
					_ = conn.Close()
				}()
			}
		}()
		return traffic.Backend{ID: name, Address: l.Addr().String(), Weight: 1}
	}
	p := start(t)
	r := webRoute(freePort(t), echo("a"), echo("b"))
	r.Protocol, r.Rules.Algorithm = traffic.TCP, traffic.RoundRobin
	r.Rules.Check = traffic.Check{Kind: traffic.CheckTCP, Every: 50 * time.Millisecond}
	p.Set([]traffic.Route{r})
	ready(t, p, 2)
	say := func() string {
		conn, err := net.Dial("tcp", address(r))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, "hi")
		_ = conn.(*net.TCPConn).CloseWrite()
		answer, _ := io.ReadAll(conn)
		_ = conn.Close()
		return string(answer)
	}
	got := []string{say(), say()}
	slices.Sort(got)
	if !slices.Equal(got, []string{"a:hi", "b:hi"}) {
		t.Errorf("answers = %v", got)
	}
	r.Rules.Algorithm = traffic.Sticky
	p.Set([]traffic.Route{r})
	if first, second, third := say(), say(), say(); first != second || first != third {
		t.Error("the same address went to several instances")
	}
	until(t, "the counters", func() bool {
		c := reading(p, "r1").Counters
		return c.Requests == 5 && c.In == 10 && c.Out == 20
	})
}

func TestBusyPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := start(t)
	r := webRoute(uint16(l.Addr().(*net.TCPAddr).Port), site(t, "a", nil)) //nolint:gosec // a port fits
	p.Set([]traffic.Route{r})
	if got := reading(p, "r1").Problem; got != "the port is used by another program" {
		t.Errorf("problem = %q", got)
	}
	_ = l.Close()
	p.Set([]traffic.Route{r})
	ready(t, p, 1)
	if got := reading(p, "r1").Problem; got != "" {
		t.Errorf("problem = %q", got)
	}
	p.Set(nil)
	if _, err := net.Dial("tcp", address(r)); err == nil {
		t.Error("still listening")
	}
}

// BenchmarkAddedLatency compares with a direct request (ENF-21), then with one whose
// visitor is counted.
func BenchmarkAddedLatency(b *testing.B) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	p := New(slog.New(slog.DiscardHandler))
	defer p.Close(b.Context())
	routes := make([]traffic.Route, 2)
	for i, id := range []string{"r1", "r2"} {
		l, _ := net.Listen("tcp", "127.0.0.1:0")
		r := webRoute(uint16(l.Addr().(*net.TCPAddr).Port), traffic.Backend{ID: id, Address: srv.Listener.Addr().String(), Weight: 1}) //nolint:gosec // a port fits
		_ = l.Close()
		r.ID, r.Rules.Check.Path = id, "/"
		routes[i] = r
	}
	routes[1].Counting = &traffic.Counting{Key: []byte("key")}
	p.Set(routes)
	for reading(p, "r1").Backends[0].Health != traffic.Ready || reading(p, "r2").Backends[0].Health != traffic.Ready {
		time.Sleep(time.Millisecond)
	}
	for _, c := range []struct{ name, url string }{
		{"direct", srv.URL}, {"entrypoint", "http://" + address(routes[0])}, {"counted", "http://" + address(routes[1])},
	} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				req, err := http.NewRequestWithContext(b.Context(), http.MethodGet, c.url, nil)
				if err != nil {
					b.Fatal(err)
				}
				req.Header.Set("User-Agent", browser)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					b.Fatal(err)
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		})
	}
}

func TestRedirects(t *testing.T) {
	p, plain := start(t), freePort(t)
	keys, err := credentials.Certificate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pair := pem(t, keys)
	secure := func(id, host string) traffic.Route {
		r := webRoute(freePort(t), site(t, id, nil))
		r.ID, r.Protocol, r.Host, r.Certificate, r.Redirect = id, traffic.HTTPS, host, &pair, plain
		return r
	}
	ask := func(host, page string) (int, string) {
		t.Helper()
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d%s", plain, page), strings.NewReader("x"))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location")
	}
	shop, every := secure("shop", "shop.example.org"), secure("every", "")
	p.Set([]traffic.Route{shop, every})
	for _, c := range []struct{ host, page, want string }{
		{"Shop.example.org", "/a%20b?c=d", fmt.Sprintf("https://shop.example.org:%d/a%%20b?c=d", shop.Port)},
		{fmt.Sprintf("other.example.org:%d", plain), "//evil.example/x", fmt.Sprintf("https://other.example.org:%d//evil.example/x", every.Port)},
		{"[::1]", "/", fmt.Sprintf("https://[::1]:%d/", every.Port)},
	} {
		if code, to := ask(c.host, c.page); code != http.StatusPermanentRedirect || to != c.want {
			t.Errorf("%s%s leads to %d %s", c.host, c.page, code, to)
		}
	}

	// An entrypoint in HTTP keeps its domain, and the redirect says so.
	own := webRoute(plain, site(t, "own", nil))
	own.Host = "shop.example.org"
	p.Set([]traffic.Route{shop, every, own})
	ready(t, p, 1)
	if code, _ := ask("shop.example.org", "/"); code != http.StatusOK {
		t.Errorf("the entrypoint in HTTP answers %d", code)
	}
	if code, _ := ask("other.example.org", "/"); code != http.StatusPermanentRedirect {
		t.Errorf("the other domains answer %d", code)
	}
	if shop, every := reading(p, "shop"), reading(p, "every"); shop.RedirectProblem == "" || shop.Problem != "" || every.RedirectProblem != "" {
		t.Errorf("readings = %+v %+v", shop, every)
	}

	// So does one in TCP, and one for every address.
	own.Protocol, own.Host = traffic.TCP, ""
	p.Set([]traffic.Route{shop, own})
	if r := reading(p, "shop"); r.RedirectProblem == "" || reading(p, "r1").Problem != "" {
		t.Errorf("reading = %+v", r)
	}
	own.Address = ""
	p.Set([]traffic.Route{own, shop})
	if r := reading(p, "shop"); r.RedirectProblem == "" || reading(p, "r1").Problem != "" {
		t.Errorf("reading = %+v %+v", r, reading(p, "r1"))
	}

	// Another program does not close the entrypoint itself.
	p.Set(nil)
	busy, err := net.Listen("tcp", address(webRoute(plain)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	p.Set([]traffic.Route{shop})
	if r := reading(p, "shop"); r.RedirectProblem != "the port is used by another program" || r.Problem != "" {
		t.Errorf("reading = %+v", r)
	}
}
