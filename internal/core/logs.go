package core

import (
	"context"
	"iter"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// LogRequest chooses the lines to read from one instance.
type LogRequest struct {
	Name string
	Kind instance.Kind
	instance.LogOptions
}

// Logs reads what an instance wrote. When it follows, it goes on through the
// restarts, until ctx ends or the instance is deleted. The caller must go
// through the lines, or end ctx.
func (s *Service) Logs(ctx context.Context, req LogRequest) (iter.Seq2[instance.LogLine, error], error) {
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	i, err := v.find(req.Name, req.Kind)
	if err != nil {
		return nil, err
	}
	if i.EngineID == "" {
		return nil, instance.Errorf(instance.CodeNotFound, "%q has no logs: it is missing from its engine", req.Name)
	}
	in, err := s.within(ctx, i.Parent)
	if err != nil {
		return nil, err
	}
	if !req.Follow {
		return s.agent.Logs(ctx, in, i.Kind, i.EngineID, req.LogOptions)
	}

	ctx, cancel := context.WithCancel(ctx)
	started := s.watchStarts(ctx, cancel, i)
	lines, err := s.agent.Logs(ctx, in, i.Kind, i.EngineID, req.LogOptions)
	if err != nil {
		cancel()
		return nil, err
	}
	return func(yield func(instance.LogLine, error) bool) {
		defer cancel()
		opts := req.LogOptions
		if opts.After.IsZero() {
			opts.After = time.Unix(0, 0) // until a line comes, everything is new
		}
		for {
			for line, err := range lines {
				if err != nil {
					yield(line, err)
					return
				}
				if line.Time.After(opts.After) {
					opts.After = line.Time
				}
				if !yield(line, nil) {
					return
				}
			}
			// The engine stops there when the program ends.
			select {
			case <-ctx.Done():
				return
			case <-started:
			}
			if lines, err = s.agent.Logs(ctx, in, i.Kind, i.EngineID, opts); err != nil {
				if ctx.Err() == nil {
					yield(instance.LogLine{}, err)
				}
				return
			}
		}
	}, nil
}

// watchStarts tells when an instance starts. It calls gone when the instance is
// deleted, or when the server stops.
func (s *Service) watchStarts(ctx context.Context, gone func(), i Instance) <-chan struct{} {
	started := make(chan struct{}, 1)
	events := s.hub.subscribe(ctx)
	go func() {
		defer gone()
		for e := range events {
			if e.Kind != InstanceEvent || e.Type != i.Kind || e.Instance != i.Name {
				continue
			}
			switch e.Action {
			case "start":
				select {
				case started <- struct{}{}:
				default:
				}
			case "destroy":
				return
			}
		}
	}()
	return started
}
