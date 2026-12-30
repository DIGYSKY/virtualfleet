package core

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// The registries are asked once a day which images have a newer version. What the
// node has is compared again far more often: it asks nobody.
const (
	imagesKey  = "images" // in the settings of the store
	imagesAge  = 24 * time.Hour
	imagesTurn = time.Minute
)

// publishedImage is what a registry answered for a name.
type publishedImage struct {
	Version string `json:"version"`
	// Had is the version that the node had then. Once it has another one, the
	// answer says nothing any more: what was downloaded may be newer.
	Had string `json:"had"`
}

type imagesState struct {
	LookedAt  time.Time                 `json:"looked_at"`
	Published map[string]publishedImage `json:"published,omitempty"`
}

// freshness keeps the list of the containers that do not run the latest version of
// their image.
type freshness struct {
	service *Service
	log     *slog.Logger
	early   chan struct{}

	lock sync.Mutex // one write of the state at a time

	mu    sync.Mutex
	stale map[string][]string // names of containers, by name of image
	known bool
}

func newFreshness(s *Service, log *slog.Logger) *freshness {
	return &freshness{service: s, log: log, early: make(chan struct{}, 1)}
}

// found returns the last comparison. known is false before the first one.
func (f *freshness) found() (map[string][]string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stale, f.known
}

func (f *freshness) run(ctx context.Context) {
	if err := f.recall(ctx); err != nil && ctx.Err() == nil {
		f.log.Error("cannot read the last versions of the images", "error", err)
	}
	for ctx.Err() == nil {
		if err := f.turn(ctx); err != nil && ctx.Err() == nil {
			f.log.Error("cannot compare the images", "error", err)
		}
		waitFor(ctx, f.early, imagesTurn)
	}
}

// recall gives back to the page of the images what was found before a restart.
func (f *freshness) recall(ctx context.Context) error {
	state, err := f.service.imagesState(ctx)
	if err != nil || len(state.Published) == 0 {
		return err
	}
	list, _ := f.service.agent.StoredImages(ctx, instance.Managed{})
	images := f.service.images
	images.mu.Lock()
	defer images.mu.Unlock()
	for _, i := range list {
		key := ImageRequest{i.Kind, i.Name}.key()
		if p, ok := state.Published[i.Name]; ok && i.Kind == instance.Container && p.Had == i.Version && images.latest[key] == "" {
			images.latest[key] = p.Version
		}
	}
	return nil
}

// turn asks the registries when it is time, then compares. With the alert off,
// nothing is asked: each question counts in the limit of a registry.
func (f *freshness) turn(ctx context.Context) error {
	s := f.service
	if s.Updating(ctx) {
		return nil // nothing is written that a return to the old version would forget
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	if !settings.Alerts.Image {
		f.keep(nil, false)
		return nil
	}
	state, err := s.imagesState(ctx)
	if err != nil {
		return err
	}
	if time.Since(state.LookedAt) >= imagesAge {
		if err := f.look(ctx); err != nil {
			return err
		}
	}
	stale, known, err := s.staleImages(ctx)
	if err != nil {
		return err
	}
	if !known {
		return nil // the engine does not answer: what was found stands
	}
	names := map[string][]string{}
	for image, list := range stale {
		for _, i := range list {
			names[image] = append(names[image], i.Name)
		}
	}
	// A container that is being changed is judged once it is done.
	before, _ := f.found()
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	for image, list := range before {
		for _, name := range list {
			if i, err := v.own(name); err == nil && i.changing && !slices.Contains(names[image], name) {
				names[image] = append(names[image], name)
				slices.Sort(names[image])
			}
		}
	}
	f.keep(names, true)
	return nil
}

func (f *freshness) keep(stale map[string][]string, known bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stale, f.known = stale, known
}

// look asks the registry of each image that a container uses.
func (f *freshness) look(ctx context.Context) error {
	s := f.service
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	list, failures := s.agent.StoredImages(ctx, instance.Managed{})
	if _, down := failures[instance.Docker]; down {
		return nil // tried again at the next turn
	}
	local := tagged(list)
	wanted := map[string]bool{}
	for _, i := range v.instances {
		if name, ok := followed(i); ok && local[name].Name != "" {
			wanted[name] = true
		}
	}
	found := s.askPublished(ctx, slices.Sorted(maps.Keys(wanted)))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return s.notePublished(ctx, found, list, func(state *imagesState) {
		state.LookedAt = time.Now().UTC()
		maps.DeleteFunc(state.Published, func(name string, _ publishedImage) bool { return !wanted[name] })
	})
}

// askPublished asks for the published version of each image. A registry that does
// not answer, or refuses because it was asked too much, gives nothing.
func (s *Service) askPublished(ctx context.Context, names []string) map[string]string {
	var wg sync.WaitGroup
	var mu sync.Mutex
	found := map[string]string{}
	slots := make(chan struct{}, checkers)
	for _, name := range names {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			req := ImageRequest{instance.Container, name}
			if err := s.latestImage(ctx, req); err != nil {
				s.freshness.log.Debug("cannot ask for the published version of an image", "image", name, "error", err)
				return
			}
			s.images.mu.Lock()
			version := s.images.latest[req.key()]
			s.images.mu.Unlock()
			mu.Lock()
			defer mu.Unlock()
			found[name] = version
		})
	}
	wg.Wait()
	return found
}

func (s *Service) imagesState(ctx context.Context) (imagesState, error) {
	var state imagesState
	err := s.store.Setting(ctx, imagesKey, &state)
	return state, err
}

// notePublished keeps what the registries answered, with what the node had.
func (s *Service) notePublished(ctx context.Context, found map[string]string, list []instance.StoredImage, also func(*imagesState)) error {
	s.freshness.lock.Lock()
	defer s.freshness.lock.Unlock()
	state, err := s.imagesState(ctx)
	if err != nil {
		return err
	}
	if state.Published == nil {
		state.Published = map[string]publishedImage{}
	}
	local := tagged(list)
	for name, version := range found {
		if had, ok := local[name]; ok {
			state.Published[name] = publishedImage{Version: version, Had: had.Version}
		}
	}
	if also != nil {
		also(&state)
	}
	return s.store.SetSetting(ctx, imagesKey, state)
}

// tagged indexes the images of containers by their names.
func tagged(list []instance.StoredImage) map[string]instance.StoredImage {
	out := map[string]instance.StoredImage{}
	for _, i := range list {
		if i.Kind == instance.Container && i.Name != "" {
			out[i.Name] = i
		}
	}
	return out
}

// followed gives the image that a container should run the latest version of.
// VirtualFleet can only act on its own containers, on the node. One that is told
// never to download keeps what it has.
func followed(i Instance) (string, bool) {
	if i.Kind != instance.Container || i.Parent != "" || i.Ownership != Managed || i.record == nil {
		return "", false
	}
	spec := i.record.Spec
	name := (ImageRequest{instance.Container, spec.Image}).tagged().Name
	if spec.Pull == "never" || name == "" || strings.Contains(name, "@") || strings.HasPrefix(name, compose.BuiltImages) {
		return "", false
	}
	return name, true
}

// behind lists, by image, the containers that do not run its latest version: the
// node has a newer one, or a registry publishes one.
func behind(instances []Instance, list []instance.StoredImage, published map[string]publishedImage) map[string][]Instance {
	local := tagged(list)
	out := map[string][]Instance{}
	for _, i := range instances {
		name, ok := followed(i)
		image := local[name]
		if !ok || image.Name == "" || i.EngineID == "" || i.Drift != "" {
			continue
		}
		p, asked := published[name]
		newer := asked && p.Had == image.Version && p.Version != image.Version && !slices.Contains(image.Also, p.Version)
		if newer || !slices.Contains(image.UsedBy, i.Name) {
			out[name] = append(out[name], i)
		}
	}
	for _, list := range out {
		slices.SortFunc(list, func(a, b Instance) int { return strings.Compare(a.Name, b.Name) })
	}
	return out
}

// staleImages compares the containers with what the node has and what was found.
// known is false when Docker does not say.
func (s *Service) staleImages(ctx context.Context) (map[string][]Instance, bool, error) {
	v, err := s.look(ctx)
	if err != nil {
		return nil, false, err
	}
	list, failures := s.agent.StoredImages(ctx, instance.Managed{})
	if _, down := failures[instance.Docker]; down {
		return nil, false, nil
	}
	if _, down := v.failures[instance.Docker]; down {
		return nil, false, nil
	}
	state, err := s.imagesState(ctx)
	if err != nil {
		return nil, false, err
	}
	return behind(v.instances, list, state.Published), true, nil
}

// planUpdateImage replaces the containers that do not run the latest version of an
// image by others, made from that version.
func (s *Service) planUpdateImage(ctx context.Context, name string) (changePlan, error) {
	req := (ImageRequest{instance.Container, name}).tagged()
	if req.Name == "" {
		return changePlan{}, invalid("the image is missing")
	}
	v, err := s.look(ctx)
	if err != nil {
		return changePlan{}, err
	}
	stale, known, err := s.staleImages(ctx)
	if err != nil {
		return changePlan{}, err
	}
	if !known {
		return changePlan{}, instance.Errorf(instance.CodeUnavailable, "docker does not answer")
	}
	list := stale[req.Name]
	if len(list) == 0 {
		return changePlan{}, invalid("no container of VirtualFleet runs an older version of %s: look for the newer versions first", req.Name)
	}
	// One that uses the network of another comes after it.
	slices.SortStableFunc(list, func(a, b Instance) int { return len(a.NetworkOf) - len(b.NetworkOf) })

	out := changePlan{actions: []string{"download the latest version of " + req.Name}}
	now := time.Now().UTC().Truncate(time.Millisecond)
	var done []string // one after another, and no further after a failure
	add := func(i Instance, action instance.Action, params store.Params, step store.Step) string {
		params.Restart = i.runs()
		step.Operation = newOperation(ctx, *i.record, action, params, now)
		out.steps = append(out.steps, step)
		if i.runs() {
			out.stops = append(out.stops, i.Name)
		}
		return step.Operation.ID
	}
	for _, i := range list {
		if i.changing {
			return changePlan{}, instance.Errorf(instance.CodeBusy, "another operation is in progress on %q", i.Name)
		}
		if err := s.reachable(ctx, *i.record); err != nil {
			return changePlan{}, err
		}
		out.actions = append(out.actions, fmt.Sprintf("replace %s by a container made from it: the files outside its volumes are lost", i.Name))
		if i.runs() {
			lines, inside, more := v.touched(i, instance.Restart)
			out.actions, out.stops, out.more = append(out.actions, lines...), append(out.stops, inside...), out.more || more
		}
		spec := i.record.Spec
		params := store.Params{Renew: true, After: slices.Clone(done), Needs: slices.Clone(done)}
		done = []string{add(i, instance.Change, params, store.Step{Spec: &spec})}
	}
	for _, other := range v.sharers(list) {
		if slices.ContainsFunc(list, func(i Instance) bool { return i.ID == other.ID }) {
			continue // replaced after the one whose network it uses
		}
		if other.Ownership != Managed {
			return changePlan{}, instance.Errorf(instance.CodeReadOnly,
				"the container %q uses the network of a container that would be replaced, and would lose it: VirtualFleet did not create it, so it cannot start it again", other.Name)
		}
		out.actions = append(out.actions, fmt.Sprintf("recreate %s, which uses its network", other.Name))
		add(other, instance.Restore, store.Params{Reattach: true, After: slices.Clone(done)}, store.Step{})
	}
	return out, nil
}

// PlanUpdateImage says what UpdateImage would do.
func (s *Service) PlanUpdateImage(ctx context.Context, name string) (Plan, error) {
	p, err := s.planUpdateImage(ctx, name)
	return p.plan(), err
}

// UpdateImage downloads the latest version of an image, and replaces the
// containers that do not run it. Nobody but the user asks for it.
func (s *Service) UpdateImage(ctx context.Context, name string) ([]Operation, error) {
	p, err := s.planUpdateImage(ctx, name)
	if err != nil {
		return nil, err
	}
	if _, err := s.begin(ctx, p.steps); err != nil {
		return nil, err
	}
	var out []Operation
	for _, step := range p.steps {
		out = append(out, step.Operation)
	}
	return out, nil
}
