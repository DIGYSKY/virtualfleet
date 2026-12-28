package core

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// BuildCache is what the builds left on an engine, for the next ones to go faster.
type BuildCache struct {
	Project string // whose VM it is in, or empty for the node
	instance.CacheUse
}

// CacheRequest says what to clear: the node, or the VM of a project. Without All, only
// what the builds of VirtualFleet left goes.
type CacheRequest struct {
	Project string
	All     bool
}

// place says where the cache is, in a sentence.
func (r CacheRequest) place() string {
	if r.Project == "" {
		return "the node"
	}
	return "the VM of the project " + r.Project
}

// BuildCaches measures the cache of the node, then of each project that has a VM.
func (s *Service) BuildCaches(ctx context.Context) ([]BuildCache, []string, error) {
	steps, err := s.store.BuildCache(ctx)
	if err != nil {
		return nil, nil, err
	}
	projects, err := s.store.Projects(ctx)
	if err != nil {
		return nil, nil, err
	}
	homes, err := s.homes(ctx)
	if err != nil {
		return nil, nil, err
	}
	places, targets := []CacheRequest{{}}, []home{{}}
	var warnings []string
	for _, p := range projects {
		if p.VMID == "" {
			continue
		}
		i := slices.IndexFunc(homes, func(h home) bool { return h.vm.ID == p.VMID })
		if i < 0 {
			warnings = append(warnings, fmt.Sprintf("the VM of the project %s does not answer", p.Name))
			continue
		}
		places, targets = append(places, CacheRequest{Project: p.Name}), append(targets, homes[i])
	}
	found, errs := make([]instance.CacheUse, len(places)), make([]error, len(places))
	var wg sync.WaitGroup
	for i, h := range targets {
		wg.Go(func() { found[i], errs[i] = s.agent.CacheUse(ctx, h.in, steps[h.in.ID()]) })
	}
	wg.Wait()
	out := []BuildCache{}
	for i, place := range places {
		if errs[i] != nil && place.Project == "" && slices.Contains(s.agent.Missing(ctx), instance.Docker) {
			continue // this node never built anything
		}
		if errs[i] != nil {
			warnings = append(warnings, fmt.Sprintf("the build cache of %s: %s", place.place(), errs[i]))
			continue
		}
		out = append(out, BuildCache{Project: place.Project, CacheUse: found[i]})
	}
	return out, warnings, ctx.Err()
}

// cacheAt finds an engine, and what the builds of VirtualFleet left there.
func (s *Service) cacheAt(ctx context.Context, req CacheRequest) (instance.Managed, []instance.CacheStep, error) {
	var at home
	if req.Project != "" {
		p, err := s.findProject(ctx, req.Project)
		if err != nil {
			return at.in, nil, err
		}
		if p.VMID == "" {
			return at.in, nil, invalid("the project %q has no VM of its own: its apps are built on the node", req.Project)
		}
		if at, err = s.homeAt(ctx, p.Name, p.VMID); err != nil {
			return at.in, nil, err
		}
	}
	steps, err := s.store.BuildCache(ctx)
	return at.in, steps[at.in.ID()], err
}

// PlanClearBuildCache says what ClearBuildCache would do.
func (s *Service) PlanClearBuildCache(ctx context.Context, req CacheRequest) (Plan, error) {
	in, steps, err := s.cacheAt(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	use, err := s.agent.CacheUse(ctx, in, steps)
	if err != nil {
		return Plan{}, err
	}
	what, size := "what the builds of VirtualFleet left on "+req.place(), use.Own
	if req.All {
		what, size = "the whole build cache of "+req.place()+", also what was built without VirtualFleet", use.Size
	}
	if size == 0 {
		return Plan{Actions: []string{"nothing: there is no such cache on " + req.place()}}, nil
	}
	return Plan{
		Actions:  []string{"delete " + what, "free " + units.FormatSize(size) + " at most: what is in use stays"},
		Warnings: []string{"the next builds will take longer: they have to do these steps again"},
	}, nil
}

// ClearBuildCache deletes what the builds left on an engine. The images and the
// versions online stay.
func (s *Service) ClearBuildCache(ctx context.Context, req CacheRequest) error {
	in, steps, err := s.cacheAt(ctx, req)
	if err != nil {
		return err
	}
	if err := s.agent.ClearCache(ctx, in, steps, req.All); err != nil {
		return err
	}
	s.publish(StorageEvent, "build cache cleared")
	return nil
}
