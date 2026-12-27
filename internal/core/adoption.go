package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	maxAdopted    = 50
	adoptionCheck = 30 * time.Second // in case a signal was lost
)

// AdoptionRequest asks to take over instances that VirtualFleet did not create.
type AdoptionRequest struct {
	Instances []AdoptionChoice
	Group     string
	// Restart accepts that they stop for a while.
	Restart bool
}

// AdoptionChoice is an instance to adopt.
type AdoptionChoice struct {
	Name string
	Kind instance.Kind // only needed to tell a VM and a container apart
	As   string        // its new name, chosen by VirtualFleet when empty
}

// AdoptionPlan says what an adoption would do.
type AdoptionPlan struct {
	Group string
	Items []AdoptionItem // in the order of the work
	// Problems keep the adoption from starting.
	Problems []AdoptionProblem
	Pause    time.Duration // the longest one
	Projects []ComposeProject
}

// AdoptionItem is what happens to one instance.
type AdoptionItem struct {
	instance.Adoptable
	Name   string // the one it has
	As     string // the one it takes
	Holder string // the new name of the container whose network it uses
	// Sharers are the new names of the containers that use its network.
	Sharers []string
	// Warning says why VirtualFleet would refuse one of its settings, which stays.
	Warning string
}

// AdoptionProblem is a reason not to start.
type AdoptionProblem struct {
	Code     string
	Instance string
	Other    string // the instance that it is about, if any
	Message  string
}

// The problems, besides the obstacles of the engines.
const (
	ProblemHolder   = "needs_holder"         // it uses the network of another one
	ProblemSharer   = "needs_sharer"         // another one uses its network
	ProblemOccupied = "used_by_virtualfleet" // by an instance that VirtualFleet manages
	ProblemName     = "name"
	ProblemTaken    = "name_taken"
	ProblemGroup    = "group" // it does not let the instance in
)

// ComposeProject is where the instances come from. Its files stay.
type ComposeProject struct {
	Name  string
	Files []string
	Rest  []string // the containers of the project that stay out
}

// AdoptionStatus is the progress of an adoption.
type AdoptionStatus string

// The statuses of an adoption.
const (
	AdoptionRunning AdoptionStatus = "running"
	AdoptionPaused  AdoptionStatus = "paused" // a step failed: someone must decide
	AdoptionDone    AdoptionStatus = "done"
	AdoptionUndone  AdoptionStatus = "undone"
)

// Adoption is an adoption in progress, or ended.
type Adoption struct {
	store.Adoption
	Status AdoptionStatus
	// Doing is the action under way on each instance, by ID.
	Doing map[string]instance.Action
	// CanUndo says that what the instances were is still there.
	CanUndo bool
}

var obstacles = map[instance.Obstacle]string{
	instance.Swarm:      "Docker Swarm runs it, and would make another one",
	instance.AutoRemove: "it is made to disappear as soon as it stops",
	instance.SharesMore: "it uses the processes or the memory of another container",
	instance.PausedNow:  "it is paused: resume it or stop it first",
	instance.Transient:  "libvirt forgets it when it stops: define it first",
}

// match finds the managed instances in the inventory. While an adoption goes on,
// what an instance was stands for it, until VirtualFleet has made its copy.
func match(managed []store.Instance, adoptions []store.Adoption, observed []instance.Observed) ([]instance.Observed, map[int]store.Instance) {
	former := map[string]store.Instance{} // by engine ID
	for _, a := range adoptions {
		for _, item := range a.Items {
			if i := slices.IndexFunc(managed, func(m store.Instance) bool { return m.ID == item.InstanceID }); i >= 0 {
				former[item.Origin.EngineID] = managed[i]
			}
		}
	}
	list := slices.DeleteFunc(slices.Clone(observed), func(o instance.Observed) bool {
		i, adopted := former[o.EngineID]
		return adopted && o.Parent == "" && slices.ContainsFunc(observed, func(c instance.Observed) bool {
			return c.Parent == "" && c.EngineID != o.EngineID && c.Marker != nil && c.Marker.ID == i.ID
		})
	})
	matched := reconcile.Match(managed, list)
	for pos, o := range list {
		if i, adopted := former[o.EngineID]; adopted && o.Parent == "" && matched[pos].ID == "" {
			matched[pos] = i
		}
	}
	return list, matched
}

// PlanAdoption says what Adopt would do.
func (s *Service) PlanAdoption(ctx context.Context, req AdoptionRequest) (AdoptionPlan, error) {
	if req.Group == "" {
		req.Group = instance.DefaultGroup
	}
	out := AdoptionPlan{Group: req.Group}
	if err := checkName("group", req.Group); err != nil {
		return out, err
	}
	if len(req.Instances) == 0 || len(req.Instances) > maxAdopted {
		return out, invalid("choose between 1 and %d instances to adopt", maxAdopted)
	}
	v, err := s.look(ctx)
	if err != nil {
		return out, err
	}
	chosen, err := v.adoptable(req.Instances)
	if err != nil {
		return out, err
	}
	names := v.newNames(chosen)
	for n, i := range chosen {
		found, err := s.agent.Examine(ctx, i.Kind, i.EngineID)
		if err != nil {
			return out, err
		}
		item := AdoptionItem{Adoptable: found, Name: i.Name}
		if item.As = req.Instances[n].As; item.As == "" {
			item.As = names.propose(i, found.Service)
		}
		out.problem(item.Name, "", string(found.Obstacle), obstacles[found.Obstacle])
		if err := checkName("name", item.As); err != nil {
			out.problem(item.Name, "", ProblemName, err.Error())
		} else if !names.take(item.As, i) {
			out.problem(item.Name, item.As, ProblemTaken, fmt.Sprintf("the name %q is already taken", item.As))
		}
		out.Items = append(out.Items, item)
	}
	out.share(v, chosen)
	for i := range out.Items {
		out.Items[i].prepare()
		out.Pause = max(out.Pause, out.Items[i].Pause)
	}
	out.projects(v)
	return out, s.checkGroup(ctx, &out)
}

// checkGroup makes sure that the group lets the instances in, as they are: an
// adoption changes no setting.
func (s *Service) checkGroup(ctx context.Context, p *AdoptionPlan) error {
	g, err := s.findGroup(ctx, p.Group)
	if err != nil {
		return err
	}
	nets, err := s.groupNetworks(ctx)
	if err != nil {
		return err
	}
	list := make([]store.Instance, len(p.Items))
	for n, item := range p.Items {
		list[n] = store.Instance{ID: item.ID, Kind: item.Kind, Name: item.As, Group: p.Group, Spec: item.Spec}
		if g.Config.Isolated {
			p.problem(item.Name, "", ProblemGroup, fmt.Sprintf("the group %q is isolated, and an adoption keeps the network of an instance: adopt it in another group, then move it", g.Name))
			continue
		}
		for _, name := range append([]string{item.Spec.Network}, item.Spec.NICs...) {
			if err := nets.checkForeign(g.Name, item.Kind, name); err != nil {
				p.problem(item.Name, "", ProblemGroup, err.Error())
			}
		}
	}
	if err := s.checkRoom(ctx, list); instance.CodeOf(err) == instance.CodeQuota && len(p.Items) > 0 {
		p.problem(p.Items[0].Name, "", ProblemGroup, err.Error())
	} else if err != nil {
		return err
	}
	return nil
}

func (p *AdoptionPlan) problem(name, other, code, message string) {
	if code != "" {
		p.Problems = append(p.Problems, AdoptionProblem{Code: code, Instance: name, Other: other, Message: message})
	}
}

// adoptable finds the instances that were asked for.
func (v view) adoptable(choices []AdoptionChoice) ([]Instance, error) {
	out := make([]Instance, 0, len(choices))
	for _, c := range choices {
		i, err := v.find(c.Name, c.Kind)
		if err != nil {
			return nil, err
		}
		if i.Ownership == Managed {
			return nil, invalid("VirtualFleet already manages %q", i.Name)
		}
		if i.Parent != "" {
			return nil, invalid("%q runs inside %q: VirtualFleet only adopts what runs on the node", i.Name, i.Within)
		}
		if slices.ContainsFunc(out, func(o Instance) bool { return o.EngineID == i.EngineID }) {
			return nil, invalid("%q is given twice", i.Name)
		}
		out = append(out, i)
	}
	return out, nil
}

// newNames holds the names that are taken, by the engine ID of the instance that
// has each one. An adoption works on one instance at a time: the name of another
// one is not free yet, even if it will change.
type newNames map[string]string

func (v view) newNames(chosen []Instance) newNames {
	taken := newNames{}
	for _, i := range chosen {
		taken[i.Name] = i.EngineID
	}
	for _, i := range v.instances {
		if !slices.ContainsFunc(chosen, func(c Instance) bool { return c.EngineID == i.EngineID && c.Kind == i.Kind && i.Parent == "" }) {
			taken[i.Name] = ""
		}
	}
	return taken
}

func (n newNames) free(name string, i Instance) bool {
	owner, taken := n[name]
	return !taken || owner == i.EngineID && name == i.Name
}

func (n newNames) take(name string, i Instance) bool {
	if !n.free(name, i) {
		return false
	}
	n[name] = "" // for good
	return true
}

// propose keeps a name that follows the rules, and gives another one otherwise
// (N-06). The name of a Compose service is the one that people know.
func (n newNames) propose(i Instance, service string) string {
	valid := checkName("name", i.Name) == nil
	if valid && n.free(i.Name, i) {
		return i.Name
	}
	base := slug(i.Name)
	if !valid && service != "" {
		base = slug(service)
	}
	if !n.free(base, i) {
		base = slug(i.Name)
	}
	out := base
	for number := 2; !n.free(out, i); number++ {
		suffix := "-" + strconv.Itoa(number)
		out = strings.TrimRight(base[:min(len(base), maxNameLength-len(suffix))], "-") + suffix
	}
	return out
}

// slug turns any text into a name.
func slug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if s := b.String(); s != "" && !strings.HasSuffix(s, "-") {
			b.WriteByte('-')
		}
	}
	out := strings.ReplaceAll(b.String()+"-", replicaInfix, "-")
	if out[0] < 'a' || out[0] > 'z' {
		out = "i-" + out
	}
	out = strings.TrimRight(out[:min(len(out), maxNameLength)], "-")
	if out == "i" && text != "i" {
		return "instance"
	}
	return out
}

// share keeps together the containers that use one network, the one that has it
// first: nothing may ever get out by another way (EF-34).
func (p *AdoptionPlan) share(v view, chosen []Instance) {
	at := map[string]int{} // position by engine ID
	for n, i := range chosen {
		at[i.EngineID] = n
	}
	for n, i := range chosen {
		item := &p.Items[n]
		if i.NetworkOf != "" {
			holder := slices.IndexFunc(v.instances, func(h Instance) bool { return h.Parent == "" && h.Kind == i.Kind && h.EngineID == i.NetworkOf })
			switch position, selected := at[i.NetworkOf]; {
			case selected:
				item.Holder = p.Items[position].As
				p.Items[position].Sharers = append(p.Items[position].Sharers, item.As)
			case holder >= 0 && v.instances[holder].Ownership == Managed:
				item.Holder = v.instances[holder].Name
			case holder < 0:
				p.problem(i.Name, "", ProblemHolder, "the container whose network it uses no longer exists")
			case !item.Recreated:
				item.Holder = v.instances[holder].Name
			default:
				other := v.instances[holder].Name
				p.problem(i.Name, other, ProblemHolder, fmt.Sprintf("%s uses the network of %s: adopt them together, or %s loses its access", i.Name, other, i.Name))
			}
			item.Spec.ShareNetwork = item.Holder
		}
		if !item.Recreated {
			continue
		}
		for _, other := range v.sharers([]Instance{i}) {
			if n, selected := at[other.EngineID]; selected && p.Items[n].Recreated {
				continue
			}
			code, message := ProblemSharer, fmt.Sprintf("%s uses the network of %s: adopt them together, or %s loses its access", other.Name, i.Name, other.Name)
			if other.Ownership != External { // it would not be created again
				code, message = ProblemOccupied, fmt.Sprintf("%s, which VirtualFleet created, uses the network of %s: give it another network first", other.Name, i.Name)
			}
			p.problem(i.Name, other.Name, code, message)
		}
	}
	var order []AdoptionItem
	done := make([]bool, len(p.Items))
	var visit func(n int, pause time.Duration)
	visit = func(n int, pause time.Duration) {
		if done[n] {
			return
		}
		done[n] = true
		item := p.Items[n]
		if item.Kind == instance.VM && item.As == item.Name || !item.Origin.Running {
			item.Pause = 0
		} else {
			item.Pause += pause // it has no network while the other one changes
		}
		order = append(order, item)
		for next, i := range chosen {
			if i.NetworkOf != "" && i.NetworkOf == chosen[n].EngineID {
				visit(next, item.Pause)
			}
		}
	}
	for n, i := range chosen {
		if _, selected := at[i.NetworkOf]; !selected {
			visit(n, 0)
		}
	}
	for n := range chosen { // should two containers use each other
		visit(n, 0)
	}
	p.Items = order
}

// prepare writes the settings the way VirtualFleet does.
func (i *AdoptionItem) prepare() {
	checked := i.Spec.Clone()
	if err := checkSpec(i.Kind, &checked); err != nil && i.Obstacle == "" {
		i.Warning = err.Error()
	}
	tidy(&i.Spec)
}

func (p *AdoptionPlan) projects(v view) {
	for _, item := range p.Items {
		if item.Project == "" || slices.ContainsFunc(p.Projects, func(c ComposeProject) bool { return c.Name == item.Project }) {
			continue
		}
		project := ComposeProject{Name: item.Project, Files: item.Files}
		for _, i := range v.instances {
			if i.Parent == "" && i.Ownership != Managed && i.Project == item.Project && !slices.ContainsFunc(p.Items, func(o AdoptionItem) bool { return o.Origin.EngineID == i.EngineID }) {
				project.Rest = append(project.Rest, i.Name)
			}
		}
		p.Projects = append(p.Projects, project)
	}
}

// Interrupts names the instances that stop for a while.
func (p AdoptionPlan) Interrupts() []string {
	var out []string
	for _, i := range p.Items {
		if i.Pause > 0 {
			out = append(out, i.Name)
		}
	}
	return out
}

// Adopt takes over instances. The adopter does the work.
func (s *Service) Adopt(ctx context.Context, req AdoptionRequest) (Adoption, error) {
	s.adopter.lock.Lock()
	defer s.adopter.lock.Unlock()
	plan, err := s.PlanAdoption(ctx, req)
	if err != nil {
		return Adoption{}, err
	}
	if len(plan.Problems) > 0 {
		first := plan.Problems[0]
		err := invalid("%s cannot be adopted: %s", first.Instance, first.Message)
		var refusal *instance.Error
		if errors.As(err, &refusal) {
			refusal.Details = map[string]string{"problem": first.Code, "instance": first.Instance, "other": first.Other}
		}
		return Adoption{}, err
	}
	if stops := plan.Interrupts(); len(stops) > 0 && !req.Restart {
		return Adoption{}, changePlan{stops: stops}.needsRestart()
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	actor, ok := access.Of(ctx)
	if !ok {
		actor.Kind = access.VirtualFleet
	}
	a := store.Adoption{ID: uuid.NewV7().String(), Group: plan.Group, Goal: store.ToAdopt, Actor: access.Actor{Kind: actor.Kind, Name: actor.Name}, CreatedAt: now}
	var instances []store.Instance
	for _, item := range plan.Items {
		i := store.Instance{
			ID: item.ID, Kind: item.Kind, Name: item.As, Group: plan.Group, Spec: item.Spec, Wanted: instance.Stopped, CreatedAt: now,
		}
		if i.ID == "" {
			i.ID = uuid.NewV4().String()
		}
		if item.Origin.Running {
			i.Wanted = instance.Running
		}
		item.Origin.Recreated = item.Recreated
		instances = append(instances, i)
		a.Items = append(a.Items, store.Adopted{InstanceID: i.ID, Name: i.Name, Kind: i.Kind, Origin: item.Origin})
	}
	err = s.admit(ctx, instances, func() error { return s.store.BeginAdoption(ctx, a, instances) })
	if errors.Is(err, store.ErrNameTaken) {
		return Adoption{}, instance.Errorf(instance.CodeNameTaken, "one of the new names has just been taken")
	}
	if err != nil {
		return Adoption{}, err
	}
	s.adopter.changed("started")
	s.adopter.wake()
	return s.progress(ctx, a)
}

func (s *Service) progress(ctx context.Context, a store.Adoption) (Adoption, error) {
	open, err := s.store.Open(ctx)
	if err != nil {
		return Adoption{}, err
	}
	out := Adoption{Adoption: a, Status: AdoptionRunning, Doing: map[string]instance.Action{}}
	settling, failed := false, false
	for _, item := range a.Items {
		for _, op := range open {
			if op.InstanceID == item.InstanceID && instance.OfAdoption(op.Action) {
				out.Doing[item.InstanceID] = op.Action
				settling = settling || op.Action == instance.Settle
			}
		}
		settling = settling || item.Step == instance.Settle
		failed = failed || item.Failure != ""
	}
	switch {
	case !a.FinishedAt.IsZero() && a.Goal == store.ToUndo:
		out.Status = AdoptionUndone
	case !a.FinishedAt.IsZero():
		out.Status = AdoptionDone
	case failed && len(out.Doing) == 0:
		out.Status = AdoptionPaused
	}
	out.CanUndo = a.FinishedAt.IsZero() && a.Goal == store.ToAdopt && !settling
	return out, nil
}

// Adoptions returns the latest adoptions, newest first.
func (s *Service) Adoptions(ctx context.Context) ([]Adoption, error) {
	list, err := s.store.Adoptions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Adoption, len(list))
	for i, a := range list {
		if out[i], err = s.progress(ctx, a); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Adoption returns an adoption.
func (s *Service) Adoption(ctx context.Context, id string) (Adoption, error) {
	a, err := s.store.Adoption(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return Adoption{}, instance.Errorf(instance.CodeNotFound, "no adoption %q", id)
	}
	if err != nil {
		return Adoption{}, err
	}
	return s.progress(ctx, a)
}

// RetryAdoption tries again the step that failed.
func (s *Service) RetryAdoption(ctx context.Context, id string) (Adoption, error) {
	return s.resume(ctx, id, func(a Adoption) (store.Goal, error) {
		if a.Status != AdoptionPaused {
			return "", invalid("no step of this adoption failed: there is nothing to try again")
		}
		return a.Goal, nil
	})
}

// UndoAdoption puts everything back as it was.
func (s *Service) UndoAdoption(ctx context.Context, id string) (Adoption, error) {
	return s.resume(ctx, id, func(a Adoption) (store.Goal, error) {
		if !a.CanUndo {
			return "", invalid("this adoption can no longer be undone: what the instances were is gone, or already back")
		}
		for _, item := range a.Items {
			if err := s.checkNoSnapshots(ctx, item.InstanceID, item.Name, "undo its adoption"); err != nil {
				return "", err
			}
		}
		return store.ToUndo, nil
	})
}

func (s *Service) resume(ctx context.Context, id string, decide func(Adoption) (store.Goal, error)) (Adoption, error) {
	s.adopter.lock.Lock()
	defer s.adopter.lock.Unlock()
	a, err := s.Adoption(ctx, id)
	if err != nil {
		return a, err
	}
	goal, err := decide(a)
	if err != nil {
		return a, err
	}
	if err := s.store.ResumeAdoption(ctx, id, goal); err != nil {
		return a, err
	}
	s.adopter.changed("resumed")
	s.adopter.wake()
	return s.Adoption(ctx, id)
}

// busy explains why an instance takes no order for now.
func busy(err error, name string) error {
	if errors.Is(err, store.ErrAdopting) {
		return instance.Errorf(instance.CodeBusy, "the adoption of %q is not over", name)
	}
	return instance.Errorf(instance.CodeBusy, "another operation is in progress on %q", name)
}

// adopter goes through the adoptions, one step after the other. It only relies on
// the state: a restart of the server changes nothing.
type adopter struct {
	service *Service
	log     *slog.Logger
	lock    sync.Mutex // on the choice of the next step
	work    chan struct{}
}

func (a *adopter) wake() {
	select {
	case a.work <- struct{}{}:
	default: // already signaled
	}
}

func (a *adopter) changed(action string) {
	a.service.hub.publish(Event{Time: time.Now().UTC(), Kind: AdoptionEvent, Action: action})
}

func (a *adopter) run(ctx context.Context) {
	for {
		if err := a.round(ctx); err != nil && ctx.Err() == nil {
			a.log.Error("cannot go on with an adoption", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-a.work:
		case <-time.After(adoptionCheck):
		}
	}
}

func (a *adopter) round(ctx context.Context) error {
	a.lock.Lock()
	defer a.lock.Unlock()
	list, err := a.service.store.OpenAdoptions(ctx)
	if err != nil {
		return err
	}
	for _, one := range list {
		now, err := a.service.progress(ctx, one)
		if err != nil {
			return err
		}
		if now.Status != AdoptionRunning || len(now.Doing) > 0 {
			continue
		}
		if err := a.next(ctx, one); err != nil {
			return err
		}
	}
	return nil
}

// next begins the next step of an adoption, or ends it.
func (a *adopter) next(ctx context.Context, one store.Adoption) error {
	steps := []instance.Action{instance.Adopt, instance.Settle}
	if one.Goal == store.ToUndo {
		steps = []instance.Action{instance.Release}
	}
	for n, step := range steps {
		for _, item := range one.Items {
			if slices.Contains(steps[n:], item.Step) || item.Step == instance.Settle {
				continue
			}
			i := store.Instance{ID: item.InstanceID, Name: item.Name, Kind: item.Kind}
			op := newOperation(ctx, i, step, store.Params{Origin: &item.Origin}, time.Now().UTC().Truncate(time.Millisecond))
			op.Actor = one.Actor
			if err := a.service.store.Begin(ctx, op, ""); err != nil {
				return fmt.Errorf("%s %s: %w", step, item.Name, err)
			}
			a.service.recorded(op)
			a.changed(string(step))
			return nil
		}
	}
	if err := a.service.store.FinishAdoption(ctx, one.ID); err != nil {
		return err
	}
	a.changed("finished")
	return nil
}
