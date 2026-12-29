package core

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	// failureKept is how long a failed operation stays reported when nothing
	// else happens to its instance: nothing says that it was put right.
	failureKept = 7 * 24 * time.Hour
	// expiresSoon is when to talk of a certificate that nobody renews.
	expiresSoon = 14 * 24 * time.Hour
	// lonely is how long an entrypoint may stay without any instance: one that
	// restarts takes a moment.
	lonely = 30 * time.Second
)

// facts is what the sentinel judges besides the instances.
type facts struct {
	failed      []store.Operation // the last operation of these instances failed
	entrypoints []Entrypoint
	subdomains  []Subdomain
	unguarded   string   // why the firewall does not work, if it does not
	backups     []Backup // newest first
	schedules   []Schedule
	channels    []store.Channel
	databases   map[string]Database // by ID of their apps
}

func (s *Service) facts(ctx context.Context, v view) (facts, error) {
	var out facts
	var err error
	out.unguarded, out.databases = s.router.firewallProblem(), s.census.all()
	if out.failed, err = s.store.FailedOperations(ctx, time.Now().Add(-failureKept)); err != nil {
		return out, err
	}
	if out.backups, err = s.Backups(ctx, BackupFilter{}); err != nil {
		return out, err
	}
	if out.schedules, err = s.Schedules(ctx); err != nil {
		return out, err
	}
	if out.channels, err = s.store.Channels(ctx); err != nil {
		return out, err
	}
	all, err := s.store.Entrypoints(ctx)
	if err != nil {
		return out, err
	}
	if out.entrypoints, err = s.describeEntrypoints(ctx, v, all); err != nil {
		return out, err
	}
	if out.subdomains, err = s.Subdomains(ctx); err != nil {
		return out, err
	}
	access, err := s.Interface(ctx)
	if access.Host != "" {
		out.entrypoints = append(out.entrypoints, access.judged())
	}
	return out, err
}

// judgeOperations reports what failed, until something works on the same
// instance. A person may be away when a long download ends badly.
func (w *sentinel) judgeOperations(f *findings, failed []store.Operation) {
	for _, op := range failed {
		if strings.HasPrefix(op.Error, reconcile.NotTried) {
			continue // the one that failed first says it all
		}
		key := alertSubject(OperationAlert, op.Instance)
		f.found[key] = AlertData{
			Kind: OperationAlert, Instance: op.Instance, Type: op.Kind, Action: op.Action, Operation: op.ID, Error: op.Error,
		}
		f.since[key] = op.FinishedAt
	}
}

// judgeBackups reports what has no good backup since the last failure, the backups that
// are damaged, and the schedules that cannot run.
func judgeBackups(f *findings, other facts) {
	judged, saved := map[string]bool{}, map[string]bool{}
	for _, b := range other.backups {
		if !b.Done() || b.Reason == store.SafetyBackup {
			continue // the restore itself tells what went wrong
		}
		data := AlertData{Kind: BackupAlert, Instance: b.Instance, Type: b.Kind, Schedule: b.Schedule, Destination: b.Destination, Error: b.Error}
		if b.Status == store.BackupSucceeded && b.Error != "" {
			key := alertSubject(BackupAlert, b.ID)
			f.found[key], f.since[key] = data, b.VerifiedAt
			continue
		}
		place := b.Series + " " + b.DestinationID
		if judged[place] {
			continue
		}
		judged[place] = true
		if b.Status == store.BackupSucceeded {
			saved[b.Series] = true
			continue
		}
		// A good backup elsewhere is enough, unless a schedule still counts on this place.
		expected := slices.ContainsFunc(other.schedules, func(o Schedule) bool { return o.ID == b.ScheduleID && sendsTo(o.Schedule, b.DestinationID) })
		if (b.Exists || b.StateBackup()) && (expected || !saved[b.Series]) {
			key := alertSubject(BackupAlert, place)
			f.found[key], f.since[key] = data, b.FinishedAt
		}
	}
	for _, schedule := range other.schedules {
		if schedule.Failure != "" {
			f.found[alertSubject(BackupAlert, schedule.ID)] = AlertData{Kind: BackupAlert, Schedule: schedule.Name, Error: schedule.Failure}
		}
	}
}

func (w *sentinel) judgeEntrypoints(f *findings, list []Entrypoint, v view, settings AlertSettings, now time.Time) {
	alone := map[string]time.Time{}
	for _, e := range list {
		if settings.Certificate && e.Certificate != nil {
			w.judgeCertificate(f, e, now)
		}
		if !settings.Entrypoint {
			continue
		}
		key := alertSubject(EntrypointAlert, e.ID)
		data := AlertData{Kind: EntrypointAlert, Entrypoint: e.Name, Error: e.Problem}
		switch {
		case e.State == Closed:
			f.found[key] = data
		case e.State == Serving:
		case v.deliberate(e):
		case v.settling(e):
			if a, open := w.open[key]; open {
				f.found[key] = a.AlertData
			} else if since, known := w.alone[e.ID]; known {
				alone[e.ID] = since
			}
		default:
			since, known := w.alone[e.ID]
			if !known {
				since = now
			}
			alone[e.ID] = since
			if _, open := w.open[key]; open || now.Sub(since) >= lonely {
				f.found[key], f.since[key] = data, since
			}
		}
	}
	w.alone = alone
}

// judgeSubdomains reports what someone must look at: a provider may refuse for a
// moment, but not for long.
func judgeSubdomains(f *findings, list []Subdomain) {
	for _, d := range list {
		if d.State == SubdomainChanged || d.State == SubdomainFailed && time.Since(d.Since) > failingWait {
			key := alertSubject(SubdomainAlert, d.Host)
			f.found[key], f.since[key] = AlertData{Kind: SubdomainAlert, Host: d.Host, Error: d.Problem}, d.Since
		}
	}
}

// deliberate says whether someone stopped all that is behind an entrypoint.
func (v view) deliberate(e Entrypoint) bool {
	return !slices.ContainsFunc(v.group(e.TargetID), func(i Instance) bool { return !i.wants(instance.Stopped) })
}

// settling says whether an instance may soon answer, or cannot be judged.
func (v view) settling(e Entrypoint) bool {
	return slices.ContainsFunc(v.group(e.TargetID), func(i Instance) bool { return i.changing || i.State == instance.Unknown }) ||
		slices.ContainsFunc(e.Instances, func(i EntrypointInstance) bool { return i.Role == Starting })
}

func (w *sentinel) judgeCertificate(f *findings, e Entrypoint, now time.Time) {
	c, key := e.Certificate, alertSubject(CertificateAlert, e.ID)
	data := AlertData{
		Kind: CertificateAlert, Entrypoint: e.Name, Error: c.Failure, ExpiresAt: c.NotAfter,
		Critical: c.NotAfter.Before(now), // nobody can come in without a warning
	}
	switch {
	case c.State == CertificateFailed, c.State == CertificateExpired:
		f.found[key] = data
	case c.Auto:
		// Being asked for, or about to: VirtualFleet forgets the failures when it stops.
		if a, open := w.open[key]; open && (c.State == CertificatePending || c.due) {
			f.found[key] = a.AlertData
		}
	case !c.NotAfter.IsZero() && c.NotAfter.Sub(now) < expiresSoon:
		f.found[key] = data
	}
}
