package docker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const maxOutput = 64 << 10

var _ driver.Prober = (*Driver)(nil)

// Output implements driver.Prober.
func (d *Driver) Output(ctx context.Context, m instance.Managed, command []string) (string, error) {
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return "", err
	}
	created, err := d.api.ExecCreate(ctx, id, client.ExecCreateOptions{AttachStdout: true, AttachStderr: true, Cmd: command})
	if errdefs.IsConflict(err) {
		return "", instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	if err != nil {
		return "", translate(err)
	}
	attached, err := d.streams.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return "", translate(err)
	}
	defer attached.Close()
	stop := context.AfterFunc(ctx, attached.Close)
	defer stop()
	var out, failure bytes.Buffer
	_, err = stdcopy.StdCopy(&out, &failure, io.LimitReader(attached.Reader, maxOutput))
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("docker: read what %s says: %w", command[0], err)
	}
	state, err := d.api.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
	if err != nil {
		return "", translate(err)
	}
	if state.ExitCode != 0 {
		return "", fmt.Errorf("%s ended with the code %d: %s", command[0], state.ExitCode, strings.TrimSpace(failure.String()+out.String()))
	}
	return out.String(), nil
}
