// Package agent carries out orders on a node and reports what runs on it. The
// server knows the engines only through the Agent interface (ADR-0002).
package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"net/netip"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/dockerfile"
	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/firewall"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/places"
	"github.com/DIGYSKY/virtualfleet/internal/proxy"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// ProtocolVersion is the version of the Agent interface.
const ProtocolVersion = 1

// Agent is a node, seen from the server. Everything it exchanges can be
// serialized: in v2 another implementation will cross the network.
type Agent interface {
	Info(ctx context.Context) Info
	// Missing lists the engines that are not installed. The failures name them too:
	// whether that is one depends on what the node should run.
	Missing(ctx context.Context) []instance.Engine
	// Inventory also looks inside the parents.
	Inventory(ctx context.Context, parents []instance.Parent) Inventory
	// Describe takes the instance that this one runs in, or the zero value for one
	// of the node. So do the methods that follow.
	Describe(ctx context.Context, in instance.Managed, kind instance.Kind, engineID string) (instance.Details, error)
	// Measure reads the load of the node, of its storage and of its instances.
	Measure(ctx context.Context, parents []instance.Parent) Reading
	// Logs reads what an instance wrote. The caller must go through the lines,
	// or end ctx.
	Logs(ctx context.Context, in instance.Managed, kind instance.Kind, engineID string, opts instance.LogOptions) (iter.Seq2[instance.LogLine, error], error)
	// Images suggests images for what was typed so far.
	Images(ctx context.Context, kind instance.Kind, query string) ([]instance.Image, error)
	Networks(ctx context.Context) ([]instance.Network, map[instance.Engine]string)
	Volumes(ctx context.Context, in instance.Managed) ([]instance.Volume, map[instance.Engine]string)
	StoredImages(ctx context.Context, in instance.Managed) ([]instance.StoredImage, map[instance.Engine]string)
	// Pools lists the storage pools for VMs, none when the node cannot run them.
	Pools(ctx context.Context) ([]instance.Pool, error)
	// Links says how the node is connected.
	Links(ctx context.Context) (instance.Links, error)
	// Boot changes each time the node starts. It is empty when it is not known.
	Boot(ctx context.Context) string
	AddNetwork(ctx context.Context, target instance.Managed, spec instance.NetworkSpec) error
	DeleteNetwork(ctx context.Context, target instance.Managed) error
	// MoveNetwork puts a network on another interface of the node, once its instances
	// are stopped.
	MoveNetwork(ctx context.Context, target instance.Managed, spec instance.NetworkSpec) error
	// NodeBridges tells the bridges that VirtualFleet made on the node, and the change
	// that nobody confirmed yet. ChangeBridge gives an order about them.
	NodeBridges(ctx context.Context) (nodebridge.State, error)
	ChangeBridge(ctx context.Context, o nodebridge.Order) (nodebridge.Answer, error)
	// NodeUpdate tells whether the node can install a new version of VirtualFleet by
	// itself, and how the last update went. InstallUpdate begins one.
	NodeUpdate(ctx context.Context) (nodeupdate.State, error)
	InstallUpdate(ctx context.Context, version string) error
	// Exposure tells the ports that something answers on, and from where they can be
	// reached through the firewalls of the node. It changes nothing.
	Exposure(ctx context.Context) (nodeguard.State, error)
	// NodeWall gives an order to the helper that holds the firewall of the node.
	NodeWall(ctx context.Context, o nodewall.Order) (nodewall.Answer, error)
	// AddVolume makes a container volume that no instance owns.
	AddVolume(ctx context.Context, target instance.Managed, place instance.VolumePlace) error
	// DeleteVolume deletes a volume that was made for target, which may be gone.
	DeleteVolume(ctx context.Context, target instance.Managed, pool, name string) error
	AddPool(ctx context.Context, target instance.Managed, path string) error
	DeletePool(ctx context.Context, target instance.Managed) error
	// FetchImage downloads the latest version of an image, which LatestImage gives
	// without downloading it.
	FetchImage(ctx context.Context, kind instance.Kind, name string) error
	LatestImage(ctx context.Context, kind instance.Kind, name string) (string, error)
	DeleteImage(ctx context.Context, in instance.Managed, kind instance.Kind, id string) error
	// SetRegistries makes the node use these accounts, and no other, to download
	// images. CheckRegistry tries one.
	SetRegistries(ctx context.Context, accounts []instance.RegistryAccount)
	// Repository lists the branches and the tags of a repository of code.
	Repository(ctx context.Context, r source.Repository) (source.Refs, error)
	// Holds says whether a commit is among the last ones of a branch.
	Holds(ctx context.Context, r source.Repository, branch, commit string) (bool, error)
	// CheckBuild says why the node, or the Docker inside an instance, cannot build
	// images.
	CheckBuild(ctx context.Context, in instance.Managed) error
	// Build makes an image from a commit, and gives what happens line by line. It
	// carries out one build at a time.
	Build(ctx context.Context, order BuildOrder, log func(line string)) (Built, error)
	// Run runs a script of a commit in a VM, once: asking again follows it. The script
	// that fails gives a job.Failed.
	Run(ctx context.Context, target instance.Managed, order RunOrder, log func(line string)) error
	// Execute runs the script of a routine, once: asking again follows it when it has a
	// container for itself, or when it is in a VM. The script that fails gives a
	// job.Failed. The end of ctx does not stop it: Abandon does, and also removes what
	// Execute left.
	Execute(ctx context.Context, order ExecuteOrder, log func(line string)) error
	Abandon(ctx context.Context, order ExecuteOrder) error
	// Executing gives the IDs of the scripts that have a container for themselves.
	Executing(ctx context.Context) ([]string, error)
	// Look reads what a commit offers to deploy, and changes nothing.
	Look(ctx context.Context, order LookOrder) (Outline, error)
	// FileVolumes names the volumes made of the files of the repositories, and
	// DeleteFiles deletes one.
	FileVolumes(ctx context.Context, in instance.Managed) ([]string, error)
	DeleteFiles(ctx context.Context, in instance.Managed, volume string) error
	// DeleteCache deletes what builds left, but not what others used since. It gives
	// what is in use, to delete later.
	DeleteCache(ctx context.Context, in instance.Managed, steps []instance.CacheStep) (busy []string, err error)
	// TrimCache deletes the oldest of these steps until they take no more than limit
	// bytes. It gives way to a build and to what a person asks: it then ends with an
	// error, and can be asked again.
	TrimCache(ctx context.Context, in instance.Managed, steps []instance.CacheStep, limit int64) (freed int64, err error)
	// CacheUse measures what the builds left, and ClearCache deletes these steps, or
	// everything. It refuses while something is built.
	CacheUse(ctx context.Context, in instance.Managed, steps []instance.CacheStep) (instance.CacheUse, error)
	ClearCache(ctx context.Context, in instance.Managed, steps []instance.CacheStep, all bool) error
	CheckRegistry(ctx context.Context, account instance.RegistryAccount) error
	// Validate checks a spec against the engine, without changing anything. before is
	// what a change starts from.
	Validate(ctx context.Context, in instance.Managed, kind instance.Kind, spec instance.Spec, before *instance.Spec) error
	// Examine tells what it takes to adopt an instance, without changing anything.
	Examine(ctx context.Context, kind instance.Kind, engineID string) (instance.Adoptable, error)
	// Owned names the volumes that deleting an instance would remove.
	Owned(ctx context.Context, target instance.Managed) ([]string, error)
	// Console opens a console on a running instance. ctx only limits the opening.
	Console(ctx context.Context, target instance.Managed, opts instance.ConsoleOptions) (instance.Console, error)
	// Connections counts those of a PostgreSQL that runs in a container of its official
	// image. The user must be one of its administrators.
	Connections(ctx context.Context, target instance.Managed, user, database string) (Connections, error)
	// CopyDatabase replaces what a database has by what another one has, which is only
	// read. Both run in a container of their official image. EmptyDatabase takes away
	// all that one has, and RunSQL carries out a script in one.
	CopyDatabase(ctx context.Context, order DatabaseCopy) (size int64, err error)
	EmptyDatabase(ctx context.Context, target instance.Managed, engine DatabaseEngine) error
	RunSQL(ctx context.Context, target instance.Managed, engine DatabaseEngine, script string) error
	// DatabaseUsers lists those who can use a database, with its roles, and
	// ChangeDatabaseUser makes, changes or deletes one.
	DatabaseUsers(ctx context.Context, target instance.Managed, engine DatabaseEngine) (DatabaseUsers, error)
	ChangeDatabaseUser(ctx context.Context, target instance.Managed, engine DatabaseEngine, change DatabaseUserChange) error
	// ReadCode gives a file of a commit.
	ReadCode(ctx context.Context, order LookOrder) (string, error)
	// Apply carries out an order. Applying it twice is harmless.
	Apply(ctx context.Context, order Order) error
	// PrepareVault makes a place ready for backups, under this ID or the one that it
	// already has. When known is true, it must already have this one. VaultRoom says what
	// is left there, and fails when the place does not answer or is not the right one.
	PrepareVault(ctx context.Context, place backup.Place, id string, known bool) (backup.Place, string, error)
	VaultRoom(ctx context.Context, v Vault) (Room, error)
	// Backup saves an instance. progress is told how much was read, and may be nil.
	Backup(ctx context.Context, order BackupOrder, progress func(bytes int64)) (backup.Manifest, error)
	// CopyArchive gives a second destination a backup of its own, under this ID, without
	// reading the instance again. The error is a backup.ErrSource when the first backup
	// is what cannot be read.
	CopyArchive(ctx context.Context, from Archive, to Vault, id string, progress func(bytes int64)) (backup.Manifest, error)
	// StoreState puts the state of the server, that fill writes, with the backups.
	StoreState(ctx context.Context, v Vault, m backup.Manifest, fill func(io.Writer) error) (backup.Manifest, error)
	// Archives reads what a destination holds, and counts what it cannot read.
	Archives(ctx context.Context, v Vault) (found []backup.Manifest, unreadable int, err error)
	ReadArchive(ctx context.Context, a Archive) (backup.Manifest, error)
	// VerifyArchive reads a backup to its end.
	VerifyArchive(ctx context.Context, a Archive) error
	// ReadExport writes the export of a backup, as the instance gave it.
	ReadExport(ctx context.Context, a Archive, to io.Writer) error
	// BrowseArchive tells what a directory of a backup has. One that has no list of its
	// files must be read to its end, which start begins.
	BrowseArchive(ctx context.Context, a Archive, at string, start bool) (Files, error)
	// ReadFiles writes a file of a backup, or a directory in an archive. begin is told its
	// name and its size, or -1, once it is found.
	ReadFiles(ctx context.Context, a Archive, at string, begin func(name string, size int64) io.Writer) error
	// DeleteArchive succeeds when there is nothing to delete.
	DeleteArchive(ctx context.Context, a Archive) error
	// TryArchive restores a backup in a copy that nothing reaches, looks at whether it goes
	// on, and deletes it. An error of the code no_space says nothing of the backup: the
	// trial did not begin. DropTrial deletes the copy of a trial that was interrupted.
	TryArchive(ctx context.Context, order TrialOrder) (Tried, error)
	DropTrial(ctx context.Context, target instance.Managed) error
	// CheckRecover says why an order could not give the data of a backup to its
	// instance. It changes nothing.
	CheckRecover(ctx context.Context, order Order) error
	// CheckSnapshot says why a snapshot of an instance would be refused, and Snapshots
	// tells what is known of those that exist.
	CheckSnapshot(ctx context.Context, target instance.Managed) error
	// CheckDropSnapshot says why a snapshot could not be deleted. It changes nothing.
	CheckDropSnapshot(ctx context.Context, target instance.Managed, id string) error
	Snapshots(ctx context.Context, target instance.Managed) ([]instance.Snapshotted, error)
	// Watch reports events until ctx ends. It calls resync whenever events may
	// have been missed: at the start and each time an engine comes back.
	Watch(ctx context.Context, resync func(), handle func(instance.Event))

	// Serve makes the node serve these entrypoints and no other.
	Serve(ctx context.Context, routes []traffic.Route)
	// Protect makes the firewall of the node protect these VMs and no other.
	Protect(ctx context.Context, guards []firewall.Guard) error
	// Pass makes the firewalls of others let through what stays inside these bridges.
	Pass(ctx context.Context, bridges []string) error
	// Naming gives rules of the firewalls of the node that name an interface, and how
	// many others there are.
	Naming(ctx context.Context, link string) (rules []string, more int, err error)
	// CheckFirewall says why the node cannot protect a VM.
	CheckFirewall(ctx context.Context) error
	// Traffic reads what the entrypoints measured since they started.
	Traffic(ctx context.Context) []traffic.Reading
	// Visits tells what the visitors did since the last call.
	Visits(ctx context.Context) traffic.Visits
	// Locate gets the base that tells where the visitors are, or a newer one, which takes
	// minutes. It erases it once nobody wants it.
	Locate(ctx context.Context, wanted bool)
	// Places tells which base there is.
	Places(ctx context.Context) traffic.PlacesState
	// PortUse says whether an entrypoint could listen there. Without try, it only
	// looks at who listens, and never disturbs a program that is about to.
	PortUse(ctx context.Context, network, address string, port uint16, try bool) traffic.PortUse
	// Probe says why an address does not pass a health check, or "". It may be the one
	// of a program inside an instance.
	Probe(ctx context.Context, check traffic.Check, in instance.Managed, address, host string) string
	// Resolve says where a domain leads.
	Resolve(ctx context.Context, host string) Destination
	// PublicAddress returns the address of the node on the Internet, in IPv4 or in
	// IPv6. It is empty when the node has none.
	PublicAddress(ctx context.Context, v6 bool) (string, error)
	// LocalAddress returns the private address of the node, in IPv4. It is empty
	// when the node is directly on the Internet.
	LocalAddress(ctx context.Context) string
	// Reach looks at a name that should lead to this node from the Internet, on a
	// port. chain is the certificate that it shows there, in PEM, if it has one.
	Reach(ctx context.Context, name string, port uint16, chain []byte) (host.Reach, error)
}

// Destination is where a domain leads.
type Destination struct {
	Addresses []string `json:"addresses,omitempty"` // none when the domain is unknown
	Here      bool     `json:"here"`                // one of them belongs to the node
}

// BuildOrder asks for an image. The directory of the build is the one where the
// node puts the code.
type BuildOrder struct {
	Repository source.Repository `json:"repository"`
	Commit     string            `json:"commit"`
	Build      instance.Build    `json:"build"`
	Compose    *ComposeOrder     `json:"compose,omitempty"` // instead of Build
	Script     string            `json:"script,omitempty"`  // instead of both: only read what it asks for
	Owner      string            `json:"owner"`             // the app
	// In is the instance whose Docker does the work. The node clones the code anyway:
	// what gives access to the repository never leaves it.
	In instance.Managed `json:"in,omitzero"`
}

// RunOrder is a script to run in a VM, as root: its text, or a file of a repository.
type RunOrder struct {
	ID         string            `json:"id"`
	Script     string            `json:"script,omitempty"`
	Repository source.Repository `json:"repository"`
	Commit     string            `json:"commit"`
	File       string            `json:"file"`
	Env        map[string]string `json:"env,omitempty"`
	Secrets    map[string]string `json:"secrets,omitempty"` // variables too, that the log must not show
	Data       string            `json:"data,omitempty"`    // the name of the disk to mount in DataDir
	Timeout    time.Duration     `json:"timeout,omitempty"` // the usual one when zero
}

// ExecuteOrder is the script of a routine.
type ExecuteOrder struct {
	ID      string            `json:"id"`
	Script  string            `json:"script"`
	Env     map[string]string `json:"env,omitempty"`
	Secrets map[string]string `json:"secrets,omitempty"` // variables too, that the log must not show
	Timeout time.Duration     `json:"timeout"`
	// In is the instance that runs it. Without one, it gets a container for itself, made
	// of Image.
	In    instance.Managed `json:"in,omitzero"`
	Image string           `json:"image,omitempty"`
	// Door is the directory of the socket that it may use to reach the server.
	Door string `json:"door,omitempty"`
	// Again says that the server has stopped since the first time.
	Again bool `json:"again,omitempty"`
}

// Where a script finds things in its VM.
const (
	CodeDir = "/opt/app" // the code of its repository
	DataDir = "/data"    // what one version leaves to the next
)

// ComposeOrder asks for everything that a file of Compose needs.
type ComposeOrder struct {
	File string `json:"file"`
	// Bundle is the file itself, when it does not come from a repository.
	Bundle  *compose.Bundle `json:"bundle,omitempty"`
	Options compose.Options `json:"options"`
}

// Built is what a build leaves.
type Built struct {
	Commit source.Commit   `json:"commit"`
	Bundle *compose.Bundle `json:"bundle,omitempty"` // of a file of Compose
	Recipe *recipe.Recipe  `json:"recipe,omitempty"` // of a script
	// Image is what the Dockerfile says, even when the build fails.
	Image *dockerfile.File `json:"image,omitempty"`
	// Cache is what stays on the engine, even when the build fails.
	Cache instance.BuildCache `json:"cache,omitzero"`
}

// LookOrder names the commit to look at, and the file of Compose to read. The first
// one is read when it is empty.
type LookOrder struct {
	Repository source.Repository `json:"repository"`
	Commit     string            `json:"commit"`
	File       string            `json:"file,omitempty"`
}

// Outline is what a commit offers to deploy.
type Outline struct {
	Files       []string `json:"files"` // of Compose
	Dockerfiles []string `json:"dockerfiles"`
	// Images says what each Dockerfile asks for.
	Images []dockerfile.File `json:"images"`
	// Scripts set a VM up.
	Scripts []recipe.Script `json:"scripts"`
	File    string          `json:"file,omitempty"` // the one that was read
	Plan    *compose.Plan   `json:"plan,omitempty"`
	Problem string          `json:"problem,omitempty"` // why it cannot be deployed as it is
}

// Info describes a node.
type Info struct {
	Protocol int                     `json:"protocol"`
	Node     string                  `json:"node"`
	Engines  []instance.EngineStatus `json:"engines"`
}

// Inventory is what runs on a node. Failures holds the engines that did not
// answer: their instances are missing from the list.
type Inventory struct {
	Instances []instance.Observed        `json:"instances"`
	Failures  map[instance.Engine]string `json:"failures,omitempty"`
	Inside    map[string]Inside          `json:"inside,omitempty"` // by ID of the parent
}

// Tells says whether what is missing from the inventory does not exist. parent is
// the ID of the instance to look in, or empty for the node.
func (i Inventory) Tells(parent string, kind instance.Kind) bool {
	failures := i.Failures
	if parent != "" {
		in, known := i.Inside[parent]
		if !known || in.Off {
			return false
		}
		failures = in.Failures
	}
	_, down := failures[instance.EngineOf(kind)]
	return !down
}

// Reading is the load of a node at one moment. Failures holds the engines that
// did not answer: their instances are missing.
type Reading struct {
	Node      *instance.NodeLoad         `json:"node,omitempty"` // nil when it cannot be measured
	Storage   []instance.Storage         `json:"storage,omitempty"`
	Instances []instance.Measured        `json:"instances"`
	Failures  map[instance.Engine]string `json:"failures,omitempty"`
	Inside    map[string]Inside          `json:"inside,omitempty"` // by ID of the parent
}

// Order is a change to one managed instance.
type Order struct {
	Action      instance.Action  `json:"action"`
	Target      instance.Managed `json:"target"`
	Spec        instance.Spec    `json:"spec"`   // what is asked
	Before      instance.Spec    `json:"before"` // for a change, or the one of the source for a copy
	Source      instance.Managed `json:"source,omitzero"`
	Force       bool             `json:"force"`           // apply every setting again
	Reattach    bool             `json:"reattach"`        // the container whose network it uses is another one
	Renew       bool             `json:"renew"`           // the image is downloaded again
	Restart     bool             `json:"restart"`         // it runs, and may stop for a while
	Running     bool             `json:"running"`         // whether it must run in the end
	Drain       time.Duration    `json:"drain"`           // to finish the requests in progress, before a stop
	StopTimeout time.Duration    `json:"stop_timeout"`    // before a stop is forced
	KeepVolumes bool             `json:"keep_volumes"`    // for a deletion
	Origin      instance.Origin  `json:"origin,omitzero"` // for an adoption
	// Rollout is for a new version of a program: it must be ready to serve.
	Rollout *instance.Rollout `json:"rollout,omitempty"`
	// Data is the app whose data disk goes away with this VM, its last one.
	Data instance.Managed `json:"data,omitzero"`

	// Archive is the backup that gives its data to the instance, for a creation or to
	// recover. Safety is the one to make before what is there is replaced.
	Archive *Archive `json:"archive,omitempty"`
	Safety  *Archive `json:"safety,omitempty"`
	// Export only loads the export of the backup, in a database that runs.
	Export bool `json:"export,omitempty"`
	// File only puts this file, or this directory, back in the instance.
	File string `json:"file,omitempty"`
	// Snapshot is the one to make, to go back to or to delete, and SnapshotFirst the one
	// to make before going back.
	Snapshot      string            `json:"snapshot,omitempty"`
	SnapshotFirst string            `json:"snapshot_first,omitempty"`
	Renamed       map[string]string `json:"renamed,omitempty"` // the volumes of a new instance, by their name in the backup
	ID            string            `json:"id,omitempty"`      // of the operation
	Volumes       []Volume          `json:"volumes,omitempty"` // that no instance owns, made again if docker lost them
	Group         string            `json:"group,omitempty"`
}

const (
	// readTimeout keeps a stuck engine from blocking what the others report.
	readTimeout  = 10 * time.Second
	minRetryWait = time.Second
	maxRetryWait = 30 * time.Second
)

// Volume is a container volume that no instance owns.
type Volume struct {
	Target instance.Managed     `json:"target"`
	Place  instance.VolumePlace `json:"place"`
}

// Machine measures the node itself.
type Machine interface {
	// PublicAddress returns host.ErrNoRoute when there is none.
	PublicAddress(ctx context.Context, v6 bool) (netip.Addr, error)
	LocalAddress(ctx context.Context) (netip.Addr, bool)
	Reach(ctx context.Context, name string, port uint16, chain []byte) (host.Reach, error)
	Load() (instance.NodeLoad, error)
	// Holding returns the filesystem of a path.
	Holding(path string) (host.Filesystem, error)
	// Discards says whether what holds a path is mounted with "discard".
	Discards(path string) bool
	// Listener finds the program that listens on a port. Its name is empty when it
	// is not known.
	Listener(network string, port uint16) (name string, found bool)
	// Links says how it is connected.
	Links() (instance.Links, error)
	// Bridges tells its bridges, and ChangeBridge asks its helper to change them.
	Bridges() (nodebridge.State, error)
	ChangeBridge(ctx context.Context, o nodebridge.Order) (nodebridge.Answer, error)
	// Update tells how the last update of VirtualFleet went, and InstallUpdate asks its
	// helper to begin one.
	Update() (nodeupdate.State, error)
	InstallUpdate(ctx context.Context, version string) error
	// Exposure tells its ports, and from where they can be reached.
	Exposure(ctx context.Context) (nodeguard.State, error)
	// Wall gives an order to the helper that holds its firewall.
	Wall(ctx context.Context, o nodewall.Order) (nodewall.Answer, error)
	// Boot changes each time the machine starts. It is empty when it is not known.
	Boot() string
}

// Local is the agent of the machine it runs on.
type Local struct {
	// Machine is this one, unless a test replaces it.
	Machine Machine
	// Firewall is the one of this node, unless a test replaces it.
	Firewall *firewall.Firewall
	// Inner opens the engines that run inside an instance, by the kind of what they
	// run. It must not change once the agent works.
	Inner map[instance.Kind]func(Dial) (driver.Driver, error)

	// Builds is the directory where the code goes for the time of a build. What it
	// holds is deleted.
	Builds string

	// Base tells where the visitors are. It must be set before the first call to Serve.
	// Without it, nobody knows.
	Base *places.Base

	// Transfers is the directory of the backups on their way to or from an S3 storage.
	// Without it, they go with the temporary files of the system.
	Transfers string
	// TrialSteady is how long the copy of a trial must run, and TrialBegins how long what it
	// says of itself is waited for. The usual times when zero.
	TrialSteady, TrialBegins time.Duration

	serving  sync.Once
	building sync.Mutex
	trimming trimming
	looking  sync.Mutex
	turns    turns
	guests   guests
	// crossings has a place for each connection to a program inside an instance.
	crossings chan struct{}
	lists     listings // of the files of the backups that someone looks at
	// trials has the IDs of the copies of the trials that go on.
	trials  sync.Map
	drivers []driver.Driver
	proxy   *proxy.Proxy
	log     *slog.Logger
}

var _ Agent = (*Local)(nil)

// NewLocal returns an agent that uses the given drivers, one per engine.
func NewLocal(log *slog.Logger, drivers ...driver.Driver) *Local {
	l := &Local{Machine: host.Machine{}, Firewall: firewall.New(), drivers: drivers, proxy: proxy.New(log), log: log, crossings: make(chan struct{}, maxCrossings)}
	l.proxy.Cross = l.cross
	return l
}

func (l *Local) driver(kind instance.Kind) (driver.Driver, error) {
	for _, d := range l.drivers {
		if d.Kind() == kind {
			return d, nil
		}
	}
	return nil, instance.Errorf(instance.CodeUnavailable, "this node cannot run instances of type %s", kind)
}

// gather asks every engine of the node at once and separates the failures.
func gather[T any](ctx context.Context, l *Local, ask func(context.Context, driver.Driver) ([]T, error)) ([]T, map[instance.Engine]string) {
	return gatherFrom(ctx, l.drivers, ask)
}

func gatherFrom[T any](ctx context.Context, drivers []driver.Driver, ask func(context.Context, driver.Driver) ([]T, error)) ([]T, map[instance.Engine]string) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	results := make([][]T, len(drivers))
	errs := make([]error, len(drivers))
	var wg sync.WaitGroup
	for i, d := range drivers {
		wg.Go(func() { results[i], errs[i] = ask(ctx, d) })
	}
	wg.Wait()
	var out []T
	var failures map[instance.Engine]string
	for i, d := range drivers {
		if errs[i] != nil {
			if failures == nil {
				failures = map[instance.Engine]string{}
			}
			failures[d.Engine()] = errs[i].Error()
			continue
		}
		out = append(out, results[i]...)
	}
	return out, failures
}

// Info implements Agent.
func (l *Local) Info(ctx context.Context) Info {
	name, err := os.Hostname()
	if err != nil {
		name = "localhost"
	}
	engines, _ := gather(ctx, l, func(ctx context.Context, d driver.Driver) ([]instance.EngineStatus, error) {
		return []instance.EngineStatus{d.Status(ctx)}, nil
	})
	return Info{Protocol: ProtocolVersion, Node: name, Engines: engines}
}

// Missing implements Agent.
func (l *Local) Missing(context.Context) []instance.Engine {
	var out []instance.Engine
	for _, d := range l.drivers {
		if !d.Installed() {
			out = append(out, d.Engine())
		}
	}
	return out
}

// Inventory implements Agent.
func (l *Local) Inventory(ctx context.Context, parents []instance.Parent) Inventory {
	list, failures := gather(ctx, l, func(ctx context.Context, d driver.Driver) ([]instance.Observed, error) { return d.List(ctx) })
	list = slices.DeleteFunc(list, onTrial)
	states := statesOf(parents, list, failures)
	l.keep(parents, states)
	more, within := inside(ctx, l, parents, states,
		func(ctx context.Context, d driver.Driver) ([]instance.Observed, error) { return d.List(ctx) }, under)
	return Inventory{Instances: append(list, more...), Failures: failures, Inside: within}
}

// Measure implements Agent.
func (l *Local) Measure(ctx context.Context, parents []instance.Parent) Reading {
	var out Reading
	var places []instance.Place
	var wg sync.WaitGroup
	wg.Go(func() {
		out.Instances, out.Failures = gather(ctx, l, func(ctx context.Context, d driver.Driver) ([]instance.Measured, error) { return d.Measure(ctx) })
		out.Instances = slices.DeleteFunc(out.Instances, func(m instance.Measured) bool { return onTrial(m.Observed) })
		list := make([]instance.Observed, len(out.Instances))
		for n, i := range out.Instances {
			list[n] = i.Observed
		}
		more, states := inside(ctx, l, parents, statesOf(parents, list, out.Failures),
			func(ctx context.Context, d driver.Driver) ([]instance.Measured, error) { return d.Measure(ctx) },
			func(i *instance.Measured, parent instance.Managed) { under(&i.Observed, parent) })
		out.Instances, out.Inside = append(out.Instances, more...), states
	})
	wg.Go(func() { // an engine that is down also fails above
		places, _ = gather(ctx, l, func(ctx context.Context, d driver.Driver) ([]instance.Place, error) { return d.Places(ctx) })
	})
	wg.Wait()
	switch load, err := l.Machine.Load(); {
	case err == nil:
		out.Node = &load
	case !errors.Is(err, host.ErrUnsupported):
		l.log.Warn("cannot measure the node", "error", err)
	}
	out.Storage = l.storage(places)
	return out
}

// storage groups the places that fill up together. The root is always there:
// nothing works on a node once it is full.
func (l *Local) storage(places []instance.Place) []instance.Storage {
	var out []instance.Storage
	at := map[string]int{} // mount point → position
	root := instance.Place{Path: "/"}
	for _, place := range append([]instance.Place{root}, places...) {
		if place.Path == "" {
			out = append(out, instance.Storage{Name: place.Name, Uses: []instance.Place{place}, Used: place.Used, Capacity: place.Capacity})
			continue
		}
		fs, err := l.Machine.Holding(place.Path)
		if err != nil {
			if !errors.Is(err, host.ErrUnsupported) {
				l.log.Warn("cannot measure a storage", "path", place.Path, "error", err)
			}
			continue
		}
		pos, known := at[fs.Mount]
		if !known {
			pos = len(out)
			at[fs.Mount] = pos
			out = append(out, instance.Storage{Name: fs.Mount, Used: fs.Used, Capacity: fs.Capacity})
		}
		if place != root {
			out[pos].Uses = append(out[pos].Uses, place)
		}
	}
	return out
}

// Networks implements Agent.
func (l *Local) Networks(ctx context.Context) ([]instance.Network, map[instance.Engine]string) {
	return gather(ctx, l, func(ctx context.Context, d driver.Driver) ([]instance.Network, error) { return d.Networks(ctx) })
}

// Volumes implements Agent.
func (l *Local) Volumes(ctx context.Context, in instance.Managed) ([]instance.Volume, map[instance.Engine]string) {
	list, failures := gatherFrom(ctx, l.driversOf(in), func(ctx context.Context, d driver.Driver) ([]instance.Volume, error) { return d.Volumes(ctx) })
	return slices.DeleteFunc(list, func(v instance.Volume) bool {
		_, trying := l.trials.Load(v.Owner)
		return trying
	}), failures
}

// Describe implements Agent.
func (l *Local) Describe(ctx context.Context, in instance.Managed, kind instance.Kind, engineID string) (instance.Details, error) {
	d, err := l.driverOf(in, kind)
	if err != nil {
		return instance.Details{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	return d.Describe(ctx, engineID)
}

// Logs implements Agent.
func (l *Local) Logs(
	ctx context.Context, in instance.Managed, kind instance.Kind, engineID string, opts instance.LogOptions,
) (iter.Seq2[instance.LogLine, error], error) {
	d, err := l.driverOf(in, kind)
	if err != nil {
		return nil, err
	}
	return d.Logs(ctx, engineID, opts)
}

// Images implements Agent.
func (l *Local) Images(ctx context.Context, kind instance.Kind, query string) ([]instance.Image, error) {
	d, err := l.driver(kind)
	if err != nil {
		return nil, err
	}
	return d.Images(ctx, query)
}

// Validate implements Agent.
func (l *Local) Validate(ctx context.Context, in instance.Managed, kind instance.Kind, spec instance.Spec, before *instance.Spec) error {
	d, err := l.driverOf(in, kind)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	return d.Validate(ctx, spec, before)
}

// Examine implements Agent.
func (l *Local) Examine(ctx context.Context, kind instance.Kind, engineID string) (instance.Adoptable, error) {
	d, err := l.driver(kind)
	if err != nil {
		return instance.Adoptable{}, err
	}
	return d.Examine(ctx, engineID)
}

// Owned implements Agent.
func (l *Local) Owned(ctx context.Context, target instance.Managed) ([]string, error) {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return nil, err
	}
	return d.Owned(ctx, target)
}

// Console implements Agent.
func (l *Local) Console(ctx context.Context, target instance.Managed, opts instance.ConsoleOptions) (instance.Console, error) {
	d, err := l.driverOf(target.Parent(), target.Kind())
	if err != nil {
		return nil, err
	}
	return d.Console(ctx, target, opts)
}

// Apply implements Agent.
func (l *Local) Apply(ctx context.Context, o Order) error {
	d, err := l.driverOf(o.Target.Parent(), o.Target.Kind())
	if err != nil {
		return err
	}
	drain := func(ctx context.Context) {
		if o.Drain > 0 {
			l.proxy.Drain(ctx, o.Target.ID(), o.Drain)
		}
	}
	change := driver.Change{
		Before: o.Before, After: o.Spec, Force: o.Force, Reattach: o.Reattach, Renew: o.Renew, Restart: o.Restart, Timeout: o.StopTimeout, Drain: drain, Rollout: o.Rollout,
	}
	adoption := driver.Adoption{Origin: o.Origin, Spec: o.Spec, Timeout: o.StopTimeout}
	for _, v := range o.Volumes { // docker would make an empty one elsewhere
		if err := l.AddVolume(ctx, v.Target, v.Place); err != nil {
			return err
		}
	}
	switch o.Action {
	case instance.Change, instance.Restore:
		defer l.proxy.Resume(o.Target.ID())
	case instance.Stop, instance.Restart, instance.Delete:
		drain(ctx)
		// Whatever happens next: an instance that is gone fails its health check.
		defer l.proxy.Resume(o.Target.ID())
	}
	if o.Action == instance.Recover || o.Action == instance.Create && o.Archive != nil {
		return l.recover(ctx, o)
	}
	if slices.Contains([]instance.Action{instance.Snapshot, instance.Revert, instance.DropSnapshot}, o.Action) {
		return l.snapshot(ctx, d, o, change)
	}
	switch o.Action {
	case instance.Create:
		if err := d.Create(ctx, o.Target, o.Spec); err != nil {
			return err
		}
		return l.start(ctx, d, o)
	case instance.Clone:
		if err := d.Clone(ctx, o.Target, o.Source, change); err != nil {
			return err
		}
		return l.start(ctx, d, o)
	case instance.Change:
		if !o.Renew && instance.OnlyKnown(o.Target.Kind(), instance.Compare(o.Target.Kind(), o.Before, o.Spec)) {
			return nil // the engine has nothing to do
		}
		if err := l.hold(ctx, d, o); err != nil {
			return err
		}
		if err := d.Change(ctx, o.Target, change); err != nil {
			return err
		}
		return l.hold(ctx, d, o) // it may have another network card
	case instance.Restore:
		if o.Force || o.Reattach {
			if err := d.Change(ctx, o.Target, change); err != nil {
				return err
			}
		}
		if !o.Running {
			return d.Stop(ctx, o.Target, o.StopTimeout)
		}
		return l.boot(ctx, d, o)
	case instance.Start:
		return l.start(ctx, d, o)
	case instance.Stop:
		return d.Stop(ctx, o.Target, o.StopTimeout)
	case instance.Restart:
		if err := d.Stop(ctx, o.Target, o.StopTimeout); err != nil {
			return err
		}
		return l.start(ctx, d, o)
	case instance.Delete:
		// A clean stop first, for the data that stays: kept volumes, and host
		// directories of a container. A VM that loses its disks can skip it.
		shared := slices.ContainsFunc(o.Spec.Disks, func(k *instance.Disk) bool { return k.Owner != "" }) && o.Data.ID() == ""
		if o.KeepVolumes || shared || o.Target.Kind() == instance.Container {
			err := d.Stop(ctx, o.Target, o.StopTimeout)
			if err != nil && instance.CodeOf(err) != instance.CodeNotFound {
				return err
			}
		}
		if err := d.Delete(ctx, o.Target, o.KeepVolumes); err != nil || o.Data.ID() == "" {
			return err
		}
		return dropData(ctx, d, o.Data)
	case instance.Adopt:
		return d.Adopt(ctx, o.Target, adoption)
	case instance.Settle:
		return d.Settle(ctx, o.Target, adoption)
	case instance.Release:
		return d.Release(ctx, o.Target, adoption)
	default:
		return fmt.Errorf("unknown action %q", o.Action)
	}
}

// dropData deletes the data disk of an app.
func dropData(ctx context.Context, d driver.Driver, owner instance.Managed) error {
	list, err := d.Volumes(ctx)
	if err != nil {
		return err
	}
	for _, v := range list {
		if v.Owner == owner.ID() {
			if err := d.DeleteVolume(ctx, owner, v.Pool, v.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// hold protects a VM that asks for the firewall. It must not run without.
func (l *Local) hold(ctx context.Context, d driver.Driver, o Order) error {
	cards, ok := d.(driver.Carded)
	if !ok || !o.Spec.Guarded() || o.Target.Parent().ID() != "" {
		return nil
	}
	list, err := cards.Cards(ctx, o.Target)
	if err != nil {
		return err
	}
	return l.Firewall.Hold(ctx, firewall.Guard{ID: o.Target.ID(), MACs: list, Open: o.Spec.Open})
}

func (l *Local) boot(ctx context.Context, d driver.Driver, o Order) error {
	if err := l.hold(ctx, d, o); err != nil {
		return err
	}
	return d.Start(ctx, o.Target)
}

// Boot implements Agent.
func (l *Local) Boot(context.Context) string { return l.Machine.Boot() }

// start waits for a program to be ready, if something depends on it.
func (l *Local) start(ctx context.Context, d driver.Driver, o Order) error {
	if err := l.boot(ctx, d, o); err != nil {
		return err
	}
	if roller, ok := d.(driver.Roller); ok && o.Rollout != nil {
		return roller.Await(ctx, o.Target, *o.Rollout)
	}
	return nil
}

// Watch implements Agent.
func (l *Local) Watch(ctx context.Context, resync func(), handle func(instance.Event)) {
	l.guests.mu.Lock()
	l.guests.ctx, l.guests.listen = ctx, func(ctx context.Context, parent instance.Managed, d driver.Driver) {
		about := func() { // whether its engine answers has changed
			handle(instance.Event{Time: time.Now().UTC(), Kind: parent.Kind(), Name: parent.Name(), Action: instance.InsideChanged})
			resync()
		}
		l.watch(ctx, l.log.With("inside", parent.Name()), d, about, func(e instance.Event) {
			e.Name = instance.JoinName(parent.Name(), e.Name)
			handle(e)
		})
	}
	l.guests.mu.Unlock()
	var wg sync.WaitGroup
	for _, d := range l.drivers {
		wg.Go(func() { l.watch(ctx, l.log, d, resync, handle) })
	}
	wg.Wait()
}

func (l *Local) watch(ctx context.Context, log *slog.Logger, d driver.Driver, resync func(), handle func(instance.Event)) {
	log = log.With("engine", d.Engine())
	wait := minRetryWait
	down := false
	for {
		err := d.Watch(ctx, func() {
			log.Info("engine connected")
			wait, down = minRetryWait, false
			resync()
		}, handle)
		if ctx.Err() != nil {
			return
		}
		if !down { // say it once, not at every attempt
			log.Warn("engine unavailable, retrying", "error", err)
			down = true
			resync()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, maxRetryWait)
	}
}
