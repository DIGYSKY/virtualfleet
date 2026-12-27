package agent

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
)

const (
	runTimeout = time.Hour
	minSecret  = 4 // characters: hiding a shorter one would hide everything else
)

func readRecipe(dir, file string) (*recipe.Recipe, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	r, err := recipe.Read(root, file)
	return &r, err
}

// Run implements Agent. The node gets the code itself: what opens the repository
// never goes into the VM.
func (l *Local) Run(ctx context.Context, target instance.Managed, order RunOrder, log func(line string)) error {
	if err := target.Check(); err != nil {
		return err
	}
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return err
	}
	g, ok := d.(driver.Guest)
	if !ok || l.Builds == "" {
		return instance.Errorf(instance.CodeUnavailable, "this node cannot run scripts in a VM")
	}
	env := maps.Clone(order.Secrets)
	if env == nil {
		env = map[string]string{}
	}
	maps.Copy(env, order.Env)
	var hide []string
	for _, value := range order.Secrets {
		for line := range strings.Lines(value) { // the log goes line by line
			if line = strings.TrimSpace(line); len(line) >= minSecret {
				hide = append(hide, line, "•••")
			}
		}
	}
	masked := strings.NewReplacer(hide...)
	runner := job.Runner{Open: func(ctx context.Context) (io.ReadWriteCloser, error) { return g.Port(ctx, target, job.Port) }}
	log("=> wait for the VM")
	work := job.Job{ID: order.ID, Script: order.Script, Env: env, Timeout: runTimeout}
	if order.Script == "" {
		work.File, work.Directory, work.Disk, work.Mount = order.File, CodeDir, order.Data, DataDir
		work.Files = func(ctx context.Context, w io.Writer) error {
			log(fmt.Sprintf("=> copy the code to the VM, and run %s there", order.File))
			return l.pack(ctx, order, w)
		}
	}
	return runner.Run(ctx, work, func(line string) { log(masked.Replace(line)) })
}

// pack writes the code of a commit, without its history.
func (l *Local) pack(ctx context.Context, order RunOrder, w io.Writer) (err error) {
	l.building.Lock()
	defer l.building.Unlock()
	dir, _, remove, err := l.clone(ctx, "code", order.Repository, order.Commit)
	defer func() { err = errors.Join(err, remove()) }()
	if err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	packed := gzip.NewWriter(w)
	out := tar.NewWriter(packed)
	if err := out.AddFS(root.FS()); err != nil {
		return fmt.Errorf("copy the code: %w", err)
	}
	return errors.Join(out.Close(), packed.Close())
}
