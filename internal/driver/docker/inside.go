package docker

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// maxAnswer bounds what an engine inside an instance may send at once: nobody
// vouches for it.
const maxAnswer = 64 << 20

// NewInside prepares a driver for the Docker of an instance, which dial reaches.
func NewInside(dial func(ctx context.Context) (net.Conn, error)) (*Driver, error) {
	reach := func(ctx context.Context, _, _ string) (net.Conn, error) { return dial(ctx) }
	host := client.WithHost(defaultHost) // only for the form of the requests
	streams, err := client.New(host, client.WithDialContext(reach))
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	api, err := client.New(host, client.WithHTTPClient(&http.Client{
		Transport: bounded{&http.Transport{DialContext: reach, IdleConnTimeout: 30 * time.Second}},
	}))
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	return &Driver{api: api, streams: streams, hub: newHub()}, nil
}

// bounded puts an end to every answer.
type bounded struct{ next http.RoundTripper }

func (b bounded) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := b.next.RoundTrip(r)
	if err == nil {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.LimitReader(resp.Body, maxAnswer), resp.Body}
	}
	return resp, err
}

// Dial connects to the Docker that runs in a container: its own client leads
// there, so that no port has to be open.
func (d *Driver) Dial(ctx context.Context, m instance.Managed, kind instance.Kind) (net.Conn, error) {
	if kind != instance.Container {
		return nil, instance.Errorf(instance.CodeInvalid, "a container cannot run VMs")
	}
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return nil, err
	}
	created, err := d.api.ExecCreate(ctx, id, client.ExecCreateOptions{
		AttachStdin: true, AttachStdout: true, AttachStderr: true, Cmd: []string{"docker", "system", "dial-stdio"},
	})
	if errdefs.IsConflict(err) {
		return nil, instance.Errorf(instance.CodeUnavailable, "the container %q does not run", m.Name())
	}
	if err != nil {
		return nil, translate(err)
	}
	attached, err := d.streams.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return nil, translate(err)
	}
	return &tunnel{Conn: attached.Conn, in: attached.Reader}, nil
}

// tunnel is what a program reads and writes. Docker mixes its output and its
// errors, in frames.
type tunnel struct {
	net.Conn
	in      io.Reader
	left    uint32 // in this frame
	failing bool   // this frame is an error
	failure strings.Builder
}

func (t *tunnel) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if t.left == 0 {
			var head [8]byte
			if _, err := io.ReadFull(t.in, head[:]); err != nil {
				return 0, t.end(err)
			}
			t.failing, t.left = head[0] == 2, binary.BigEndian.Uint32(head[4:])
			continue
		}
		n, err := t.in.Read(p[:min(uint32(len(p)), t.left)]) //nolint:gosec // the size of a buffer
		t.left -= uint32(n)                                  //nolint:gosec // never negative
		if !t.failing && n > 0 {
			return n, nil
		}
		if room := maxFailure - t.failure.Len(); t.failing && room > 0 {
			t.failure.Write(p[:min(n, room)])
		}
		if err != nil {
			return 0, t.end(err)
		}
	}
}

func (t *tunnel) end(err error) error {
	if text := strings.TrimSpace(t.failure.String()); text != "" {
		return errors.New(text)
	}
	return err
}

// CloseWrite says that nothing more will be sent.
func (t *tunnel) CloseWrite() error {
	if c, ok := t.Conn.(client.CloseWriter); ok {
		return c.CloseWrite()
	}
	return nil
}
