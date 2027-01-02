// Package server owns the lifecycle of the VirtualFleet daemon: it opens the local
// socket and the HTTPS port, serves both and stops cleanly.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"syscall"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
)

const (
	readHeaderTimeout = 5 * time.Second
	readBodyTimeout   = time.Minute // the API takes 1 MB at most
	idleTimeout       = 2 * time.Minute
	shutdownTimeout   = 10 * time.Second
	socketMode        = 0o660 // owner and the "virtualfleet" group
)

// ErrAlreadyRunning is returned when another server answers on the socket.
var ErrAlreadyRunning = errors.New("another VirtualFleet server is already running")

// Config holds what the server needs to start.
type Config struct {
	Socket string       // path of the Unix socket
	Local  http.Handler // served on the socket, whose permissions are the only guard

	Listen      string // HTTPS address, empty to serve the socket only
	Certificate tls.Certificate
	Remote      http.Handler // served over HTTPS, must authenticate its requests

	OnReady    func() // once both are open, may be nil
	OnShutdown func() // ends the long requests (events, waits), may be nil
	Logger     *slog.Logger
}

// Server is the VirtualFleet daemon.
type Server struct {
	cfg    Config
	log    *slog.Logger
	local  *http.Server
	remote *http.Server
}

// New prepares a server. Nothing is opened before Run.
func New(cfg Config) *Server {
	s := &Server{cfg: cfg, log: cfg.Logger}
	s.local = s.newHTTP(cfg.Local)
	s.local.ConnContext = withPeer
	s.remote = s.newHTTP(cfg.Remote)
	s.remote.ConnContext = func(ctx context.Context, _ net.Conn) context.Context { return access.OpeningNow(ctx) }
	s.remote.TLSConfig = &tls.Config{
		Certificates: []tls.Certificate{cfg.Certificate},
		MinVersion:   tls.VersionTLS13,
	}
	if cfg.OnShutdown != nil {
		s.local.RegisterOnShutdown(cfg.OnShutdown)
	}
	return s
}

func (s *Server) newHTTP(handler http.Handler) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	if handler != nil {
		mux.Handle("/", handler)
	}
	return &http.Server{
		Handler:           Hurry(mux),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(s.log.Handler(), slog.LevelDebug),
	}
}

// Hurry limits the time that a client takes to send a body. An answer may last: the
// events and the consoles stay open for hours. A console takes the connection over, which
// lifts the limit as well.
func Hurry(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil && r.Body != http.NoBody {
			// The server lifts it by itself at the end of the body.
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(readBodyTimeout))
		}
		next.ServeHTTP(w, r)
	})
}

// Run serves until ctx is canceled, then lets the requests in progress finish.
// It returns nil after a clean stop.
func (s *Server) Run(ctx context.Context) error {
	// The socket comes first: it tells whether another server is running.
	socket, err := listenUnix(ctx, s.cfg.Socket)
	if err != nil {
		return err
	}
	served := make(chan error, 2)
	if s.cfg.Listen != "" {
		var lc net.ListenConfig
		port, err := lc.Listen(ctx, family(s.cfg.Listen), s.cfg.Listen)
		if err != nil {
			_ = socket.Close()
			return fmt.Errorf("listen: %w", err)
		}
		go func() { served <- s.remote.ServeTLS(port, "", "") }()
		s.log.Info("listening", "address", "https://"+port.Addr().String())
	}
	go func() { served <- s.local.Serve(socket) }()
	s.log.Info("listening", "socket", s.cfg.Socket)
	if s.cfg.OnReady != nil {
		s.cfg.OnReady()
	}

	var failure error
	select {
	case err := <-served:
		failure = fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	s.log.Info("stopping")
	// ctx is already canceled: the grace period needs a context of its own.
	graceCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	stops := make(chan error, 2)
	for _, h := range []*http.Server{s.local, s.remote} {
		go func() {
			err := h.Shutdown(graceCtx)
			if err != nil {
				_ = h.Close()
				err = fmt.Errorf("shutdown: %w", err)
			}
			stops <- err
		}()
	}
	if err := errors.Join(failure, <-stops, <-stops); err != nil {
		return err
	}
	s.log.Info("stopped")
	return nil
}

// family keeps IPv6 out when the address is of IPv4: Go would open 0.0.0.0 to both.
func family(address string) string {
	if at, err := netip.ParseAddrPort(address); err == nil && at.Addr().Is4() {
		return "tcp4"
	}
	return "tcp"
}

// listenUnix opens the socket, replacing one left behind by a crash.
func listenUnix(ctx context.Context, path string) (net.Listener, error) {
	if err := removeStaleSocket(ctx, path); err != nil {
		return nil, err
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}
	if err := os.Chmod(path, socketMode); err != nil { //nolint:gosec // the group must be able to connect
		_ = listener.Close()
		return nil, fmt.Errorf("set socket permissions: %w", err)
	}
	return listener, nil
}

// removeStaleSocket deletes path only when it is a socket nobody listens on.
func removeStaleSocket(ctx context.Context, path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check socket: %w", err)
	}
	if info.Mode().Type() != fs.ModeSocket {
		return fmt.Errorf("%s exists and is not a socket", path)
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", path)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("%w on %s", ErrAlreadyRunning, path)
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("check socket: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove stale socket: %w", err)
	}
	return nil
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"status":"ok"}` + "\n"))
}
