package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
)

const (
	visitKeysKey = "visit_keys" // those of the fingerprints, sealed, by ID of the entrypoint

	visitsEvery  = 5 * time.Second // between two readings
	weighEvery   = time.Minute     // between two looks at the size
	placesEvery  = 15 * time.Minute
	lastVisits   = 2 * time.Second // to write them when the server stops
	minVisitRoom = 10 << 20
)

// counter keeps the visits of the entrypoints that count them (ADR-0073).
type counter struct {
	service *Service
	log     *slog.Logger
	history *visits.Store
	every   time.Duration
	dirty   chan struct{} // the history has to be tidied
	places  chan struct{} // the base of the places may be wanted, or no longer

	keyLock sync.Mutex

	mu     sync.Mutex // held while the visits go from the node to the history
	full   bool       // the visits of today alone take all the room
	warned time.Time
}

func newCounter(s *Service, history *visits.Store, log *slog.Logger) *counter {
	return &counter{service: s, log: log, history: history, every: visitsEvery, dirty: make(chan struct{}, 1), places: make(chan struct{}, 1)}
}

func (c *counter) run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { c.locate(ctx) })
	wg.Go(func() { c.write(ctx) })
	wg.Wait()
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), lastVisits)
	defer cancel()
	c.collect(last)
}

func (c *counter) write(ctx context.Context) {
	read, weigh, tidy := time.NewTicker(c.every), time.NewTicker(weighEvery), time.NewTicker(housekeeping)
	defer read.Stop()
	defer weigh.Stop()
	defer tidy.Stop()
	c.tidy(ctx, true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-read.C:
			c.collect(ctx)
		case <-weigh.C:
			c.tidy(ctx, false)
		case <-tidy.C:
			c.tidy(ctx, true)
		case <-c.dirty:
			c.tidy(ctx, true)
		}
	}
}

// collect writes what the visitors did since the last time.
func (c *counter) collect(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	seen := c.service.agent.Visits(ctx)
	if seen.Lost > 0 || c.full && len(seen.Views)+len(seen.Flows) > 0 {
		if now := time.Now(); now.Sub(c.warned) > housekeeping {
			c.warned = now
			c.log.Warn("some visits were not counted", "lost", seen.Lost, "no_room", c.full)
		}
	}
	if c.full {
		return
	}
	if err := c.history.Add(ctx, c.service.today(), seen); err != nil && ctx.Err() == nil {
		c.log.Error("cannot record the visits", "error", err)
	}
}

// today is now, in the time zone that the days are in.
func (s *Service) today() time.Time {
	return time.Now().In(time.Local) //nolint:gosmopolitan // that is what people mean
}

// tidy forgets what is too old, or too much. Unless always, it only does so when the
// history takes too much room.
func (c *counter) tidy(ctx context.Context, always bool) {
	if err := c.tidyUp(ctx, always); err != nil && ctx.Err() == nil {
		c.log.Error("cannot tidy the visits", "error", err)
	}
}

func (c *counter) tidyUp(ctx context.Context, always bool) error {
	settings, err := c.service.Settings(ctx)
	if err != nil {
		return err
	}
	size, err := c.history.Size(ctx)
	if err != nil || !always && size <= settings.VisitsLimit {
		return err
	}
	all, err := c.service.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	exists := func(id string) bool {
		return slices.ContainsFunc(all, func(e store.Entrypoint) bool { return e.ID == id })
	}
	if size, err = c.history.Tidy(ctx, c.service.today(), settings.VisitsMonths, settings.VisitsLimit, exists); err != nil {
		return err
	}
	c.mu.Lock()
	c.full = size > settings.VisitsLimit
	c.mu.Unlock()
	return c.changeKeys(ctx, func(keys map[string][]byte) bool {
		before := len(keys)
		maps.DeleteFunc(keys, func(id string, _ []byte) bool { return !exists(id) })
		return len(keys) != before
	})
}

// locate keeps the base of the places on the node, as long as it is of use.
func (c *counter) locate(ctx context.Context) {
	for ctx.Err() == nil {
		if err := c.wantPlaces(ctx); err != nil && ctx.Err() == nil {
			c.log.Error("cannot say whether the places are wanted", "error", err)
		}
		waitFor(ctx, c.places, placesEvery)
	}
}

func (c *counter) wantPlaces(ctx context.Context) error {
	settings, err := c.service.Settings(ctx)
	if err != nil {
		return err
	}
	all, err := c.service.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	// Nobody to place: what is there stays, for when somebody counts again.
	if settings.VisitsPlaces && !slices.ContainsFunc(all, func(e store.Entrypoint) bool { return e.Spec.Visits }) {
		return nil
	}
	c.service.agent.Locate(ctx, settings.VisitsPlaces)
	return nil
}

// changeKeys lets change look at the keys. They are written when it says so.
func (c *counter) changeKeys(ctx context.Context, change func(keys map[string][]byte) bool) error {
	c.keyLock.Lock()
	defer c.keyLock.Unlock()
	text, err := c.service.store.Secret(ctx, visitKeysKey)
	if err != nil {
		return err
	}
	keys := map[string][]byte{}
	if text != "" {
		if err := json.Unmarshal([]byte(text), &keys); err != nil {
			return err
		}
	}
	if !change(keys) {
		return nil
	}
	out, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return c.service.store.SetSecret(ctx, visitKeysKey, string(out))
}

// counting tells the node how to count the visitors of each entrypoint.
func (c *counter) counting(ctx context.Context, all []store.Entrypoint) (map[string]*traffic.Counting, error) {
	out := map[string]*traffic.Counting{}
	for _, e := range all {
		if e.Spec.Visits {
			out[e.ID] = &traffic.Counting{Except: networksOf(e.Spec.Uncounted)}
		}
	}
	if len(out) == 0 {
		return nil, nil //nolint:nilnil // nobody counts
	}
	return out, c.changeKeys(ctx, func(keys map[string][]byte) (changed bool) {
		for id, counting := range out {
			if len(keys[id]) == 0 {
				keys[id] = make([]byte, 32)
				_, _ = rand.Read(keys[id]) // it never fails
				changed = true
			}
			counting.Key = keys[id]
		}
		return changed
	})
}

// VisitPeriod is how far back a report goes.
type VisitPeriod string

var visitPeriods = map[VisitPeriod]int{"7d": 7, "30d": 30, "90d": 90, "12mo": 365, "all": 0}

// VisitReport is what the visitors of an entrypoint did.
type VisitReport struct {
	visits.Report
	Counting bool // else nobody counts them now
	Full     bool // there is no room to count them
	Places   traffic.PlacesState
	Located  bool // whether the places are wanted
}

func (s *Service) visitDays(ctx context.Context, name string, period VisitPeriod) (store.Entrypoint, int, error) {
	days, known := visitPeriods[period]
	if !known {
		return store.Entrypoint{}, 0, invalid("unknown period %q: use 7d, 30d, 90d, 12mo or all", period)
	}
	e, _, err := s.findEntrypoint(ctx, name)
	return e, days, err
}

// Visits tells what the visitors of an entrypoint did.
func (s *Service) Visits(ctx context.Context, name string, period VisitPeriod) (VisitReport, error) {
	e, days, err := s.visitDays(ctx, name, period)
	if err != nil {
		return VisitReport{}, err
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		return VisitReport{}, err
	}
	s.counter.collect(ctx) // who reads it wants to see their own last page
	s.counter.mu.Lock()
	out := VisitReport{Counting: e.Spec.Visits, Full: s.counter.full, Located: settings.VisitsPlaces}
	s.counter.mu.Unlock()
	if out.Located {
		out.Places = s.agent.Places(ctx)
	}
	out.Report, err = s.counter.history.Report(ctx, e.ID, s.today(), days)
	return out, err
}

// VisitTrail is the way of a visitor through a site.
type VisitTrail struct {
	visits.Visitor
	Steps []visits.Step
	More  bool // there are older ones
}

// VisitTrail tells the pages that a visitor saw, in order.
func (s *Service) VisitTrail(ctx context.Context, name, mark string, period VisitPeriod) (VisitTrail, error) {
	e, days, err := s.visitDays(ctx, name, period)
	if err != nil {
		return VisitTrail{}, err
	}
	var out VisitTrail
	out.Visitor, out.Steps, out.More, err = s.counter.history.Trail(ctx, e.ID, mark, s.today(), days)
	if errors.Is(err, visits.ErrUnknown) {
		return out, instance.Errorf(instance.CodeNotFound, "no visitor of %q has the fingerprint %q", name, mark)
	}
	return out, err
}

// PlanEraseVisits says what EraseVisits would do.
func (s *Service) PlanEraseVisits(ctx context.Context, name string) (Plan, error) {
	e, _, err := s.findEntrypoint(ctx, name)
	if err != nil {
		return Plan{}, err
	}
	actions := []string{"erase everything that is known of the visitors of " + e.Name}
	if e.Spec.Visits {
		actions = append(actions, "go on counting, with new fingerprints: nobody can tie them to the old ones")
	}
	return Plan{Actions: actions}, nil
}

// EraseVisits forgets the visitors of an entrypoint. Their fingerprints then change.
func (s *Service) EraseVisits(ctx context.Context, name string) error {
	e, _, err := s.findEntrypoint(ctx, name)
	if err != nil {
		return err
	}
	if err := s.counter.forget(ctx, e.ID); err != nil {
		return err
	}
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: EntrypointEvent, Action: "visits erased", Entrypoint: name})
	return nil
}

func (c *counter) forget(ctx context.Context, id string) error {
	err := c.changeKeys(ctx, func(keys map[string][]byte) bool {
		_, had := keys[id]
		delete(keys, id)
		return had
	})
	if err != nil {
		return err
	}
	c.service.router.sync(ctx) // from now on, the node counts with another key
	c.collect(ctx)
	return c.history.Erase(ctx, id)
}
