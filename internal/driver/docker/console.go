package docker

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// openShell first writes its process number, in a sequence that a terminal
	// would ignore: Docker does not say it, and Close needs it.
	openShell = `[ -n "$1" ] && ! command -v "$1" >/dev/null && set -- "$1" missing
printf '\033]virtualfleet;%s\007' "${2:-$$}"
[ -n "$2" ] && exit
[ -n "$1" ] && exec "$1"
command -v bash >/dev/null 2>&1 && exec bash
exec sh`
	announce    = "\x1b]virtualfleet;"
	announceEnd = '\a'
	missing     = "missing" // instead of the number

	openTimeout = 10 * time.Second
	hangTimeout = 5 * time.Second
	maxFailure  = 1 << 10

	// What a shell, or Docker, answers for a program that cannot run.
	exitCannotRun = 126
	exitNotFound  = 127
)

// shell is a program that runs in a container, with a terminal.
type shell struct {
	api             *client.Client
	container, exec string
	user, pid       string
	link            client.HijackedResponse
}

var _ instance.Console = (*shell)(nil)

// Console implements driver.Driver.
func (d *Driver) Console(ctx context.Context, m instance.Managed, opts instance.ConsoleOptions) (instance.Console, error) {
	if opts.Mode != instance.Shell {
		return nil, instance.Errorf(instance.CodeInvalid, "a container has no %s console: open a shell", opts.Mode)
	}
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	if opts.Confined {
		found, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return nil, translate(err)
		}
		if d.reachesNode(ctx, found.Container) {
			return nil, instance.ErrReachesNode(m.Name())
		}
	}
	size := client.ConsoleSize{Width: uint(max(opts.Columns, 0)), Height: uint(max(opts.Rows, 0))}
	created, err := d.api.ExecCreate(ctx, id, client.ExecCreateOptions{
		User: opts.User, TTY: true, ConsoleSize: size, AttachStdin: true, AttachStdout: true, AttachStderr: true,
		Env: []string{"TERM=xterm-256color"}, Cmd: []string{"sh", "-c", openShell, "virtualfleet", opts.Shell},
	})
	if errdefs.IsConflict(err) {
		return nil, instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	if err != nil {
		return nil, d.explain(ctx, "", err.Error(), translate(err))
	}
	attached, err := d.streams.ExecAttach(ctx, created.ID, client.ExecAttachOptions{TTY: true, ConsoleSize: size})
	if err != nil {
		return nil, d.explain(ctx, created.ID, err.Error(), translate(err))
	}
	s := &shell{api: d.api, container: id, exec: created.ID, user: opts.User, link: attached.HijackedResponse}
	stop := context.AfterFunc(ctx, s.link.Close)
	pid, output, err := readAnnounce(s.link.Reader)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if pid == missing {
		s.link.Close()
		return nil, instance.Errorf(instance.CodeInvalid, "this container does not have %s", opts.Shell)
	}
	if err != nil {
		s.link.Close()
		return nil, d.explain(ctx, created.ID, output, fmt.Errorf("docker: open a shell: %w", err))
	}
	s.pid = pid
	return s, nil
}

// readAnnounce reads the first thing that openShell writes. Anything else is
// the reason why it did not start.
func readAnnounce(r *bufio.Reader) (pid, output string, err error) {
	if start, err := r.Peek(len(announce)); err != nil || string(start) != announce {
		failure, _ := io.ReadAll(io.LimitReader(r, maxFailure))
		return "", strings.TrimSpace(string(failure)), errors.Join(errors.New("it did not start"), err)
	}
	line, err := r.ReadString(announceEnd)
	if err != nil {
		return "", "", err
	}
	pid = strings.TrimSuffix(strings.TrimPrefix(line, announce), string(announceEnd))
	if _, err := strconv.Atoi(pid); err != nil && pid != missing {
		return "", "", fmt.Errorf("unexpected process number: %w", err)
	}
	return pid, "", nil
}

// explain turns what Docker says of a shell that did not start into something
// the user can act upon, or returns other.
func (d *Driver) explain(ctx context.Context, exec, output string, other error) error {
	if strings.Contains(output, "unable to find user") || strings.Contains(output, "no matching entries in passwd") {
		return instance.Errorf(instance.CodeInvalid, "this container does not have this account")
	}
	if strings.Contains(output, "executable file not found") {
		return noShell()
	}
	if state, err := d.api.ExecInspect(ctx, exec, client.ExecInspectOptions{}); err == nil &&
		(state.ExitCode == exitCannotRun || state.ExitCode == exitNotFound) {
		return noShell()
	}
	return other
}

func noShell() error {
	return instance.Errorf(instance.CodeInvalid, "this container has no shell: its image only holds its program")
}

func (s *shell) Read(p []byte) (int, error) {
	n, err := s.link.Reader.Read(p)
	if err != nil {
		err = io.EOF // the shell, the container, Docker or Close
	}
	return n, err
}

func (s *shell) Write(p []byte) (int, error) { return s.link.Conn.Write(p) }

func (s *shell) Resize(columns, rows int) error {
	ctx, cancel := context.WithTimeout(context.Background(), hangTimeout)
	defer cancel()
	_, err := s.api.ExecResize(ctx, s.exec, client.ExecResizeOptions{Width: uint(max(columns, 0)), Height: uint(max(rows, 0))})
	return translate(err)
}

// Close hangs up, as when a terminal is closed. Docker would otherwise leave
// the shell running in the container, with what it runs.
func (s *shell) Close() error {
	defer s.link.Close()
	ctx, cancel := context.WithTimeout(context.Background(), hangTimeout)
	defer cancel()
	state, err := s.api.ExecInspect(ctx, s.exec, client.ExecInspectOptions{})
	if err != nil || !state.Running {
		return nil //nolint:nilerr // the container is gone, and the shell with it
	}
	hang, err := s.api.ExecCreate(ctx, s.container, client.ExecCreateOptions{
		User: s.user, Cmd: []string{"sh", "-c", `kill -HUP "$1"`, "virtualfleet", s.pid},
	})
	if err == nil {
		_, err = s.api.ExecStart(ctx, hang.ID, client.ExecStartOptions{Detach: true})
	}
	return translate(err)
}
