package core

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	// firstInterval makes the rates available soon after the start.
	firstInterval = 3 * time.Second
	// Something happened: measure soon, but not at each event of a burst.
	wakeDelay    = time.Second
	wakeSpace    = 3 * time.Second
	housekeeping = time.Hour // between two cleanings of the history

	forecastFrom  = 30 * 24 * time.Hour // what a forecast is based on, at most
	forecastAfter = 3 * 24 * time.Hour  // and at least
	forecastUntil = 365 * 24 * time.Hour
)

// Flow is a number of bytes per second in each direction.
type Flow struct {
	In  float64 // received, or written to a disk
	Out float64 // sent, or read from a disk
}

// Rates come from two measures: they are nil after the first one.
type Rates struct {
	CPU     *float64 // cores in use
	Network *Flow    // also nil when it cannot be told apart
	Disk    *Flow
}

// NodeLoad is what the machine uses.
type NodeLoad struct {
	Rates
	Cores       int
	Memory      int64
	MemoryTotal int64
}

// StorageLoad is how full a storage is.
type StorageLoad struct {
	instance.Storage
	FullAt time.Time // when it will be full at this pace, zero if not within a year
}

// InstanceLoad is what a running instance uses.
type InstanceLoad struct {
	Rates
	Kind        instance.Kind
	Name        string
	CPULimit    float64 // 0 means no limit
	Memory      int64
	MemoryLimit int64 // 0 means no limit
	Resident    int64 // what it takes from the node
}

// Loads is the latest measure of everything.
type Loads struct {
	Time      time.Time
	Node      *NodeLoad // nil when it cannot be measured
	Storage   []StorageLoad
	Instances []InstanceLoad
	Warnings  []string
}

const (
	nodeSubject    = "node"
	storageSubject = "storage/"
)

// subject names an instance in the history. An external one is known by its
// name: Docker Compose changes the identifier at each update.
func subject(kind instance.Kind, id, name string) string {
	if id != "" {
		return string(kind) + "/id/" + id
	}
	return string(kind) + "/name/" + name
}

type reading struct {
	instance.Counters
	time time.Time
}

// monitor measures the load regularly.
type monitor struct {
	service *Service
	agent   agent.Agent
	store   store.Store
	history *metrics.Store
	log     *slog.Logger
	ready   chan struct{} // closed after the first measure
	early   chan struct{} // asks for a measure without waiting
	dirty   chan struct{} // asks for a cleaning

	previous map[string]reading // by subject, only used by run
	failing  bool

	mu       sync.Mutex
	latest   Loads
	forecast map[string]time.Time // by storage
}

func newMonitor(s *Service, h *metrics.Store, log *slog.Logger) *monitor {
	return &monitor{
		service: s, agent: s.agent, store: s.store, history: h, log: log, previous: map[string]reading{},
		ready: make(chan struct{}), early: make(chan struct{}, 1), dirty: make(chan struct{}, 1),
	}
}

// wake asks for a measure soon, because something has changed.
func (m *monitor) wake() { signal(m.early) }

// clean asks for a cleaning of the history.
func (m *monitor) clean() { signal(m.dirty) }

func signal(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default: // already asked
	}
}

func (m *monitor) run(ctx context.Context) {
	next := time.NewTimer(0)
	defer next.Stop()
	clean := time.NewTicker(housekeeping)
	defer clean.Stop()
	first := true
	var started, due time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-clean.C:
			m.housekeep(ctx)
			continue
		case <-m.dirty:
			m.housekeep(ctx)
			continue
		case <-m.early:
			soon := time.Now().Add(wakeDelay)
			if after := started.Add(wakeSpace); after.After(soon) {
				soon = after
			}
			if soon.Before(due) {
				due = soon
				next.Reset(time.Until(due))
			}
			continue
		case <-next.C:
		}
		started = time.Now()
		m.round(ctx)
		wait := metrics.Interval
		if first {
			m.housekeep(ctx)
			close(m.ready)
			first, wait = false, firstInterval
		}
		due = started.Add(wait)
		next.Reset(max(time.Until(due), wakeDelay))
	}
}

// round measures once, then looks for what is wrong.
func (m *monitor) round(ctx context.Context) {
	began := time.Now()
	parents, err := m.store.Parents(ctx)
	if err != nil && ctx.Err() == nil {
		m.log.Error("cannot measure what runs inside the instances", "error", err)
	}
	r := m.agent.Measure(ctx, parents)
	if ctx.Err() != nil { // stopping: what was read is not complete
		return
	}
	m.measure(ctx, r)
	m.check(ctx, began, r)
}

func (m *monitor) check(ctx context.Context, began time.Time, r agent.Reading) {
	inventory := agent.Inventory{Failures: r.Failures, Inside: r.Inside}
	for _, i := range r.Instances {
		inventory.Instances = append(inventory.Instances, i.Observed)
	}
	v, err := m.service.assemble(ctx, began, inventory)
	if err == nil {
		var settings Settings
		if settings, err = m.service.Settings(ctx); err == nil {
			var other facts
			if other, err = m.service.facts(ctx, v); err == nil {
				m.service.sentinel.check(ctx, v, r, other, settings.Alerts)
				return
			}
		}
	}
	if ctx.Err() == nil {
		m.log.Error("cannot look for alerts", "error", err)
	}
}

// measure turns a reading of the agent into the latest load, and records it.
func (m *monitor) measure(ctx context.Context, r agent.Reading) {
	now := time.Now().UTC()
	managed, err := m.store.Instances(ctx)
	if err != nil {
		m.log.Error("cannot measure the load", "error", err)
		return
	}
	out := Loads{Time: now, Warnings: append(warnings(ctx, m.agent, managed, r.Failures), insideFailures(managed, r.Inside)...)}
	var samples []metrics.Sample
	current := map[string]reading{}
	rates := func(name string, c instance.Counters, at time.Time, cores int) Rates {
		current[name] = reading{c, at}
		var out Rates
		if before, ok := m.previous[name]; ok {
			out = rate(before, current[name])
		}
		if out.CPU != nil && cores > 0 {
			*out.CPU = min(*out.CPU, float64(cores)) // the clocks are not exactly those of the counters
		}
		samples = append(samples, out.samples(name)...)
		return out
	}

	cores := 0
	if n := r.Node; n != nil {
		cores = n.Cores
		out.Node = &NodeLoad{
			Rates: rates(nodeSubject, n.Counters, n.Time, cores), Cores: n.Cores, Memory: n.Memory, MemoryTotal: n.MemoryTotal,
		}
		samples = append(samples, metrics.Sample{Subject: nodeSubject, Metric: metrics.Memory, Value: float64(n.Memory)})
	}
	for _, s := range r.Storage {
		out.Storage = append(out.Storage, StorageLoad{Storage: s})
		samples = append(samples, metrics.Sample{Subject: storageSubject + s.Name, Metric: metrics.Used, Value: float64(s.Used)})
	}
	observed := make([]instance.Observed, len(r.Instances))
	for pos, i := range r.Instances {
		observed[pos] = i.Observed
	}
	known := reconcile.Match(managed, observed)
	for pos, i := range r.Instances {
		if i.Load == nil {
			continue
		}
		load := InstanceLoad{
			Kind: i.Kind, Name: i.Name, CPULimit: i.VCPU, Memory: i.Load.Memory, MemoryLimit: i.Memory, Resident: i.Load.Resident,
		}
		record, ok := known[pos]
		if ok {
			load.Name = record.Name
		}
		name := subject(i.Kind, record.ID, i.Name)
		load.Rates = rates(name, i.Load.Counters, i.Load.Time, cores)
		samples = append(samples, metrics.Sample{Subject: name, Metric: metrics.Memory, Value: float64(load.Memory)})
		out.Instances = append(out.Instances, load)
	}
	slices.SortFunc(out.Instances, func(a, b InstanceLoad) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Kind, b.Kind))
	})
	m.previous = current

	m.mu.Lock()
	m.latest = out
	m.mu.Unlock()

	err = m.history.Add(ctx, now, samples)
	if err != nil && !m.failing && ctx.Err() == nil { // say it once, not every 15 seconds
		m.log.Error("cannot record the load", "error", err)
	}
	m.failing = err != nil
}

func rate(before, after reading) Rates {
	elapsed := after.time.Sub(before.time).Seconds()
	if elapsed <= 0 || after.CPUSeconds < before.CPUSeconds { // started again meanwhile
		return Rates{}
	}
	cpu := (after.CPUSeconds - before.CPUSeconds) / elapsed
	return Rates{CPU: &cpu, Network: flow(before.Network, after.Network, elapsed), Disk: flow(before.Disk, after.Disk, elapsed)}
}

func flow(before, after *instance.Transfer, elapsed float64) *Flow {
	if before == nil || after == nil || after.In < before.In || after.Out < before.Out {
		return nil
	}
	return &Flow{In: float64(after.In-before.In) / elapsed, Out: float64(after.Out-before.Out) / elapsed}
}

func (r Rates) samples(subject string) []metrics.Sample {
	var out []metrics.Sample
	if r.CPU != nil {
		out = append(out, metrics.Sample{Subject: subject, Metric: metrics.CPU, Value: *r.CPU})
	}
	if f := r.Network; f != nil {
		out = append(out, metrics.Sample{Subject: subject, Metric: metrics.NetworkIn, Value: f.In},
			metrics.Sample{Subject: subject, Metric: metrics.NetworkOut, Value: f.Out})
	}
	if f := r.Disk; f != nil {
		out = append(out, metrics.Sample{Subject: subject, Metric: metrics.DiskWrite, Value: f.In},
			metrics.Sample{Subject: subject, Metric: metrics.DiskRead, Value: f.Out})
	}
	return out
}

// housekeep cleans the history and foresees when each storage will be full.
func (m *monitor) housekeep(ctx context.Context) {
	now := time.Now()
	settings, err := m.service.Settings(ctx)
	if err == nil {
		err = m.history.Prune(ctx, now, settings.keep())
	}
	if err != nil && ctx.Err() == nil {
		m.log.Error("cannot clean the history of the load", "error", err)
	}
	m.mu.Lock()
	storage := m.latest.Storage
	m.mu.Unlock()
	forecast := map[string]time.Time{}
	for _, s := range storage {
		h, err := m.history.Read(ctx, storageSubject+s.Name, now.Add(-forecastFrom), now)
		if err == nil && len(h.Series) == 1 {
			forecast[s.Name] = fullAt(h, s.Used, s.Capacity, now)
		}
	}
	m.mu.Lock()
	m.forecast = forecast
	m.mu.Unlock()
}

// fullAt extends the trend of a storage, by least squares. It returns zero when
// there is not enough to tell, or nothing to fear within a year.
func fullAt(h metrics.History, used, capacity int64, now time.Time) time.Time {
	var n, sumX, sumY, sumXX, sumXY float64
	first, last := math.Inf(1), math.Inf(-1)
	for i, y := range h.Series[0].Mean {
		if math.IsNaN(y) {
			continue
		}
		x := float64(i) * h.Step.Seconds()
		first, last = min(first, x), max(last, x)
		n, sumX, sumY, sumXX, sumXY = n+1, sumX+x, sumY+y, sumXX+x*x, sumXY+x*y
	}
	if last-first < forecastAfter.Seconds() {
		return time.Time{}
	}
	pace := (n*sumXY - sumX*sumY) / (n*sumXX - sumX*sumX) // bytes per second
	left := float64(capacity-used) / pace
	if pace <= 0 || left < 0 || left > forecastUntil.Seconds() {
		return time.Time{}
	}
	return now.Add(time.Duration(left * float64(time.Second))).UTC()
}

// Loads returns the latest measure of everything.
func (s *Service) Loads(ctx context.Context) (Loads, error) {
	select {
	case <-s.monitor.ready:
	case <-ctx.Done():
		return Loads{}, ctx.Err()
	}
	s.monitor.mu.Lock()
	defer s.monitor.mu.Unlock()
	out := s.monitor.latest
	out.Storage = slices.Clone(out.Storage)
	for i := range out.Storage {
		out.Storage[i].FullAt = s.monitor.forecast[out.Storage[i].Name]
	}
	return out, nil
}

// Period is how far a history goes back.
type Period string

// periods gives their length. Zero means everything.
var periods = map[Period]time.Duration{
	"1h": time.Hour, "24h": 24 * time.Hour, "30d": 30 * 24 * time.Hour, "1y": 365 * 24 * time.Hour, "all": 0,
}

// HistoryRequest chooses a part of a history.
type HistoryRequest struct {
	Period Period
	Until  time.Time // now when zero
}

func (s *Service) history(ctx context.Context, subject string, req HistoryRequest) (metrics.History, error) {
	length, ok := periods[req.Period]
	if !ok {
		return metrics.History{}, invalid("unknown period %q: use 1h, 24h, 30d, 1y or all", req.Period)
	}
	to := time.Now()
	if !req.Until.IsZero() && req.Until.Before(to) {
		to = req.Until
	}
	var from time.Time
	if length > 0 {
		from = to.Add(-length)
	}
	return s.monitor.history.Read(ctx, subject, from, to)
}

// NodeHistory returns the past load of the machine.
func (s *Service) NodeHistory(ctx context.Context, req HistoryRequest) (metrics.History, error) {
	return s.history(ctx, nodeSubject, req)
}

// StorageHistory returns how a storage filled up.
func (s *Service) StorageHistory(ctx context.Context, name string, req HistoryRequest) (metrics.History, error) {
	loads, err := s.Loads(ctx)
	if err != nil {
		return metrics.History{}, err
	}
	if !slices.ContainsFunc(loads.Storage, func(l StorageLoad) bool { return l.Name == name }) {
		return metrics.History{}, instance.Errorf(instance.CodeNotFound, "no storage is named %q", name)
	}
	return s.history(ctx, storageSubject+name, req)
}

// InstanceHistory returns the past load of an instance.
func (s *Service) InstanceHistory(ctx context.Context, name string, kind instance.Kind, req HistoryRequest) (metrics.History, error) {
	v, err := s.look(ctx)
	if err != nil {
		return metrics.History{}, err
	}
	i, err := v.find(name, kind)
	if err != nil {
		return metrics.History{}, err
	}
	return s.history(ctx, subject(i.Kind, i.ID, i.Name), req)
}
