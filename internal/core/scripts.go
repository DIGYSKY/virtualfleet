package core

import (
	"context"
	"errors"
	"iter"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// The library holds scripts that a new VM runs once, as root (ADR-0032).

const (
	maxScript  = 100 << 10 // bytes
	maxScripts = 20        // for one VM
	maxAbout   = 500
	setupCheck = time.Minute
)

// Script is one of the library, with the values that it asks for.
type Script struct {
	store.Script

	Inputs []recipe.Input
}

// Scripts lists the library.
func (s *Service) Scripts(ctx context.Context) ([]Script, error) {
	list, err := s.store.Scripts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Script, 0, len(list))
	for _, script := range list {
		inputs, err := recipe.Inputs(script.Body)
		if err != nil {
			return nil, of(script.Name, err)
		}
		out = append(out, Script{Script: script, Inputs: inputs})
	}
	return out, nil
}

// PutScript adds a script to the library, or replaces the one of the same name. The
// VMs that already have it do not change.
func (s *Service) PutScript(ctx context.Context, script store.Script) (Script, error) {
	if err := checkName("script", script.Name); err != nil {
		return Script{}, err
	}
	inputs, err := cleanScript(&script.Description, &script.Body)
	if err != nil {
		return Script{}, err
	}
	script.ChangedAt = time.Now().UTC().Truncate(time.Millisecond)
	return Script{Script: script, Inputs: inputs}, s.store.PutScript(ctx, script)
}

// cleanScript checks the text of a script, and tells which values it asks for.
func cleanScript(description, body *string) ([]recipe.Input, error) {
	*description = strings.TrimSpace(*description)
	*body = strings.ReplaceAll(*body, "\r\n", "\n") // from Windows: sh would not read it
	switch {
	case len(*description) > maxAbout:
		return nil, invalid("the description is too long: %d characters at most", maxAbout)
	case strings.TrimSpace(*body) == "":
		return nil, invalid("the script is empty")
	case len(*body) > maxScript:
		return nil, invalid("the script is too long: %d KiB at most", maxScript>>10)
	case strings.ContainsRune(*body, 0):
		return nil, invalid("this is a program, not the text of a script")
	}
	return recipe.Inputs(*body)
}

// PlanDeleteScript says what DeleteScript would do (C-05).
func (s *Service) PlanDeleteScript(ctx context.Context, name string) (Plan, error) {
	list, err := s.store.Scripts(ctx)
	if err != nil {
		return Plan{}, err
	}
	if !slices.ContainsFunc(list, func(one store.Script) bool { return one.Name == name }) {
		return Plan{}, noScript(name)
	}
	return Plan{Actions: []string{"delete the script " + name + ", the VMs that ran it do not change"}}, nil
}

// DeleteScript removes a script from the library. What it did in the VMs stays.
func (s *Service) DeleteScript(ctx context.Context, name string) error {
	err := s.store.DeleteScript(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return noScript(name)
	}
	return err
}

func noScript(name string) error {
	return instance.Errorf(instance.CodeNotFound, "there is no script named %q", name)
}

// prepareScripts reads the scripts that a new VM will run, and gives each one the
// values that it asks for.
func (s *Service) prepareScripts(ctx context.Context, req CreateRequest) (CreateRequest, error) {
	req.runs = nil
	if len(req.Scripts) == 0 {
		if len(req.Values) > 0 {
			return req, invalid("these values are for the scripts of a new VM, and there is none")
		}
		return req, nil
	}
	if req.Kind != instance.VM {
		return req, invalid("scripts only apply to a new VM")
	}
	if len(req.Scripts) > maxScripts {
		return req, invalid("too many scripts: %d at most", maxScripts)
	}
	library, err := s.Scripts(ctx)
	if err != nil {
		return req, err
	}
	used := map[string]bool{}
	var missing []string
	for n, name := range req.Scripts {
		i := slices.IndexFunc(library, func(one Script) bool { return one.Name == name })
		if i < 0 {
			return req, noScript(name)
		}
		if slices.Contains(req.Scripts[:n], name) {
			return req, invalid("the script %s is there twice", name)
		}
		run := store.Run{
			ID: uuid.NewV7().String(), Number: n + 1, Script: name, Status: store.RunWaiting,
			Work: store.Work{Body: library[i].Body, Values: map[string]string{}, Secrets: map[string]string{}},
		}
		for _, input := range library[i].Inputs {
			used[input.Name] = true
			value := req.Values[input.Name]
			if value == "" {
				value = input.Default
			}
			if value == "" && !input.Optional {
				if !slices.Contains(missing, input.Name) {
					missing = append(missing, input.Name)
				}
				continue
			}
			if strings.ContainsRune(value, 0) {
				return req, invalid("the value of %s holds a character that no variable can", input.Name)
			}
			if input.Secret {
				run.Work.Secrets[input.Name] = value
			} else {
				run.Work.Values[input.Name] = value
			}
		}
		req.runs = append(req.runs, run)
	}
	if len(missing) > 0 {
		return req, invalid("the scripts need a value for %s", strings.Join(missing, ", "))
	}
	for name := range req.Values {
		if !used[name] {
			return req, invalid("no script asks for the value %s", name)
		}
	}
	req.Spec.Runner = true
	return req, nil
}

// setups runs the scripts of the new VMs, each VM on its own.
type setups struct {
	service *Service
	log     *slog.Logger
	work    chan struct{}

	mu    sync.Mutex
	going map[string]bool // by ID of the VM
}

func (m *setups) wake() {
	select {
	case m.work <- struct{}{}:
	default: // already signaled
	}
}

func (m *setups) run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		if err := m.begin(ctx, &wg); err != nil && ctx.Err() == nil {
			m.log.Error("cannot read the scripts to run", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-m.work:
		case <-time.After(setupCheck):
		}
	}
}

func (m *setups) begin(ctx context.Context, wg *sync.WaitGroup) error {
	runs, err := m.service.store.Runs(ctx, "")
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range runs {
		if r.Status.Done() || m.going[r.InstanceID] {
			continue
		}
		m.going[r.InstanceID] = true
		wg.Go(func() {
			err := m.carryOut(ctx, r.InstanceID)
			if err != nil && ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) { // deleted meanwhile
				m.log.Error("cannot run the scripts of a VM for now", "error", err)
			}
			m.mu.Lock()
			delete(m.going, r.InstanceID)
			m.mu.Unlock()
			if err == nil { // someone may have asked for more just before
				m.wake()
			}
		})
	}
	return nil
}

// carryOut runs the scripts of a VM that are still to run, in order.
func (m *setups) carryOut(ctx context.Context, id string) error {
	s := m.service
	if err := m.created(ctx, id); err != nil {
		return err
	}
	for {
		runs, err := s.store.Runs(ctx, id)
		if err != nil {
			return err
		}
		n := slices.IndexFunc(runs, func(r store.Run) bool { return !r.Status.Done() })
		if n < 0 {
			return nil
		}
		if err := m.runOne(ctx, runs[n], runs[n+1:]); err != nil {
			return err
		}
	}
}

// created waits for the end of the creation of a VM.
func (m *setups) created(ctx context.Context, id string) error {
	for {
		if _, err := m.service.store.InstanceByID(ctx, id); err != nil {
			return err // the VM is forgotten when its creation fails
		}
		last, err := m.service.store.Operations(ctx, id, latestShown)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(last, func(op Operation) bool { return op.Action == instance.Create && !op.Done() }) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(busyPoll):
		}
	}
}

func (m *setups) runOne(ctx context.Context, r store.Run, next []store.Run) error {
	s := m.service
	i, err := s.store.InstanceByID(ctx, r.InstanceID)
	if err != nil {
		return err
	}
	target, err := s.store.Managed(ctx, i.ID)
	if err != nil {
		return err
	}
	out, err := s.openLog(r.ID)
	if err != nil {
		return err
	}
	defer out.close()
	if r.Status == store.RunRunning {
		out.say("=> the server has restarted: here is what the script printed, from its start")
	} else {
		r.Status, r.StartedAt = store.RunRunning, time.Now().UTC()
		if err := s.store.UpdateRuns(ctx, r); err != nil {
			return err
		}
		m.publish(i, r)
	}
	env := map[string]string{"VF_VM": i.Name}
	for name, value := range r.Work.Values {
		env[name] = value
	}
	err = s.agent.Run(ctx, target, agent.RunOrder{ID: r.ID, Script: r.Work.Body, Env: env, Secrets: r.Work.Secrets}, out.say)
	if ctx.Err() != nil {
		return ctx.Err() // it goes on without us
	}
	changed := []store.Run{r}
	changed[0].FinishedAt = time.Now().UTC()
	if err == nil {
		out.say("=> done")
		changed[0].Status, changed[0].Work = store.RunSucceeded, store.Work{}
	} else {
		changed[0].Status, changed[0].Error = store.RunFailed, describe(err)
		out.say("ERROR: " + changed[0].Error)
		for _, o := range next {
			o.Status = store.RunSkipped
			changed = append(changed, o)
		}
	}
	if err := s.store.UpdateRuns(ctx, changed...); err != nil {
		return err
	}
	m.publish(i, changed[0])
	s.monitor.wake()
	return nil
}

func (m *setups) publish(i store.Instance, r store.Run) {
	m.service.hub.publish(Event{
		Time: time.Now().UTC(), Kind: InstanceEvent, Action: "script " + r.Script + " " + string(r.Status), Instance: i.Name, Type: i.Kind,
	})
}

// RetryScripts runs the script that failed in a VM again, then those that were to
// follow.
func (s *Service) RetryScripts(ctx context.Context, name string) ([]store.Run, error) {
	i, err := s.checkAction(ctx, ActionRequest{Name: name, Kind: instance.VM})
	if err != nil {
		return nil, err
	}
	if i.Wanted != instance.Running {
		return nil, invalid("%q is stopped: start it first", name)
	}
	s.setups.mu.Lock() // two requests at once
	defer s.setups.mu.Unlock()
	runs, err := s.store.Runs(ctx, i.ID)
	if err != nil {
		return nil, err
	}
	var again []store.Run
	for n, r := range runs {
		if !r.Status.Done() {
			return nil, instance.Errorf(instance.CodeBusy, "the script %s has not ended yet", r.Script)
		}
		if r.Status == store.RunSucceeded {
			continue
		}
		// The VM runs an ID once.
		runs[n] = store.Run{ID: uuid.NewV7().String(), InstanceID: r.InstanceID, Number: r.Number, Script: r.Script, Work: r.Work, Status: store.RunWaiting}
		again = append(again, runs[n])
	}
	if len(again) == 0 {
		return nil, invalid("no script has failed in %q", name)
	}
	if err := s.store.UpdateRuns(ctx, again...); err != nil {
		return nil, err
	}
	s.setups.wake()
	return runs, nil
}

// ScriptLog reads the log of a script of a VM, by its number. When it follows, it goes
// on until the script ends. The caller must go through the lines, or end ctx.
func (s *Service) ScriptLog(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error) {
	i, err := s.checkAction(ctx, ActionRequest{Name: name, Kind: instance.VM})
	if err != nil {
		return nil, err
	}
	find := func() (store.Run, bool, error) {
		runs, err := s.store.Runs(ctx, i.ID)
		n := slices.IndexFunc(runs, func(r store.Run) bool { return r.Number == number })
		if err != nil || n < 0 {
			return store.Run{}, false, err
		}
		return runs[n], true, nil
	}
	r, found, err := find()
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, instance.Errorf(instance.CodeNotFound, "%q has no script number %d", name, number)
	}
	return s.readLog(ctx, r.ID, after, follow, func() bool {
		now, found, err := find()
		return err != nil || !found || now.ID != r.ID || now.Status.Done()
	}), nil
}
