package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// A routine is a script that runs at fixed times, when something happens or when
// someone asks (ADR-0051).

const (
	minutesADay    = 24 * 60
	routineCheck   = 15 * time.Second
	routinesAtOnce = 4
	// A routine that comes later than this does not run: what is right at night may
	// not be in the morning.
	routineGrace   = 10 * time.Minute
	executionsKept = 100 // of each routine
	minEvery       = 5
	maxRoutineTime = minutesADay
	usualTimeout   = 60
	usualImage     = "debian:stable-slim"
	// What a routine does may start it again. This keeps a loop slow, and visible.
	maxByEvents = 12
	eventWindow = time.Hour

	doorsDir     = "routines" // in StateDir
	maxImageName = 500
)

// Routine is a routine, with what became of it.
type Routine struct {
	store.Routine

	Inputs []recipe.Input
	NextAt time.Time        // zero when nothing is planned
	Last   *store.Execution // nil until the first one
	// Instance is the name of the one that runs the script. Gone says that it no longer
	// exists.
	Instance string
	Gone     bool
}

// RoutineRequest describes a routine.
type RoutineRequest struct {
	Name        string
	Description string
	Body        string
	// Values are for what the script asks for. A secret that is absent keeps its value.
	Values map[string]string
	// Instance is the one that runs the script. Without it, the script gets a container
	// for itself.
	Instance string
	Config   store.RoutineConfig
}

// execute runs the script of a routine, and gives every line that it prints. When the
// server has restarted, it gets the same execution again, and is told so.
type execute func(ctx context.Context, r store.Routine, e store.Execution, again bool, say func(string)) error

// routines runs the routines whose time has come. The state is its queue.
type routines struct {
	service *Service
	log     *slog.Logger
	work    chan struct{}
	execute execute // replaced by the tests
	swept   bool    // nothing is left of the executions that ended

	// changing is held while the routines change, or while their executions begin.
	changing sync.Mutex

	mu    sync.Mutex
	going map[string]context.CancelCauseFunc // by ID of the execution
}

func newRoutines(s *Service, log *slog.Logger) *routines {
	m := &routines{service: s, log: log, work: make(chan struct{}, 1), going: map[string]context.CancelCauseFunc{}}
	m.execute = m.onNode
	return m
}

func (m *routines) run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for ctx.Err() == nil {
		if m.service.Updating(ctx) {
			waitFor(ctx, m.work, routineCheck)
			continue
		}
		err := errors.Join(m.plan(ctx, time.Now()), m.begin(ctx, &wg), m.service.store.TrimExecutions(ctx, executionsKept))
		if !m.swept {
			m.swept = m.sweep(ctx) == nil // an engine may be away
		}
		if err != nil && ctx.Err() == nil {
			m.log.Error("cannot look after the routines", "error", err)
		}
		waitFor(ctx, m.work, routineCheck)
	}
}

// plan records the executions whose time has come.
func (m *routines) plan(ctx context.Context, now time.Time) error {
	m.changing.Lock()
	defer m.changing.Unlock()
	list, err := m.service.store.Routines(ctx)
	if err != nil {
		return err
	}
	for _, r := range list {
		if r.Config.Paused || r.Config.At == nil {
			continue
		}
		due := timeAround(*r.Config.At, now, -1)
		if due.IsZero() || !due.After(r.LastDueAt) || !due.After(r.Config.Since) {
			continue
		}
		e := newExecution(r.ID, store.OnSchedule, now)
		if now.Sub(due) > routineGrace {
			e.Status, e.FinishedAt = store.RunMissed, e.CreatedAt
		}
		if err := m.add(ctx, r, &e, due); err != nil {
			return err
		}
	}
	return nil
}

func newExecution(routine string, cause store.ExecutionCause, now time.Time) store.Execution {
	return store.Execution{
		ID: uuid.NewV7().String(), RoutineID: routine, Cause: cause, Status: store.RunWaiting, CreatedAt: now.UTC().Truncate(time.Millisecond),
	}
}

// add records an execution. A routine never runs twice at once: at a fixed time, the
// one that comes while another goes on is skipped. The caller holds changing.
func (m *routines) add(ctx context.Context, r store.Routine, e *store.Execution, due time.Time) error {
	known, err := m.service.store.Executions(ctx, r.ID)
	if err != nil {
		return err
	}
	going := slices.ContainsFunc(known, func(o store.Execution) bool { return !o.Status.Done() })
	recent := 0
	for _, o := range known {
		if o.Cause == store.OnEvent && o.Status != store.RunSkipped && e.CreatedAt.Sub(o.CreatedAt) < eventWindow {
			recent++
		}
	}
	switch {
	case e.Status != store.RunWaiting:
	case e.Cause == store.OnEvent && recent >= maxByEvents:
		e.Status, e.FinishedAt = store.RunSkipped, e.CreatedAt
		e.Error = fmt.Sprintf("events started it %d times in an hour: it may start itself", maxByEvents)
	case e.Cause == store.OnEvent: // each event counts: it waits for its turn
	case going:
		if e.Cause == store.OnDemand {
			return instance.Errorf(instance.CodeBusy, "the routine %s is already running", r.Name)
		}
		e.Status, e.FinishedAt = store.RunSkipped, e.CreatedAt
	}
	if *e, err = m.service.store.AddExecution(ctx, *e, due); err != nil {
		return err
	}
	m.publish(r.Name, string(e.Status))
	return nil
}

// begin starts what waits, oldest first, and what a restart of the server left.
func (m *routines) begin(ctx context.Context, wg *sync.WaitGroup) error {
	m.changing.Lock()
	defer m.changing.Unlock()
	list, err := m.service.store.Routines(ctx)
	if err != nil {
		return err
	}
	open, err := m.service.store.Executions(ctx, "")
	if err != nil {
		return err
	}
	open = slices.DeleteFunc(open, func(e store.Execution) bool { return e.Status.Done() })
	slices.SortFunc(open, func(a, b store.Execution) int {
		return cmp.Or(cmp.Compare(a.Status, b.Status), a.CreatedAt.Compare(b.CreatedAt)) // "running" comes before "waiting"
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	busy := map[string]bool{} // by ID of the routine
	for _, e := range open {
		if m.going[e.ID] != nil {
			busy[e.RoutineID] = true
		}
	}
	for _, e := range open {
		n := slices.IndexFunc(list, func(r store.Routine) bool { return r.ID == e.RoutineID })
		if busy[e.RoutineID] || n < 0 {
			continue
		}
		if len(m.going) == routinesAtOnce {
			return nil
		}
		busy[e.RoutineID] = true
		attempt, cancel := context.WithCancelCause(ctx)
		m.going[e.ID] = cancel
		wg.Go(func() {
			if err := m.carryOut(attempt, list[n], e); err != nil && ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) { // deleted meanwhile
				m.log.Error("cannot record a routine", "routine", list[n].Name, "error", err)
			}
			cancel(nil)
			m.mu.Lock()
			delete(m.going, e.ID)
			m.mu.Unlock()
			signal(m.work) // another one may wait for the room
		})
	}
	return nil
}

func (m *routines) carryOut(ctx context.Context, r store.Routine, e store.Execution) error {
	s := m.service
	out, err := s.openLog(e.ID)
	if err != nil {
		return err
	}
	defer out.close()
	again := e.Status == store.RunRunning
	if again {
		out.say("=> the server has restarted: here is what the script printed, from its start")
	} else {
		e.Status, e.StartedAt = store.RunRunning, time.Now().UTC().Truncate(time.Millisecond)
		if err := s.store.UpdateExecution(ctx, e); err != nil {
			return err
		}
		m.publish(r.Name, string(e.Status))
	}
	limit := time.Duration(r.Config.Timeout) * time.Minute
	working, cancel := context.WithDeadlineCause(ctx, e.StartedAt.Add(limit), instance.Errorf(instance.CodeInternal, "the script takes more than %s", limit))
	defer cancel()
	err = m.execute(working, r, e, again, out.say)
	cause := context.Cause(ctx)
	if cause != nil && !errors.Is(cause, errCancelled) {
		return cause // it goes on at the next start
	}
	e.FinishedAt = time.Now().UTC().Truncate(time.Millisecond)
	switch {
	case err == nil:
		e.Status = store.RunSucceeded
		out.say("=> done")
	case cause != nil:
		e.Status = store.RunCanceled
		out.say("=> cancelled")
	default:
		if late := context.Cause(working); late != nil {
			err = late
		}
		e.Status, e.Error = store.RunFailed, describe(err)
		out.say("ERROR: " + e.Error)
	}
	if err := s.store.UpdateExecution(context.WithoutCancel(ctx), e); err != nil {
		return err
	}
	m.clear(context.WithoutCancel(ctx), r, e)
	m.publish(r.Name, string(e.Status))
	s.monitor.wake()
	return nil
}

// order is what the agent needs to know of an execution.
func (m *routines) order(ctx context.Context, r store.Routine, e store.Execution) (agent.ExecuteOrder, error) {
	o := agent.ExecuteOrder{
		ID: e.ID, Script: r.Work.Body, Secrets: r.Work.Secrets, Image: r.Config.Image, Timeout: time.Duration(r.Config.Timeout) * time.Minute,
		Env: map[string]string{"VF_ROUTINE": r.Name, "VF_CAUSE": string(e.Cause)},
	}
	maps.Copy(o.Env, e.Details)
	maps.Copy(o.Env, r.Work.Values) // whoever wrote the script chose these names
	if r.Config.InstanceID == "" {
		return o, nil
	}
	var err error
	o.In, err = m.service.store.Managed(ctx, r.Config.InstanceID)
	if errors.Is(err, store.ErrNotFound) {
		err = instance.Errorf(instance.CodeInvalid, "the instance that ran this routine no longer exists: choose another one")
	}
	return o, err
}

// onNode runs a script where its routine says.
func (m *routines) onNode(ctx context.Context, r store.Routine, e store.Execution, again bool, say func(string)) error {
	o, err := m.order(ctx, r, e)
	if err != nil {
		return err
	}
	o.Again = again
	if r.Config.Role != "" {
		door, err := m.open(r, e)
		if err != nil {
			return err
		}
		defer func() { _ = door.Close() }()
		o.Door = m.doorOf(e.ID)
	}
	for end := time.Now().Add(engineWait); ; { // after a reboot, the engines may come later
		silent := true
		err := m.service.agent.Execute(ctx, o, func(line string) {
			silent = silent && strings.HasPrefix(line, "=> ")
			say(line)
		})
		if !silent || instance.CodeOf(err) != instance.CodeUnavailable || time.Now().After(end) {
			return err
		}
		waitFor(ctx, nil, time.Second)
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

func (m *routines) doorOf(execution string) string {
	return filepath.Join(m.service.StateDir, doorsDir, execution)
}

// open lets the script of an execution reach the API, with the role of its routine.
func (m *routines) open(r store.Routine, e store.Execution) (io.Closer, error) {
	if m.service.OpenDoor == nil {
		return nil, instance.Errorf(instance.CodeUnavailable, "this server does not let the routines reach it")
	}
	directory := m.doorOf(e.ID)
	if err := os.MkdirAll(filepath.Dir(directory), 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	// Any account of the container may use the socket. On the node, the directory above
	// keeps the others out.
	if err := os.Chmod(directory, 0o755); err != nil { //nolint:gosec // see above
		return nil, err
	}
	return m.service.OpenDoor(directory, access.Actor{Kind: access.Routine, Name: r.Name, Role: r.Config.Role})
}

// clear removes what an execution leaves. What cannot go now goes later.
func (m *routines) clear(ctx context.Context, r store.Routine, e store.Execution) {
	err := os.RemoveAll(m.doorOf(e.ID))
	if r.Config.InstanceID == "" || e.Status != store.RunSucceeded {
		o, failure := m.order(ctx, r, e)
		if failure == nil {
			failure = m.service.agent.Abandon(ctx, o)
		}
		if r.Config.InstanceID == "" {
			err = errors.Join(err, failure)
		} else if failure != nil {
			m.log.Warn("cannot make sure that a script has stopped", "routine", r.Name, "error", failure)
		}
	}
	if err != nil {
		m.log.Warn("a routine left something behind", "routine", r.Name, "error", err)
	}
}

// sweep removes the containers and the sockets of the executions that ended.
func (m *routines) sweep(ctx context.Context) error {
	there, failure := m.service.agent.Executing(ctx) // before the executions: a new one has its row first
	entries, err := os.ReadDir(filepath.Join(m.service.StateDir, doorsDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		there = append(there, entry.Name())
	}
	executions, err := m.service.store.Executions(ctx, "")
	if err != nil {
		return err
	}
	for _, id := range there {
		if slices.ContainsFunc(executions, func(e store.Execution) bool { return e.ID == id && !e.Status.Done() }) {
			continue
		}
		failure = errors.Join(failure, os.RemoveAll(m.doorOf(id)), m.service.agent.Abandon(ctx, agent.ExecuteOrder{ID: id}))
	}
	return failure
}

func (m *routines) publish(routine, action string) {
	m.service.hub.publish(Event{Time: time.Now().UTC(), Kind: RoutineEvent, Action: action, Routine: routine})
}

// Routines lists the routines.
func (s *Service) Routines(ctx context.Context) ([]Routine, error) {
	list, err := s.store.Routines(ctx)
	if err != nil {
		return nil, err
	}
	executions, err := s.store.Executions(ctx, "")
	if err != nil {
		return nil, err
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]Routine, 0, len(list))
	for _, r := range list {
		one := Routine{Routine: r}
		if one.Inputs, err = recipe.Inputs(r.Work.Body); err != nil {
			return nil, of(r.Name, err)
		}
		if r.Config.At != nil && !r.Config.Paused {
			one.NextAt = timeAround(*r.Config.At, now, 1)
		}
		if n := slices.IndexFunc(executions, func(e store.Execution) bool { return e.RoutineID == r.ID }); n >= 0 {
			one.Last = &executions[n]
		}
		if id := r.Config.InstanceID; id != "" {
			n := slices.IndexFunc(instances, func(i store.Instance) bool { return i.ID == id })
			if one.Gone = n < 0; !one.Gone {
				one.Instance = instances[n].Name
			}
		}
		out = append(out, one)
	}
	return out, nil
}

// Routine returns one routine.
func (s *Service) Routine(ctx context.Context, name string) (Routine, error) {
	list, err := s.Routines(ctx)
	if err != nil {
		return Routine{}, err
	}
	n := slices.IndexFunc(list, func(r Routine) bool { return r.Name == name })
	if n < 0 {
		return Routine{}, instance.Errorf(instance.CodeNotFound, "there is no routine named %q", name)
	}
	return list[n], nil
}

// PutRoutine adds a routine, or replaces the one of the same name. An execution under
// way does not change.
func (s *Service) PutRoutine(ctx context.Context, req RoutineRequest) (Routine, error) {
	if err := checkName("routine", req.Name); err != nil {
		return Routine{}, err
	}
	inputs, err := cleanScript(&req.Description, &req.Body)
	if err != nil {
		return Routine{}, err
	}
	if err := checkRoutine(&req.Config); err != nil {
		return Routine{}, err
	}
	if err := s.placeRoutine(ctx, &req); err != nil {
		return Routine{}, err
	}
	s.routines.changing.Lock()
	defer s.routines.changing.Unlock()
	now := time.Now().UTC().Truncate(time.Millisecond)
	r := store.Routine{ID: uuid.NewV4().String(), Name: req.Name, CreatedAt: now}
	known, err := s.store.Routines(ctx)
	if err != nil {
		return Routine{}, err
	}
	if n := slices.IndexFunc(known, func(o store.Routine) bool { return o.Name == req.Name }); n >= 0 {
		r = known[n]
	}
	if r.Work, err = routineWork(req, inputs, r.Work.Secrets); err != nil {
		return Routine{}, err
	}
	r.Description, r.Config = req.Description, req.Config
	r.Config.Since = now
	if err := s.store.PutRoutine(ctx, r); err != nil {
		return Routine{}, err
	}
	s.routines.publish(r.Name, "changed")
	return s.Routine(ctx, r.Name)
}

func checkRoutine(c *store.RoutineConfig) error {
	c.Timeout = cmp.Or(c.Timeout, usualTimeout)
	if c.Timeout < 1 || c.Timeout > maxRoutineTime {
		return invalid("a routine may last from 1 to %d minutes", maxRoutineTime)
	}
	for _, e := range c.Events {
		if !slices.Contains(store.RoutineEvents, e) {
			return invalid("unknown event %q", e)
		}
	}
	for _, kind := range c.Alerts {
		if !slices.Contains(alertKinds, AlertKind(kind)) || AlertKind(kind) == RoutineAlert {
			return invalid("no routine can wait for alerts of the kind %q", kind)
		}
	}
	about := func(e store.RoutineEvent) bool { return e == store.AlertOpened || e == store.AlertEnded }
	switch {
	case len(c.Alerts) > 0 && !slices.ContainsFunc(c.Events, about):
		return invalid("the kinds of alerts are for a routine that waits for alerts")
	case len(c.About) > 0 && len(c.Events) == 0:
		return invalid("the names are for a routine that waits for events")
	}
	c.Events, c.Alerts, c.About = distinct(c.Events), distinct(c.Alerts), distinct(c.About)
	if c.At == nil {
		return nil
	}
	at := *c.At
	at.Days = slices.Clone(at.Days)
	switch {
	case at.Minute < 0 || at.Minute >= minutesADay:
		return invalid("the time goes from 00:00 to 23:59")
	case at.Every != 0 && (at.Every < minEvery || at.Every >= minutesADay):
		return invalid("a routine can run every %d minutes at most, and at least once a day", minEvery)
	}
	for _, d := range at.Days {
		if d < time.Sunday || d > time.Saturday {
			return invalid("unknown day %d", d)
		}
	}
	slices.Sort(at.Days)
	at.Days = slices.Compact(at.Days)
	c.At = &at
	return nil
}

func distinct[T ~string](list []T) []T { return slices.Compact(slices.Sorted(slices.Values(list))) }

// placeRoutine checks where a script runs, and what it may do from there.
func (s *Service) placeRoutine(ctx context.Context, req *RoutineRequest) error {
	c := &req.Config
	c.InstanceID = ""
	if req.Instance == "" {
		c.Image = cmp.Or(strings.TrimSpace(c.Image), usualImage)
		if c.Role != "" && c.Role != access.Viewer && c.Role != access.Operator {
			return invalid("a routine may read or operate, nothing more")
		}
		if len(c.Image) > maxImageName || strings.ContainsFunc(c.Image, func(r rune) bool { return r <= ' ' || r == 0x7f }) || c.Image[0] == '-' {
			return invalid("%q is not the name of an image", c.Image)
		}
		return nil
	}
	switch {
	case c.Image != "":
		return invalid("an image is for a routine that has a container for itself, and not for one that runs in %s", req.Instance)
	case c.Role != "":
		return invalid("a script that runs in %s cannot use VirtualFleet: only one that has a container for itself can", req.Instance)
	}
	i, err := s.checkAction(ctx, ActionRequest{Name: req.Instance})
	if err != nil {
		return err
	}
	if i.Kind == instance.VM && !i.Spec.Runner {
		return invalid("the VM %s was not created to run scripts: that is chosen when it is created", i.Name)
	}
	if i.Kind == instance.Container {
		if _, err := instance.InlineCommand(req.Body); err != nil {
			return err
		}
	}
	c.InstanceID = i.ID
	return nil
}

// routineWork gives a script the values that it asks for.
func routineWork(req RoutineRequest, inputs []recipe.Input, secrets map[string]string) (store.Work, error) {
	work := store.Work{Body: req.Body, Values: map[string]string{}, Secrets: map[string]string{}}
	var missing []string
	for _, input := range inputs {
		value, given := req.Values[input.Name]
		if !given && input.Secret {
			value = secrets[input.Name]
		}
		if value == "" {
			value = input.Default
		}
		switch {
		case value == "" && !input.Optional:
			missing = append(missing, input.Name)
		case strings.ContainsRune(value, 0):
			return work, invalid("the value of %s holds a character that no variable can", input.Name)
		case input.Secret:
			work.Secrets[input.Name] = value
		default:
			work.Values[input.Name] = value
		}
	}
	if len(missing) > 0 {
		return work, invalid("the script needs a value for %s", strings.Join(missing, ", "))
	}
	for name := range req.Values {
		if !slices.ContainsFunc(inputs, func(i recipe.Input) bool { return i.Name == name }) {
			return work, invalid("the script does not ask for the value %s", name)
		}
	}
	return work, nil
}

// PlanDeleteRoutine says what DeleteRoutine would do (C-05).
func (s *Service) PlanDeleteRoutine(ctx context.Context, name string) (Plan, error) {
	if _, err := s.Routine(ctx, name); err != nil {
		return Plan{}, err
	}
	return Plan{Actions: []string{"delete the routine " + name + ", with the logs of its executions"}}, nil
}

// DeleteRoutine deletes a routine. It returns CodeBusy while it runs.
func (s *Service) DeleteRoutine(ctx context.Context, name string) error {
	r, err := s.Routine(ctx, name)
	if err != nil {
		return err
	}
	s.routines.changing.Lock()
	defer s.routines.changing.Unlock()
	executions, err := s.store.Executions(ctx, r.ID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(executions, func(e store.Execution) bool { return !e.Status.Done() }) {
		return instance.Errorf(instance.CodeBusy, "the routine %s is running: wait for its end, or cancel it", name)
	}
	if err := s.store.DeleteRoutine(ctx, r.ID); err != nil {
		return err
	}
	s.routines.publish(name, "deleted")
	s.monitor.wake()
	return nil
}

// RunRoutine runs a routine now, even a paused one.
func (s *Service) RunRoutine(ctx context.Context, name string) (store.Execution, error) {
	r, err := s.Routine(ctx, name)
	if err != nil {
		return store.Execution{}, err
	}
	s.routines.changing.Lock()
	defer s.routines.changing.Unlock()
	e := newExecution(r.ID, store.OnDemand, time.Now())
	if actor, ok := access.Of(ctx); ok {
		e.Reason = actor.Name
	}
	if err := s.routines.add(ctx, r.Routine, &e, time.Time{}); err != nil {
		return store.Execution{}, err
	}
	signal(s.routines.work)
	return e, nil
}

// Executions lists those of a routine, newest first.
func (s *Service) Executions(ctx context.Context, name string) ([]store.Execution, error) {
	r, err := s.Routine(ctx, name)
	if err != nil {
		return nil, err
	}
	return s.store.Executions(ctx, r.ID)
}

func (s *Service) execution(ctx context.Context, name string, number int) (store.Execution, error) {
	list, err := s.Executions(ctx, name)
	if err != nil {
		return store.Execution{}, err
	}
	n := slices.IndexFunc(list, func(e store.Execution) bool { return e.Number == number })
	if n < 0 {
		return store.Execution{}, instance.Errorf(instance.CodeNotFound, "the routine %s has no execution number %d", name, number)
	}
	return list[n], nil
}

// CancelExecution stops an execution, or takes it out of the queue.
func (s *Service) CancelExecution(ctx context.Context, name string, number int) error {
	s.routines.changing.Lock() // nothing begins meanwhile
	defer s.routines.changing.Unlock()
	e, err := s.execution(ctx, name, number)
	if err != nil {
		return err
	}
	s.routines.mu.Lock()
	cancel := s.routines.going[e.ID]
	s.routines.mu.Unlock()
	switch {
	case cancel != nil:
		cancel(errCancelled)
		return nil
	case e.Status.Done():
		return invalid("this execution has already ended")
	}
	e.Status, e.FinishedAt = store.RunCanceled, time.Now().UTC().Truncate(time.Millisecond)
	if err := s.store.UpdateExecution(ctx, e); err != nil {
		return err
	}
	s.routines.publish(name, string(e.Status))
	return nil
}

// ExecutionLog reads the log of an execution. When it follows, it goes on until its
// end. The caller must go through the lines, or end ctx.
func (s *Service) ExecutionLog(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error) {
	e, err := s.execution(ctx, name, number)
	if err != nil {
		return nil, err
	}
	return s.readLog(ctx, e.ID, after, follow, func() bool {
		now, err := s.execution(ctx, name, number)
		return err != nil || now.ID != e.ID || now.Status.Done()
	}), nil
}
