// Package driver defines what an engine must offer to the agent. Adding an
// engine means adding an implementation, and nothing else.
package driver

import (
	"context"
	"errors"
	"io"
	"iter"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// DefaultStopTimeout is how long a clean stop may take before it is forced.
const DefaultStopTimeout = 30 * time.Second

// DefaultDrainTimeout is how long an instance may take, before it is stopped, to
// finish the requests that the entrypoints gave it.
const DefaultDrainTimeout = time.Minute

// Change is what Driver.Change must do.
type Change struct {
	Before, After instance.Spec
	// Force applies every setting, even those that did not change, since something
	// else than VirtualFleet may have altered them.
	Force bool
	// Reattach says that the container whose network it uses is another one now.
	Reattach bool
	// Renew says to download the image again, and to make another container from
	// it even when no setting changes.
	Renew bool
	// Restart allows a running instance to stop for a while. Without it, what
	// needs a restart waits for the next one.
	Restart bool
	Timeout time.Duration
	// Drain is called just before the instance stops.
	Drain func(ctx context.Context)
	// Progress tells what is going on, and may be nil.
	Progress func(step string)
	// Rollout says that this is a new version of a program, which runs beside the
	// old one when it can, and only replaces it once it is ready.
	Rollout *instance.Rollout
}

// Roller is a driver that can tell when a new version is ready.
type Roller interface {
	// Await waits until an instance that just started is ready to serve. The first
	// line of its error stands on its own, and the others are what the program wrote.
	Await(ctx context.Context, m instance.Managed, rollout instance.Rollout) error
}

// Adoption is the instance that Driver.Adopt takes over.
type Adoption struct {
	Origin instance.Origin
	Spec   instance.Spec
	// Timeout is how long a stop may take before it is forced.
	Timeout time.Duration
}

// Driver pilots one engine.
//
// Every write takes an instance.Managed, reads the marker again on the resource
// itself just before acting, and refuses when it is missing (ADR-0008). Writes
// are idempotent: repeating one that has already been done succeeds.
type Driver interface {
	Engine() instance.Engine
	Kind() instance.Kind
	// Installed says whether the engine is there, even when it does not answer.
	Installed() bool
	Status(ctx context.Context) instance.EngineStatus

	List(ctx context.Context) ([]instance.Observed, error)
	Describe(ctx context.Context, engineID string) (instance.Details, error)
	// Measure lists the instances with the load of those that run.
	Measure(ctx context.Context) ([]instance.Measured, error)
	// Places says where the engine keeps its data.
	Places(ctx context.Context) ([]instance.Place, error)
	// Logs reads what an instance wrote. The caller must go through the lines,
	// or end ctx.
	Logs(ctx context.Context, engineID string, opts instance.LogOptions) (iter.Seq2[instance.LogLine, error], error)
	// Images suggests images for what was typed so far.
	Images(ctx context.Context, query string) ([]instance.Image, error)
	Networks(ctx context.Context) ([]instance.Network, error)
	AddNetwork(ctx context.Context, m instance.Managed, spec instance.NetworkSpec) error
	// MoveNetwork puts a network that it made on another interface of the node. Its
	// instances must be stopped. Doing it twice is harmless.
	MoveNetwork(ctx context.Context, m instance.Managed, spec instance.NetworkSpec) error
	// DeleteNetwork refuses while an instance is on the network.
	DeleteNetwork(ctx context.Context, m instance.Managed) error
	Volumes(ctx context.Context) ([]instance.Volume, error)
	// DeleteVolume deletes a volume made for m, which may be gone. It refuses
	// while something uses it.
	DeleteVolume(ctx context.Context, m instance.Managed, pool, name string) error

	// StoredImages lists the images that the node keeps.
	StoredImages(ctx context.Context) ([]instance.StoredImage, error)
	// FetchImage downloads the latest version of an image, if it is missing.
	FetchImage(ctx context.Context, name string) error
	// LatestImage asks for the version that FetchImage would download.
	LatestImage(ctx context.Context, name string) (string, error)
	// DeleteImage takes the ID of a stored image. It refuses while an instance
	// uses it.
	DeleteImage(ctx context.Context, id string) error

	// Validate checks a spec without changing anything. before is nil for a new
	// instance; for a change, the networks that stay are not checked again.
	Validate(ctx context.Context, spec instance.Spec, before *instance.Spec) error
	// Create makes the instance, stopped.
	Create(ctx context.Context, m instance.Managed, spec instance.Spec) error
	// Clone makes a copy of a stopped instance, stopped too. c.Before is the spec
	// of the source and c.After the one of the copy.
	Clone(ctx context.Context, m, source instance.Managed, c Change) error
	// Change applies new settings. Repeating it after a crash finishes the work.
	Change(ctx context.Context, m instance.Managed, c Change) error
	Start(ctx context.Context, m instance.Managed) error
	// Stop asks for a clean stop, then forces it after the timeout.
	Stop(ctx context.Context, m instance.Managed, timeout time.Duration) error
	// Delete removes the instance and, unless keepVolumes is set, the volumes
	// and disks that were created for it.
	Delete(ctx context.Context, m instance.Managed, keepVolumes bool) error
	// Owned names the volumes that Delete would remove.
	Owned(ctx context.Context, m instance.Managed) ([]string, error)

	// Examine tells what it takes to adopt an instance that VirtualFleet did not create.
	// It changes nothing.
	Examine(ctx context.Context, engineID string) (instance.Adoptable, error)
	// Adopt puts the marker of m on the instance of a.Origin, or on a copy that
	// takes its place. It is the only write to something without a marker, and
	// repeating it finishes the work (ADR-0022).
	Adopt(ctx context.Context, m instance.Managed, a Adoption) error
	// Settle removes what Adopt kept to go back.
	Settle(ctx context.Context, m instance.Managed, a Adoption) error
	// Release puts everything back as it was before Adopt.
	Release(ctx context.Context, m instance.Managed, a Adoption) error

	// Console opens a console on a running instance. ctx only limits the opening.
	Console(ctx context.Context, m instance.Managed, opts instance.ConsoleOptions) (instance.Console, error)

	// Watch calls ready once subscribed, then handle for each event. It returns
	// nil when ctx ends, or the reason why events are no longer received.
	Watch(ctx context.Context, ready func(), handle func(instance.Event)) error

	Close() error
}

// Guest is a driver that reaches a program in its instances, without any network.
type Guest interface {
	// Port opens a virtual serial port of a running instance, and takes it from
	// whoever had it. ctx only limits the opening.
	Port(ctx context.Context, m instance.Managed, name string) (io.ReadWriteCloser, error)
}

// Prober is a driver that can ask a program of a running instance for something.
type Prober interface {
	// Output runs a program without any input, and gives what it writes. Its errors
	// have what it says of its failure.
	Output(ctx context.Context, m instance.Managed, command []string) (string, error)
}

// Streamer is a driver that can run a program of an instance on data of any size.
type Streamer interface {
	// Stream gives in to a program, and what it writes to out. Its error has the end of
	// what the program says of its failure. The end of ctx does not stop the program, but
	// closes what it reads and writes.
	Stream(ctx context.Context, m instance.Managed, command []string, in io.Reader, out io.Writer) error
}

// Worker is a driver that can run a script, beside its instances or in one of them.
type Worker interface {
	// Work runs a script in a container of its own, once: asking again follows it, from
	// its first line. It returns the code that the script ended with. The container
	// stays until DropWork, which stops it if it runs.
	Work(ctx context.Context, w Work, log func(line string)) (int, error)
	DropWork(ctx context.Context, id string) error
	// Works gives the IDs of those that are there.
	Works(ctx context.Context) ([]string, error)
	// Exec runs a command in a running instance, and returns its code. The end of ctx
	// does not stop the command.
	Exec(ctx context.Context, m instance.Managed, command []string, env map[string]string, log func(line string)) (int, error)
}

// Work is a script that gets a container for itself.
type Work struct {
	ID     string
	Image  string
	Script string
	Env    map[string]string
	// Door is the directory of the node that has the socket of the server, and Program
	// is vfctl. Without them, the script knows nothing of VirtualFleet.
	Door, Program string
}

// Carded is a driver whose instances have network cards that the node sees.
type Carded interface {
	// Cards lists the MAC addresses of an instance, now and when it starts again.
	Cards(ctx context.Context, m instance.Managed) ([]string, error)
}

// Puller is a driver whose images may come from a registry that asks for an
// account.
type Puller interface {
	// SetRegistries replaces the accounts. There is one per registry.
	SetRegistries(accounts []instance.RegistryAccount)
	// CheckRegistry logs in, and keeps nothing.
	CheckRegistry(ctx context.Context, account instance.RegistryAccount) error
}

// Builder is a driver that can make images.
type Builder interface {
	// CheckBuild says why it cannot.
	CheckBuild(ctx context.Context) error
	// Build makes an image, and gives what happens line by line. The secrets of the
	// build never appear there. It also says what it left, even when it fails.
	Build(ctx context.Context, b instance.Build, log func(line string)) (instance.BuildCache, error)
	// DeleteCache deletes what builds left, but not what others used since. It gives
	// what is in use, to delete later.
	DeleteCache(ctx context.Context, steps []instance.CacheStep) (busy []string, err error)
	// TrimCache deletes the oldest of what DeleteCache would, until that takes no more
	// than limit bytes. It gives the room that it freed.
	TrimCache(ctx context.Context, steps []instance.CacheStep, limit int64) (freed int64, err error)
	// CacheUse measures what all the builds left, and what DeleteCache would free.
	CacheUse(ctx context.Context, steps []instance.CacheStep) (instance.CacheUse, error)
	// ClearCache deletes what all the builds left, whoever made them, but not what is
	// in use.
	ClearCache(ctx context.Context) error
	// Download gets an image if the node does not have it, or anyway when it is
	// always.
	Download(ctx context.Context, image string, always bool) error
	// WriteFiles makes a volume that has these files, for the containers to read. An
	// image that the node has is needed to reach it: nothing of it runs.
	WriteFiles(ctx context.Context, volume, image string, files []instance.File) error
	// FileVolumes names what WriteFiles made, and DeleteFiles deletes one, unless a
	// container uses it.
	FileVolumes(ctx context.Context) ([]string, error)
	DeleteFiles(ctx context.Context, volume string) error
}

// Pooler is a driver that keeps its volumes in pools.
type Pooler interface {
	Pools(ctx context.Context) ([]instance.Pool, error)
	// AddPool makes a pool of a directory of the node.
	AddPool(ctx context.Context, m instance.Managed, path string) error
	// DeletePool forgets an empty pool. Its directory stays.
	DeletePool(ctx context.Context, m instance.Managed) error
}

// Keeper is a driver whose volumes can be made for no instance in particular.
type Keeper interface {
	// AddVolume makes an empty volume, or finds back the files of its place. It does
	// nothing when the volume is there.
	AddVolume(ctx context.Context, m instance.Managed, place instance.VolumePlace) error
}

// Saver is a driver that can copy what its instances hold, and put it back
// (ADR-0035).
type Saver interface {
	// Save gives the data of an instance, one part after the other. What it had to
	// change for that is put back, even when it fails.
	Save(ctx context.Context, m instance.Managed, s Saving) (Saved, error)
	// Load makes an instance of these parts, or gives its data back to the one that
	// is there, which must be stopped. It starts it when it is asked to. An error
	// that wraps ErrDamaged means that the instance has lost what it had.
	Load(ctx context.Context, m instance.Managed, l Loading) error
	// CheckLoad says why Load could not give its data back to an instance. It changes
	// nothing.
	CheckLoad(ctx context.Context, m instance.Managed, l Loading) error
}

// Placer is a driver that can write in the volumes of an instance without stopping it.
type Placer interface {
	// CheckPlace says why Place would refuse the volume that an instance has at a path.
	CheckPlace(ctx context.Context, m instance.Managed, volume string) error
	// Place extracts the archive that fill writes, whose paths are those of the volume.
	// there tells whether a directory exists in it.
	Place(ctx context.Context, m instance.Managed, volume string, fill func(there func(dir string) (bool, error), to io.Writer) error) error
}

// Snapshotter is a driver that can go back to what an instance was (ADR-0036). The
// IDs are those of VirtualFleet: what others made is not touched.
type Snapshotter interface {
	// CheckSnapshot says why Snapshot would refuse. It changes nothing.
	CheckSnapshot(ctx context.Context, m instance.Managed) error
	// Snapshot keeps the disks as they are now, and lets the instance go on.
	Snapshot(ctx context.Context, m instance.Managed, id string) error
	// Snapshots tells what is known of those that exist.
	Snapshots(ctx context.Context, m instance.Managed) ([]instance.Snapshotted, error)
	// Revert gives a stopped instance the disks that it had. What it wrote since is lost.
	Revert(ctx context.Context, m instance.Managed, id string) error
	// CheckDropSnapshot says why DropSnapshot would refuse. It changes nothing.
	CheckDropSnapshot(ctx context.Context, m instance.Managed, id string) error
	// DropSnapshot forgets one, and leaves the disks as they are.
	DropSnapshot(ctx context.Context, m instance.Managed, id string) error
}

// ErrDamaged is wrapped by the error of a Load that stopped halfway.
var ErrDamaged = errors.New("the data were being replaced")

// Saving is what Saver.Save must do.
type Saving struct {
	ID   string // of the backup
	Spec instance.Spec
	Mode instance.BackupMode
	// Again says that an earlier attempt may have been interrupted at any time, and
	// Running that the instance ran then.
	Again   bool
	Running bool
	Timeout time.Duration // before a stop is forced
	// Put keeps one part, that fill writes. Without it, there is only to clean up after
	// the earlier attempt.
	Put func(part backup.Part, fill func(io.Writer) error) error
}

// Saved tells how the data were read.
type Saved struct {
	Consistency backup.Consistency
	Warnings    []string // what is missing
}

// Loading is what Saver.Load must do.
type Loading struct {
	ID            string // of the operation
	Before, After instance.Spec
	// Fresh says that the instance is a new one, beside the one that was saved.
	Fresh   bool
	Running bool
	// Alone leaves a new instance without any network.
	Alone bool
	Parts []backup.Part
	// Names gives the volumes of a new container, by their name in the backup.
	Names map[string]string
	Open  func(part backup.Part) (io.ReadCloser, error)
}
