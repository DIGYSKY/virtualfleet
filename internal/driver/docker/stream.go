package docker

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const maxComplaint = 4 << 10 // of what a program says of its failure

var _ driver.Streamer = (*Driver)(nil)

// Stream implements driver.Streamer.
func (d *Driver) Stream(ctx context.Context, m instance.Managed, command []string, in io.Reader, out io.Writer) error {
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return err
	}
	created, err := d.api.ExecCreate(ctx, id, client.ExecCreateOptions{AttachStdin: true, AttachStdout: true, AttachStderr: true, Cmd: command})
	if errdefs.IsConflict(err) {
		return instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	if err != nil {
		return translate(err)
	}
	attached, err := d.streams.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return translate(err)
	}
	link := attached.HijackedResponse
	defer link.Close()
	defer context.AfterFunc(ctx, link.Close)()

	unread := make(chan error, 1)
	go func() {
		from := &source{from: in}
		_, _ = io.Copy(link.Conn, from) // a program that ends early says why itself
		if from.err != nil {
			unread <- from.err
			link.Close() // the program must not take this for the end
			return
		}
		_ = link.CloseWrite()
	}()
	failure := &tail{}
	_, err = stdcopy.StdCopy(out, failure, link.Reader)
	select {
	case broken := <-unread:
		return broken
	default:
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("docker: read what %s gives: %w", m.Name(), err)
	}
	for { // Docker closes the stream a little before it knows the code
		state, err := d.api.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
		if err != nil {
			return translate(err)
		}
		if !state.Running {
			if state.ExitCode != 0 {
				return instance.Errorf(instance.CodeInvalid, "%s: the code %d: %s", m.Name(), state.ExitCode, strings.TrimSpace(string(failure.kept)))
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// source remembers why it could not be read to its end.
type source struct {
	from io.Reader
	err  error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.from.Read(p)
	if err != nil && err != io.EOF { //nolint:errorlint // what io.Copy does
		s.err = err
	}
	return n, err
}

// tail keeps the end of what it receives.
type tail struct{ kept []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.kept = append(t.kept, p...)
	if extra := len(t.kept) - maxComplaint; extra > 0 {
		t.kept = append(t.kept[:0], t.kept[extra:]...)
	}
	return len(p), nil
}
