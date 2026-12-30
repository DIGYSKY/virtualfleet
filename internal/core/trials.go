package core

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	// trialEvery is a month, less what lets the backup of the same night count.
	trialEvery = 30*day - 12*time.Hour
	// trialWindow is how long after a backup it may be tried: at night with the backups,
	// not in the middle of the day.
	trialWindow = 6 * time.Hour
	trialLimit  = 6 * time.Hour
	// trialSpare is the memory that must stay free on the node.
	trialSpare = 512 << 20
)

// tryAll restores backups in copies that nothing reaches, one at a time, to see whether
// they start (ADR-0067).
func (k *keeper) tryAll(ctx context.Context) {
	for ctx.Err() == nil {
		more, err := k.tryNext(ctx, time.Now())
		if err != nil && ctx.Err() == nil {
			k.log.Error("cannot try to restore a backup for now", "error", err)
		}
		if !more || err != nil {
			waitFor(ctx, nil, keeperCheck)
		}
	}
}

// tryNext tries the backup whose turn has come, if any.
func (k *keeper) tryNext(ctx context.Context, now time.Time) (bool, error) {
	k.trials.Lock()
	defer k.trials.Unlock()
	s := k.service
	if s.Updating(ctx) {
		return false, nil
	}
	trials, err := s.store.Trials(ctx)
	if err != nil {
		return false, err
	}
	for _, t := range trials {
		if t.Status != store.TrialRunning {
			continue
		}
		if err := k.dropCopy(ctx, t); err != nil {
			return false, err
		}
		t.Status, t.Error, t.FinishedAt = store.TrialSkipped, "it was interrupted", now.UTC().Truncate(time.Millisecond)
		if err := s.store.PutTrial(ctx, t); err != nil {
			return false, err
		}
	}
	schedules, err := s.store.Schedules(ctx)
	if err != nil {
		return false, err
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return false, err
	}
	for _, t := range trials {
		if !slices.ContainsFunc(schedules, func(o store.Schedule) bool { return o.ID == t.ScheduleID }) || !slices.ContainsFunc(instances, func(o store.Instance) bool { return o.ID == t.InstanceID }) {
			if err := s.store.DeleteTrial(ctx, t.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
				return false, err
			}
		}
	}
	backups, err := s.store.Backups(ctx)
	if err != nil {
		return false, err
	}
	b, last := dueTrial(schedules, instances, backups, trials, now)
	if b == nil {
		return false, nil
	}
	return true, k.try(ctx, *b, last)
}

// dueTrial chooses the backup to try, with the last trial of its instance if there was
// one. Nothing is tried while backups are being made. backups goes from the newest to the
// oldest.
func dueTrial(schedules []store.Schedule, instances []store.Instance, backups []store.Backup, trials []store.Trial, now time.Time) (*store.Backup, *store.Trial) {
	if slices.ContainsFunc(backups, func(b store.Backup) bool { return !b.Done() }) {
		return nil, nil
	}
	var due *store.Backup
	var last *store.Trial
	seen := map[string]bool{}
	for n, b := range backups {
		i := slices.IndexFunc(schedules, func(o store.Schedule) bool { return b.ScheduleID != "" && o.ID == b.ScheduleID })
		if i < 0 || !schedules[i].Config.Trial || schedules[i].Config.Paused || b.InstanceID == backup.StateOwner ||
			b.Status != store.BackupSucceeded || b.Error != "" || b.CopyOf != "" || now.Sub(b.FinishedAt) > trialWindow ||
			!slices.ContainsFunc(instances, func(o store.Instance) bool { return o.ID == b.InstanceID }) {
			continue
		}
		who := b.ScheduleID + " " + b.InstanceID
		if seen[who] {
			continue
		}
		seen[who] = true
		var before *store.Trial
		if i := slices.IndexFunc(trials, func(t store.Trial) bool { return t.ScheduleID == b.ScheduleID && t.InstanceID == b.InstanceID }); i >= 0 {
			before = &trials[i]
			if before.BackupID == b.ID || before.Status == store.TrialSucceeded && now.Sub(before.StartedAt) < trialEvery {
				continue
			}
		}
		if due == nil || last != nil && (before == nil || before.StartedAt.Before(last.StartedAt)) {
			due, last = &backups[n], before
		}
	}
	return due, last
}

func (k *keeper) dropCopy(ctx context.Context, t store.Trial) error {
	target, err := k.service.store.ManagedTrial(ctx, t.ID)
	if err != nil {
		return err
	}
	if err := k.service.agent.DropTrial(ctx, target); err != nil {
		return fmt.Errorf("delete the copy %s of %s: %w", target.Name(), t.Instance, err)
	}
	return nil
}

func (k *keeper) isTrying(id string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.trying == id
}

func (k *keeper) setTrying(id string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.trying = id
}

// skipped is the error of a trial that says nothing of the backup.
type skippedError struct{ error }

func skip(format string, args ...any) error { return skippedError{fmt.Errorf(format, args...)} }

// try restores a backup in a copy, and records what became of it.
func (k *keeper) try(ctx context.Context, b store.Backup, last *store.Trial) error {
	s := k.service
	k.setTrying(b.ID)
	defer k.setTrying("")
	t := store.Trial{
		ID: uuid.NewV4().String(), ScheduleID: b.ScheduleID, InstanceID: b.InstanceID, Instance: b.Instance, Kind: b.Kind, BackupID: b.ID,
		Status: store.TrialRunning, StartedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
	if last != nil {
		t.Failure, t.FailedAt = last.Failure, last.FailedAt
	}
	if err := s.store.PutTrial(ctx, t); err != nil {
		return err
	}
	s.changedBackups("trial")
	defer func() {
		s.changedBackups("trial")
		s.monitor.wake()
	}()
	notes, err := k.attempt(ctx, t, b)
	if ctx.Err() != nil {
		return ctx.Err() // the copy is looked for at the next start
	}
	if err != nil {
		if err := k.dropCopy(ctx, t); err != nil {
			return err // later
		}
		if _, gone := s.store.Backup(ctx, b.ID); errors.Is(gone, store.ErrNotFound) {
			return s.store.DeleteTrial(ctx, t.ID) // someone deleted it meanwhile
		}
	}
	t.Notes, t.FinishedAt = notes, time.Now().UTC().Truncate(time.Millisecond)
	var none skippedError
	switch {
	case err == nil:
		t.Status, t.Failure, t.FailedAt = store.TrialSucceeded, "", time.Time{}
	case errors.As(err, &none):
		t.Status, t.Error = store.TrialSkipped, describe(err)
	default:
		t.Status, t.Error = store.TrialFailed, describe(err)
		t.Failure, _, _ = strings.Cut(t.Error, "\n") // what a program writes does not go to the channels
		t.FailedAt = t.FinishedAt
		k.log.Warn("a backup was restored in a copy, which does not start", "backup", b.ID, "instance", b.Instance, "error", err)
	}
	return s.store.PutTrial(ctx, t)
}

func (k *keeper) attempt(ctx context.Context, t store.Trial, b store.Backup) ([]string, error) {
	s := k.service
	from, err := s.archive(ctx, b)
	if err != nil {
		return nil, skippedError{err}
	}
	if _, err := s.agent.VaultRoom(ctx, from.Vault); err != nil {
		return nil, skip("the destination does not answer: %w", err)
	}
	m, err := s.agent.ReadArchive(ctx, from)
	if err != nil {
		return nil, err
	}
	order := agent.TrialOrder{Archive: from}
	var notes []string
	if order.Spec, order.Renamed, notes, err = alone(m, t.Copy()); err != nil {
		return nil, err
	}
	if err := s.memoryFor(b.Instance, m.Kind, order.Spec); err != nil {
		return notes, err
	}
	if order.Target, err = s.store.ManagedTrial(ctx, t.ID); err != nil {
		return notes, err
	}
	limited, cancel := context.WithTimeout(ctx, trialLimit)
	defer cancel()
	out, err := s.agent.TryArchive(limited, order)
	notes = append(notes, out.Notes...)
	switch code := instance.CodeOf(err); {
	case err == nil && out.Stopped != "":
		return notes, errors.New(out.Stopped)
	case err == nil:
		return notes, nil
	case limited.Err() != nil:
		return notes, skip("it took more than %d hours", int(trialLimit/time.Hour))
	case code == instance.CodeNoSpace, code == instance.CodeUnavailable, strings.Contains(err.Error(), "no space left on device"):
		return notes, skippedError{err}
	}
	if _, away := s.agent.VaultRoom(ctx, from.Vault); away != nil {
		return notes, skip("the destination no longer answers: %w", away)
	}
	return notes, err
}

// memoryFor makes sure that the node has enough memory for one more instance.
func (s *Service) memoryFor(name string, kind instance.Kind, spec instance.Spec) error {
	s.monitor.mu.Lock()
	loads := s.monitor.latest
	s.monitor.mu.Unlock()
	if loads.Node == nil || loads.Node.MemoryTotal <= 0 {
		return nil
	}
	wants := spec.Memory
	if kind == instance.Container { // its limit may be far from what it takes
		for _, l := range loads.Instances {
			if l.Name == name && l.Kind == kind && l.Memory > 0 {
				wants = l.Memory
			}
		}
	}
	if free := loads.Node.MemoryTotal - loads.Node.Memory; free < wants+trialSpare {
		return skip("the copy may take %s of memory, and the node must keep %s: only %s is left",
			units.FormatSize(wants), units.FormatSize(trialSpare), units.FormatSize(max(free, 0)))
	}
	return nil
}

// alone gives the settings of a copy that reaches nothing: no network, no port, and nothing
// of the node. The notes say what it misses.
func alone(m backup.Manifest, name string) (instance.Spec, map[string]string, []string, error) {
	spec := withDisks(m.Spec, m)
	req := CreateRequest{Name: name, Kind: m.Kind, Spec: spec}
	if spec.Privileged || slices.ContainsFunc(spec.Mounts, func(m instance.Mount) bool { return opensDocker(m.Source) }) {
		return spec, nil, nil, skip("this container needs rights on the node, which a copy must not have")
	}
	unshare(&req)
	spec = req.Spec
	var notes []string
	spec.Network, spec.NICs, spec.ShareNetwork, spec.Ports, spec.MAC = "", nil, "", nil, ""
	spec.After, spec.Delay, spec.Inside = nil, 0, nil
	spec.BackupExport = ""
	if m.Kind == instance.VM {
		if len(m.Spec.PCI)+len(m.Spec.USB) > 0 {
			notes = append(notes, "it was tried without the devices of the node")
		}
		spec.Firewall, spec.Open, spec.HugePages, spec.Runner, spec.OnCrash = nil, nil, false, false, "stop"
		spec.Autostart = new(false)
		if spec.Boot == "network" {
			spec.Boot = ""
		}
		return spec, nil, notes, nil
	}
	spec.Restart = "no"
	if len(spec.Devices) > 0 || spec.GPU != "" {
		spec.Devices, spec.GPU = nil, ""
		notes = append(notes, "it was tried without the devices of the node")
	}
	if kept := slices.DeleteFunc(slices.Clone(spec.Capabilities), func(c string) bool { return !instance.Usual(c) }); len(kept) < len(spec.Capabilities) {
		spec.Capabilities = kept
		notes = append(notes, "it was tried without its capabilities on the node")
	}
	renamed := map[string]string{}
	var mounts []instance.Mount
	for n, mount := range m.Spec.Mounts {
		if path.IsAbs(mount.Source) {
			notes = append(notes, fmt.Sprintf("it was tried without the directory %s of the node", mount.Source))
			continue
		}
		renamed[mount.Source] = spec.Mounts[n].Source
		mounts = append(mounts, spec.Mounts[n])
	}
	spec.Mounts = mounts
	return spec, renamed, notes, nil
}

// opensDocker says whether a path of the node leads to the socket of Docker.
func opensDocker(source string) bool {
	if !path.IsAbs(source) {
		return false
	}
	switch source = path.Clean(source); source {
	case "/", "/var", "/var/run", "/run":
		return true
	}
	return path.Base(source) == "docker.sock"
}

// judgeTrials reports the instances whose backups do not start in a copy, as long as their
// schedules ask to try them.
func judgeTrials(f *findings, other facts, v view) {
	for _, t := range other.trials {
		if t.Failure == "" {
			continue
		}
		s := slices.IndexFunc(other.schedules, func(o Schedule) bool { return o.ID == t.ScheduleID && o.Config.Trial })
		i := slices.IndexFunc(v.instances, func(o Instance) bool { return o.ID == t.InstanceID })
		if s < 0 || i < 0 {
			continue
		}
		key := alertSubject(BackupAlert, t.ScheduleID+" "+t.InstanceID+" trial")
		f.found[key] = AlertData{Kind: BackupAlert, Instance: v.instances[i].Name, Type: t.Kind, Schedule: other.schedules[s].Name, Error: t.Failure, Trial: true}
		f.since[key] = t.FailedAt
	}
}
