package agent

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver/drivertest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestInCode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for link, to := range map[string]string{"good": "a", "bad": "/etc/hosts", "up": "../.."} {
		if err := os.Symlink(to, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	for name, good := range map[string]bool{"a": true, "good": true, "bad": false, "up": false, "none": false} {
		if _, err := inCode(dir, name); (err == nil) != good {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// slowTrim takes until someone ends it.
type slowTrim struct {
	*drivertest.Fake
	started chan struct{}
}

func (s slowTrim) TrimCache(ctx context.Context, _ []instance.CacheStep, _ int64) (int64, error) {
	s.started <- struct{}{}
	<-ctx.Done()
	return 0, ctx.Err()
}

func TestTheTrimGivesWay(t *testing.T) {
	engine := slowTrim{Fake: drivertest.New(instance.Container), started: make(chan struct{})}
	l := NewLocal(slog.New(slog.DiscardHandler), engine)
	l.Builds = t.TempDir()
	node := instance.Managed{}
	trim := func() <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := l.TrimCache(t.Context(), node, nil, 1)
			done <- err
		}()
		select {
		case <-engine.started:
		case err := <-done:
			t.Fatalf("the trim did not start: %v", err)
		}
		return done
	}
	for name, first := range map[string]func(context.Context) error{
		"a build": func(ctx context.Context) error {
			_, err := l.Build(ctx, BuildOrder{Compose: &ComposeOrder{}}, func(string) {})
			return err
		},
		"a clearing that was asked": func(ctx context.Context) error { return l.ClearCache(ctx, node, nil, true) },
		"the cache of a deleted app": func(ctx context.Context) error {
			_, err := l.DeleteCache(ctx, node, nil)
			return err
		},
	} {
		done := trim()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		err := first(ctx)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) || instance.CodeOf(err) == instance.CodeBusy {
			t.Errorf("%s waited for the trim: %v", name, err)
		}
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("%s: the trim ended with %v", name, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s did not end the trim", name)
		}
	}
	// And no trim starts while one of them is there.
	building, end := make(chan struct{}), make(chan struct{})
	engine.OnClear(func() { close(building); <-end })
	go func() { _ = l.ClearCache(context.Background(), node, nil, true) }()
	<-building
	if _, err := l.TrimCache(t.Context(), node, nil, 1); instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("during a clearing: %v", err)
	}
	close(end)
}
