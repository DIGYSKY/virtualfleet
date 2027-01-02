package core

import (
	"context"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	routeInterval  = 30 * time.Second // in case an event was lost
	routeDelay     = 100 * time.Millisecond
	sampleInterval = 5 * time.Second
	window         = 10 * time.Second // what the live figures are the average of
	keptSamples    = 12
	webPortsEvery  = time.Minute
)

// router keeps the node serving the entrypoints as the state describes them, and
// measures what goes through them.
type router struct {
	service *Service
	log     *slog.Logger
	changed chan struct{}

	syncing   sync.Mutex
	addresses map[string]string // of the instances, for when their engine does not answer

	mu        sync.Mutex
	samples   []sample // oldest first
	recorded  sample   // the last one written to the history
	webPorts  []PortHolder
	webPort   uint16 // the usual one of HTTP, which can also redirect
	webLooked time.Time
	unguarded string // why the firewall does not work, if it does not
}

// sample is a reading of every entrypoint, by ID.
type sample struct {
	time time.Time
	byID map[string]traffic.Reading
}

func newRouter(s *Service, log *slog.Logger) *router {
	return &router{service: s, log: log, webPort: 80, changed: make(chan struct{}, 1), addresses: map[string]string{}}
}

func (r *router) wake() { signal(r.changed) }

func (r *router) run(ctx context.Context) {
	routes := time.NewTicker(routeInterval)
	defer routes.Stop()
	samples := time.NewTicker(r.service.sampleEvery)
	defer samples.Stop()
	r.sync(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-routes.C:
			r.sync(ctx)
		case <-r.changed:
			select { // events come in bursts
			case <-ctx.Done():
				return
			case <-time.After(routeDelay):
			}
			r.sync(ctx)
		case <-samples.C:
			r.sample(ctx)
			r.service.scaler.step(ctx)
		}
	}
}

// sync gives the node the entrypoints to serve.
func (r *router) sync(ctx context.Context) {
	r.syncing.Lock()
	defer r.syncing.Unlock()
	v, err := r.service.look(ctx)
	var routes []traffic.Route
	if err == nil {
		r.service.followBridges(ctx, v)
		r.protect(ctx, v)
		routes, err = r.routes(ctx, v)
	}
	if err != nil {
		if ctx.Err() == nil {
			r.log.Error("cannot prepare the entrypoints", "error", err)
		}
		return
	}
	r.service.agent.Serve(ctx, routes)
}

func (r *router) routes(ctx context.Context, v view) ([]traffic.Route, error) {
	entrypoints, err := r.service.store.Entrypoints(ctx)
	if err != nil {
		return nil, err
	}
	pairs, err := r.service.store.Certificates(ctx)
	if err != nil {
		return nil, err
	}
	face, err := r.service.front(ctx)
	if err != nil {
		return nil, err
	}
	known := map[string]string{}
	find := func(i Instance) string {
		address := ""
		if i.actual == instance.Running {
			address = addressOf(i)
		} else if v.mute(i) { // it probably still runs
			address = r.addresses[i.ID]
		}
		if address != "" {
			known[i.ID] = address
		}
		return address
	}
	clients, err := r.service.clients(ctx, entrypoints)
	if err != nil {
		return nil, err
	}
	counting, err := r.service.counter.counting(ctx, entrypoints)
	if err != nil {
		return nil, err
	}
	out := make([]traffic.Route, 0, len(entrypoints))
	for _, e := range entrypoints {
		route := traffic.Route{
			ID: e.ID, Name: e.Name, Protocol: e.Spec.Protocol, Address: e.Spec.Address, Port: e.Spec.Port, Host: e.Spec.Host,
			Rules: e.Spec.Rules, Challenge: r.service.certifier.challenge(e.ID), Password: e.Spec.Password,
			Relays: relays(e.Spec), Counting: counting[e.ID], VisitorLimit: e.Spec.VisitorLimit,
		}
		if e.Spec.Maintenance {
			route.Maintenance = new(e.Spec.Message)
		}
		route.Restricted, route.From = visitors(e.Spec, clients)
		if pair, ok := pairs[e.ID]; ok {
			route.Certificate = &pair
		}
		if e.Spec.Redirect {
			route.Redirect = r.webPort
		}
		for _, i := range v.group(e.TargetID) {
			address := find(i)
			if address == "" {
				continue
			}
			in, err := r.service.within(ctx, i.Parent)
			if err != nil {
				return nil, err
			}
			weight := e.Spec.Rules.ReplicaWeight
			if i.record.OriginID == "" {
				weight = e.Spec.Rules.OriginWeight
			}
			route.Backends = append(route.Backends, traffic.Backend{
				ID: i.ID, Address: net.JoinHostPort(address, strconv.Itoa(int(e.Spec.TargetPort))), Weight: weight,
				Paused: slices.Contains(e.Spec.Paused, i.ID), In: in,
			})
		}
		out = append(out, route)
	}
	if face != nil {
		route := traffic.Route{
			ID: interfaceID, Name: interfaceName, Protocol: traffic.HTTPS, Port: face.entry.Spec.Port, Host: face.Host,
			Interface: true, Open: face.Open, Challenge: r.service.certifier.challenge(interfaceID),
		}
		if face.keys != nil {
			route.Certificate = &face.keys.KeyPair
		}
		out = append(out, route)
	}
	for _, i := range v.instances {
		out = append(out, portRoutes(i, find(i))...)
	}
	r.addresses = known
	return out, nil
}

// measured is what goes through an entrypoint, on average over the last seconds.
type measured struct {
	Traffic
	problem  string
	redirect string // why it does not redirect
	visited4 time.Time
	visited6 time.Time
	rejected bool
	conn     float64 // average of the requests in progress or waiting
	backends map[string]measuredBackend
}

type measuredBackend struct {
	traffic.BackendReading
	Traffic
	Active int
}

func (r *router) read(ctx context.Context) sample {
	out := sample{time: time.Now(), byID: map[string]traffic.Reading{}}
	for _, reading := range r.service.agent.Traffic(ctx) {
		out.byID[reading.ID] = reading
	}
	return out
}

func (r *router) sample(ctx context.Context) {
	now := r.read(ctx)
	r.mu.Lock()
	r.samples = append(r.samples, now)
	if len(r.samples) > keptSamples {
		r.samples = slices.Delete(r.samples, 0, len(r.samples)-keptSamples)
	}
	before := r.recorded
	due := now.time.Sub(before.time) >= metrics.Interval-time.Second
	if due {
		r.recorded = now
	}
	r.mu.Unlock()
	if !due || before.time.IsZero() || len(now.byID) == 0 {
		return
	}
	var samples []metrics.Sample
	for id, m := range compare(before, now) {
		add := func(metric metrics.Metric, value float64) {
			samples = append(samples, metrics.Sample{Subject: entrypointSubject(id), Metric: metric, Value: value})
		}
		add(metrics.Requests, m.Requests)
		add(metrics.Errors, m.Errors)
		add(metrics.Active, m.conn)
		add(metrics.NetworkIn, m.In)
		add(metrics.NetworkOut, m.Out)
		if m.Latency != nil {
			add(metrics.Latency, m.Latency.Seconds())
		}
	}
	if err := r.service.monitor.history.Add(ctx, now.time, samples); err != nil && ctx.Err() == nil {
		r.log.Warn("cannot record the traffic", "error", err)
	}
}

func entrypointSubject(id string) string { return "entrypoint/" + id }

// measure returns the live figures, by entrypoint ID.
func (r *router) measure(ctx context.Context) map[string]measured {
	now := r.read(ctx)
	before := sample{byID: map[string]traffic.Reading{}}
	r.mu.Lock()
	for _, s := range r.samples {
		for id, reading := range s.byID { // the latest one that is old enough, or else the oldest
			if _, ok := before.byID[id]; !ok || now.time.Sub(s.time) >= window {
				before.byID[id] = reading
			}
		}
	}
	r.mu.Unlock()
	return compare(before, now)
}

func compare(before, now sample) map[string]measured {
	out := map[string]measured{}
	for id, reading := range now.byID {
		old, known := before.byID[id]
		if !known {
			old = traffic.Reading{Time: reading.Time}
		}
		elapsed := reading.Time.Sub(old.Time).Seconds()
		change := reading.Counters.Sub(old.Counters)
		m := measured{
			Traffic: rates(change, elapsed), problem: reading.Problem, redirect: reading.RedirectProblem, visited4: reading.Visited4, visited6: reading.Visited6, rejected: known && change.Rejected > 0,
			conn: float64(reading.Active + reading.Waiting), backends: map[string]measuredBackend{},
		}
		m.Active, m.Waiting = reading.Active, reading.Waiting
		if known && elapsed > 0 {
			m.conn = (change.ActiveSeconds + change.WaitingSeconds) / elapsed
		}
		for _, b := range reading.Backends {
			i := slices.IndexFunc(old.Backends, func(o traffic.BackendReading) bool { return o.ID == b.ID })
			var was traffic.Counters
			if i >= 0 {
				was = old.Backends[i].Counters
			}
			item := measuredBackend{BackendReading: b, Traffic: rates(b.Counters.Sub(was), elapsed), Active: b.Active}
			item.Traffic.Active = b.Active
			m.backends[b.ID] = item
		}
		out[id] = m
	}
	return out
}

func rates(c traffic.Counters, elapsed float64) Traffic {
	var out Traffic
	if elapsed <= 0 {
		return out
	}
	out.Requests, out.Errors = float64(c.Requests)/elapsed, float64(c.Errors)/elapsed
	out.In, out.Out = float64(c.In)/elapsed, float64(c.Out)/elapsed
	if d, ok := c.Latency.Quantile(0.95); ok {
		out.Latency = &d
	}
	return out
}

// takenWebPorts says which of the web ports another program has. An entrypoint
// cannot use them.
func (r *router) takenWebPorts(ctx context.Context, v view, all []store.Entrypoint) []PortHolder {
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Since(r.webLooked) > webPortsEvery {
		r.webLooked, r.webPorts = time.Now(), nil
		for _, port := range []uint16{443, 80} {
			if use := r.service.agent.PortUse(ctx, "tcp", "", port, false); !use.Free {
				r.webPorts = append(r.webPorts, PortHolder{Port: port, Holder: use.Holder})
			}
		}
	}
	var out []PortHolder
	for _, p := range r.webPorts {
		if slices.ContainsFunc(all, func(e store.Entrypoint) bool { return e.Spec.Port == p.Port && e.Spec.Protocol.Network() == "tcp" }) {
			continue
		}
		if publisher := v.publisher("tcp", p.Port); publisher != "" {
			p.Holder = publisher
		}
		out = append(out, p)
	}
	return out
}

// EntrypointHistory returns the past traffic of an entrypoint.
func (s *Service) EntrypointHistory(ctx context.Context, name string, req HistoryRequest) (metrics.History, error) {
	e, _, err := s.findEntrypoint(ctx, name)
	if err != nil {
		return metrics.History{}, err
	}
	return s.history(ctx, entrypointSubject(e.ID), req)
}
