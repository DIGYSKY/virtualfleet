package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	trialSteady = 30 * time.Second // how long a copy must run
	trialBegins = 5 * time.Minute  // how long a health check or a guest agent may take to answer
	trialPoll   = time.Second
	trialLines  = 5 // of the log of a copy that stopped
	trialEnd    = 5 * time.Minute
)

// TrialOrder asks to restore a backup in a copy that is alone, to see whether it starts
// (ADR-0067). The copy does not outlive the trial.
type TrialOrder struct {
	Archive Archive           `json:"archive"`
	Target  instance.Managed  `json:"target"`
	Spec    instance.Spec     `json:"spec"`
	Renamed map[string]string `json:"renamed,omitempty"` // the volumes, by their name in the backup
}

// Tried is how a trial ended. Stopped says why the copy did not go on, and is empty when it
// did. The notes are what a person should know, and no failure.
type Tried struct {
	Stopped string   `json:"stopped,omitempty"`
	Notes   []string `json:"notes,omitempty"`
}

// onTrial says whether an instance is only the copy of a trial.
func onTrial(o instance.Observed) bool {
	return o.Marker != nil && o.Marker.Group == instance.TrialGroup
}

// TryArchive implements Agent.
func (l *Local) TryArchive(ctx context.Context, o TrialOrder) (out Tried, err error) {
	s, d, err := l.saver(o.Target)
	if err != nil {
		return out, err
	}
	l.trials.Store(o.Target.ID(), true)
	defer l.trials.Delete(o.Target.ID())
	for from, to := range o.Renamed { // the volumes of the copy are deleted with it
		if !strings.HasPrefix(to, o.Target.Name()+"-") {
			return out, fmt.Errorf("the volume %s would be tried in %s, which is not the one of a copy", from, to)
		}
	}
	for _, m := range o.Spec.Mounts {
		if !strings.HasPrefix(m.Source, o.Target.Name()+"-") {
			return out, fmt.Errorf("the copy would have %s, which belongs to others", m.Source)
		}
	}
	a, err := o.Archive.open(ctx)
	if err != nil {
		return out, err
	}
	load := driver.Loading{
		ID: o.Target.ID(), After: o.Spec, Fresh: true, Running: true, Alone: true, Parts: a.Parts, Names: o.Renamed,
		Open: func(p backup.Part) (io.ReadCloser, error) { return a.Part(ctx, p) },
	}
	if err := l.roomFor(ctx, d, a); err != nil {
		return out, err
	}
	if err := s.CheckLoad(ctx, o.Target, load); err != nil {
		return out, err
	}
	a, done, err := l.fetch(ctx, o.Archive)
	if err != nil {
		return out, err
	}
	defer done()
	had, err := storedImage(ctx, d, o.Spec.Image)
	if err != nil {
		return out, err
	}
	defer func() { // even when the server stops: nothing must stay
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), trialEnd)
		defer cancel()
		if failed := d.Delete(ctx, o.Target, false); failed != nil {
			err = errors.Join(err, fmt.Errorf("delete the copy %s: %w", o.Target.Name(), failed))
			return
		}
		if o.Target.Kind() != instance.Container || had != "" {
			return
		}
		if brought, failed := storedImage(ctx, d, o.Spec.Image); failed == nil && brought != "" {
			_ = d.DeleteImage(ctx, brought) // refused if something else uses it by now
		}
	}()
	if err := s.Load(ctx, o.Target, load); err != nil {
		return out, err
	}
	return l.observe(ctx, d, o.Target)
}

// storedImage gives the ID of an image that the node has, or "".
func storedImage(ctx context.Context, d driver.Driver, name string) (string, error) {
	list, err := d.StoredImages(ctx)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(list, func(o instance.StoredImage) bool { return o.Name == name || o.Name == name+":latest" })
	if i < 0 {
		return "", nil
	}
	return list[i].ID, nil
}

// DropTrial implements Agent.
func (l *Local) DropTrial(ctx context.Context, target instance.Managed) error {
	d, err := l.driver(target.Kind())
	if err != nil {
		return err
	}
	return d.Delete(ctx, target, false)
}

// roomFor makes sure that the volumes of a copy fit where the engine keeps them. CheckLoad
// looks at the pools of a VM.
func (l *Local) roomFor(ctx context.Context, d driver.Driver, a *backup.Archive) error {
	if d.Kind() != instance.Container {
		return nil
	}
	need := int64(spareRoom)
	for _, p := range a.Parts {
		if p.Kind == backup.Volume {
			need += p.Size
		}
	}
	places, err := d.Places(ctx)
	if err != nil {
		return err
	}
	for _, place := range places {
		if place.Path == "" {
			continue
		}
		fs, err := l.Machine.Holding(place.Path)
		if errors.Is(err, host.ErrUnsupported) {
			return nil
		}
		if err != nil {
			return err
		}
		if free := fs.Capacity - fs.Used; free < need {
			return instance.Errorf(instance.CodeNoSpace, "the copy may take %s in %s, which only has %s left", units.FormatSize(need), place.Path, units.FormatSize(free))
		}
	}
	return nil
}

// observe waits until a copy has run for long enough.
func (l *Local) observe(ctx context.Context, d driver.Driver, target instance.Managed) (Tried, error) {
	var out Tried
	begun, steady, limit := time.Now(), l.TrialSteady, l.TrialBegins
	if steady == 0 {
		steady, limit = trialSteady, trialBegins
	}
	for {
		seen, err := l.inspect(ctx, d, target)
		if err != nil {
			return out, err
		}
		age, silent := time.Since(begun), target.Kind() == instance.VM && seen.Agent != instance.AgentReady
		switch {
		case seen.State != instance.Running:
			if e := seen.LastExit; e != nil && e.Code == 0 && !e.OutOfMemory {
				out.Notes = append(out.Notes, "its program ended by itself, without an error")
				return out, nil
			}
			out.Stopped = l.whyStopped(ctx, d, seen)
			return out, nil
		case age < steady, age < limit && (seen.Health == instance.Starting || silent && seen.Agent != instance.AgentNone):
		case seen.Health == instance.Unhealthy:
			out.Notes = append(out.Notes, "it runs, but its health check fails, perhaps only because it has no network")
			return out, nil
		case seen.Health == instance.Starting:
			out.Notes = append(out.Notes, "it runs, but its health check did not answer in time")
			return out, nil
		case silent:
			out.Notes = append(out.Notes, "the VM runs, but no guest agent answers in it: nothing tells whether its system started")
			return out, nil
		default:
			return out, nil
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-time.After(min(trialPoll, steady)):
		}
	}
}

func (l *Local) inspect(ctx context.Context, d driver.Driver, target instance.Managed) (instance.Details, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	list, err := d.List(ctx)
	if err != nil {
		return instance.Details{}, err
	}
	i := slices.IndexFunc(list, func(o instance.Observed) bool { return o.Marker != nil && o.Marker.ID == target.ID() })
	if i < 0 {
		return instance.Details{}, instance.Errorf(instance.CodeNotFound, "the copy %s was deleted by something else", target.Name())
	}
	return d.Describe(ctx, list[i].EngineID)
}

// whyStopped tells how a copy ended, with the last lines that it wrote.
func (l *Local) whyStopped(ctx context.Context, d driver.Driver, seen instance.Details) string {
	out := "the copy started, then stopped"
	switch e := seen.LastExit; {
	case e == nil:
	case e.OutOfMemory:
		out += ", for want of memory"
	default:
		out += fmt.Sprintf(" with the code %d", e.Code)
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	if seen.Kind != instance.Container {
		return out
	}
	lines, err := d.Logs(ctx, seen.EngineID, instance.LogOptions{Tail: trialLines})
	if err != nil {
		return out
	}
	for line, err := range lines {
		if err != nil {
			break
		}
		out += "\n" + strings.TrimSpace(line.Text)
	}
	return out
}
