package docker

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// labelWork marks the containers that only live for the time of a script. They are
	// no instances: nobody sees them.
	labelWork  = "virtualfleet.work"
	workPrefix = "virtualfleet-work-"

	workDoor    = "/run/virtualfleet"    // where vfctl looks for the server
	workProgram = "/usr/local/bin/vfctl" // in the PATH of any image
	workScript  = "virtualfleet-script"  // at the root

	// A script that goes wrong must not take the node with it.
	workMemory    = 512 << 20
	workVCPU      = 1
	workProcesses = 512
	workLogSize   = "10m"
)

var _ driver.Worker = (*Driver)(nil)

// Work implements driver.Worker.
func (d *Driver) Work(ctx context.Context, w driver.Work, log func(line string)) (int, error) {
	id, state, err := d.findWork(ctx, w.ID)
	if err != nil {
		return 0, err
	}
	if id == "" {
		if err := d.pull(ctx, w.Image, ""); err != nil {
			return 0, err
		}
		if id, err = d.prepareWork(ctx, w); err != nil {
			return 0, err
		}
	}
	if state == "" || state == container.StateCreated {
		if _, err := d.api.ContainerStart(ctx, id, client.ContainerStartOptions{}); err != nil {
			return 0, cannotRun(err)
		}
	}
	lines, err := d.Logs(ctx, id, instance.LogOptions{Tail: instance.AllLines, Follow: true})
	if err != nil {
		return 0, err
	}
	for line, err := range lines { // until its end
		if err != nil {
			return 0, err
		}
		log(line.Text)
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	waiting := d.api.ContainerWait(ctx, id, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	select {
	case end := <-waiting.Result:
		full, err := d.api.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err == nil && full.Container.State != nil && full.Container.State.OOMKilled {
			return int(end.StatusCode), instance.Errorf(instance.CodeInvalid, "the script needs more than the %d MiB of memory that it may use", workMemory>>20)
		}
		if end.StatusCode == exitCannotRun || end.StatusCode == exitNotFound {
			log(fmt.Sprintf("(the code %d often means that the image %s does not have a program)", end.StatusCode, w.Image))
		}
		return int(end.StatusCode), nil
	case err := <-waiting.Error:
		return 0, translate(err)
	}
}

func cannotRun(err error) error {
	if errdefs.IsInvalidArgument(err) || errdefs.IsNotFound(err) {
		return instance.Errorf(instance.CodeInvalid, "this image cannot run the script: %s", err)
	}
	return translate(err)
}

// prepareWork makes the container, with the script in it.
func (d *Driver) prepareWork(ctx context.Context, w driver.Work) (string, error) {
	b := newBlueprint()
	b.config.Image, b.config.Labels = w.Image, map[string]string{labelWork: w.ID}
	b.config.Entrypoint, b.config.Cmd = instance.ScriptCommand(w.Script, "/"+workScript), nil
	b.config.Healthcheck = &container.HealthConfig{Test: []string{"NONE"}}
	for name, value := range w.Env {
		b.config.Env = append(b.config.Env, name+"="+value)
	}
	processes, initial := int64(workProcesses), true
	b.host.Init = &initial
	b.host.NetworkMode = defaultNetwork
	b.host.SecurityOpt = []string{"no-new-privileges"}
	b.host.Memory, b.host.MemorySwap, b.host.NanoCPUs, b.host.PidsLimit = workMemory, workMemory, workVCPU*1e9, &processes
	b.host.LogConfig = container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": workLogSize, "max-file": "1"}}
	if w.Door != "" {
		b.host.Mounts = []mount.Mount{
			// The server opens the socket again after a restart: were the script able to write
			// there, it could put a link in its place, to a file of the node.
			{Type: mount.TypeBind, Source: w.Door, Target: workDoor, ReadOnly: true},
			{Type: mount.TypeBind, Source: w.Program, Target: workProgram, ReadOnly: true},
		}
	}
	id, err := d.create(ctx, workPrefix+w.ID, b)
	if err != nil {
		return "", err
	}
	var files bytes.Buffer
	out := tar.NewWriter(&files)
	err = out.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: workScript, Size: int64(len(w.Script)), Mode: 0o755})
	if err == nil {
		_, err = io.WriteString(out, w.Script)
	}
	if err = errors.Join(err, out.Close()); err == nil {
		_, err = d.api.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: "/", Content: &files})
	}
	if err != nil { // without its script, it must not be found again
		undo, cancel := context.WithTimeout(context.WithoutCancel(ctx), undoTimeout)
		defer cancel()
		return "", errors.Join(translate(err), d.discard(undo, id))
	}
	return id, nil
}

// findWork finds the container of a script. The label is what gives the right to
// touch it (ADR-0008).
func (d *Driver) findWork(ctx context.Context, id string) (string, container.ContainerState, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", labelWork+"="+id)})
	if err != nil {
		return "", "", translate(err)
	}
	for _, s := range list.Items {
		if s.Labels[labelWork] == id { // do not rely on the filter alone
			return s.ID, s.State, nil
		}
	}
	return "", "", nil
}

// Works implements driver.Worker.
func (d *Driver) Works(ctx context.Context) ([]string, error) {
	list, err := d.api.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", labelWork)})
	if err != nil {
		return nil, translate(err)
	}
	var out []string
	for _, s := range list.Items {
		if id := s.Labels[labelWork]; id != "" {
			out = append(out, id)
		}
	}
	return out, nil
}

// DropWork implements driver.Worker.
func (d *Driver) DropWork(ctx context.Context, id string) error {
	found, _, err := d.findWork(ctx, id)
	if err != nil || found == "" {
		return err
	}
	return d.discard(ctx, found)
}

// Exec implements driver.Worker.
func (d *Driver) Exec(ctx context.Context, m instance.Managed, command []string, env map[string]string, log func(line string)) (int, error) {
	id, err := d.mustFind(ctx, m)
	if err != nil {
		return 0, err
	}
	options := client.ExecCreateOptions{AttachStdout: true, AttachStderr: true, Cmd: command}
	for name, value := range env {
		options.Env = append(options.Env, name+"="+value)
	}
	created, err := d.api.ExecCreate(ctx, id, options)
	if errdefs.IsConflict(err) {
		return 0, instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	if err != nil {
		return 0, translate(err)
	}
	attached, err := d.streams.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return 0, translate(err)
	}
	link := attached.HijackedResponse
	defer link.Close()
	defer context.AfterFunc(ctx, link.Close)()
	out := &lineWriter{say: log}
	_, err = stdcopy.StdCopy(out, out, link.Reader)
	out.end()
	if err != nil && ctx.Err() == nil {
		return 0, fmt.Errorf("docker: read what the script prints: %w", err)
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	for { // Docker closes the stream a little before it knows the code
		state, err := d.api.ExecInspect(ctx, created.ID, client.ExecInspectOptions{})
		if err != nil {
			return 0, translate(err)
		}
		if !state.Running {
			if state.ExitCode == exitCannotRun || state.ExitCode == exitNotFound {
				log(fmt.Sprintf("(the code %d often means that %q does not have a program)", state.ExitCode, m.Name()))
			}
			return state.ExitCode, nil
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// lineWriter cuts what it receives in lines.
type lineWriter struct {
	say  func(string)
	rest []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.rest = append(w.rest, p...)
	for {
		line, rest, found := bytes.Cut(w.rest, []byte{'\n'})
		if !found && len(w.rest) < maxLine {
			return len(p), nil
		}
		w.say(strings.ToValidUTF8(cut(string(line)), "\uFFFD"))
		w.rest = rest
	}
}

func (w *lineWriter) end() {
	if len(w.rest) > 0 {
		w.say(strings.ToValidUTF8(string(w.rest), "\uFFFD"))
		w.rest = nil
	}
}
