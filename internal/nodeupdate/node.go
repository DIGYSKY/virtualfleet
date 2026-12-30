package nodeupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/server"
)

const (
	serverSocket = "/run/virtualfleet/virtualfleet.sock"
	serverState  = "/var/lib/virtualfleet"
	dpkgLock     = "/var/lib/dpkg/lock-frontend"

	probePatience = 3 * time.Second
	maxProbe      = 1 << 16
	maxOutput     = 1 << 20
	maxMessage    = 500
)

// Node is what the helper needs from the machine.
type Node struct {
	// Run runs a command in a directory, and returns what it printed. The error says why
	// it failed, without any secret.
	Run func(ctx context.Context, dir, name string, args ...string) (string, error)
	// Probe asks the server which version it is.
	Probe func(ctx context.Context) (Answering, error)
	// Room is how many bytes are free where a path is.
	Room func(path string) (uint64, error)
	// Quiet waits until nothing installs any package.
	Quiet func(ctx context.Context) error
	// Program is the path of this very program.
	Program string
}

// Answering is a server that answers.
type Answering struct {
	Version string // as in the package
	Process int
}

// RealNode is the machine that this program runs on.
func RealNode() Node {
	return Node{Run: run, Probe: probe, Room: room, Quiet: quiet, Program: "/proc/self/exe"}
}

// environment is all that the commands get. needrestart would restart services, and this
// one, in the middle of the installation.
var environment = []string{
	"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LC_ALL=C.UTF-8",
	"DEBIAN_FRONTEND=noninteractive", "DEBIAN_PRIORITY=critical", "NEEDRESTART_SUSPEND=1",
	"APT_LISTCHANGES_FRONTEND=none", "APT_LISTBUGS_FRONTEND=none",
}

func run(ctx context.Context, dir, name string, args ...string) (string, error) {
	var out bytes.Buffer
	kept := &limited{to: &out, left: maxOutput}
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // the arguments are ours, or checked
	cmd.Dir, cmd.Env = dir, environment
	// The journal of the service has the whole of it, and only administrators read it.
	var said bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stderr, kept)
	cmd.Stderr = io.MultiWriter(os.Stderr, kept, &limited{to: &said, left: maxOutput})
	cmd.WaitDelay = 5 * time.Second // what it started may keep its output open
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	if ctx.Err() != nil {
		return out.String(), ctx.Err()
	}
	if err != nil {
		if reason := reasonOf(said.String()); reason != "" {
			return out.String(), errors.New(reason)
		}
		return out.String(), fmt.Errorf("%s: %w", name, err)
	}
	return out.String(), nil
}

// limited drops what is too long, without stopping the command.
type limited struct {
	to   io.Writer
	left int
}

// Write implements io.Writer.
func (l *limited) Write(data []byte) (int, error) {
	kept := data[:min(len(data), l.left)]
	l.left -= len(kept)
	_, err := l.to.Write(kept)
	return len(data), err
}

var credentials = regexp.MustCompile(`://\S*@`)

// reasonOf keeps the lines of an output that say why it failed. Whoever may see the
// version may read them: the password of a proxy must not be there.
func reasonOf(output string) string {
	var out []string
	for line := range strings.SplitSeq(output, "\n") {
		text, apt := strings.CutPrefix(line, "E: ")
		if !apt {
			_, text, apt = strings.Cut(line, "error: ") // of dpkg
		}
		if text = strings.TrimSpace(text); apt && text != "" {
			out = append(out, text)
		}
	}
	text := []rune(strings.ToValidUTF8(credentials.ReplaceAllString(strings.Join(out, " "), "://"), ""))
	return string(text[:min(len(text), maxMessage)])
}

func probe(ctx context.Context) (Answering, error) {
	var out Answering
	ctx, cancel := context.WithTimeout(ctx, probePatience)
	defer cancel()
	client := http.Client{Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			conn, err := d.DialContext(ctx, "unix", serverSocket)
			if socket, ok := conn.(*net.UnixConn); ok && err == nil {
				out.Process, _ = server.PeerProcess(socket)
			}
			return conn, err
		},
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://virtualfleet/api/v1/updates", nil)
	if err != nil {
		return out, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return out, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("the server answers %s", resp.Status)
	}
	var body struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxProbe)).Decode(&body); err != nil {
		return out, err
	}
	out.Version = PackageVersion(body.Version)
	return out, nil
}

// quiet waits for the lock that apt and dpkg hold while they work.
func quiet(ctx context.Context) error {
	f, err := os.OpenFile(dpkgLock, os.O_RDWR|os.O_CREATE, 0o640) //nolint:gosec // as dpkg makes it
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		lock := syscall.Flock_t{Type: syscall.F_WRLCK}
		err := syscall.FcntlFlock(f.Fd(), syscall.F_SETLK, &lock)
		if !errors.Is(err, syscall.EAGAIN) && !errors.Is(err, syscall.EACCES) {
			return err // closing the file gives the lock back
		}
		select {
		case <-ctx.Done():
			return errors.New("another program is installing packages")
		case <-time.After(time.Second):
		}
	}
}
