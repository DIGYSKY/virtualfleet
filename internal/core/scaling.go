package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	maxInstances    = 50 // for one origin
	defaultFor      = time.Minute
	defaultDown     = 70
	defaultDownFor  = 5 * time.Minute
	minHold         = 10 * time.Second
	maxHold         = 24 * time.Hour
	firstScaleRetry = time.Minute
	maxScaleRetry   = 30 * time.Minute
	megabit         = 1e6 / 8 // bytes
)

// ScaleRequest asks for a number of replicas, or for an automatic scaling.
type ScaleRequest struct {
	Name     string
	Replicas *int // without the origin
	Auto     *store.Scaling
	// Force accepts that replicas share what the origin keeps on its volumes.
	Force bool
}

// Scaling is the capacity of an origin.
type Scaling struct {
	Origin    string
	Instances []string       // the origin first
	Auto      *store.Scaling // nil for a fixed number
	// Measures are the averages that thresholds are compared with. What cannot be
	// measured is missing.
	Measures   map[store.Measure]float64
	LocalState []string // volumes that replicas would share
	Databases  []DatabaseUse
	Problem    string // why the automatic scaling does not work
	Last       *ScaleEvent
}

// ScaleEvent is what the automatic scaling last did.
type ScaleEvent struct {
	Time      time.Time
	Instances int // how many there are since
	Added     bool
	Cause     ScaleCause
	// What crossed its threshold, for an overload.
	Measure   store.Measure
	Value     float64
	Threshold float64
}

// ScaleCause says why the number of replicas changed.
type ScaleCause string

// The causes.
const (
	Overload ScaleCause = "overload"
	Refusals ScaleCause = "refusals" // some requests found no room
	Quiet    ScaleCause = "quiet"
	Bounds   ScaleCause = "bounds" // there were fewer or more than allowed
)

// String describes an event in the logs.
func (e ScaleEvent) String() string {
	verb := "replica removed"
	if e.Added {
		verb = "replica added"
	}
	switch e.Cause {
	case Overload:
		return fmt.Sprintf("%s: %s is %.0f, over %.0f", verb, e.Measure, e.Value, e.Threshold)
	case Refusals:
		return verb + ": requests were refused for lack of room"
	case Quiet:
		return verb + ": the load is low"
	default:
		return verb + ": the number of instances was out of its bounds"
	}
}

// scalePlan is a request that was checked.
type scalePlan struct {
	origin   Instance
	change   store.ScaleChange
	warnings []string
}

func (p scalePlan) created() []store.Instance {
	out := make([]store.Instance, len(p.change.Create))
	for i, c := range p.change.Create {
		out[i] = c.Instance
	}
	return out
}

func (p scalePlan) actions() []string {
	var out []string
	for _, c := range p.change.Create {
		out = append(out, fmt.Sprintf("create container %s, a replica of %s", c.Instance.Name, p.origin.Name))
	}
	for _, op := range p.change.Delete {
		out = append(out, fmt.Sprintf("delete container %s, once it has finished its requests", op.Instance))
	}
	if a := p.change.Scaling; a != nil {
		out = append(out, fmt.Sprintf("keep between %d and %d instances of %s, according to the load", a.Min, a.Max, p.origin.Name))
	}
	if len(out) == 0 {
		out = append(out, "nothing: this is already so")
	}
	return out
}

func normalizeScaling(a *store.Scaling) error {
	fill(&a.For, defaultFor)
	fill(&a.Down, defaultDown)
	fill(&a.DownFor, defaultDownFor)
	switch {
	case a.Min < 1 || a.Max < a.Min || a.Max > maxInstances:
		return invalid("the number of instances must go from at least 1 to at most %d, the origin included", maxInstances)
	case len(a.Thresholds) == 0:
		return invalid("choose at least one measure of the load, such as conn>50")
	case min(a.For, a.DownFor) < minHold || max(a.For, a.DownFor) > maxHold:
		return invalid("a duration must be between 10 seconds and 24 hours")
	case a.Down < 1 || a.Down > 99:
		return invalid("the limit to remove a replica must be between 1 and 99 %% of the threshold")
	}
	seen := map[store.Measure]bool{}
	for _, t := range a.Thresholds {
		percent := t.Measure == store.CPU || t.Measure == store.Memory
		switch {
		case !slices.Contains([]store.Measure{store.Active, store.CPU, store.Memory, store.Out, store.In, store.Latency}, t.Measure):
			return invalid("unknown measure %q: use conn, cpu, mem, out, in or lat", t.Measure)
		case seen[t.Measure]:
			return invalid("the measure %q is given twice", t.Measure)
		case math.IsNaN(t.Value) || t.Value < 1 || percent && t.Value > 100 || t.Value > 1e6:
			return invalid("the threshold of %s must be at least 1, and at most 100 for a percentage", t.Measure)
		}
		seen[t.Measure] = true
	}
	return nil
}

// planScale checks a request against what runs. It changes nothing.
func (s *Service) planScale(ctx context.Context, req ScaleRequest, v view) (scalePlan, error) {
	origin, err := v.find(req.Name, "")
	switch {
	case err != nil:
		return scalePlan{}, err
	case origin.Ownership != Managed:
		return scalePlan{}, instance.Errorf(instance.CodeReadOnly, "%q was not created by VirtualFleet: it is read-only", req.Name)
	case origin.Kind != instance.Container:
		return scalePlan{}, invalid("%q is a VM: only containers have replicas", req.Name)
	case origin.Parent != "":
		return scalePlan{}, invalid("%q runs inside %q: only the containers of the node have replicas", req.Name, origin.Within)
	case origin.record.OriginID != "":
		return scalePlan{}, invalid("%q is a replica: scale its origin instead", req.Name)
	case (req.Replicas == nil) == (req.Auto == nil):
		return scalePlan{}, invalid("give a number of replicas, or a minimum and a maximum of instances")
	}
	out := scalePlan{origin: origin}
	// Those that are going away do not count, but still have their name.
	replicas := slices.DeleteFunc(v.group(origin.ID)[1:], func(i Instance) bool { return i.doing == instance.Delete })
	count, most := len(replicas), 0
	if req.Replicas != nil {
		if count = *req.Replicas; count < 0 || count >= maxInstances {
			return out, invalid("the number of replicas must be between 0 and %d", maxInstances-1)
		}
		most, out.change.Fixed = count, true
	} else {
		auto := *req.Auto
		if err := normalizeScaling(&auto); err != nil {
			return out, err
		}
		most, out.change.Scaling = auto.Max-1, &auto
		count = min(max(count, auto.Min-1), auto.Max-1)
	}
	if most > 0 {
		if len(origin.record.Spec.Inside) > 0 {
			return out, invalid("%q runs a Docker of its own: its replicas would each have another one, with other containers", req.Name)
		}
		if origin.record.Spec.Network == hostNetwork {
			return out, invalid("%q uses the network of the node: its replicas would all want the same ports", req.Name)
		}
		if kept := s.localState(ctx, origin); len(kept) > 0 && !req.Force {
			err := instance.Errorf(instance.CodeLocalState,
				"%s keeps data on a volume (%s): instances that write to the same files may damage them. Use --force if the program supports it",
				origin.Name, strings.Join(kept, ", "))
			err.Details = map[string]string{"volumes": strings.Join(kept, ", ")}
			return out, err
		}
	}
	if out.warnings, err = s.connectionWarnings(ctx, append([]Instance{origin}, replicas...), most+1); err != nil {
		return out, err
	}
	s.resize(ctx, &out, replicas, count, v)
	return out, s.checkRoom(ctx, out.created())
}

// resize adds the missing replicas, or removes the last ones.
func (s *Service) resize(ctx context.Context, p *scalePlan, replicas []Instance, count int, v view) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	p.change.OriginID = p.origin.ID
	taken := map[string]bool{}
	for _, i := range v.instances {
		taken[i.Name] = true
	}
	for n := 0; len(p.change.Create) < count-len(replicas); n++ {
		name := p.origin.Name + replicaInfix + strconv.Itoa(n)
		if taken[name] {
			continue
		}
		spec := replicaSpec(p.origin.record.Spec)
		i := store.Instance{
			ID: uuid.NewV4().String(), Kind: instance.Container, Name: name, Group: p.origin.Group, Spec: spec,
			Wanted: instance.Running, CreatedAt: now, OriginID: p.origin.ID,
		}
		p.change.Create = append(p.change.Create, store.Creation{Instance: i, Operation: newOperation(ctx, i, instance.Create, store.Params{}, now)})
	}
	for _, i := range replicas[min(max(count, 0), len(replicas)):] {
		p.change.Delete = append(p.change.Delete, newOperation(ctx, *i.record, instance.Delete, store.Params{}, now))
	}
}

// localState names the volumes that a container can write to.
func (s *Service) localState(ctx context.Context, i Instance) []string {
	mounts := i.record.Spec.Mounts
	if i.EngineID != "" {
		// Its image may declare others.
		if details, err := s.agent.Describe(ctx, instance.Managed{}, i.Kind, i.EngineID); err == nil && len(details.Mounts) > 0 {
			mounts = details.Mounts
		}
	}
	var out []string
	for _, m := range mounts {
		if !m.ReadOnly {
			out = append(out, m.Target)
		}
	}
	return out
}

// carryOut records a plan and returns its operations.
func (s *Service) carryOut(ctx context.Context, p scalePlan) ([]Operation, error) {
	err := s.admit(ctx, p.created(), func() error { return s.store.Scale(ctx, p.change) })
	switch {
	case errors.Is(err, store.ErrBusy):
		return nil, busy(err, p.origin.Name)
	case errors.Is(err, store.ErrNameTaken):
		return nil, instance.Errorf(instance.CodeNameTaken, "the name of a replica of %q has just been taken", p.origin.Name)
	case errors.Is(err, store.ErrNotFound):
		return nil, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", p.origin.Name)
	case err != nil:
		return nil, err
	}
	var out []Operation
	for _, c := range p.change.Create {
		out = append(out, c.Operation)
	}
	out = append(out, p.change.Delete...)
	for _, op := range out {
		s.recorded(op)
	}
	if p.change.Scaling != nil || p.change.Fixed {
		s.scaler.forget(p.origin.ID)
	}
	return out, nil
}

// PlanScale says what Scale would do.
func (s *Service) PlanScale(ctx context.Context, req ScaleRequest) (Plan, error) {
	v, err := s.look(ctx)
	if err != nil {
		return Plan{}, err
	}
	p, err := s.planScale(ctx, req, v)
	return Plan{Actions: p.actions(), Warnings: p.warnings}, err
}

// Scale changes the number of replicas of a container.
func (s *Service) Scale(ctx context.Context, req ScaleRequest) (Scaling, []Operation, error) {
	s.scaler.lock.Lock()
	defer s.scaler.lock.Unlock()
	v, err := s.look(ctx)
	if err != nil {
		return Scaling{}, nil, err
	}
	p, err := s.planScale(ctx, req, v)
	if err != nil {
		return Scaling{}, nil, err
	}
	operations, err := s.carryOut(ctx, p)
	if err != nil {
		return Scaling{}, nil, err
	}
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: InstanceEvent, Action: "scaling changed", Instance: req.Name, Type: instance.Container})
	out, err := s.Scaling(ctx, req.Name)
	return out, operations, err
}

// Scaling describes the capacity of a container.
func (s *Service) Scaling(ctx context.Context, name string) (Scaling, error) {
	v, err := s.look(ctx)
	if err != nil {
		return Scaling{}, err
	}
	origin, err := v.find(name, instance.Container)
	if err != nil {
		return Scaling{}, err
	}
	if origin.Ownership != Managed {
		return Scaling{}, instance.Errorf(instance.CodeReadOnly, "%q was not created by VirtualFleet: it is read-only", name)
	}
	if origin.record.OriginID != "" {
		return Scaling{}, invalid("%q is a replica: ask for its origin instead", name)
	}
	all, err := s.store.Scalings(ctx)
	if err != nil {
		return Scaling{}, err
	}
	entrypoints, err := s.store.Entrypoints(ctx)
	if err != nil {
		return Scaling{}, err
	}
	group := slices.DeleteFunc(v.group(origin.ID), func(i Instance) bool { return i.doing == instance.Delete })
	out := Scaling{Origin: origin.Name, LocalState: s.localState(ctx, origin)}
	for _, i := range group {
		out.Instances = append(out.Instances, i.Name)
	}
	if out.Databases, err = s.databasesOf(ctx, group); err != nil {
		return Scaling{}, err
	}
	out.Measures, _ = s.weigh(group, entrypoints, s.router.measure(ctx))
	if auto, ok := all[origin.ID]; ok {
		out.Auto = &auto
		out.Problem, out.Last = s.scaler.report(origin.ID)
		if out.Problem == "" && !behindEntrypoint(origin.ID, entrypoints) && !slices.ContainsFunc(auto.Thresholds, func(t store.Threshold) bool {
			return t.Measure == store.CPU || t.Measure == store.Memory
		}) {
			out.Problem = "no entrypoint leads to this container: its traffic cannot be measured"
		}
	}
	return out, nil
}

func behindEntrypoint(originID string, entrypoints []store.Entrypoint) bool {
	return slices.ContainsFunc(entrypoints, func(e store.Entrypoint) bool { return e.TargetID == originID })
}

// weigh averages the load over the instances of an origin that work. rejected
// says that some requests found no room.
func (s *Service) weigh(group []Instance, entrypoints []store.Entrypoint, now map[string]measured) (out map[store.Measure]float64, rejected bool) {
	out = map[store.Measure]float64{}
	working := 0
	var served map[string]bool
	var conn, in, sent, latency float64
	for _, e := range entrypoints {
		m, ok := now[e.ID]
		if e.TargetID != group[0].ID || !ok {
			continue
		}
		if served == nil {
			served = map[string]bool{}
		}
		for id, b := range m.backends {
			if b.Health == traffic.Ready && !b.Draining {
				served[id] = true
			}
		}
		conn, in, sent = conn+m.conn, in+m.In, sent+m.Out
		if m.Latency != nil {
			latency = max(latency, m.Latency.Seconds()*1000)
		}
		rejected = rejected || m.rejected
	}
	if served != nil {
		n := float64(max(len(served), 1))
		out[store.Active], out[store.In], out[store.Out], out[store.Latency] = conn/n, in/megabit/n, sent/megabit/n, latency
	}

	s.monitor.mu.Lock()
	loads := s.monitor.latest
	s.monitor.mu.Unlock()
	var cpu, memory float64
	for _, i := range group {
		at := slices.IndexFunc(loads.Instances, func(l InstanceLoad) bool { return l.Kind == instance.Container && l.Name == i.Name })
		if at < 0 || loads.Instances[at].CPU == nil {
			continue
		}
		l := loads.Instances[at]
		cores, total := l.CPULimit, float64(l.MemoryLimit)
		if n := loads.Node; n != nil { // without a limit, the node is the limit
			cores, total = cmp.Or(cores, float64(n.Cores)), cmp.Or(total, float64(n.MemoryTotal))
		}
		if cores <= 0 || total <= 0 {
			continue
		}
		working++
		cpu, memory = cpu+*l.CPU*100/cores, memory+float64(l.Memory)*100/total
	}
	if working > 0 {
		out[store.CPU], out[store.Memory] = cpu/float64(working), memory/float64(working)
	}
	return out, rejected
}

// scaler adds and removes replicas according to the load.
type scaler struct {
	service *Service
	log     *slog.Logger
	lock    sync.Mutex // one change of the number of replicas at a time

	mu     sync.Mutex
	states map[string]*scaleState // by ID of the origin
}

type scaleState struct {
	over, under time.Time // since when
	last        *ScaleEvent
	problem     string
	pending     []string // the creations under way
	failures    int
	retry       time.Time // not before, after a failure
}

func newScaler(s *Service, log *slog.Logger) *scaler {
	return &scaler{service: s, log: log, states: map[string]*scaleState{}}
}

// forget starts afresh, with other rules.
func (c *scaler) forget(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.states, id)
}

func (c *scaler) report(id string) (string, *ScaleEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.states[id]; s != nil {
		return s.problem, s.last
	}
	return "", nil
}

func (c *scaler) step(ctx context.Context) {
	s := c.service
	scalings, err := s.store.Scalings(ctx)
	if err != nil || len(scalings) == 0 || s.Updating(ctx) {
		return
	}
	c.lock.Lock()
	defer c.lock.Unlock()
	entrypoints, err := s.store.Entrypoints(ctx)
	if err != nil {
		return
	}
	v, err := s.look(ctx)
	if err != nil {
		return
	}
	if _, down := v.failures[instance.Docker]; down {
		return
	}
	now := s.router.measure(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	maps.DeleteFunc(c.states, func(id string, _ *scaleState) bool { _, ok := scalings[id]; return !ok })
	for id, rule := range scalings {
		group := v.group(id)
		if len(group) == 0 || group[0].ID != id || !group[0].wants(instance.Running) {
			continue
		}
		state := c.states[id]
		if state == nil {
			state = &scaleState{}
			c.states[id] = state
		}
		c.judge(ctx, state, rule, group, v, entrypoints, now)
	}
}

// judge must be called with the locks held.
func (c *scaler) judge(ctx context.Context, state *scaleState, rule store.Scaling, group []Instance, v view, entrypoints []store.Entrypoint, now map[string]measured) {
	c.settle(ctx, state)
	moment := time.Now()
	busy := len(state.pending) > 0 || starting(group, entrypoints, now)
	alive := slices.DeleteFunc(slices.Clone(group), func(i Instance) bool {
		busy = busy || i.doing != ""
		return i.doing == instance.Delete
	})
	measures, rejected := c.service.weigh(alive, entrypoints, now)
	over, under, event := compareLoad(rule, measures, rejected)
	if busy || !over {
		state.over = time.Time{}
	} else if state.over.IsZero() {
		state.over = moment
	}
	if busy || !under {
		state.under = time.Time{}
	} else if state.under.IsZero() {
		state.under = moment
	}
	n, count := len(alive), 0
	switch {
	case busy:
		return
	case n < rule.Min:
		count, event = rule.Min, ScaleEvent{Cause: Bounds}
	case n > rule.Max:
		count, event = rule.Max, ScaleEvent{Cause: Bounds}
	case n < rule.Max && !state.over.IsZero() && moment.Sub(state.over) >= rule.For:
		count = n + 1
	case n > rule.Min && !state.under.IsZero() && moment.Sub(state.under) >= rule.DownFor:
		count, event = n-1, ScaleEvent{Cause: Quiet}
	default:
		return
	}
	if count > n && moment.Before(state.retry) {
		return
	}
	plan := scalePlan{origin: alive[0]}
	c.service.resize(ctx, &plan, alive[1:], count-1, v)
	if _, err := c.service.carryOut(ctx, plan); err != nil {
		c.log.Error("cannot change the number of replicas", "instance", alive[0].Name, "error", err)
		return
	}
	for _, creation := range plan.change.Create {
		state.pending = append(state.pending, creation.Operation.ID)
	}
	state.over, state.under = time.Time{}, time.Time{}
	event.Time, event.Instances, event.Added = moment.UTC(), count, count > n
	state.last = &event
	c.log.Info(event.String(), "instance", alive[0].Name, "instances", count)
	c.service.hub.publish(Event{
		Time: event.Time, Kind: InstanceEvent, Action: event.String(), Instance: alive[0].Name, Type: instance.Container,
	})
}

// settle looks at how the last creations ended. One that fails must not be tried
// again and again.
func (c *scaler) settle(ctx context.Context, state *scaleState) {
	if len(state.pending) == 0 {
		return
	}
	failure := ""
	for _, id := range state.pending {
		op, err := c.service.store.Operation(ctx, id)
		if err != nil {
			continue
		}
		if !op.Done() {
			return
		}
		failure = cmp.Or(op.Error, failure)
	}
	state.pending, state.problem = nil, failure
	if failure == "" {
		state.failures, state.retry = 0, time.Time{}
		return
	}
	state.retry = time.Now().Add(min(firstScaleRetry<<min(state.failures, 10), maxScaleRetry))
	state.failures++
}

// starting says whether an instance is about to take its share.
func starting(group []Instance, entrypoints []store.Entrypoint, now map[string]measured) bool {
	for _, e := range entrypoints {
		if e.TargetID != group[0].ID {
			continue
		}
		for _, i := range group {
			if b, ok := now[e.ID].backends[i.ID]; ok && b.Health == traffic.Checking {
				return true
			}
		}
	}
	return false
}

// compareLoad says whether there is too much work, or too little. The event
// tells what crossed its threshold by the most.
func compareLoad(rule store.Scaling, measures map[store.Measure]float64, rejected bool) (over, under bool, event ScaleEvent) {
	crossed, low, worst := 0, 0, 0.0
	for _, t := range rule.Thresholds {
		value, known := measures[t.Measure]
		if !known {
			continue
		}
		full := t.Measure == store.Active && rejected
		if value > t.Value || full {
			crossed++
		}
		if full && value <= t.Value && event.Cause == "" {
			event = ScaleEvent{Cause: Refusals}
		} else if value > t.Value && value/t.Value > worst {
			worst = value / t.Value
			event = ScaleEvent{Cause: Overload, Measure: t.Measure, Value: value, Threshold: t.Value}
		}
		if value <= t.Value*float64(rule.Down)/100 && !full {
			low++
		}
	}
	all := len(rule.Thresholds)
	return crossed > 0 && (!rule.All || crossed == all), low == all, event
}
