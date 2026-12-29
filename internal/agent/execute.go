package agent

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job"
)

const (
	// executionVariable is in the environment of a script, and of all that it starts:
	// this is how to find them again.
	executionVariable = "VF_EXECUTION"
	stopLimit         = time.Minute

	// stopScript ends a script and what it started. It must not have the variable
	// itself, or it would be the first to go.
	stopScript = `for signal in TERM KILL; do
	for process in /proc/[0-9]*; do
		grep -q "` + executionVariable + `=$VF_STOP" "$process/environ" 2>/dev/null && kill -$signal "${process#/proc/}" 2>/dev/null
	done
	[ $signal = TERM ] && sleep 3
done
exit 0`
)

func (l *Local) worker(in instance.Managed) (driver.Worker, error) {
	parent := instance.Managed{}
	if in.ID() != "" {
		parent = in.Parent()
	}
	d, err := l.driverOf(parent, instance.Container)
	if err != nil {
		return nil, err
	}
	w, ok := d.(driver.Worker)
	if !ok {
		return nil, instance.Errorf(instance.CodeUnavailable, "this node cannot run scripts in a container")
	}
	return w, nil
}

// Execute implements Agent.
func (l *Local) Execute(ctx context.Context, o ExecuteOrder, log func(line string)) error {
	plain := map[string]string{executionVariable: o.ID}
	for name, value := range o.Env {
		plain[name] = value
	}
	if o.In.ID() != "" && o.In.Kind() == instance.VM {
		return l.Run(ctx, o.In, RunOrder{ID: o.ID, Script: o.Script, Env: plain, Secrets: o.Secrets, Timeout: o.Timeout}, log)
	}
	w, err := l.worker(o.In)
	if err != nil {
		return err
	}
	env, masked := environment(plain, o.Secrets)
	say := func(line string) { log(masked.Replace(line)) }
	if o.In.ID() == "" {
		work := driver.Work{ID: o.ID, Image: o.Image, Script: o.Script, Env: env, Door: o.Door}
		if o.Door != "" {
			if work.Program, err = os.Executable(); err != nil {
				return err
			}
		}
		return ended(w.Work(ctx, work, say))
	}
	if err := o.In.Check(); err != nil {
		return err
	}
	if o.Again { // nothing keeps what a command prints, nor how it ends
		err := errors.New("the server stopped while the script ran: what was left of it was stopped too")
		return errors.Join(err, l.Abandon(ctx, o))
	}
	command, err := instance.InlineCommand(o.Script)
	if err != nil {
		return err
	}
	return ended(w.Exec(ctx, o.In, command, env, say))
}

func ended(code int, err error) error {
	if err == nil && code != 0 {
		return &job.Failed{Code: code}
	}
	return err
}

// Abandon implements Agent.
func (l *Local) Abandon(ctx context.Context, o ExecuteOrder) error {
	ctx, cancel := context.WithTimeout(ctx, stopLimit)
	defer cancel()
	stop := map[string]string{"VF_STOP": o.ID}
	quiet := func(string) {}
	if o.In.ID() != "" && o.In.Kind() == instance.VM {
		return l.Run(ctx, o.In, RunOrder{ID: o.ID + "-stop", Script: stopScript, Env: stop, Timeout: stopLimit}, quiet)
	}
	w, err := l.worker(o.In)
	if err != nil {
		return err
	}
	if o.In.ID() == "" {
		return w.DropWork(ctx, o.ID)
	}
	return ended(w.Exec(ctx, o.In, []string{"/bin/sh", "-c", stopScript}, stop, quiet))
}

// Executing implements Agent.
func (l *Local) Executing(ctx context.Context) ([]string, error) {
	w, err := l.worker(instance.Managed{})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	return w.Works(ctx)
}
