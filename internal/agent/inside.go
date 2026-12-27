package agent

import (
	"context"
	"fmt"
	"maps"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Inside is what an instance runs, by itself.
type Inside struct {
	// Off says that it is stopped: so is everything inside it.
	Off      bool                       `json:"off,omitempty"`
	Failures map[instance.Engine]string `json:"failures,omitempty"`
}

// Dial reaches an engine.
type Dial func(ctx context.Context) (net.Conn, error)

// reacher is a driver whose instances may run engines of their own.
type reacher interface {
	Dial(ctx context.Context, m instance.Managed, kind instance.Kind) (net.Conn, error)
}

// crosser is a driver that also reaches the programs inside its instances.
type crosser interface {
	Cross(ctx context.Context, m instance.Managed, address string) (net.Conn, error)
}

// maxCrossings leaves enough of the ports of root to reach the engines, which need
// the same ones: there are 512 for all the VMs.
const maxCrossings = 384

// cross connects to a program inside an instance.
func (l *Local) cross(ctx context.Context, in instance.Managed, address string) (net.Conn, error) {
	d, err := l.driver(in.Kind())
	if err != nil {
		return nil, err
	}
	c, ok := d.(crosser)
	if !ok {
		return nil, instance.Errorf(instance.CodeInvalid, "the node only reaches what runs inside a VM, and %q is a container", in.Name())
	}
	select {
	case l.crossings <- struct{}{}:
	default:
		return nil, instance.Errorf(instance.CodeUnavailable, "too many connections to what runs inside the VMs")
	}
	conn, err := c.Cross(ctx, in, address)
	if err != nil {
		<-l.crossings
		return nil, err
	}
	return &crossing{Conn: conn, leave: sync.OnceFunc(func() { <-l.crossings })}, nil
}

// crossing gives its place back once closed.
type crossing struct {
	net.Conn
	leave func()
}

func (c *crossing) Close() error {
	defer c.leave()
	return c.Conn.Close()
}

// CloseWrite says that nothing more will be sent.
func (c *crossing) CloseWrite() error {
	if half, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return c.Close()
}

const (
	// insideTimeout is short: an instance that does not answer must not keep the
	// others waiting.
	insideTimeout = 4 * time.Second
	// insideRest is how long one that did not answer in time is left alone.
	insideRest = 15 * time.Second
)

// guest holds the drivers of the engines inside one instance.
type guest struct {
	target  instance.Managed
	drivers map[instance.Kind]driver.Driver

	mu    sync.Mutex
	stuck map[instance.Engine]stuck

	watched map[instance.Kind]context.CancelFunc // the engines whose events someone listens to
}

type stuck struct {
	until time.Time
	err   error
}

// guests are the instances that run others, by ID.
type guests struct {
	mu       sync.Mutex
	open     map[string]*guest
	listen   func(ctx context.Context, parent instance.Managed, d driver.Driver) // once someone watches
	accounts []instance.RegistryAccount                                          // of the registries
	ctx      context.Context                                                     //nolint:containedctx // the one of Watch, for the guests that come later
}

// driverOf returns the driver that reaches an instance of a kind, on the node or
// inside another instance.
func (l *Local) driverOf(parent instance.Managed, kind instance.Kind) (driver.Driver, error) {
	if parent.ID() == "" {
		return l.driver(kind)
	}
	return l.guest(parent).driver(kind)
}

// driversOf returns the drivers of the node, or those of an instance.
func (l *Local) driversOf(in instance.Managed) []driver.Driver {
	if in.ID() == "" {
		return l.drivers
	}
	return slices.Collect(maps.Values(l.guest(in).drivers))
}

func (g *guest) driver(kind instance.Kind) (driver.Driver, error) {
	d, ok := g.drivers[kind]
	if !ok {
		return nil, instance.Errorf(instance.CodeUnavailable, "%q cannot run instances of type %s", g.target.Name(), kind)
	}
	return d, nil
}

// guest returns the drivers of a parent. Nothing is opened before the first call.
func (l *Local) guest(parent instance.Managed) *guest {
	l.guests.mu.Lock()
	defer l.guests.mu.Unlock()
	if g := l.guests.open[parent.ID()]; g != nil && g.target.Name() == parent.Name() {
		return g
	} else if g != nil {
		g.close()
	}
	g := &guest{
		target: parent, drivers: map[instance.Kind]driver.Driver{}, stuck: map[instance.Engine]stuck{},
		watched: map[instance.Kind]context.CancelFunc{},
	}
	outer, err := l.driver(parent.Kind())
	if reach, ok := outer.(reacher); err == nil && ok {
		for kind, open := range l.Inner {
			d, err := open(func(ctx context.Context) (net.Conn, error) { return reach.Dial(ctx, parent, kind) })
			if err != nil {
				l.log.Error("cannot prepare an engine", "instance", parent.Name(), "error", err)
				continue
			}
			g.drivers[kind] = d
			if t, ok := d.(interface {
				Through(cross func(ctx context.Context, address string) (net.Conn, error))
			}); ok {
				if _, ok := outer.(crosser); ok {
					t.Through(func(ctx context.Context, address string) (net.Conn, error) { return l.cross(ctx, parent, address) })
				}
			}
			if p, ok := d.(driver.Puller); ok {
				p.SetRegistries(l.guests.accounts)
			}
		}
	}
	if l.guests.open == nil {
		l.guests.open = map[string]*guest{}
	}
	l.guests.open[parent.ID()] = g
	return g
}

// ignore stops listening to the engines that are not among the kinds.
func (g *guest) ignore(except ...instance.Kind) {
	for kind, stop := range g.watched {
		if !slices.Contains(except, kind) {
			stop()
			delete(g.watched, kind)
		}
	}
}

// close does not wait: nobody knows how long an engine takes to say goodbye.
func (g *guest) close() {
	g.ignore()
	for _, d := range g.drivers {
		go func() { _ = d.Close() }()
	}
}

// keep forgets the instances that are gone, or that run nothing anymore, and
// listens to the ones that run.
func (l *Local) keep(parents []instance.Parent, states map[string]instance.State) {
	for _, p := range parents {
		if states[p.Target.ID()] == instance.Running {
			l.guest(p.Target)
		}
	}
	l.guests.mu.Lock()
	defer l.guests.mu.Unlock()
	for id, g := range l.guests.open {
		i := slices.IndexFunc(parents, func(p instance.Parent) bool { return p.Target.ID() == id })
		if i < 0 {
			g.close()
			delete(l.guests.open, id)
			continue
		}
		if states[id] != instance.Running {
			g.ignore()
			continue
		}
		g.ignore(parents[i].Inside...)
		if l.guests.listen == nil || l.guests.ctx.Err() != nil {
			continue
		}
		for _, kind := range parents[i].Inside {
			if d := g.drivers[kind]; d != nil && g.watched[kind] == nil {
				ctx, stop := context.WithCancel(l.guests.ctx)
				g.watched[kind] = stop
				go l.guests.listen(ctx, g.target, d)
			}
		}
	}
}

// inside asks the engines of every parent that runs. place puts a result under
// its parent.
func inside[T any](
	ctx context.Context, l *Local, parents []instance.Parent, runs map[string]instance.State,
	ask func(context.Context, driver.Driver) ([]T, error), place func(*T, instance.Managed),
) ([]T, map[string]Inside) {
	if len(parents) == 0 {
		return nil, nil
	}
	states := make(map[string]Inside, len(parents))
	var asking []instance.Parent
	for _, p := range parents {
		in := Inside{Failures: map[instance.Engine]string{}}
		switch state := runs[p.Target.ID()]; state {
		case instance.Running:
			asking = append(asking, p)
		case instance.Stopped, instance.Failed, instance.Absent:
			in = Inside{Off: true}
		default: // nobody can tell
			for _, kind := range p.Inside {
				in.Failures[instance.EngineOf(kind)] = fmt.Sprintf("%s is %s", p.Target.Name(), state)
			}
		}
		states[p.Target.ID()] = in
	}
	var mu sync.Mutex // for what follows
	var wg sync.WaitGroup
	var out []T
	for _, p := range asking {
		g, failures := l.guest(p.Target), states[p.Target.ID()].Failures
		for _, kind := range p.Inside {
			wg.Go(func() {
				list, err := asked(ctx, g, kind, ask)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failures[instance.EngineOf(kind)] = err.Error()
					return
				}
				for i := range list {
					place(&list[i], p.Target)
				}
				out = append(out, list...)
			})
		}
	}
	wg.Wait()
	return out, states
}

func asked[T any](ctx context.Context, g *guest, kind instance.Kind, ask func(context.Context, driver.Driver) ([]T, error)) ([]T, error) {
	d, err := g.driver(kind)
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	rest := g.stuck[d.Engine()]
	g.mu.Unlock()
	if time.Now().Before(rest.until) {
		return nil, rest.err
	}
	limited, cancel := context.WithTimeout(ctx, insideTimeout)
	defer cancel()
	list, err := ask(limited, d)
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		err = instance.Errorf(instance.CodeUnavailable, "no answer in time")
		g.mu.Lock()
		g.stuck[d.Engine()] = stuck{time.Now().Add(insideRest), err}
		g.mu.Unlock()
	}
	return list, err
}

// under names an instance after its parent.
func under(o *instance.Observed, parent instance.Managed) {
	o.Parent, o.Name = parent.ID(), instance.JoinName(parent.Name(), o.Name)
}

// statesOf finds how the parents are, among the instances of the node.
func statesOf(parents []instance.Parent, list []instance.Observed, failures map[instance.Engine]string) map[string]instance.State {
	out := map[string]instance.State{}
	for _, p := range parents {
		out[p.Target.ID()] = instance.Absent
		if _, down := failures[instance.EngineOf(p.Target.Kind())]; down {
			out[p.Target.ID()] = instance.Unknown
		}
		for _, o := range list {
			// Copies of a container keep its marker: the right name wins.
			if o.Marker != nil && o.Marker.ID == p.Target.ID() && o.Kind == p.Target.Kind() &&
				(out[p.Target.ID()] == instance.Absent || o.Name == p.Target.Name()) {
				out[p.Target.ID()] = o.State
			}
		}
	}
	return out
}
