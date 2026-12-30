// Package drivertest offers an engine that lives in memory, for the tests of
// the upper layers.
package drivertest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job/jobtest"
)

// Fake is an engine in memory. Its writes follow the same rules as real drivers.
type Fake struct {
	ending *instance.Exit // of the programs that start

	kind instance.Kind

	mu        sync.Mutex
	instances map[string]*instance.Observed // by engine ID
	calls     []string
	fail      map[instance.Action]error
	down      error
	missing   bool
	block     chan struct{}
	watchers  map[chan instance.Event]struct{}
	logs      map[string][]instance.LogLine // by name
	logged    chan struct{}                 // closed when a log or a state changes
	loads     map[string]instance.Load      // by name
	places    []instance.Place
	address   string
	agent     instance.GuestAgent

	networks []instance.Network
	volumes  []instance.Volume
	images   []instance.StoredImage
	reaching map[string]bool                   // by name
	consoles map[string][]instance.ConsoleMode // by name
	shallow  bool                              // its VMs cannot run others
	crossed  []string                          // the addresses reached through its VMs
	builds   []instance.Build
	building func(b instance.Build, log func(string)) error
	awaiting func(instance.Rollout) error
	clearing func()
	files    map[string][]instance.File
	cache    map[string]time.Time // what the builds left

	guests    map[string]*jobtest.Guest // by ID of the VM
	scripting func(vm string, s jobtest.Script) (string, int)
	scripts   []string

	commanding func(ctx context.Context, c Command) (int, error)
	works      map[string]bool // the containers of the scripts, by ID

	pools  []instance.Pool
	latest map[string]string // the version of each image

	cards    map[string][]instance.Attachment // by name of the instance
	reserved map[string]string                // the address of each instance, by its name

	registries []instance.RegistryAccount
	password   string // the only one that the registries accept

	adoptable map[string]func(*instance.Adoptable) // by name

	data      map[string]string // what the instances hold, by name
	badLoads  int
	outputs   map[string]func() (string, error) // by name, what their programs answer
	streaming func(name string, command []string, in io.Reader, out io.Writer) error
	kept      map[string][]keptState // the snapshots, by the ID of the instance
	now       map[string]string      // the snapshot that each instance goes on from
	damaged   bool
	saving    atomic.Bool
}

var _ driver.Driver = (*Fake)(nil)

// New returns an empty engine for one kind of instances.
func New(kind instance.Kind) *Fake {
	return &Fake{
		agent: instance.AgentReady, kind: kind, instances: map[string]*instance.Observed{}, fail: map[instance.Action]error{},
		watchers: map[chan instance.Event]struct{}{}, logs: map[string][]instance.LogLine{}, logged: make(chan struct{}),
		cards: map[string][]instance.Attachment{}, reserved: map[string]string{},
		loads: map[string]instance.Load{}, latest: map[string]string{}, adoptable: map[string]func(*instance.Adoptable){},
		guests: map[string]*jobtest.Guest{}, data: map[string]string{},
		kept: map[string][]keptState{}, now: map[string]string{},
		networks: []instance.Network{{Engine: instance.EngineOf(kind), Name: "nat", Kind: instance.NAT, Default: true}},
	}
}

// Put adds or replaces an instance, as someone else would.
func (f *Fake) Put(o instance.Observed) {
	o.Kind = f.kind
	f.mu.Lock()
	f.instances[o.EngineID] = &o
	f.mu.Unlock()
	f.emit(o.Name, "create")
}

// Alter modifies an instance by name, as someone else would.
func (f *Fake) Alter(name string, change func(*instance.Observed)) {
	f.mu.Lock()
	for _, o := range f.instances {
		if o.Name == name {
			if o.Settings != nil { // the last List still reads the previous ones
				own := *o.Settings
				own.Spec = own.Spec.Clone()
				o.Settings = &own
			}
			change(o)
		}
	}
	f.mu.Unlock()
	f.emit(name, "update")
}

// Remove deletes an instance by name, as someone else would.
func (f *Fake) Remove(name string) {
	f.mu.Lock()
	for id, o := range f.instances {
		if o.Name == name {
			delete(f.instances, id)
		}
	}
	f.mu.Unlock()
	f.emit(name, "destroy")
}

// Get returns a copy of the instance with this name, or nil.
func (f *Fake) Get(name string) *instance.Observed {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.instances {
		if o.Name == name {
			c := *o
			return &c
		}
	}
	return nil
}

// Fail makes an action fail with err, or succeed again if err is nil.
func (f *Fake) Fail(action instance.Action, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[action] = err
}

// SetMissing says that the engine is not installed: it does not answer either.
func (f *Fake) SetMissing(err error) {
	f.SetDown(err)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.missing = true
}

// SetDown makes the engine stop answering, or answer again if err is nil.
func (f *Fake) SetDown(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = err
	if err != nil {
		for c := range f.watchers {
			close(c)
			delete(f.watchers, c)
		}
	}
}

// Block makes the writes wait until the returned function is called.
func (f *Fake) Block() (release func()) {
	c := make(chan struct{})
	f.mu.Lock()
	defer f.mu.Unlock()
	f.block = c
	return func() { close(c) }
}

// Calls returns the writes received so far.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *Fake) emit(name, action string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wake()
	for c := range f.watchers {
		select {
		case c <- instance.Event{Time: time.Now(), Kind: f.kind, Name: name, Action: action}:
		default:
		}
	}
}

// begin records a write, then waits or fails as the test asked.
func (f *Fake) begin(ctx context.Context, action instance.Action, m instance.Managed) error {
	return f.enter(ctx, action, m, false)
}

// enter is begin. By force, nothing makes it wait.
func (f *Fake) enter(ctx context.Context, action instance.Action, m instance.Managed, force bool) error {
	if err := m.Check(); err != nil {
		return err
	}
	f.mu.Lock()
	f.calls = append(f.calls, string(action)+" "+m.Name())
	block := f.block
	f.mu.Unlock()
	if block != nil && !force {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return errors.Join(f.down, f.fail[action])
}

func (f *Fake) find(m instance.Managed) *instance.Observed {
	for _, o := range f.instances {
		if o.Marker != nil && o.Marker.ID == m.ID() {
			return o
		}
	}
	return nil
}

func (f *Fake) set(m instance.Managed, state instance.State) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.find(m)
	if o == nil {
		return instance.Errorf(instance.CodeNotFound, "%s no longer exists", m.Name())
	}
	o.State, o.Addresses = state, nil
	if state == instance.Running {
		o.StartedAt, o.NoNetwork = time.Now(), false
		if f.address != "" {
			o.Addresses = []string{f.address}
		}
	}
	return nil
}

// Engine implements driver.Driver.
func (f *Fake) Engine() instance.Engine { return instance.EngineOf(f.kind) }

// Kind implements driver.Driver.
func (f *Fake) Kind() instance.Kind { return f.kind }

// Close implements driver.Driver.
func (f *Fake) Close() error { return nil }

// Installed implements driver.Driver.
func (f *Fake) Installed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.missing
}

// Status implements driver.Driver.
func (f *Fake) Status(context.Context) instance.EngineStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return instance.EngineStatus{Engine: f.Engine(), Available: f.down == nil, Installed: !f.missing, Version: "fake"}
}

// List implements driver.Driver.
func (f *Fake) List(context.Context) ([]instance.Observed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []instance.Observed
	for _, o := range f.instances {
		out = append(out, *o)
	}
	return out, f.down
}

// Describe implements driver.Driver.
func (f *Fake) Describe(_ context.Context, engineID string) (instance.Details, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.instances[engineID]
	if o == nil {
		return instance.Details{}, instance.Errorf(instance.CodeNotFound, "gone")
	}
	out := instance.Details{Observed: *o, ReachesNode: f.reaching[o.Name], Consoles: f.consoles[o.Name]}
	if f.kind == instance.VM && o.State == instance.Running {
		out.Agent = f.agent
	}
	out.Networks = slices.Clone(f.cards[o.Name])
	if len(out.Networks) > 0 {
		out.Networks[0].Reserved = f.reserved[o.Name]
	}
	if f.kind == instance.VM && strings.HasPrefix(o.Image, "debian") {
		out.User = "debian"
	}
	return out, f.down
}

// Reach gives a container an access to the node that its settings do not say.
func (f *Fake) Reach(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reaching = map[string]bool{name: true}
}

// Offer sets the consoles that an instance has.
func (f *Fake) Offer(name string, modes ...instance.ConsoleMode) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.consoles == nil {
		f.consoles = map[string][]instance.ConsoleMode{}
	}
	f.consoles[name] = modes
}

// Plug sets what an instance is connected to.
func (f *Fake) Plug(name string, cards ...instance.Attachment) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cards[name] = cards
}

// SetAgent says what the guest agents of the VMs do.
func (f *Fake) SetAgent(agent instance.GuestAgent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.agent = agent
}

// Use sets the load of an instance. Without it, a running instance uses nothing.
func (f *Fake) Use(name string, load instance.Load) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loads[name] = load
}

// SetAddress chooses the address of the instances that start.
func (f *Fake) SetAddress(address string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.address = address
}

// Measure implements driver.Driver.
func (f *Fake) Measure(ctx context.Context) ([]instance.Measured, error) {
	list, err := f.List(ctx)
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]instance.Measured, len(list))
	for i, o := range list {
		out[i].Observed = o
		if o.State != instance.Running {
			continue
		}
		load := f.loads[o.Name]
		if load.Time.IsZero() {
			load.Time = time.Now().UTC()
		}
		out[i].Load = &load
	}
	return out, err
}

// SetPlaces chooses where the engine keeps its data.
func (f *Fake) SetPlaces(places ...instance.Place) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.places = places
}

// Places implements driver.Driver.
func (f *Fake) Places(context.Context) ([]instance.Place, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.places), f.down
}

// Log writes a line, as the program of an instance would.
func (f *Fake) Log(name string, source instance.LogSource, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logs[name] = append(f.logs[name], instance.LogLine{Time: time.Now().UTC(), Source: source, Text: text})
	f.wake()
}

// wake must be called with the lock held.
func (f *Fake) wake() {
	close(f.logged)
	f.logged = make(chan struct{})
}

// Logs implements driver.Driver. Like an engine, it stops when the program ends.
func (f *Fake) Logs(ctx context.Context, engineID string, opts instance.LogOptions) (iter.Seq2[instance.LogLine, error], error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.instances[engineID]
	if o == nil {
		return nil, instance.Errorf(instance.CodeNotFound, "gone")
	}
	name, next := o.Name, max(0, len(f.logs[o.Name])-opts.Tail)
	if !opts.After.IsZero() || opts.Tail == instance.AllLines {
		next = 0
	}
	return func(yield func(instance.LogLine, error) bool) {
		for {
			f.mu.Lock()
			fresh, changed := slices.Clone(f.logs[name][next:]), f.logged
			o := f.instances[engineID]
			running := o != nil && o.State == instance.Running
			f.mu.Unlock()
			next += len(fresh)
			for _, line := range fresh {
				if line.Time.After(opts.After) && !yield(line, nil) {
					return
				}
			}
			if !opts.Follow || !running {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-changed:
			}
		}
	}, f.down
}

// Images implements driver.Driver.
func (f *Fake) Images(_ context.Context, query string) ([]instance.Image, error) {
	return []instance.Image{{Name: query + "x"}}, f.down
}

// Validate implements driver.Driver.
func (f *Fake) Validate(_ context.Context, spec instance.Spec, _ *instance.Spec) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if spec.ReservedIP == "10.0.0.66" { // whatever has it
		return instance.Errorf(instance.CodeInvalid, "something has the address %s at the moment", spec.ReservedIP)
	}
	if spec.Nested && f.shallow {
		return instance.Errorf(instance.CodeInvalid, "this node does not let its VMs run others")
	}
	return f.down
}

// Create implements driver.Driver.
func (f *Fake) Create(ctx context.Context, m instance.Managed, spec instance.Spec) error {
	if err := f.begin(ctx, instance.Create, m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reserved[m.Name()] = spec.ReservedIP
	if f.find(m) == nil {
		marker := m.Marker()
		f.instances["e-"+m.ID()] = &instance.Observed{
			Kind: f.kind, EngineID: "e-" + m.ID(), Name: m.Name(), Marker: &marker, State: instance.Stopped,
			Image: spec.Image, VCPU: spec.VCPU, Memory: spec.Memory, Settings: f.settings(spec),
			MACs: macs(f.kind, m),
		}
		for _, d := range spec.Disks {
			if d.Owner != "" && !slices.ContainsFunc(f.volumes, func(v instance.Volume) bool { return v.Owner == d.Owner }) {
				f.volumes = append(f.volumes, instance.Volume{
					Engine: instance.Libvirt, Pool: "default", Name: "virtualfleet_app-" + d.Owner + "-" + d.Name, Capacity: d.Size, Owner: d.Owner,
				})
			}
		}
	}
	return nil
}

// Cards implements driver.Carded.
func (f *Fake) Cards(_ context.Context, m instance.Managed) ([]string, error) {
	return macs(f.kind, m), nil
}

func macs(kind instance.Kind, m instance.Managed) []string {
	if kind != instance.VM {
		return nil
	}
	return []string{MAC(m.ID())}
}

// MAC is the address of the network card of a VM.
func MAC(id string) string {
	return "52:54:00:" + id[0:2] + ":" + id[2:4] + ":" + id[4:6]
}

// Clone implements driver.Driver.
func (f *Fake) Clone(ctx context.Context, m, source instance.Managed, c driver.Change) error {
	if err := f.begin(ctx, instance.Clone, m); err != nil {
		return err
	}
	f.mu.Lock()
	from := f.find(source)
	if from == nil || from.State != instance.Stopped {
		f.mu.Unlock()
		return instance.Errorf(instance.CodeInvalid, "%s is not stopped", source.Name())
	}
	f.mu.Unlock()
	return f.Create(ctx, m, c.After)
}

// Change implements driver.Driver. A VM that runs keeps its settings until it
// restarts.
func (f *Fake) Change(ctx context.Context, m instance.Managed, c driver.Change) error {
	if err := f.begin(ctx, instance.Change, m); err != nil {
		return err
	}
	f.mu.Lock()
	o := f.find(m)
	f.mu.Unlock()
	if o == nil && (c.Force || c.Reattach) {
		return f.Create(ctx, m, c.After)
	}
	if o == nil {
		return instance.Errorf(instance.CodeNotFound, "%s no longer exists", m.Name())
	}
	effect := instance.Heaviest(instance.Compare(f.kind, c.Before, c.After))
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reserved[m.Name()] = c.After.ReservedIP
	if (effect != instance.Live || c.Force || c.Reattach || c.Renew) && o.State == instance.Running {
		if !c.Restart && f.kind == instance.Container {
			return instance.Errorf(instance.CodeRestart, "%s runs", m.Name())
		}
		if !c.Restart {
			o.Pending, o.Settings = true, f.settings(c.After)
			return nil
		}
		c.Drain(ctx)
	}
	if c.Rollout != nil && f.awaiting != nil {
		if err := f.awaiting(*c.Rollout); err != nil {
			return err
		}
	}
	o.Name, o.Image, o.VCPU, o.Memory, o.Pending = m.Name(), c.After.Image, c.After.VCPU, c.After.Memory, false
	o.Settings = f.settings(c.After)
	return nil
}

// settings says what an engine would read back.
func (f *Fake) settings(spec instance.Spec) *instance.Actual {
	out := &instance.Actual{Read: []string{"disks", "network", "nics", "pci", "usb"}, Spec: spec.Clone()}
	if f.kind == instance.Container {
		out.Read = []string{"image", "network", "nics", "ports", "env", "mounts", "restart", "cpuset", "pids"}
		if spec.Restart == "" {
			out.Spec.Restart = "unless-stopped"
		}
	}
	return out
}

// Start implements driver.Driver.
func (f *Fake) Start(ctx context.Context, m instance.Managed) error {
	if err := f.begin(ctx, instance.Start, m); err != nil {
		return err
	}
	defer f.emit(m.Name(), "start")
	if err := f.set(m, instance.Running); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if o := f.find(m); f.ending != nil && o != nil {
		o.State, o.LastExit = instance.Stopped, f.ending
	}
	return nil
}

// EndAtOnce makes the programs that start next end like this, or go on if exit is nil.
func (f *Fake) EndAtOnce(exit *instance.Exit) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ending = exit
}

// Stop implements driver.Driver.
func (f *Fake) Stop(ctx context.Context, m instance.Managed, timeout time.Duration) error {
	if err := f.enter(ctx, instance.Stop, m, timeout == 0); err != nil {
		return err
	}
	defer f.emit(m.Name(), "die")
	return f.set(m, instance.Stopped)
}

// Delete implements driver.Driver.
func (f *Fake) Delete(ctx context.Context, m instance.Managed, _ bool) error {
	if err := f.begin(ctx, instance.Delete, m); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if o := f.find(m); o != nil {
		delete(f.instances, o.EngineID)
	}
	return nil
}

// Owned implements driver.Driver.
func (f *Fake) Owned(_ context.Context, m instance.Managed) ([]string, error) {
	return []string{m.Name() + "-data"}, m.Check()
}

// Console implements driver.Driver. The console sends back what it is given,
// and ends after "exit".
func (f *Fake) Console(_ context.Context, m instance.Managed, opts instance.ConsoleOptions) (instance.Console, error) {
	if err := m.Check(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("console %s %s", m.Name(), opts.Mode))
	if o := f.find(m); o == nil || o.State != instance.Running {
		return nil, instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	if opts.Confined && f.reaching[m.Name()] {
		return nil, instance.ErrReachesNode(m.Name())
	}
	out, in := io.Pipe()
	return &echo{fake: f, name: m.Name(), out: out, in: in}, f.down
}

// Say chooses what the programs that run in an instance answer.
func (f *Fake) Say(name string, output func() (string, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.outputs == nil {
		f.outputs = map[string]func() (string, error){}
	}
	f.outputs[name] = output
}

// Output implements driver.Prober.
func (f *Fake) Output(_ context.Context, m instance.Managed, command []string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.find(m)
	if o == nil || o.State != instance.Running {
		return "", instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	if say := f.outputs[m.Name()]; say != nil {
		return say()
	}
	return "", fmt.Errorf("%s: executable file not found", command[0])
}

type echo struct {
	fake *Fake
	name string
	out  *io.PipeReader
	in   *io.PipeWriter
}

func (e *echo) Read(p []byte) (int, error) { return e.out.Read(p) }

func (e *echo) Write(p []byte) (int, error) {
	if string(p) == "exit" {
		return len(p), e.in.Close()
	}
	return e.in.Write(p)
}

func (e *echo) Resize(columns, rows int) error {
	_, err := fmt.Fprintf(e.in, "%dx%d", columns, rows)
	return err
}

func (e *echo) Close() error {
	e.fake.mu.Lock()
	e.fake.calls = append(e.fake.calls, "hang up "+e.name)
	e.fake.mu.Unlock()
	return e.in.Close()
}

// Watch implements driver.Driver.
func (f *Fake) Watch(ctx context.Context, ready func(), handle func(instance.Event)) error {
	c := make(chan instance.Event, 100)
	f.mu.Lock()
	if f.down != nil {
		defer f.mu.Unlock()
		return f.down
	}
	f.watchers[c] = struct{}{}
	f.mu.Unlock()
	ready()
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-c:
			if !ok {
				return errors.New("engine lost")
			}
			handle(e)
		}
	}
}

// Watched says whether someone receives the events.
func (f *Fake) Watched() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.watchers) > 0
}

// Dial makes the instances of this engine able to run others. The test chooses
// the engines that agent.Local.Inner opens: nothing goes through the connection.
func (f *Fake) Dial(context.Context, instance.Managed, instance.Kind) (net.Conn, error) {
	return nil, errors.New("a fake engine leads nowhere")
}

// Cross reaches a program inside an instance: here, one of this machine.
func (f *Fake) Cross(ctx context.Context, m instance.Managed, address string) (net.Conn, error) {
	f.mu.Lock()
	f.crossed = append(f.crossed, m.Name()+" "+address)
	f.mu.Unlock()
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", address)
}

// Crossed lists what Cross reached.
func (f *Fake) Crossed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.crossed)
}

// ForbidNesting makes the VMs of this engine unable to run others.
func (f *Fake) ForbidNesting() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shallow = true
}
