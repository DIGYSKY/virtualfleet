// Package store keeps what VirtualFleet must not forget: the instances it manages, the
// operations on them, the entrypoints, the settings and the alerts (ADR-0007). Metrics and logs never go in there.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// The errors callers can tell apart.
var (
	ErrNotFound  = errors.New("not found")
	ErrNameTaken = errors.New("name already taken")
	ErrBusy      = errors.New("an operation is already in progress")
)

// Store is the state of one node.
type Store interface {
	// Create records a new instance together with its creation. It returns
	// ErrNameTaken when the name is in use, and then writes nothing. It returns
	// ErrNotFound when its parent is gone, and ErrBusy when it is changing.
	// The runs are what it will do once it exists.
	Create(ctx context.Context, i Instance, op Operation, runs ...Run) error
	// Begin records an operation and, unless wanted is empty, the state it aims
	// at. It returns ErrBusy while another operation is open on the instance, on
	// its parent, or on what runs inside it.
	Begin(ctx context.Context, op Operation, wanted instance.State) error
	// BeginAll records several operations, all or none.
	BeginAll(ctx context.Context, steps ...Step) error
	// Update replaces what was asked of an instance, without any operation. It
	// returns ErrBusy while one is open, and ErrNameTaken. What runs inside the
	// instance follows its name.
	Update(ctx context.Context, i Instance) error
	// SetRunning marks an operation as being carried out.
	SetRunning(ctx context.Context, operationID string) error
	// Finish closes an operation. failure is empty on success: otherwise, the
	// instance gets back the settings it had. With forget, the instance is removed
	// at the same time.
	Finish(ctx context.Context, operationID, failure string, forget bool) error
	// SetDrift records the last drift that was reported, so that it is reported
	// once, even across a restart.
	SetDrift(ctx context.Context, instanceID, drift string) error

	Instances(ctx context.Context) ([]Instance, error)
	InstanceByName(ctx context.Context, name string) (Instance, error)
	InstanceByID(ctx context.Context, id string) (Instance, error)
	Operation(ctx context.Context, id string) (Operation, error)
	// Operations returns the latest operations of an instance, newest first.
	Operations(ctx context.Context, instanceID string, limit int) ([]Operation, error)
	// LatestOperations returns the latest operations on any instance, newest first.
	LatestOperations(ctx context.Context, limit int) ([]Operation, error)
	// ForceStop makes an open stop force the instance, instead of waiting for it.
	// It returns ErrNotFound when none is open.
	ForceStop(ctx context.Context, instanceID string) (Operation, error)
	// FailedOperations returns those that failed since a time, when nothing has
	// ended since on the same instance, nor on another one of that name. The backups
	// do not count: they change nothing.
	FailedOperations(ctx context.Context, since time.Time) ([]Operation, error)
	// Open returns the operations that have not ended, oldest first.
	Open(ctx context.Context) ([]Operation, error)
	// OpenSince adds those that ended since t.
	OpenSince(ctx context.Context, t time.Time) ([]Operation, error)

	// Managed gives the right to write to an instance (ADR-0008). It exists only
	// for an instance the state holds.
	Managed(ctx context.Context, instanceID string) (instance.Managed, error)
	// Parents returns the instances that others can run in.
	Parents(ctx context.Context) ([]instance.Parent, error)

	// Groups returns the groups of instances, by name. "default" is always there.
	Groups(ctx context.Context) ([]Group, error)
	// CreateGroup records a group with its secrets and the instances that begin in it,
	// all or none.
	// It returns ErrNameTaken when the name of the group or of an instance is in use.
	CreateGroup(ctx context.Context, g Group, secrets []SharedSecret, copies ...Creation) error
	// UpdateGroup changes a group, and begins the operations that this takes.
	UpdateGroup(ctx context.Context, g Group, steps ...Step) error
	// DeleteGroup returns ErrNotEmpty while it has instances, secrets, or a project.
	DeleteGroup(ctx context.Context, name string) error
	// Approvals returns what the AI agents asked for and that has this status, or all
	// of it when it is empty, newest first.
	Approvals(ctx context.Context, status ApprovalStatus) ([]Approval, error)
	// SharedSecrets returns the secrets of every group, by group then by name.
	SharedSecrets(ctx context.Context) ([]SharedSecret, error)
	// AddSharedSecret returns ErrNameTaken, or ErrNotFound without its group.
	AddSharedSecret(ctx context.Context, secret SharedSecret) error
	// UpdateSharedSecret replaces the value and the description of a secret.
	UpdateSharedSecret(ctx context.Context, secret SharedSecret) error
	DeleteSharedSecret(ctx context.Context, group, name string) error

	// Owners gives the right to delete the volumes that were made for an instance,
	// by ID. It also has the instances that are gone.
	Owners(ctx context.Context) (map[string]Owner, error)
	// Networks and Pools return what VirtualFleet made, by name.
	Networks(ctx context.Context) ([]Network, error)
	// PutNetwork replaces the network of this kind with the same name, if any.
	PutNetwork(ctx context.Context, n Network) error
	DeleteNetwork(ctx context.Context, id string) error
	// ManagedNetwork and ManagedPool give the right to write to one.
	ManagedNetwork(ctx context.Context, id string) (instance.Managed, error)

	// Record adds an entry to the audit log, and Audit reads it.
	Record(ctx context.Context, e AuditEntry) error
	Audit(ctx context.Context, f AuditFilter) (AuditPage, error)
	ManagedPool(ctx context.Context, id string) (instance.Managed, error)
	Pools(ctx context.Context) ([]Pool, error)
	// PutPool replaces the pool with the same name, if any.
	PutPool(ctx context.Context, p Pool) error
	DeletePool(ctx context.Context, id string) error
	// Volumes returns the container volumes that no instance owns, by name, and
	// ManagedVolume gives the right to write to one.
	Volumes(ctx context.Context) ([]Volume, error)
	PutVolume(ctx context.Context, v Volume) error
	ManagedVolume(ctx context.Context, id string) (instance.Managed, error)
	DeleteVolume(ctx context.Context, id string) error

	// Registries returns the accounts of the registries, by host.
	Registries(ctx context.Context) ([]Registry, error)
	// PutRegistry replaces the account of the same registry, if any.
	PutRegistry(ctx context.Context, r Registry) error
	DeleteRegistry(ctx context.Context, host string) error

	// Scripts returns the scripts that new VMs can run, by name.
	Scripts(ctx context.Context) ([]Script, error)
	// PutScript replaces the script of the same name, if any.
	PutScript(ctx context.Context, s Script) error
	DeleteScript(ctx context.Context, name string) error
	// Runs returns the scripts that an instance runs, in order, or those of every
	// instance when it is empty. They go away with their instance.
	Runs(ctx context.Context, instanceID string) ([]Run, error)
	// UpdateRuns replaces runs, all or none. Their instance and their number say which.
	UpdateRuns(ctx context.Context, runs ...Run) error

	// Routines returns the scripts that run by themselves, by name.
	Routines(ctx context.Context) ([]Routine, error)
	// PutRoutine returns ErrNameTaken when another one has the name, which never
	// changes.
	PutRoutine(ctx context.Context, r Routine) error
	// DeleteRoutine also forgets its executions.
	DeleteRoutine(ctx context.Context, id string) error
	// AddExecution gives its number to an execution. due, unless it is zero, is the time
	// that it deals with. It returns ErrNotFound when the routine is gone.
	AddExecution(ctx context.Context, e Execution, due time.Time) (Execution, error)
	// Executions returns those of a routine, or of all when it is empty, newest first.
	Executions(ctx context.Context, routineID string) ([]Execution, error)
	UpdateExecution(ctx context.Context, e Execution) error
	// TrimExecutions forgets those that ended, beyond the latest ones of each routine.
	TrimExecutions(ctx context.Context, keep int) error

	// Destinations returns where the backups go, by name.
	Destinations(ctx context.Context) ([]Destination, error)
	// AddDestination returns ErrNameTaken when another one has the name or the path.
	AddDestination(ctx context.Context, d Destination) error
	// ChangeDestination changes the place of a destination, and nothing else.
	ChangeDestination(ctx context.Context, d Destination) error
	// DeleteDestination also forgets the backups that it holds. It returns ErrNotEmpty
	// while a schedule uses it, and ErrBusy while a backup goes there.
	DeleteDestination(ctx context.Context, id string) error
	Schedules(ctx context.Context) ([]Schedule, error)
	// PutSchedule returns ErrNameTaken when another one has the name, which never
	// changes.
	PutSchedule(ctx context.Context, schedule Schedule) error
	// RunSchedule records that a schedule was carried out, with its backups.
	RunSchedule(ctx context.Context, id string, at time.Time, backups ...Backup) error
	// DeleteSchedule keeps its backups.
	DeleteSchedule(ctx context.Context, id string) error
	// Backups returns every backup, newest first.
	Backups(ctx context.Context) ([]Backup, error)
	Backup(ctx context.Context, id string) (Backup, error)
	// Snapshots returns those of an instance, or of all when id is empty, oldest first.
	Snapshots(ctx context.Context, instanceID string) ([]Snapshot, error)
	// BeginSnapshot adds one, if it is not nil, with the operation that needs it. It
	// returns ErrNameTaken when the instance has one of that name.
	BeginSnapshot(ctx context.Context, added *Snapshot, step Step) error
	DeleteSnapshot(ctx context.Context, id string) error
	// AddBackups leaves those that are already known as they are.
	AddBackups(ctx context.Context, backups ...Backup) error
	UpdateBackup(ctx context.Context, b Backup) error
	DeleteBackup(ctx context.Context, id string) error
	// Trials returns the last trial of each instance in each schedule, oldest first.
	Trials(ctx context.Context) ([]Trial, error)
	// PutTrial replaces the one of the same instance in the same schedule.
	PutTrial(ctx context.Context, t Trial) error
	DeleteTrial(ctx context.Context, id string) error
	// ManagedTrial returns the copy of a trial that goes on.
	ManagedTrial(ctx context.Context, id string) (instance.Managed, error)

	// Forges returns the accesses to the forges, by name.
	Forges(ctx context.Context) ([]Forge, error)
	// PutForge returns ErrNameTaken when another one has the name, which never
	// changes.
	PutForge(ctx context.Context, f Forge) error
	DeleteForge(ctx context.Context, id string) error
	// Watches returns what is known of the repositories, by app.
	Watches(ctx context.Context) (map[string]Watch, error)
	// PutWatch returns ErrNotFound when the app is gone.
	PutWatch(ctx context.Context, appID string, w Watch) error

	// DNSAccesses returns the accesses to the DNS providers, by name.
	DNSAccesses(ctx context.Context) ([]DNSAccess, error)
	// PutDNSAccess returns ErrNameTaken when another one has the name, which never
	// changes.
	PutDNSAccess(ctx context.Context, a DNSAccess) error
	// DeleteDNSAccess returns ErrNotEmpty while a domain needs it.
	DeleteDNSAccess(ctx context.Context, id string) error
	// Domains returns the domains that VirtualFleet manages, by name.
	Domains(ctx context.Context) ([]Domain, error)
	// PutDomain returns ErrNotFound when its access is gone.
	PutDomain(ctx context.Context, d Domain) error
	// DeleteDomain also forgets its subdomains and its records.
	DeleteDomain(ctx context.Context, name string) error
	// Subdomains returns those that someone asked for, by host.
	Subdomains(ctx context.Context) ([]Subdomain, error)
	// PutSubdomain returns ErrNotFound when its domain is gone.
	PutSubdomain(ctx context.Context, d Subdomain) error
	DeleteSubdomain(ctx context.Context, host string) error
	// DNSRecords returns the records that VirtualFleet made.
	DNSRecords(ctx context.Context) ([]DNSRecord, error)
	// PutDNSRecord adds a record, to which it gives an ID, or changes its value.
	PutDNSRecord(ctx context.Context, r DNSRecord) (DNSRecord, error)
	DeleteDNSRecord(ctx context.Context, id int64) error

	// Projects returns the projects, by name, and Apps the apps of all of them.
	Projects(ctx context.Context) ([]Project, error)
	// PutProject returns ErrNameTaken when another one has the name, which never
	// changes. The project gets the group of that name, made if there is none.
	PutProject(ctx context.Context, p Project) error
	// DeleteProject returns ErrNotEmpty while it has apps.
	DeleteProject(ctx context.Context, id string) error
	Apps(ctx context.Context) ([]App, error)
	// PutApp returns ErrNameTaken when another one has the name. The name and the
	// project never change.
	PutApp(ctx context.Context, a App) error
	// DeleteApp also deletes its releases.
	DeleteApp(ctx context.Context, id string) error
	// Releases returns the releases of an app, newest first.
	Releases(ctx context.Context, appID string) ([]Release, error)
	// CurrentReleases returns those that matter now, oldest first: the ones on their
	// way, the one online, and the last one of each app.
	CurrentReleases(ctx context.Context) ([]Release, error)
	// AddRelease gives its number to a release. It takes the place of the one that
	// waits, if any.
	AddRelease(ctx context.Context, r Release) (Release, error)
	// UpdateRelease returns ErrBusy when the release has none of the statuses that
	// from names. When it goes live, the one that was becomes a previous one.
	UpdateRelease(ctx context.Context, r Release, from ...ReleaseStatus) error
	// Bundle returns what it takes to put a release of a file of Compose online. It is
	// encrypted, and the releases never come with it.
	Bundle(ctx context.Context, releaseID string) ([]byte, error)
	// ForgetImage says that an image is no longer there.
	ForgetImage(ctx context.Context, image string) error
	// KeepBuildCache remembers what a build of an app left on an engine, and forgets
	// what the engine no longer has.
	KeepBuildCache(ctx context.Context, engine, appID string, c instance.BuildCache) error
	// BuildCache returns what the builds of the apps left, by engine. It may be gone.
	BuildCache(ctx context.Context) (map[string][]instance.CacheStep, error)
	// UselessBuildCache returns what only deleted apps used, by engine.
	UselessBuildCache(ctx context.Context) (map[string][]instance.CacheStep, error)
	// ForgetBuildCache forgets what deleted apps left on an engine, except these steps.
	ForgetBuildCache(ctx context.Context, engine string, except []string) error

	Accounts(ctx context.Context) ([]Account, error)
	// Tokens returns the API tokens, by name.
	Tokens(ctx context.Context) ([]Token, error)
	// Setting reads what the user chose into a value that holds the defaults.
	Setting(ctx context.Context, key string, into any) error
	SetSetting(ctx context.Context, key string, value any) error
	// Secret reads a setting that is encrypted, empty when there is none.
	Secret(ctx context.Context, key string) (string, error)
	SetSecret(ctx context.Context, key, secret string) error

	// Events returns the latest events of the instances, oldest first.
	Events(ctx context.Context) ([]Event, error)
	// AddEvents records events, and forgets the oldest ones beyond limit.
	AddEvents(ctx context.Context, events []Event, limit int) error

	// Alerts returns the alerts that have not ended, oldest first.
	Alerts(ctx context.Context) ([]Alert, error)
	// PutAlert and DeleteAlert also record who must be told, at the same time.
	PutAlert(ctx context.Context, a Alert, told ...Notice) error
	DeleteAlert(ctx context.Context, subject string, told ...Notice) error

	// Channels returns where the alerts are told, by name.
	Channels(ctx context.Context) ([]Channel, error)
	// PutChannel keeps a channel. What a paused one had to send is forgotten.
	PutChannel(ctx context.Context, c Channel) error
	DeleteChannel(ctx context.Context, id string) error
	// Notices returns what waits to be sent, oldest first.
	Notices(ctx context.Context) ([]Notice, error)
	// RecordDelivery records an attempt, and forgets the notices that went through.
	RecordDelivery(ctx context.Context, channelID string, d Delivery, done []int64) error
	DropNotices(ctx context.Context, ids []int64) error

	// Entrypoints returns the entrypoints, by name.
	Entrypoints(ctx context.Context) ([]Entrypoint, error)
	// CreateEntrypoint returns ErrNameTaken when another one has the name. keys
	// may be nil.
	CreateEntrypoint(ctx context.Context, e Entrypoint, keys *traffic.KeyPair) error
	UpdateEntrypoint(ctx context.Context, e Entrypoint) error
	DeleteEntrypoint(ctx context.Context, id string) error
	// Certificates returns the certificates by entrypoint ID.
	Certificates(ctx context.Context) (map[string]traffic.KeyPair, error)
	// SetCertificate replaces the certificate of an entrypoint, or removes it.
	SetCertificate(ctx context.Context, entrypointID string, keys *traffic.KeyPair) error

	// Scalings returns the automatic scalings by ID of the origin.
	Scalings(ctx context.Context) (map[string]Scaling, error)
	// Scale adds and removes replicas, all or none.
	Scale(ctx context.Context, change ScaleChange) error
	// DeleteOrigin begins the deletion of an instance and of its replicas. Its
	// entrypoints go away at once.
	DeleteOrigin(ctx context.Context, operations []Operation) error

	// BeginAdoption records an adoption with the instances that it takes over. It
	// returns ErrNameTaken when a name is in use. Until the adoption ends, every
	// other operation on them returns ErrBusy.
	BeginAdoption(ctx context.Context, a Adoption, instances []Instance) error
	// ResumeAdoption forgets the failures of an adoption, and may turn it back. It
	// returns ErrNotFound once it has ended.
	ResumeAdoption(ctx context.Context, id string, goal Goal) error
	FinishAdoption(ctx context.Context, id string) error
	Adoption(ctx context.Context, id string) (Adoption, error)
	// Adoptions returns the latest adoptions, newest first.
	Adoptions(ctx context.Context) ([]Adoption, error)
	// OpenAdoptions returns those that did not end.
	OpenAdoptions(ctx context.Context) ([]Adoption, error)

	// Copy writes the whole state to a new file, while others go on. Its secrets only
	// open with the key of the vault.
	Copy(ctx context.Context, path string) error
	Close() error
}

// Owner is the instance that a volume was made for, or the app whose data it holds.
type Owner struct {
	Managed instance.Managed
	App     bool
	Former  bool // it is gone
}

// Step is one operation of several that begin together.
type Step struct {
	Operation Operation
	Wanted    instance.State // unchanged when empty
	Spec      *instance.Spec // the new settings, if they change
	Group     string         // the new group, if it changes
}

// Snapshot is what a VM was at one moment. Its engine has the disks.
type Snapshot struct {
	ID         string
	InstanceID string
	Name       string // its own in the instance
	Spec       instance.Spec
	Auto       bool // made before going back to another one
	CreatedAt  time.Time
	ExpiresAt  time.Time // zero when it stays
}

// ScaleChange is a change of the number of replicas.
type ScaleChange struct {
	OriginID string
	Create   []Creation
	Delete   []Operation
	Scaling  *Scaling // the new automatic scaling, if it changes
	Fixed    bool     // ends the automatic scaling
}

// Creation is a new instance, with the operation that creates it.
type Creation struct {
	Instance  Instance
	Operation Operation
}

// Instance is an instance VirtualFleet manages, as the user asked for it.
type Instance struct {
	ID        string
	Kind      instance.Kind
	Name      string
	Group     string
	Spec      instance.Spec
	Wanted    instance.State // running or stopped
	Drift     string
	CreatedAt time.Time
	OriginID  string // of the instance that a replica copies
	ParentID  string // of the instance that it runs in, empty on the node
	// Previous holds the settings that an open operation is replacing.
	Previous *instance.Spec
}

// Status is the progress of an operation.
type Status string

// The statuses of an operation.
const (
	Pending   Status = "pending"
	Running   Status = "running"
	Succeeded Status = "succeeded"
	Failed    Status = "failed"
)

// Operation is a change in progress, or done. It outlives its instance.
type Operation struct {
	ID         string
	InstanceID string
	Instance   string // name
	Kind       instance.Kind
	Action     instance.Action
	Params     Params
	Actor      access.Actor // only its kind and its name
	Status     Status
	Error      string
	CreatedAt  time.Time
	FinishedAt time.Time // zero until done
	Warnings   []string  // not recorded: only for who asks for it
}

// Params are the options of an operation.
type Params struct {
	StopTimeout *time.Duration `json:"stop_timeout,omitempty"`
	KeepVolumes bool           `json:"keep_volumes,omitempty"`
	Forget      bool           `json:"forget,omitempty"`   // delete it from the state only: its engine does not answer
	After       []string       `json:"after,omitempty"`    // the operations that must end first
	Needs       []string       `json:"needs,omitempty"`    // those, among After, that must succeed
	Delay       int            `json:"delay,omitempty"`    // to wait after them, in seconds
	Restart     bool           `json:"restart,omitempty"`  // if that is what a change takes
	Force       bool           `json:"force,omitempty"`    // apply every setting again
	Reattach    bool           `json:"reattach,omitempty"` // to the network of a container that was replaced
	Renew       bool           `json:"renew,omitempty"`    // download the image again, and make the container from it
	Source      string         `json:"source,omitempty"`   // ID of the instance to clone
	// Origin is what an adopted instance was.
	Origin *instance.Origin `json:"origin,omitempty"`
	// Rollout is for a new version of a program: it must be ready to serve.
	Rollout *instance.Rollout `json:"rollout,omitempty"`
	// DropData is the ID of the app whose data disk goes away with its last VM.
	DropData string `json:"drop_data,omitempty"`
	// Backup is the ID of the one that gives its data to an instance, and Safety of the
	// one to make before.
	Backup string `json:"backup,omitempty"`
	Safety string `json:"safety,omitempty"`
	// Export only loads the export of the backup, in the database of the instance.
	Export bool `json:"export,omitempty"`
	// File only puts this file of the backup, or this directory, back in the instance.
	File string `json:"file,omitempty"`
	// Snapshot is the ID of the one to make, to go back to or to delete.
	Snapshot string `json:"snapshot,omitempty"`
	// Renamed gives the volumes of an instance made of a backup, by their name in it.
	Renamed map[string]string `json:"renamed,omitempty"`
}

// Done says whether the operation has ended, well or not.
func (o Operation) Done() bool { return o.Status == Succeeded || o.Status == Failed }
