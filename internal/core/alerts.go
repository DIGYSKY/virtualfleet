package core

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	// criticalPercent brings back an alert on a storage that was seen.
	criticalPercent = 95
	// A threshold is crossed back a little lower, or an alert would come and go.
	margin = 1

	// An instance that came back by itself stays reported, unless it was seen
	// and has been quiet since.
	quietOnceSeen = time.Hour
	quietUnseen   = 7 * 24 * time.Hour

	// recentStop is how old a stop may be when VirtualFleet discovers it.
	recentStop = 24 * time.Hour
	recentOOM  = 5 * time.Minute
)

// AlertKind says what is wrong.
type AlertKind string

// The kinds of alerts.
const (
	StoppedAlert AlertKind = "stopped" // without having been asked to
	HealthAlert  AlertKind = "health"
	DriftAlert   AlertKind = "drift"
	StorageAlert AlertKind = "storage"
	MemoryAlert  AlertKind = "memory"
	// DeploymentAlert says that the last version of an app did not go online.
	DeploymentAlert AlertKind = "deployment"
	// ScriptAlert says that a script failed in a new VM.
	ScriptAlert AlertKind = "script"
	// RoutineAlert says that the last execution of a routine failed.
	RoutineAlert AlertKind = "routine"
	// RepositoryAlert says that the repository of an app cannot be read, and
	// VersionAlert that a new version waits for someone.
	RepositoryAlert AlertKind = "repository"
	VersionAlert    AlertKind = "version"
	// SuggestionAlert says that a repository asks for settings that its app does not
	// have.
	SuggestionAlert AlertKind = "suggestion"

	OperationAlert   AlertKind = "operation"   // it failed
	CertificateAlert AlertKind = "certificate" // refused, or about to expire
	EntrypointAlert  AlertKind = "entrypoint"  // nobody answers behind it
	SubdomainAlert   AlertKind = "subdomain"   // it cannot be changed, or it was changed without VirtualFleet
	FirewallAlert    AlertKind = "firewall"    // it does not protect the VMs that ask for it
	// BackupAlert says that the last backup of something failed, that one is damaged,
	// or that a schedule cannot run.
	BackupAlert AlertKind = "backup"
	// ChannelAlert says that the notifications no longer go through one.
	ChannelAlert AlertKind = "channel"
	// ConnectionsAlert says that a PostgreSQL of the catalog has almost all the
	// connections that it accepts.
	ConnectionsAlert AlertKind = "connections"
	// ImageAlert says that containers do not run the latest version of their
	// images. There is one for all of them.
	ImageAlert AlertKind = "image"
	// ApprovalAlert says that an AI agent asks for something, and waits for a person.
	ApprovalAlert AlertKind = "approval"
	// SecurityAlert says that the node is exposed to something serious. There is one for
	// all that should be corrected.
	SecurityAlert AlertKind = "security"
)

// StopReason says why an instance stopped, when it is known.
type StopReason string

// The reasons of a stop.
const (
	OutOfMemory StopReason = "out_of_memory"
	ExitError   StopReason = "error"
	Crash       StopReason = "crash"
)

// Alert is something the user should look at. It ends by itself.
type Alert struct {
	ID     string
	Since  time.Time
	SeenAt time.Time // zero until the user has seen it
	AlertData
}

// AlertData tells an alert. Only what suits its kind is set.
type AlertData struct {
	Kind     AlertKind     `json:"kind"`
	Instance string        `json:"instance,omitempty"`
	Type     instance.Kind `json:"type,omitempty"`
	Storage  string        `json:"storage,omitempty"`

	Reason    StopReason `json:"reason,omitempty"`
	ExitCode  int        `json:"exit_code,omitempty"`
	Restarted bool       `json:"restarted,omitempty"` // it came back by itself
	LastAt    time.Time  `json:"last_at,omitzero"`    // of the last stop

	Drift string `json:"drift,omitempty"`

	App        string          `json:"app,omitempty"`
	Script     string          `json:"script,omitempty"`
	Routine    string          `json:"routine,omitempty"`
	Execution  int             `json:"execution,omitempty"` // its number
	Release    int             `json:"release,omitempty"`
	Entrypoint string          `json:"entrypoint,omitempty"`
	Host       string          `json:"host,omitempty"`      // of a subdomain
	Action     instance.Action `json:"action,omitempty"`    // that failed
	Operation  string          `json:"operation,omitempty"` // its ID
	Schedule   string          `json:"schedule,omitempty"`  // of a backup
	// Destination is where the backup was going.
	Destination string `json:"destination,omitempty"`
	// Export says that the backup is good, but not the export before it.
	Export bool `json:"export,omitempty"`
	// Trial says that a copy made of the backup does not start.
	Trial bool `json:"trial,omitempty"`

	Channel   string    `json:"channel,omitempty"`   // of notifications
	Error     string    `json:"error,omitempty"`     // what went wrong, in English
	ExpiresAt time.Time `json:"expires_at,omitzero"` // of a certificate

	// The images that have a newer version, and the containers that would take
	// it, separated by commas.
	Images     string `json:"images,omitempty"`
	Containers string `json:"containers,omitempty"`

	// Points are the serious ones of the security of the node, each with its kind then what
	// it is about, separated by commas.
	Points string `json:"points,omitempty"`

	// Suggested names what a repository asks for.
	Suggested string `json:"suggested,omitempty"`

	Percent   int  `json:"percent,omitempty"`
	Threshold int  `json:"threshold,omitempty"`
	Critical  bool `json:"critical,omitempty"`

	// The connections of a database, and whether something shares them.
	Used   int  `json:"used,omitempty"`
	Limit  int  `json:"limit,omitempty"`
	Pooled bool `json:"pooled,omitempty"`

	// What an AI agent asks for.
	Agent    string `json:"agent,omitempty"`
	Approval string `json:"approval,omitempty"` // its ID
	Request  string `json:"request,omitempty"`  // the operation of the API
	Target   string `json:"target,omitempty"`
}

// sentinel compares each reading with what is expected.
type sentinel struct {
	store store.Store
	hub   *hub
	log   *slog.Logger
	told  chan struct{} // something waits to be sent
	// happened starts the routines that wait for an alert. It must not come back here.
	happened func(context.Context, happening)

	// Only used by check, from one reading to the next.
	running  map[string]bool      // subjects
	restarts map[string]int       // by engine ID
	over     time.Time            // since when the memory of the node is above its threshold
	alone    map[string]time.Time // since when an entrypoint has no instance, by ID

	mu   sync.Mutex
	open map[string]*Alert // nil until read from the state
}

func newSentinel(s store.Store, h *hub, told chan struct{}, log *slog.Logger) *sentinel {
	return &sentinel{store: s, hub: h, log: log, told: told, running: map[string]bool{}, restarts: map[string]int{}}
}

// load must be called with the lock held.
func (w *sentinel) load(ctx context.Context) error {
	if w.open != nil {
		return nil
	}
	list, err := w.store.Alerts(ctx)
	if err != nil {
		return err
	}
	open := map[string]*Alert{}
	for _, a := range list {
		alert := &Alert{ID: a.ID, Since: a.Since, SeenAt: a.SeenAt}
		if err := json.Unmarshal(a.Data, &alert.AlertData); err != nil {
			return err
		}
		open[a.Subject] = alert
	}
	w.open = open
	return nil
}

func (w *sentinel) save(ctx context.Context, subject string, a *Alert, told ...store.Notice) {
	data, err := json.Marshal(a.AlertData)
	if err == nil {
		err = w.store.PutAlert(ctx, store.Alert{Subject: subject, ID: a.ID, Data: data, Since: a.Since, SeenAt: a.SeenAt}, told...)
	}
	if err != nil && ctx.Err() == nil {
		w.log.Error("cannot record an alert", "alert", subject, "error", err)
	}
	if err == nil && len(told) > 0 {
		signal(w.told)
	}
}

func (w *sentinel) publish(action string, a *Alert) {
	w.hub.publish(Event{Time: time.Now().UTC(), Kind: AlertEvent, Action: action, Instance: a.Instance, Type: a.Type, Entrypoint: a.Entrypoint})
}

// findings is what one reading says.
type findings struct {
	found map[string]AlertData
	since map[string]time.Time // when it is not now
	// unsure holds the instances that cannot be judged now: their alerts stay
	// as they are.
	unsure map[string]bool
}

func alertSubject(kind AlertKind, what string) string { return string(kind) + " " + what }

func (w *sentinel) check(ctx context.Context, v view, r agent.Reading, other facts, settings AlertSettings) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.load(ctx); err != nil {
		if ctx.Err() == nil {
			w.log.Error("cannot read the alerts", "error", err)
		}
		return
	}
	now := time.Now().UTC()
	f := findings{found: map[string]AlertData{}, since: map[string]time.Time{}, unsure: map[string]bool{}}
	if settings.Operation {
		w.judgeOperations(&f, other.failed)
	}
	running, restarts := map[string]bool{}, map[string]int{}
	for _, i := range v.instances {
		name := subject(i.Kind, i.ID, i.Name)
		w.judge(&f, i, name, settings, now)
		// What an engine that is down had running is still worth knowing.
		running[name] = i.State == instance.Running || i.State == instance.Unknown && w.running[name]
		if i.EngineID != "" {
			restarts[i.Parent+i.EngineID] = i.Restarts // the copy of a VM has the same containers
		}
	}
	w.running, w.restarts = running, restarts
	w.judgeStorage(&f, r.Storage, settings.StoragePercent)
	w.judgeMemory(&f, r.Node, settings, now)
	if err := errors.Join(w.judgeReleases(ctx, &f, v), w.judgeScripts(ctx, &f, v), w.judgeRoutines(ctx, &f)); err != nil {
		if ctx.Err() == nil {
			w.log.Error("cannot read the releases and the scripts", "error", err)
		}
		return
	}
	judgeSubdomains(&f, other.subdomains)
	if other.unguarded != "" {
		f.found[alertSubject(FirewallAlert, "node")] = AlertData{Kind: FirewallAlert, Error: other.unguarded}
	}
	if settings.Backup {
		judgeBackups(&f, other, v)
		judgeTrials(&f, other, v)
	}
	judgeChannels(&f, other.channels)
	judgeApprovals(&f, other.approvals)
	w.judgeConnections(&f, other.databases, settings.ConnectionsPercent)
	if settings.Image {
		judgeImages(&f, other.images, other.imagesKnown)
	}
	if settings.Security {
		judgeSecurity(&f, other.points, other.pointsKnown)
	}
	w.judgeEntrypoints(&f, other.entrypoints, v, settings, now)

	for key, data := range f.found {
		w.record(ctx, key, data, cmp.Or(f.since[key], now))
	}
	for key, a := range w.open {
		if _, ok := f.found[key]; ok {
			continue
		}
		_, what, _ := strings.Cut(key, " ")
		_, down := v.failures[instance.EngineOf(a.Type)]
		if f.unsure[what] || a.Type != "" && down || v.silent(a.Instance, a.Type) {
			continue
		}
		if a.Kind == StorageAlert && len(v.failures) > 0 && !slices.ContainsFunc(r.Storage, func(s instance.Storage) bool { return s.Name == what }) {
			continue // it belongs to an engine that does not answer
		}
		told := w.notices(ctx, a, true)
		if err := w.store.DeleteAlert(ctx, key, told...); err != nil {
			if ctx.Err() == nil {
				w.log.Error("cannot end an alert", "alert", key, "error", err)
			}
			continue
		}
		if len(told) > 0 {
			signal(w.told)
		}
		delete(w.open, key)
		w.publish("closed", a)
		w.happened(ctx, ofAlert(store.AlertEnded, a.AlertData))
	}
}

// record opens an alert, or updates the one that is open.
func (w *sentinel) record(ctx context.Context, key string, data AlertData, since time.Time) {
	a, known := w.open[key]
	if !known {
		a = &Alert{ID: uuid.NewV4().String()[:8], Since: since, AlertData: data}
		w.open[key] = a
		w.save(ctx, key, a, w.notices(ctx, a, false)...)
		w.publish("opened", a)
		w.happened(ctx, ofAlert(store.AlertOpened, a.AlertData))
		return
	}
	before := a.AlertData
	a.AlertData = data
	before.Percent, before.Threshold, before.Used = data.Percent, data.Threshold, data.Used
	if before == data { // a measure alone is not worth a write
		return
	}
	news := data.Drift != before.Drift || data.Release != before.Release || data.Critical && !before.Critical ||
		data.Operation != before.Operation || data.Suggested != before.Suggested || anyNew(before.Images, data.Images) ||
		anyNew(before.Points, data.Points)
	if news {
		a.SeenAt = time.Time{} // this is not what the user has seen
	}
	if data.Operation != before.Operation {
		a.Since = since
	}
	var told []store.Notice
	if news {
		told = w.notices(ctx, a, false)
	}
	w.save(ctx, key, a, told...)
	w.publish("changed", a)
}

func (w *sentinel) judge(f *findings, i Instance, name string, settings AlertSettings, now time.Time) {
	if i.Parent != "" && i.parentOff {
		return // what runs inside a stopped instance is stopped too
	}
	if i.changing || i.State == instance.Unknown {
		f.unsure[name] = true
		return
	}
	about := AlertData{Instance: i.Name, Type: i.Kind}
	failure := alertSubject(OperationAlert, i.Name)
	op, failed := f.found[failure]
	failed = failed && i.record != nil
	if failed && op.Action == instance.Start && i.State == instance.Running {
		delete(f.found, failure) // it started in another way
		failed = false
	}
	// It does not run because it could not start: one alert is enough.
	starting := failed && (op.Action == instance.Start || op.Action == instance.Restart) &&
		(i.LastExit == nil || !i.LastExit.At.After(f.since[failure]))
	if settings.Stopped && !starting {
		about := about
		about.Kind = StoppedAlert
		key := alertSubject(StoppedAlert, name)
		if data, ok := w.stop(i, name, about, w.open[key], now); ok {
			f.found[key] = data
			f.since[key] = data.LastAt
		}
	}
	if settings.Health {
		switch i.Health {
		case instance.Unhealthy:
			about := about
			about.Kind = HealthAlert
			f.found[alertSubject(HealthAlert, name)] = about
		case instance.Starting:
			if a, ok := w.open[alertSubject(HealthAlert, name)]; ok {
				f.found[alertSubject(HealthAlert, name)] = a.AlertData
			}
		}
	}
	_, stopped := f.found[alertSubject(StoppedAlert, name)]
	if failed && !reconcile.SettingsDrift(*i.record, i.observed) {
		stopped = true // what failed already says why it does not run
	}
	if settings.Drift && i.Drift != "" && !stopped {
		about.Kind, about.Drift = DriftAlert, i.Drift
		f.found[alertSubject(DriftAlert, name)] = about
	}
}

// stop says whether an instance stopped although nobody asked for it.
func (w *sentinel) stop(i Instance, name string, data AlertData, open *Alert, now time.Time) (AlertData, bool) {
	data.Reason, data.ExitCode = w.reason(i, now)
	data.LastAt = now
	if i.LastExit != nil {
		data.LastAt = i.LastExit.At.UTC().Truncate(time.Millisecond) // the precision of the state
	}
	if i.State == instance.Stopped || i.State == instance.Failed {
		switch {
		case !w.unexpected(i, name, data, open != nil, now):
			return data, false
		case open != nil && i.LastExit == nil:
			data.LastAt = open.LastAt
		}
		return data, true
	}
	if i.State != instance.Running && i.State != instance.Restarting {
		return data, false
	}
	before, known := w.restarts[i.Parent+i.EngineID]
	again := known && i.Restarts > before
	if again || i.State == instance.Restarting && (open == nil || !open.Restarted) {
		data.Restarted = true
		if data.Reason == "" && open != nil { // it is already running again: nothing says why
			data.Reason, data.ExitCode = open.Reason, open.ExitCode
		}
		return data, true
	}
	if open == nil || !open.Restarted {
		return data, false
	}
	quiet := now.Sub(open.LastAt)
	if quiet > quietUnseen || !open.SeenAt.IsZero() && quiet > quietOnceSeen {
		return data, false
	}
	open.Instance = i.Name
	return open.AlertData, true
}

// unexpected judges an instance that does not run.
func (w *sentinel) unexpected(i Instance, name string, data AlertData, open bool, now time.Time) bool {
	if i.record != nil {
		if !i.wants(instance.Running) {
			return false
		}
		if i.LastExit == nil && !i.Crashed && !w.running[name] && !open {
			return false // as far as VirtualFleet knows, it never ran: this is a drift
		}
		// Without a restart policy, a container may end once its work is done.
		oneShot := i.record.Spec.Restart == "no" || i.record.Spec.Restart == "on-failure"
		return !oneShot || data.Reason != ""
	}
	// Nobody told VirtualFleet what is wanted from the others: only a failure counts,
	// and not one that is older than what it knows.
	seen := open || w.running[name] || i.LastExit != nil && now.Sub(i.LastExit.At) < recentStop
	return seen && (data.Reason != "" || i.State == instance.Failed)
}

// reason tells why an instance has stopped, as far as the engine knows.
func (w *sentinel) reason(i Instance, now time.Time) (StopReason, int) {
	if i.Crashed {
		return Crash, 0
	}
	if e := i.LastExit; e != nil {
		switch {
		case e.OutOfMemory:
			return OutOfMemory, e.Code
		case e.Code == 0:
			return "", 0
		case i.record == nil && slices.Contains([]int{130, 137, 143}, e.Code):
			return "", 0 // ended by a signal: someone stopped it
		default:
			return ExitError, e.Code
		}
	}
	for _, e := range w.hub.latest(i.Kind, i.Name, latestShown) {
		if e.Action == "oom" && now.Sub(e.Time) < recentOOM {
			return OutOfMemory, 0
		}
	}
	return "", 0
}

func (w *sentinel) judgeStorage(f *findings, list []instance.Storage, threshold int) {
	for _, s := range list {
		if s.Capacity <= 0 {
			continue
		}
		key := alertSubject(StorageAlert, s.Name)
		_, open := w.open[key]
		percent := float64(s.Used) * 100 / float64(s.Capacity)
		if above(percent, threshold, open) {
			f.found[key] = AlertData{
				Kind: StorageAlert, Storage: s.Name, Percent: int(percent), Threshold: threshold,
				Critical: percent >= criticalPercent && threshold < criticalPercent,
			}
		}
	}
}

func (w *sentinel) judgeMemory(f *findings, n *instance.NodeLoad, settings AlertSettings, now time.Time) {
	if n == nil || n.MemoryTotal <= 0 {
		return
	}
	key := alertSubject(MemoryAlert, nodeSubject)
	_, open := w.open[key]
	percent := float64(n.Memory) * 100 / float64(n.MemoryTotal)
	if !above(percent, settings.MemoryPercent, open) {
		w.over = time.Time{}
		return
	}
	if w.over.IsZero() {
		w.over = now
	}
	if open || now.Sub(w.over) >= time.Duration(settings.MemoryMinutes)*time.Minute {
		f.found[key] = AlertData{Kind: MemoryAlert, Percent: int(percent), Threshold: settings.MemoryPercent}
		f.since[key] = w.over
	}
}

// judgeScripts reports the scripts that failed, until they succeed or their VM is gone.
func (w *sentinel) judgeScripts(ctx context.Context, f *findings, v view) error {
	runs, err := w.store.Runs(ctx, "")
	if err != nil {
		return err
	}
	for _, r := range runs {
		n := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID != "" && i.ID == r.InstanceID })
		if r.Status != store.RunFailed || n < 0 {
			continue
		}
		key := alertSubject(ScriptAlert, r.ID)
		f.found[key] = AlertData{Kind: ScriptAlert, Instance: v.instances[n].Name, Type: v.instances[n].Kind, Script: r.Script}
		f.since[key] = r.FinishedAt
	}
	return nil
}

// judgeRoutines reports the routines whose last execution failed, until one succeeds.
func (w *sentinel) judgeRoutines(ctx context.Context, f *findings) error {
	list, err := w.store.Routines(ctx)
	if err != nil || len(list) == 0 {
		return err
	}
	executions, err := w.store.Executions(ctx, "")
	if err != nil {
		return err
	}
	for _, r := range list {
		n := slices.IndexFunc(executions, func(e store.Execution) bool { // newest first
			return e.RoutineID == r.ID && (e.Status == store.RunSucceeded || e.Status == store.RunFailed)
		})
		if n < 0 || executions[n].Status != store.RunFailed {
			continue
		}
		key := alertSubject(RoutineAlert, r.ID)
		f.found[key] = AlertData{Kind: RoutineAlert, Routine: r.Name, Execution: executions[n].Number, Error: executions[n].Error}
		f.since[key] = executions[n].FinishedAt
	}
	return nil
}

// judgeReleases reports the apps whose last version failed. While another one is
// on its way, nothing changes.
func (w *sentinel) judgeReleases(ctx context.Context, f *findings, v view) error {
	apps, err := w.store.Apps(ctx)
	if err != nil || len(apps) == 0 {
		return err
	}
	releases, err := w.store.CurrentReleases(ctx)
	if err != nil {
		return err
	}
	watches, err := w.store.Watches(ctx)
	if err != nil {
		return err
	}
	for _, a := range apps {
		if a.Config.Preview != nil || a.Config.Serves != nil { // its author sees it on the page of the app
			continue
		}
		var last store.Release
		for _, r := range releases {
			if r.AppID == a.ID && r.Number > last.Number {
				last = r
			}
		}
		key := alertSubject(DeploymentAlert, a.ID)
		switch open := w.open[key]; {
		case last.Status == store.ReleaseFailed:
			f.found[key] = AlertData{Kind: DeploymentAlert, App: a.Name, Release: last.Number}
			f.since[key] = last.FinishedAt
		case !last.Status.Done() && last.Number > 0 && open != nil:
			f.found[key] = open.AlertData
		}
		spec := a.Config.Spec
		if i := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID != "" && i.ID == a.InstanceID && i.record != nil }); i >= 0 {
			spec = v.instances[i].record.Spec
		}
		var asked []string
		for _, one := range suggestions(a.Name, a.Config, spec) {
			asked = append(asked, one.String())
		}
		if len(asked) > 0 {
			f.found[alertSubject(SuggestionAlert, a.ID)] = AlertData{Kind: SuggestionAlert, App: a.Name, Suggested: strings.Join(asked, ", ")}
		}
		watch := watches[a.ID]
		if a.Config.Manual() || watch.Paused {
			continue
		}
		if !watch.Failing.IsZero() && time.Since(watch.Failing) > failingWait {
			key := alertSubject(RepositoryAlert, a.ID)
			f.found[key], f.since[key] = AlertData{Kind: RepositoryAlert, App: a.Name}, watch.Failing
		}
		if watch.Offer != nil {
			f.found[alertSubject(VersionAlert, a.ID)] = AlertData{Kind: VersionAlert, App: a.Name}
		}
	}
	return nil
}

func above(percent float64, threshold int, open bool) bool {
	if open {
		return percent > float64(threshold-margin)
	}
	return percent > float64(threshold)
}

// Alerts lists what the user should look at: what was not seen first, then the
// most recent.
func (s *Service) Alerts(ctx context.Context) ([]Alert, error) {
	select {
	case <-s.monitor.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	w := s.sentinel
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.load(ctx); err != nil {
		return nil, err
	}
	out := make([]Alert, 0, len(w.open))
	for _, a := range w.open {
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b Alert) int {
		if a.SeenAt.IsZero() != b.SeenAt.IsZero() {
			if a.SeenAt.IsZero() {
				return -1
			}
			return 1
		}
		return cmp.Or(b.Since.Compare(a.Since), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// MarkAlert hides an alert that the user knows about, or shows it again.
func (s *Service) MarkAlert(ctx context.Context, id string, seen bool) (Alert, error) {
	w := s.sentinel
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.load(ctx); err != nil {
		return Alert{}, err
	}
	for key, a := range w.open {
		if a.ID != id {
			continue
		}
		if seen == a.SeenAt.IsZero() {
			before := a.SeenAt
			a.SeenAt = time.Time{}
			if seen {
				a.SeenAt = time.Now().UTC().Truncate(time.Millisecond)
			}
			data, err := json.Marshal(a.AlertData)
			if err == nil {
				err = w.store.PutAlert(ctx, store.Alert{Subject: key, ID: a.ID, Data: data, Since: a.Since, SeenAt: a.SeenAt})
			}
			if err != nil {
				a.SeenAt = before
				return Alert{}, err
			}
			w.publish("changed", a)
		}
		return *a, nil
	}
	return Alert{}, instance.Errorf(instance.CodeNotFound, "no alert %q: it may have ended", id)
}
