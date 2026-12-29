package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/credentials"
)

func socketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "virtualfleet") // t.TempDir is too long for a socket path on macOS
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "a.sock")
}

func newServer(path string) *Server {
	return New(Config{Socket: path, Logger: slog.New(slog.DiscardHandler)})
}

func client(path string) *http.Client {
	return &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", path)
			},
		},
	}
}

func get(t *testing.T, path, url string) (int, string, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://virtualfleet"+url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client(path).Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), err
}

// start runs the server until the returned function is called.
func start(t *testing.T, s *Server) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if code, _, err := get(t, s.cfg.Socket, "/healthz"); err == nil && code == http.StatusOK {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("server stopped early: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("server never answered")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			return errors.New("server did not stop")
		}
	}
}

func TestRunServesThenStopsCleanly(t *testing.T) {
	path := socketPath(t)
	stop := start(t, newServer(path))

	code, body, err := get(t, path, "/healthz")
	if err != nil || code != http.StatusOK || body != "{\"status\":\"ok\"}\n" {
		t.Errorf("GET /healthz = %d %q %v", code, body, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != socketMode {
		t.Errorf("socket mode = %o, want %o", got, socketMode)
	}

	if err := stop(); err != nil {
		t.Errorf("Run() = %v, want nil", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the socket is still there after the stop: %v", err)
	}
}

func TestRunLetsRequestsInProgressFinish(t *testing.T) {
	path := socketPath(t)
	s := newServer(path)
	entered, release := make(chan struct{}), make(chan struct{})
	health := s.local.Handler
	s.local.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/slow" {
			health.ServeHTTP(w, r)
			return
		}
		close(entered)
		<-release
		_, _ = io.WriteString(w, "finished")
	})
	stop := start(t, s)

	response := make(chan string, 1)
	go func() {
		_, body, err := get(t, path, "/slow")
		if err != nil {
			body = err.Error()
		}
		response <- body
	}()
	<-entered

	stopped := make(chan error, 1)
	go func() { stopped <- stop() }()
	select {
	case err := <-stopped:
		t.Fatalf("server stopped during a request: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)

	if got := <-response; got != "finished" {
		t.Errorf("response = %q, want finished", got)
	}
	if err := <-stopped; err != nil {
		t.Errorf("Run() = %v, want nil", err)
	}
}

func TestRunRefusesASecondServer(t *testing.T) {
	path := socketPath(t)
	stop := start(t, newServer(path))

	if err := newServer(path).Run(t.Context()); !errors.Is(err, ErrAlreadyRunning) {
		t.Errorf("second Run() = %v, want ErrAlreadyRunning", err)
	}
	if code, _, err := get(t, path, "/healthz"); err != nil || code != http.StatusOK {
		t.Errorf("the first server no longer answers: %d %v", code, err)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
}

func TestRunReplacesAStaleSocket(t *testing.T) {
	path := socketPath(t)
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false) // what a crash leaves behind
	if err := stale.Close(); err != nil {
		t.Fatal(err)
	}

	if err := start(t, newServer(path))(); err != nil {
		t.Errorf("Run() = %v, want nil", err)
	}
}

func TestRunKeepsAFileThatIsNotASocket(t *testing.T) {
	path := socketPath(t)
	if err := os.WriteFile(path, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := newServer(path).Run(t.Context())
	if err == nil || !strings.Contains(err.Error(), "not a socket") {
		t.Errorf("Run() = %v, want a refusal", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "precious" {
		t.Errorf("the file was modified: %q", got)
	}
}

func TestRunServesHTTPSNextToTheSocket(t *testing.T) {
	cert, err := credentials.Certificate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var lc net.ListenConfig
	probe, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := probe.Addr().String()
	_ = probe.Close()

	text := func(body string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
	}
	path := socketPath(t)
	stop := start(t, New(Config{
		Socket: path, Local: text("local"),
		Listen: address, Certificate: cert, Remote: text("remote"),
		Logger: slog.New(slog.DiscardHandler),
	}))

	if _, body, err := get(t, path, "/x"); err != nil || body != "local" {
		t.Errorf("socket answered %q %v", body, err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert.Leaf)
	https := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	resp, err := https.Get("https://" + address + "/x")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "remote" {
		t.Errorf("HTTPS answered %q", body)
	}
	https.CloseIdleConnections()
	if err := stop(); err != nil {
		t.Error(err)
	}
}

// Without OnShutdown, an open event stream would hold the stop for 10 seconds.
func TestRunEndsLongRequestsOnShutdown(t *testing.T) {
	path := socketPath(t)
	entered, release := make(chan struct{}), make(chan struct{})
	stop := start(t, New(Config{
		Socket: path,
		Local: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(entered)
			<-release
		}),
		OnShutdown: func() { close(release) },
		Logger:     slog.New(slog.DiscardHandler),
	}))
	go func() { _, _, _ = get(t, path, "/events") }()
	<-entered
	if err := stop(); err != nil {
		t.Error(err)
	}
}

func TestFamily(t *testing.T) {
	for address, want := range map[string]string{"0.0.0.0:7443": "tcp4", "127.0.0.1:0": "tcp4", "[::]:7443": "tcp", ":7443": "tcp", "localhost:7443": "tcp"} {
		if got := family(address); got != want {
			t.Errorf("%s: %s", address, got)
		}
	}
}

func TestABodyHasALimitedTimeButNotAnAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		read := make(chan error, 1)
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := io.ReadAll(r.Body)
			read <- err
			if err != nil {
				return
			}
			select { // an answer that lasts
			case <-r.Context().Done():
				t.Error("the client seems to have left")
			case <-time.After(3 * readBodyTimeout):
			}
			_, _ = w.Write([]byte("done"))
		})
		s := New(Config{Remote: handler, Logger: slog.New(slog.DiscardHandler)})
		if s.remote.IdleTimeout == 0 || s.local.IdleTimeout == 0 {
			t.Error("a connection that does nothing stays open")
		}
		send := func(body string) net.Conn {
			theirs, ours := net.Pipe()
			go func() { _ = s.remote.Serve(&oneConn{conn: ours, closed: make(chan struct{})}) }()
			if _, err := theirs.Write([]byte("POST / HTTP/1.1\r\nHost: a\r\nUpgrade: x\r\nContent-Length: 4\r\n\r\n" + body)); err != nil {
				t.Fatal(err)
			}
			return theirs
		}
		slow := send("ab")
		start := time.Now()
		if err := <-read; err == nil || time.Since(start) > 2*readBodyTimeout {
			t.Errorf("half a body: %v after %s", err, time.Since(start))
		}
		_ = slow.Close()
		whole := send("abcd")
		if err := <-read; err != nil {
			t.Fatal(err)
		}
		answer := make([]byte, 15)
		if _, err := io.ReadFull(whole, answer); err != nil || string(answer) != "HTTP/1.1 200 OK" {
			t.Errorf("a long answer: %q %v", answer, err)
		}
		_ = whole.Close()
		_ = s.remote.Close()
	})
}

// oneConn is a listener that receives one connection.
type oneConn struct {
	conn   net.Conn
	once   sync.Once
	closed chan struct{}
}

func (l *oneConn) Accept() (net.Conn, error) {
	if c := l.conn; c != nil {
		l.conn = nil
		return c, nil
	}
	<-l.closed
	return nil, net.ErrClosed
}

func (l *oneConn) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *oneConn) Addr() net.Addr { return &net.UnixAddr{} }
