package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
	"github.com/DIGYSKY/virtualfleet/internal/statefile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
)

const latestShown = 10 // operations and events in the details of an instance

// Service applies the business rules. It records what is wanted; the
// reconciler does the work.
type Service struct {
	// ReleaseLogs is the directory of the logs of the releases. It must not change
	// once Run has begun.
	ReleaseLogs string
	// StateDir has the files that a copy of the state needs, and BackupKey opens the
	// backups. The same goes for them.
	StateDir, BackupKey string
	// ReleaseSite is where the new versions of VirtualFleet are found. Nothing looks for
	// them when it is empty. The same goes for it.
	ReleaseSite string
	// ReportSite is where the statistics and the reports go, once someone agreed. Nothing
	// leaves when it is empty. Journal has the last lines of the log, and Crashed says that
	// the former server did not stop by itself. The same goes for them.
	ReportSite string
	Journal    *sharing.Journal
	Crashed    bool
	// ListenPort is the port of the web interface without its domain, 0 without one.
	// The same goes for it.
	ListenPort uint16
	// OpenDoor makes a socket in a directory, by which a routine reaches the API as this
	// actor, until it is closed. Without it, no routine can.
	OpenDoor func(directory string, actor access.Actor) (io.Closer, error)

	store      store.Store
	agent      agent.Agent
	version    string
	hub        *hub
	reconciler *reconcile.Reconciler
	monitor    *monitor
	census     *census
	sentinel   *sentinel
	sender     *sender
	heartbeat  *heartbeat
	router     *router
	scaler     *scaler
	adopter    *adopter
	certifier  *certifier
	registrar  *registrar
	scout      *scout
	updater    *updater
	sharer     *sharer
	counter    *counter
	freshness  *freshness
	lookout    *lookout

	sampleEvery   time.Duration // between two looks at the traffic
	clearWait     time.Duration // how long a request waits for a cache to be cleared
	trimBatch     int64         // what the automatic trim of a cache deletes at once, and
	trimPause     time.Duration // how long it then waits
	interfacePort uint16        // of the web interface, on its domain

	settingsLock   sync.Mutex
	entrypointLock sync.Mutex
	domainLock     sync.Mutex
	resourceLock   sync.Mutex // on the networks, the volumes and the pools
	undoneAt       time.Time  // the start of the last change of the network that the audit log knows as undone
	// groupLock is held while something takes room in a group. groupNetworkLock comes
	// after it, and resourceLock last.
	groupLock        sync.Mutex
	databaseLock     sync.Mutex // while the users of a database change
	groupNetworkLock sync.Mutex
	groupWork        chan struct{} // an instance may have left a network
	images           *imageKeeper
	deployer         *deployer
	watcher          *watcher
	previewer        *previewer
	setups           *setups
	routines         *routines
	keeper           *keeper
	relinker         *relinker
	forges           forges
	consoles         consoles
}

// WriteState gives a copy of the state, in clear.
func (s *Service) WriteState(ctx context.Context, to io.Writer) error {
	return statefile.Write(ctx, to, s.store, s.StateDir)
}

// SealState gives a copy of the state that only the key of the backups opens.
func (s *Service) SealState(ctx context.Context, to io.Writer) error {
	key, err := backup.ParseKey(s.BackupKey)
	if err != nil {
		return err
	}
	sealed, err := backup.Seal(to, key)
	if err != nil {
		return err
	}
	if err := s.WriteState(ctx, sealed); err != nil {
		return err // the file has no end: nothing opens it
	}
	return sealed.Close()
}

// New returns a service. Operations are only carried out, and the load only
// measured, during Run. authority issues the certificates of the entrypoints.
func New(s store.Store, h *metrics.Store, seen *visits.Store, a agent.Agent, authority certs.Authority, version string, log *slog.Logger) *Service {
	svc := &Service{store: s, agent: a, version: version, hub: newHub(), images: newImageKeeper(), sampleEvery: sampleInterval, clearWait: clearWait, trimBatch: trimBatch, trimPause: trimPause, interfacePort: 443, groupWork: make(chan struct{}, 1)}
	svc.router, svc.scaler, svc.certifier = newRouter(svc, log), newScaler(svc, log), newCertifier(svc, authority, log)
	svc.registrar, svc.scout = newRegistrar(svc, log), newScout(svc, log)
	svc.updater, svc.sharer = newUpdater(svc, log), newSharer(svc, log)
	svc.freshness, svc.lookout = newFreshness(svc, log), newLookout(svc, log)
	svc.counter = newCounter(svc, seen, log)
	svc.adopter = &adopter{service: svc, log: log, work: make(chan struct{}, 1)}
	svc.deployer, svc.watcher, svc.previewer = newDeployer(svc, log), newWatcher(svc, log), newPreviewer(svc, log)
	svc.setups = &setups{service: svc, log: log, work: make(chan struct{}, 1), going: map[string]bool{}}
	svc.routines = newRoutines(svc, log)
	svc.keeper = newKeeper(svc, log)
	svc.relinker = &relinker{service: svc, look: svc.look, log: log, work: make(chan struct{}, 1), done: map[string]int64{}}
	svc.forges = forges{clients: map[string]*forgeClient{}, register: map[string]registration{}}
	svc.sender = newSender(svc, log)
	svc.heartbeat = newHeartbeat(svc, log)
	svc.sentinel = newSentinel(s, svc.hub, svc.sender.work, log)
	svc.sentinel.happened = svc.routines.happened
	svc.monitor, svc.census = newMonitor(svc, h, log), &census{service: svc, log: log}
	svc.reconciler = reconcile.New(s, a, svc.notifier(), log)
	return svc
}

// UseDNS replaces the DNS providers, for the tests. It must come before Run.
func (s *Service) UseDNS(provider func(dns.Account) dns.Provider, resolver dns.Resolver) {
	s.registrar.provider, s.registrar.resolver = provider, resolver
}

// Run carries out the operations and measures the load until ctx ends.
func (s *Service) Run(ctx context.Context) {
	s.reconciler.BackupKey = s.BackupKey
	if err := s.shareRegistries(ctx); err != nil { // before anything downloads an image
		s.monitor.log.Error("cannot read the accounts of the registries", "error", err)
	}
	if err := s.hub.load(ctx, s.store); err != nil {
		s.monitor.log.Error("cannot read the past events", "error", err)
	}
	var wg sync.WaitGroup
	wg.Go(func() { s.hub.save(ctx, s.store, s.monitor.log) })
	wg.Go(func() { s.reconciler.Run(ctx) })
	wg.Go(func() { s.monitor.run(ctx) })
	wg.Go(func() { s.census.run(ctx) })
	wg.Go(func() { s.router.run(ctx) })
	wg.Go(func() { s.counter.run(ctx) })
	wg.Go(func() { s.certifier.run(ctx) })
	wg.Go(func() { s.registrar.run(ctx) })
	wg.Go(func() { s.scout.run(ctx) })
	wg.Go(func() { s.updater.run(ctx) })
	wg.Go(func() { s.updater.follow(ctx) })
	wg.Go(func() { s.freshness.run(ctx) })
	wg.Go(func() { s.lookout.run(ctx) })
	wg.Go(func() { s.sharer.run(ctx) })
	wg.Go(func() { s.adopter.run(ctx) })
	wg.Go(func() { s.images.run(ctx) })
	wg.Go(func() { s.deployer.run(ctx) })
	wg.Go(func() { s.watcher.run(ctx) })
	wg.Go(func() { s.setups.run(ctx) })
	wg.Go(func() { s.routines.run(ctx) })
	wg.Go(func() { s.keeper.run(ctx) })
	wg.Go(func() { s.sender.run(ctx) })
	wg.Go(func() { s.heartbeat.run(ctx) })
	wg.Go(func() { s.tidyGroups(ctx) })
	wg.Go(func() { s.relinker.run(ctx) })
	wg.Go(func() { s.startWithNode(ctx) })
	wg.Wait()
	s.consoles.close() // the shells must not outlive the server
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	s.hub.flush(last, s.store, s.monitor.log)
}

// CloseStreams ends the subscriptions, the waits and the consoles, so that the server can stop.
func (s *Service) CloseStreams() {
	s.hub.close()
	s.consoles.end()
}

// Subscribe sends events until ctx ends, then closes the channel. It also
// closes it when the subscriber is too slow.
func (s *Service) Subscribe(ctx context.Context) <-chan Event { return s.hub.subscribe(ctx) }

// notifier turns what the reconciler reports into events.
type notifier struct {
	hub      *hub
	monitor  *monitor
	router   *router
	adopter  *adopter
	deployer *deployer
	keeper   *keeper
	relinker *relinker
	groups   chan struct{}
}

func (s *Service) notifier() notifier {
	return notifier{s.hub, s.monitor, s.router, s.adopter, s.deployer, s.keeper, s.relinker, s.groupWork}
}

func (n notifier) OperationChanged(op store.Operation) {
	if op.Done() {
		n.monitor.wake()
		n.router.wake()
		signal(n.groups)
		signal(n.relinker.work)
	}
	if op.Done() && instance.OfAdoption(op.Action) {
		n.adopter.wake()
	}
	if op.Done() && op.Action == instance.Delete {
		n.deployer.wake() // nothing holds its image and its files any more
	}
	if op.Done() && op.Action == instance.Recover {
		signal(n.keeper.tidy) // it made a backup first
	}
	if op.Done() && op.Params.Snapshot != "" {
		signal(n.keeper.tidy) // going back may have failed before it kept anything
		n.hub.publish(Event{Time: time.Now().UTC(), Kind: BackupEvent, Action: "snapshot", Instance: op.Instance, Type: op.Kind})
	}
	n.hub.publish(Event{
		Time: time.Now().UTC(), Kind: OperationEvent, Action: fmt.Sprintf("%s %s", op.Action, op.Status), Instance: op.Instance, Type: op.Kind,
	})
}

func (n notifier) EngineEvent(e instance.Event) {
	n.monitor.wake()
	n.router.wake()
	if e.Kind == instance.Container {
		signal(n.relinker.work)
	}
	n.hub.publish(Event{Time: e.Time, Kind: InstanceEvent, Action: e.Action, Instance: e.Name, Type: e.Kind})
}

func (n notifier) DriftChanged(i store.Instance, drift string) {
	action := "drift: " + drift
	if drift == "" {
		action = "drift ended"
	}
	n.hub.publish(Event{Time: time.Now().UTC(), Kind: InstanceEvent, Action: action, Instance: i.Name, Type: i.Kind})
}

// Node describes the machine and its engines.
func (s *Service) Node(ctx context.Context) Node {
	info := s.agent.Info(ctx)
	return Node{Name: info.Node, Address: s.agent.LocalAddress(ctx), Version: s.version, Engines: info.Engines}
}

// Images suggests images for a new instance, from what was typed so far.
func (s *Service) Images(ctx context.Context, kind instance.Kind, query string) ([]instance.Image, error) {
	if kind != instance.VM && kind != instance.Container {
		return nil, invalid("unknown type %q: use vm or ctr", kind)
	}
	if len(query) > maxQuery {
		return nil, invalid("the search is too long: %d characters at most", maxQuery)
	}
	return s.agent.Images(ctx, kind, query)
}

// warnings names the engines that do not answer. One that is not installed only counts
// when an instance needs it: some nodes run no VMs, or no containers.
func warnings(ctx context.Context, a agent.Agent, managed []store.Instance, failures map[instance.Engine]string) []string {
	if len(failures) == 0 {
		return nil
	}
	missing := a.Missing(ctx)
	var out []string
	for engine, failure := range failures {
		needed := slices.ContainsFunc(managed, func(i store.Instance) bool {
			return i.ParentID == "" && instance.EngineOf(i.Kind) == engine
		})
		if slices.Contains(missing, engine) && !needed {
			continue
		}
		out = append(out, fmt.Sprintf("%s: %s", engine, failure))
	}
	slices.Sort(out)
	return out
}

// view is everything on the node at one moment.
type view struct {
	instances []Instance
	failures  map[instance.Engine]string
	down      []string                // those of them that are worth a warning
	inside    map[string]agent.Inside // by ID of the instance that runs the engines
	unheard   []string                // which engines do not answer inside the instances
}

// warnings names the engines that do not answer.
func (v view) warnings() []string { return slices.Concat(v.down, v.unheard) }

func (s *Service) look(ctx context.Context) (view, error) {
	parents, err := s.store.Parents(ctx)
	if err != nil {
		return view{}, err
	}
	began := time.Now()
	return s.assemble(ctx, began, s.agent.Inventory(ctx, parents))
}

// assemble puts together what runs and what is wanted. began is when the
// inventory did.
func (s *Service) assemble(ctx context.Context, began time.Time, inventory agent.Inventory) (view, error) {
	managed, err := s.store.Instances(ctx)
	if err != nil {
		return view{}, err
	}
	recent, err := s.store.OpenSince(ctx, began)
	if err != nil {
		return view{}, err
	}
	doing := map[string]instance.Action{}
	// An instance that an operation was changing during the inventory may have
	// been seen halfway, or before it existed: that is no drift.
	changing := map[string]bool{}
	for _, op := range recent {
		changing[op.InstanceID] = true
		if op.FinishedAt.IsZero() {
			doing[op.InstanceID] = op.Action
		}
	}

	adoptions, err := s.store.OpenAdoptions(ctx)
	if err != nil {
		return view{}, err
	}
	v := view{
		failures: inventory.Failures, down: warnings(ctx, s.agent, managed, inventory.Failures),
		inside: inventory.Inside, unheard: insideFailures(managed, inventory.Inside),
	}
	var matched map[int]store.Instance
	inventory.Instances, matched = match(managed, adoptions, inventory.Instances)
	for _, a := range adoptions {
		for _, item := range a.Items {
			changing[item.InstanceID] = true
		}
	}
	seen := map[string]bool{}
	for pos, o := range inventory.Instances {
		if i, ok := matched[pos]; ok {
			seen[i.ID] = true
			merged := merge(i, o, doing[i.ID])
			merged.changing = changing[i.ID] || changing[i.ParentID]
			if !merged.changing {
				merged.Drift = reconcile.Drift(i, &o)
			}
			v.instances = append(v.instances, merged)
			continue
		}
		ownership := External
		if o.Marker != nil {
			ownership = Orphan
		}
		v.instances = append(v.instances, Instance{Observed: o, Ownership: ownership, actual: o.State})
	}
	for _, i := range managed {
		if seen[i.ID] {
			continue
		}
		state, drift := instance.Absent, reconcile.Drift(i, nil)
		off := inventory.Inside[i.ParentID].Off
		switch {
		case off:
			state, drift = instance.Stopped, ""
		case !inventory.Tells(i.ParentID, i.Kind):
			state, drift = instance.Unknown, ""
		}
		merged := merge(i, instance.Observed{
			Kind: i.Kind, Parent: i.ParentID, State: state, Image: i.Spec.Image, VCPU: i.Spec.VCPU, Memory: i.Spec.Memory, CreatedAt: i.CreatedAt,
		}, doing[i.ID])
		merged.changing, merged.parentOff = changing[i.ID] || changing[i.ParentID], off
		if !merged.changing {
			merged.Drift = drift
		}
		v.instances = append(v.instances, merged)
	}
	names := map[string]string{}
	for _, i := range managed {
		names[i.ID] = i.Name
	}
	for pos, i := range v.instances {
		v.instances[pos].Within = names[i.Parent]
		if i.record != nil {
			v.instances[pos].Origin = names[i.record.OriginID]
		}
		if i.NetworkOf == "" {
			continue
		}
		for _, holder := range v.instances {
			if holder.Parent != i.Parent || holder.Kind != i.Kind || holder.EngineID != i.NetworkOf {
				continue
			}
			v.instances[pos].Holder = holder.Name
			if len(i.Addresses) == 0 { // it answers at the address of the other
				v.instances[pos].Addresses = holder.Addresses
			}
		}
	}
	slices.SortFunc(v.instances, func(a, b Instance) int {
		// What runs inside an instance follows it.
		return cmp.Or(
			cmp.Compare(cmp.Or(a.Within, a.Name), cmp.Or(b.Within, b.Name)),
			cmp.Compare(a.Within, b.Within), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Kind, b.Kind),
		)
	})
	return v, nil
}

// merge shows an instance under the name VirtualFleet knows, with the progress of the
// operation under way, if any.
func merge(i store.Instance, o instance.Observed, action instance.Action) Instance {
	observed := o
	o.Name = i.Name
	if i.Kind == instance.VM {
		o.Ports = i.Spec.Ports // the proxy opens them, and libvirt does not know
	}
	if o.CreatedAt.IsZero() { // libvirt does not know
		o.CreatedAt = i.CreatedAt
	}
	actual := o.State
	switch action {
	case instance.Create, instance.Clone:
		o.State = instance.Creating
	case instance.Stop, instance.Delete:
		o.State = instance.Stopping
	case instance.Restart, instance.Restore, instance.Recover, instance.Revert, instance.Adopt, instance.Release:
		o.State = instance.Restarting
	}
	return Instance{
		Observed: o, ID: i.ID, Group: i.Group, Ownership: Managed, record: &i, doing: action, actual: actual, observed: observed,
		Description: i.Spec.Description, Tags: i.Spec.Tags, Protected: i.Spec.Protected, Runs: i.Spec.Inside,
	}
}

// Instances lists what runs on the node, managed or not (EF-01, EF-30).
func (s *Service) Instances(ctx context.Context, f Filter) (InstanceList, error) {
	v, err := s.look(ctx)
	if err != nil {
		return InstanceList{}, err
	}
	items := slices.DeleteFunc(v.instances, func(i Instance) bool {
		return f.Kind != "" && i.Kind != f.Kind || f.Group != "" && i.Group != f.Group || f.Ownership != "" && i.Ownership != f.Ownership
	})
	return InstanceList{Items: items, Warnings: v.warnings()}, nil
}

// find resolves a name. Managed instances win: their names are unique, whereas
// an external VM and an external container may share one.
func (v view) find(name string, kind instance.Kind) (Instance, error) {
	var found []Instance
	for _, i := range v.instances {
		if i.Name != name || kind != "" && i.Kind != kind {
			continue
		}
		if i.Ownership == Managed {
			return i, nil
		}
		found = append(found, i)
	}
	switch len(found) {
	case 0:
		err := instance.Errorf(instance.CodeNotFound, "no instance is named %q", name)
		if w := v.warnings(); len(w) > 0 {
			err.Message += fmt.Sprintf(" (but some engines do not answer: %v)", w)
		}
		return Instance{}, err
	case 1:
		return found[0], nil
	default:
		return Instance{}, instance.Errorf(instance.CodeAmbiguous, "%q is both a VM and a container: give the type", name)
	}
}

// Instance describes one instance (EF-02).
func (s *Service) Instance(ctx context.Context, name string, kind instance.Kind) (InstanceDetails, error) {
	v, err := s.look(ctx)
	if err != nil {
		return InstanceDetails{}, err
	}
	i, err := v.find(name, kind)
	if err != nil {
		return InstanceDetails{}, err
	}
	out := InstanceDetails{Instance: i, Events: s.hub.latest(i.Kind, i.Name, latestShown)}
	if i.EngineID != "" {
		in, err := s.within(ctx, i.Parent)
		if err == nil {
			out.Details, err = s.agent.Describe(ctx, in, i.Kind, i.EngineID)
		}
		if err != nil && instance.CodeOf(err) != instance.CodeNotFound { // deleted meanwhile
			return InstanceDetails{}, err
		}
	}
	if i.Ownership != Managed {
		out.Details.Consoles = nil // read-only (ADR-0008)
		return out, nil
	}
	if i.Kind == instance.Container && !administers(ctx) && (out.Details.ReachesNode || i.record.Spec.ReachesNode()) {
		out.Details.Consoles = nil
	}
	if i.record.Spec.User != "" {
		out.Details.User = i.record.Spec.User
	}
	if i.Kind == instance.VM && len(out.Details.Networks) > 0 {
		out.Details.Networks[0].Fixed, _, _ = strings.Cut(i.record.Spec.IP, "/")
	}
	out.Inside = v.engines(i)
	out.PasswordLogin = i.record.Spec.PasswordHash != ""
	out.Spec = new(i.record.Spec.Clone())
	if out.Operations, err = s.store.Operations(ctx, i.ID, latestShown); err != nil {
		return InstanceDetails{}, err
	}
	record, err := s.store.InstanceByName(ctx, i.Name)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return InstanceDetails{}, err
	}
	out.Wanted = record.Wanted
	out.Scripts, err = s.store.Runs(ctx, i.ID)
	return out, err
}

// checkCreate applies every rule of a creation. It changes nothing.
func (s *Service) checkCreate(ctx context.Context, req CreateRequest) (CreateRequest, error) {
	v, err := s.look(ctx)
	if err != nil {
		return req, err
	}
	if err := checkInstanceName(req.Name); err != nil {
		return req, err
	}
	parent, err := v.parent(req.Name, req.Kind)
	if err != nil {
		return req, err
	}
	if parent != nil {
		req.parentID = parent.ID
		fill(&req.Group, parent.Group)
	}
	fill(&req.Group, instance.DefaultGroup)
	if err := checkName("group", req.Group); err != nil {
		return req, err
	}
	if req.group, err = s.findGroup(ctx, req.Group); err != nil {
		return req, err
	}
	if req.Kind == instance.Container {
		if err := s.giveSecrets(ctx, req.Group, instance.Spec{}, &req.Spec, true); err != nil {
			return req, err
		}
	}
	if parent == nil {
		nets, err := s.groupNetworks(ctx)
		if err != nil {
			return req, err
		}
		if err := nets.place(req.group, req.Kind, &req.Spec, v); err != nil {
			return req, err
		}
	}
	if req, err = s.prepareScripts(ctx, req); err != nil {
		return req, err
	}
	if req, err = normalize(req); err != nil {
		return req, err
	}
	for _, i := range v.instances {
		if i.Name == req.Name {
			return req, nameTaken(i, s.agent.Info(ctx).Node)
		}
	}
	if err := v.checkOrder(req.record(), nil); err != nil {
		return req, err
	}
	if parent != nil {
		if err := checkNested(*parent, req.Kind, req.Spec); err != nil {
			return req, err
		}
	}
	if req.Kind == instance.VM {
		s.fillFirewall(ctx, req.parentID, &req.Spec)
		if err := s.checkFirewall(ctx, req.parentID, req.Spec); err != nil {
			return req, err
		}
		if err := s.checkVMPorts(ctx, v, "", req.Spec.Ports); err != nil {
			return req, err
		}
		if err := v.checkAddress("", req.parentID, req.Spec); err != nil {
			return req, err
		}
	} else if req.warnings, err = s.checkContainerPorts(ctx, v, "", req.parentID, nil, req.Spec.Ports); err != nil {
		return req, err
	}
	if req.Kind == instance.VM && parent == nil {
		req.warnings = append(req.warnings, s.exposure(ctx, req.Name, req.Spec)...)
	}
	req.warnings = append(req.warnings, s.memoryWarning(v, req.Name, req.parentID, 0, req.Spec.Memory)...)
	in, err := s.within(ctx, req.parentID)
	if err != nil {
		return req, err
	}
	valid := req.Spec
	if parent == nil {
		if valid, err = s.existing(ctx, req.group, req.Kind, req.Spec); err != nil {
			return req, err
		}
	}
	if err := s.agent.Validate(ctx, in, req.Kind, valid, nil); err != nil {
		return req, err
	}
	if err := s.checkRoom(ctx, []store.Instance{req.record()}); err != nil || parent != nil {
		return req, err // the storage that VirtualFleet knows is the one of the node
	}
	there := instance.Spec{}
	if req.Spec.Source == instance.SourceDisk {
		there.Source, there.Image = req.Spec.Source, req.Spec.Image
	}
	return req, s.checkSpace(ctx, req.Kind, there, req.Spec)
}

// nameTaken says what already bears the name (N-02).
func nameTaken(i Instance, node string) error {
	err := instance.Errorf(instance.CodeNameTaken, "the name %q is already taken by %s %s", i.Name, article(i.Ownership), describeKind(i.Kind))
	err.Details = map[string]string{"type": string(i.Kind), "ownership": string(i.Ownership), "node": node}
	if i.Group != "" {
		err.Message += fmt.Sprintf(" of group %q", i.Group)
		err.Details["group"] = i.Group
	}
	err.Message += fmt.Sprintf(" on node %q", node)
	return err
}

func article(o Ownership) string {
	if o == Managed {
		return "a managed"
	}
	return "an " + string(o)
}

func describeKind(k instance.Kind) string {
	if k == instance.VM {
		return "VM"
	}
	return "container"
}

// record is the instance that a request asks for, without its ID.
func (r CreateRequest) record() store.Instance {
	return store.Instance{Kind: r.Kind, Name: r.Name, Group: r.Group, Spec: r.Spec, Wanted: instance.Running, ParentID: r.parentID}
}

// PlanCreate says what Create would do (C-05).
func (s *Service) PlanCreate(ctx context.Context, req CreateRequest) (Plan, error) {
	req, err := s.checkCreate(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	kind := describeKind(req.Kind)
	actions := []string{fmt.Sprintf("create %s %s from image %s in group %s", kind, req.Name, req.Spec.Image, req.Group)}
	if req.Spec.Guarded() {
		actions = append(actions, describeGuard(req.Name, req.Spec))
	}
	plan := Plan{Warnings: req.warnings, Actions: append(actions, fmt.Sprintf("start %s %s", kind, req.Name))}
	for _, r := range req.runs {
		plan.Actions = append(plan.Actions, fmt.Sprintf("run the script %s in it, as root", r.Script))
	}
	return plan, nil
}

// Create records a new instance, which will be created and started.
func (s *Service) Create(ctx context.Context, req CreateRequest) (Operation, error) {
	req, err := s.checkCreate(ctx, req)
	if err != nil {
		return Operation{}, err
	}
	if req.Password != "" {
		if req.Spec.PasswordHash, err = hashPassword(req.Kind, req.Password); err != nil {
			return Operation{}, err
		}
	}
	if err := s.ensureNetwork(ctx, req.group, req.Kind, req.Spec); err != nil {
		return Operation{}, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond) // the precision of the state
	i := req.record()
	i.ID, i.CreatedAt = uuid.NewV4().String(), now
	for n := range req.runs {
		req.runs[n].InstanceID = i.ID
	}
	op, err := s.create(ctx, i, newOperation(ctx, i, instance.Create, store.Params{Rollout: req.rollout}, now), req.runs...)
	op.Warnings = req.warnings
	if len(req.runs) > 0 && err == nil {
		s.setups.wake()
	}
	return op, err
}

// hashPassword gives what the system of a VM keeps of a password.
func hashPassword(kind instance.Kind, password string) (string, error) {
	if kind != instance.VM {
		return "", invalid("a password only applies to a VM")
	}
	if err := checkPassword(password); err != nil {
		return "", err
	}
	// The systems of the catalog all read bcrypt, as every libxcrypt does.
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hash the password: %w", err)
	}
	return string(hash), nil
}

// newOperation prepares an operation. Its actor is the one of the context, or
// VirtualFleet itself.
func newOperation(ctx context.Context, i store.Instance, action instance.Action, params store.Params, now time.Time) Operation {
	actor, ok := access.Of(ctx)
	if !ok {
		actor.Kind = access.VirtualFleet
	}
	return Operation{
		Actor: access.Actor{Kind: actor.Kind, Name: actor.Name},
		ID:    uuid.NewV7().String(), InstanceID: i.ID, Instance: i.Name, Kind: i.Kind,
		Action: action, Params: params, Status: store.Pending, CreatedAt: now,
	}
}

func (s *Service) recorded(op Operation) {
	s.notifier().OperationChanged(op)
	s.reconciler.Wake()
}

// checkAction finds the target and refuses anything VirtualFleet did not create.
func (s *Service) checkAction(ctx context.Context, req ActionRequest) (store.Instance, error) {
	i, err := s.store.InstanceByName(ctx, req.Name)
	if err == nil && (req.Kind == "" || req.Kind == i.Kind) {
		return i, nil
	}
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.Instance{}, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return store.Instance{}, err
	}
	other, err := v.find(req.Name, req.Kind)
	if err != nil {
		return store.Instance{}, err
	}
	return store.Instance{}, instance.Errorf(instance.CodeReadOnly,
		"%s %q was not created by VirtualFleet (%s): it is read-only", describeKind(other.Kind), other.Name, other.Ownership)
}

// PlanAction says what Act would do (C-05).
func (s *Service) PlanAction(ctx context.Context, req ActionRequest) (Plan, error) {
	i, err := s.checkAction(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	if req.Forget {
		if err := s.checkDelete(ctx, i); err != nil {
			return Plan{}, err
		}
		parent, _ := instance.SplitName(i.Name)
		line := "forget %s %s: %s does not answer in %s, so nothing is deleted there"
		return Plan{Actions: []string{fmt.Sprintf(line, describeKind(i.Kind), i.Name, instance.EngineOf(i.Kind), parent)}}, s.checkForget(ctx, i)
	}
	if err := s.reachable(ctx, i); err != nil {
		return Plan{}, err
	}
	plan := Plan{Actions: []string{fmt.Sprintf("%s %s %s", req.Action, describeKind(i.Kind), i.Name)}}
	if len(i.Spec.Inside) > 0 && req.Action != instance.Start {
		v, err := s.look(ctx)
		if err != nil {
			return Plan{}, err
		}
		if err := v.protectedChild(i.ID); err != nil && req.Action == instance.Delete {
			return Plan{}, err
		}
		target, err := v.find(i.Name, i.Kind)
		if err != nil {
			return Plan{}, err
		}
		lines, stops, unlisted := v.touched(target, req.Action)
		plan.Actions, plan.Interrupts, plan.Unlisted = append(plan.Actions, lines...), stops, unlisted
	}
	if req.Action == instance.Restart || req.Action == instance.Start {
		sharers, err := s.managedSharers(ctx, i, req.Action)
		for _, o := range sharers {
			plan.Actions = append(plan.Actions, fmt.Sprintf("restart container %s, which uses its network", o.Name))
		}
		return plan, err
	}
	if req.Action != instance.Delete {
		return plan, nil
	}
	if err := s.checkDelete(ctx, i); err != nil {
		return Plan{}, err
	}
	also, err := s.dependents(ctx, i)
	if err != nil {
		return Plan{}, err
	}
	snapshots, err := s.store.Snapshots(ctx, i.ID)
	if err != nil {
		return Plan{}, err
	}
	if len(snapshots) > 0 {
		plan.Actions = append(plan.Actions, fmt.Sprintf("delete its snapshots (%d)", len(snapshots)))
	}
	for _, replica := range also.replicas {
		plan.Actions = append(plan.Actions, fmt.Sprintf("%s %s %s, its replica", req.Action, describeKind(replica.Kind), replica.Name))
	}
	for _, e := range also.entrypoints {
		plan.Actions = append(plan.Actions, closing(e))
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return Plan{}, err
	}
	volumes, err := s.agent.Owned(ctx, target)
	if err != nil {
		return Plan{}, err
	}
	verb := "delete"
	if req.KeepVolumes {
		verb = "keep"
	}
	plan.Volumes = volumes
	for _, volume := range volumes {
		plan.Actions = append(plan.Actions, fmt.Sprintf("%s volume %s", verb, volume))
	}
	return plan, nil
}

// Act records a change to a managed instance.
func (s *Service) Act(ctx context.Context, req ActionRequest) (Operation, error) {
	i, err := s.checkAction(ctx, req)
	if err != nil {
		return Operation{}, err
	}
	var wanted instance.State
	switch req.Action {
	case instance.Start, instance.Restart:
		wanted = instance.Running
	case instance.Stop, instance.Delete:
		wanted = instance.Stopped
	default:
		return Operation{}, invalid("unknown action %q", req.Action)
	}
	if req.Action == instance.Stop && req.Timeout != nil && *req.Timeout == 0 {
		switch op, err := s.store.ForceStop(ctx, i.ID); {
		case err == nil: // it was already stopping, and someone lost patience
			s.reconciler.Reconsider(op.ID)
			return op, nil
		case !errors.Is(err, store.ErrNotFound):
			return Operation{}, err
		}
	}
	if err := s.checkNotCopied(ctx, i.ID, i.Name); err != nil {
		return Operation{}, err
	}
	req.Forget = req.Forget && req.Action == instance.Delete
	check := s.reachable
	if req.Forget {
		check = s.checkForget
	}
	if err := check(ctx, i); err != nil {
		return Operation{}, err
	}
	op := newOperation(ctx, i, req.Action, store.Params{StopTimeout: req.Timeout, KeepVolumes: req.KeepVolumes, Forget: req.Forget, Rollout: req.rollout, After: req.after, DropData: req.dropData},
		time.Now().UTC().Truncate(time.Millisecond))
	operations := []Operation{op}
	begin := func() error { return s.store.Begin(ctx, op, wanted) }
	if req.Action == instance.Restart || req.Action == instance.Start {
		sharers, err := s.managedSharers(ctx, i, req.Action)
		if err != nil {
			return Operation{}, err
		}
		steps := []store.Step{{Operation: op, Wanted: wanted}}
		for _, o := range sharers {
			next := newOperation(ctx, *o.record, instance.Restart, store.Params{StopTimeout: req.Timeout, After: []string{op.ID}}, op.CreatedAt)
			operations, steps = append(operations, next), append(steps, store.Step{Operation: next})
		}
		begin = func() error { return s.store.BeginAll(ctx, steps...) }
	}
	if req.Action == instance.Delete {
		if err := s.checkDelete(ctx, i); err != nil {
			return Operation{}, err
		}
		if len(i.Spec.Inside) > 0 {
			v, err := s.look(ctx)
			if err == nil {
				err = v.protectedChild(i.ID)
			}
			if err != nil {
				return Operation{}, err
			}
		}
		also, err := s.dependents(ctx, i)
		if err != nil {
			return Operation{}, err
		}
		if len(also.replicas)+len(also.entrypoints) > 0 {
			// The replicas go first: they use the volumes of the origin.
			operations = nil
			for _, r := range also.replicas {
				replica := newOperation(ctx, r, instance.Delete, store.Params{StopTimeout: req.Timeout}, op.CreatedAt)
				operations = append(operations, replica)
				op.Params.After = append(op.Params.After, replica.ID)
			}
			operations = append(operations, op)
			begin = func() error { return s.store.DeleteOrigin(ctx, operations) }
		}
	}
	switch err := begin(); {
	case errors.Is(err, store.ErrBusy):
		return Operation{}, busy(err, i.Name)
	case errors.Is(err, store.ErrNotFound):
		return Operation{}, instance.Errorf(instance.CodeNotFound, "%q has just been deleted", i.Name)
	case err != nil:
		return Operation{}, err
	}
	for _, o := range operations {
		s.recorded(o)
	}
	s.registrar.wake() // its entrypoints are gone
	return op, nil
}

func checkProtected(i store.Instance) error {
	if !i.Spec.Protected {
		return nil
	}
	return instance.Errorf(instance.CodeProtected, "%q is protected against deletion: remove the protection first", i.Name)
}

// managedSharers lists the running containers that use the network of another:
// they lose it when that one stops, until it runs and they restart too.
func (s *Service) managedSharers(ctx context.Context, i store.Instance, action instance.Action) ([]Instance, error) {
	if i.Kind != instance.Container {
		return nil, nil
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	holder, err := v.find(i.Name, i.Kind)
	if err != nil {
		return nil, err
	}
	if action == instance.Start && holder.runs() {
		return nil, nil // it lost nothing
	}
	return slices.DeleteFunc(v.sharers([]Instance{holder}), func(o Instance) bool { return o.Ownership != Managed || !o.runs() }), nil
}

// dependents is what goes away with an instance.
type dependents struct {
	replicas    []store.Instance
	entrypoints []store.Entrypoint
}

func (s *Service) dependents(ctx context.Context, i store.Instance) (dependents, error) {
	var out dependents
	open, err := s.store.Open(ctx)
	if err != nil {
		return out, err
	}
	all, err := s.store.Instances(ctx)
	if err != nil {
		return out, err
	}
	for _, other := range all {
		leaving := slices.ContainsFunc(open, func(op Operation) bool { return op.InstanceID == other.ID && op.Action == instance.Delete })
		if other.OriginID == i.ID && !leaving {
			out.replicas = append(out.replicas, other)
		}
	}
	entrypoints, err := s.store.Entrypoints(ctx)
	for _, e := range entrypoints {
		if e.TargetID == i.ID {
			out.entrypoints = append(out.entrypoints, e)
		}
	}
	return out, err
}

// Operations returns the latest operations on any instance, most recent first.
func (s *Service) Operations(ctx context.Context, limit int) ([]Operation, error) {
	return s.store.LatestOperations(ctx, limit)
}

// Operation returns an operation, waiting at most wait for it to end.
func (s *Service) Operation(ctx context.Context, id string, wait time.Duration) (Operation, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := s.hub.subscribe(ctx) // before reading, not to miss the end
	timeout := time.After(wait)
	for {
		op, err := s.store.Operation(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return Operation{}, instance.Errorf(instance.CodeNotFound, "no operation %q", id)
		}
		if err != nil || op.Done() || wait == 0 {
			return op, err
		}
		for relevant := false; !relevant; {
			select {
			case e, ok := <-events:
				if !ok {
					return op, nil // stopping
				}
				relevant = e.Kind == OperationEvent && e.Instance == op.Instance
			case <-timeout:
				return op, nil
			}
		}
	}
}
