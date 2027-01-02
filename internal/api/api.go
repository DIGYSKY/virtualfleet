// Package api serves the public HTTP API. It translates between the contract
// (package apiv1) and the business rules (package core), and nothing more.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	"github.com/DIGYSKY/virtualfleet/internal/agent"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/catalog"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/dns"
	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/metrics"
	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
	"github.com/DIGYSKY/virtualfleet/internal/session"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// BasePath is where the API is mounted.
const BasePath = "/api/v1"

const (
	maxBody      = 1 << 20
	maxWait      = 60 // seconds
	maxTimeout   = 3600
	maxListed    = 200 // operations
	listed       = 50
	loggedLines  = 200
	maxLogged    = 2000
	streamBuffer = 256
	pingInterval = 15 * time.Second
)

// Service is what the API needs from the business layer.
type Service interface {
	Node(ctx context.Context) core.Node
	Instances(ctx context.Context, filter core.Filter) (core.InstanceList, error)
	Instance(ctx context.Context, name string, kind instance.Kind) (core.InstanceDetails, error)
	PlanCreate(ctx context.Context, req core.CreateRequest) (core.Plan, error)
	Create(ctx context.Context, req core.CreateRequest) (core.Operation, error)
	SetupScript(ctx context.Context, name string) (string, error)
	PlanAction(ctx context.Context, req core.ActionRequest) (core.Plan, error)
	Act(ctx context.Context, req core.ActionRequest) (core.Operation, error)
	PlanChange(ctx context.Context, req core.ChangeRequest) (core.Plan, error)
	Change(ctx context.Context, req core.ChangeRequest) (core.Operation, error)
	PlanClone(ctx context.Context, req core.CloneRequest) (core.Plan, error)
	Clone(ctx context.Context, req core.CloneRequest) (core.Operation, error)
	PlanDrift(ctx context.Context, req core.DriftRequest) (core.Plan, error)
	SettleDrift(ctx context.Context, req core.DriftRequest) (*core.Operation, error)
	Operations(ctx context.Context, limit int) ([]core.Operation, error)
	Operation(ctx context.Context, id string, wait time.Duration) (core.Operation, error)
	// Logs reads what an instance wrote, until ctx ends when it follows.
	Logs(ctx context.Context, req core.LogRequest) (iter.Seq2[instance.LogLine, error], error)
	// Console opens a console, until ctx ends. The caller must close it.
	Console(ctx context.Context, req core.ConsoleRequest) (*core.Console, error)
	Images(ctx context.Context, kind instance.Kind, query string) ([]instance.Image, error)
	PlanAdoption(ctx context.Context, req core.AdoptionRequest) (core.AdoptionPlan, error)
	Adopt(ctx context.Context, req core.AdoptionRequest) (core.Adoption, error)
	Adoptions(ctx context.Context) ([]core.Adoption, error)
	Adoption(ctx context.Context, id string) (core.Adoption, error)
	RetryAdoption(ctx context.Context, id string) (core.Adoption, error)
	UndoAdoption(ctx context.Context, id string) (core.Adoption, error)
	Networks(ctx context.Context) (core.NetworkList, error)
	PlanNetwork(ctx context.Context, req core.NetworkRequest) (core.Plan, error)
	CreateNetwork(ctx context.Context, req core.NetworkRequest) (core.Network, error)
	PlanDeleteNetwork(ctx context.Context, name string, kind instance.Kind) (core.Plan, error)
	DeleteNetwork(ctx context.Context, name string, kind instance.Kind) error
	Bridges(ctx context.Context) (core.BridgeList, error)
	PlanBridge(ctx context.Context, card string) (core.Plan, error)
	CreateBridge(ctx context.Context, card string, accepted bool) (core.BridgeList, error)
	PlanRemoveBridge(ctx context.Context, name string) (core.Plan, error)
	RemoveBridge(ctx context.Context, name string) (core.BridgeList, error)
	SettleBridge(ctx context.Context, name string, keep bool) (core.BridgeList, error)
	Volumes(ctx context.Context) ([]core.Volume, []string, error)
	PlanDeleteVolume(ctx context.Context, req core.VolumeRequest) (core.Plan, error)
	DeleteVolume(ctx context.Context, req core.VolumeRequest) error
	PlanVolume(ctx context.Context, req core.VolumeRequest) (core.Plan, error)
	CreateVolume(ctx context.Context, req core.VolumeRequest) (core.Volume, error)
	Pools(ctx context.Context) ([]core.Pool, error)
	PlanPool(ctx context.Context, name, path string) (core.Plan, error)
	CreatePool(ctx context.Context, name, path string) (core.Pool, error)
	PlanDeletePool(ctx context.Context, name string) (core.Plan, error)
	DeletePool(ctx context.Context, name string) error
	StoredImages(ctx context.Context) ([]core.StoredImage, []string, error)
	// FetchImage downloads an image in the background.
	FetchImage(ctx context.Context, req core.ImageRequest) error
	CheckImages(ctx context.Context) ([]core.StoredImage, []string, error)
	PlanUpdateImage(ctx context.Context, name string) (core.Plan, error)
	UpdateImage(ctx context.Context, name string) ([]core.Operation, error)
	PlanDeleteImage(ctx context.Context, req core.ImageRequest) (core.Plan, error)
	DeleteImage(ctx context.Context, req core.ImageRequest) error
	PlanDeleteOldImages(ctx context.Context) (core.Plan, error)
	DeleteOldImages(ctx context.Context) error
	BuildCaches(ctx context.Context) ([]core.BuildCache, []string, error)
	PlanClearBuildCache(ctx context.Context, req core.CacheRequest) (core.Plan, error)
	ClearBuildCache(ctx context.Context, req core.CacheRequest) (going bool, err error)
	Registries(ctx context.Context) ([]core.Registry, error)
	SetRegistry(ctx context.Context, account instance.RegistryAccount) (core.Registry, error)
	PlanDeleteRegistry(ctx context.Context, host string) (core.Plan, error)
	DeleteRegistry(ctx context.Context, host string) error
	Groups(ctx context.Context) ([]core.Group, error)
	Group(ctx context.Context, name string) (core.Group, error)
	CreateGroup(ctx context.Context, req core.GroupRequest) (core.Group, error)
	PlanGroup(ctx context.Context, req core.GroupRequest) (core.Plan, error)
	PlanGroupAction(ctx context.Context, req core.GroupActionRequest) (core.Plan, error)
	ActOnGroup(ctx context.Context, req core.GroupActionRequest) ([]core.Operation, error)
	PlanGroupCopy(ctx context.Context, req core.GroupCopyRequest) (core.Plan, error)
	CopyGroup(ctx context.Context, req core.GroupCopyRequest) (core.Group, []core.Operation, error)
	ChangeGroup(ctx context.Context, req core.GroupRequest) (core.Group, []core.Operation, error)
	DeleteGroup(ctx context.Context, name string) error
	Secrets(ctx context.Context, group string) ([]core.Secret, error)
	Secret(ctx context.Context, group, name string) (core.Secret, error)
	SecretValue(ctx context.Context, group, name string) (string, error)
	CreateSecret(ctx context.Context, req core.SecretRequest) (core.Secret, error)
	ChangeSecret(ctx context.Context, req core.SecretRequest) (core.Secret, error)
	DeleteSecret(ctx context.Context, group, name string) error
	PlanRelaunch(ctx context.Context, req core.RelaunchRequest) (core.Plan, error)
	Relaunch(ctx context.Context, req core.RelaunchRequest) (core.Relaunched, error)
	Projects(ctx context.Context) ([]core.Project, error)
	Project(ctx context.Context, name string) (core.Project, error)
	CreateProject(ctx context.Context, req core.ProjectRequest) (core.Project, error)
	ChangeProject(ctx context.Context, name string, change core.ProjectChange) (core.Project, error)
	DeleteProject(ctx context.Context, name string) error
	Refs(ctx context.Context, address, access string) (source.Refs, error)
	Outline(ctx context.Context, req core.OutlineRequest) (core.Outline, error)
	Previews(ctx context.Context, name string) (core.Previews, error)
	ChangePreviews(ctx context.Context, name string, req core.PreviewsRequest) (core.Previews, error)
	CreatePreview(ctx context.Context, name string, req core.PreviewStart) (core.Previews, error)
	StartPreview(ctx context.Context, name, key string, fresh bool) (core.Previews, error)
	DeletePreview(ctx context.Context, name, key string) error
	PreviewsPassword(ctx context.Context, name string) (string, error)
	SetPreviewsPassword(ctx context.Context, name, password string) (string, error)
	AnswerSuggestions(ctx context.Context, name string, accept, ignore []core.SuggestionAnswer) (core.App, error)
	DNSAccesses(ctx context.Context) ([]core.DNSAccess, error)
	SetDNSAccess(ctx context.Context, name string, account dns.Account) (core.DNSAccess, error)
	PlanDeleteDNSAccess(ctx context.Context, name string) (core.Plan, error)
	DeleteDNSAccess(ctx context.Context, name string) error
	OpenedDomains(ctx context.Context, name string) ([]string, error)
	Domains(ctx context.Context) ([]core.Domain, error)
	SetDomain(ctx context.Context, req core.DomainRequest) (core.Domain, error)
	PlanDeleteDomain(ctx context.Context, name string, forget bool) (core.Plan, error)
	DeleteDomain(ctx context.Context, name string, forget bool) error
	Subdomains(ctx context.Context) ([]core.Subdomain, error)
	PlanSubdomain(ctx context.Context, host string, to []string) (core.Plan, error)
	SetSubdomain(ctx context.Context, host string, to []string) (core.Subdomain, error)
	PlanDeleteSubdomain(ctx context.Context, host string) (core.Plan, error)
	DeleteSubdomain(ctx context.Context, host string) error
	RepairSubdomain(ctx context.Context, host string) (core.Subdomain, error)
	Channels(ctx context.Context) ([]core.Channel, error)
	PutChannel(ctx context.Context, req core.ChannelRequest) (core.Channel, error)
	PlanDeleteChannel(ctx context.Context, name string) (core.Plan, error)
	DeleteChannel(ctx context.Context, name string) error
	TestChannel(ctx context.Context, name string) error
	Forges(ctx context.Context) ([]core.Forge, error)
	SetForge(ctx context.Context, name string, account forge.Account) (core.Forge, error)
	PlanDeleteForge(ctx context.Context, name string) (core.Plan, error)
	DeleteForge(ctx context.Context, name string) error
	ForgeRepositories(ctx context.Context, name, search string) (list []forge.Repository, more bool, err error)
	Scripts(ctx context.Context) ([]core.Script, error)
	PutScript(ctx context.Context, script store.Script) (core.Script, error)
	PlanDeleteScript(ctx context.Context, name string) (core.Plan, error)
	DeleteScript(ctx context.Context, name string) error
	RetryScripts(ctx context.Context, name string) ([]store.Run, error)
	ScriptLog(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error)
	Routines(ctx context.Context) ([]core.Routine, error)
	Routine(ctx context.Context, name string) (core.Routine, error)
	PutRoutine(ctx context.Context, req core.RoutineRequest) (core.Routine, error)
	PlanDeleteRoutine(ctx context.Context, name string) (core.Plan, error)
	DeleteRoutine(ctx context.Context, name string) error
	RunRoutine(ctx context.Context, name string) (store.Execution, error)
	Executions(ctx context.Context, name string) ([]store.Execution, error)
	CancelExecution(ctx context.Context, name string, number int) error
	ExecutionLog(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error)
	// Snapshots returns those of an instance, or of all without a name.
	Snapshots(ctx context.Context, name string) ([]core.Snapshot, error)
	AddSnapshot(ctx context.Context, req core.SnapshotRequest) (core.Operation, error)
	PlanDeleteSnapshot(ctx context.Context, req core.SnapshotRequest) (core.Plan, error)
	DeleteSnapshot(ctx context.Context, req core.SnapshotRequest) (core.Operation, error)
	PlanRevert(ctx context.Context, req core.SnapshotRequest) (core.Plan, error)
	RevertSnapshot(ctx context.Context, req core.SnapshotRequest) (core.Operation, error)
	StartBackup(ctx context.Context, req core.BackupRequest) (core.Backup, error)
	Backups(ctx context.Context, f core.BackupFilter) ([]core.Backup, error)
	Backup(ctx context.Context, id string) (core.Backup, error)
	PlanDeleteBackup(ctx context.Context, id string) (core.Plan, error)
	DeleteBackup(ctx context.Context, id string) error
	PlanRestoreBackup(ctx context.Context, req core.RestoreRequest) (core.Plan, error)
	RestoreBackup(ctx context.Context, req core.RestoreRequest) (core.Operation, error)
	// VerifyBackup reads a backup again, in the background.
	VerifyBackup(ctx context.Context, id string) (core.Backup, error)
	Destinations(ctx context.Context) ([]core.Destination, error)
	// AddDestination also says what is good to know about the place.
	AddDestination(ctx context.Context, req core.DestinationRequest) (core.Destination, []string, error)
	PlanDeleteDestination(ctx context.Context, name string) (core.Plan, error)
	DeleteDestination(ctx context.Context, name string) error
	ScanDestination(ctx context.Context, name string) (found, unreadable int, err error)
	Schedules(ctx context.Context) ([]core.Schedule, error)
	PutSchedule(ctx context.Context, req core.ScheduleRequest) (core.Schedule, error)
	PlanDeleteSchedule(ctx context.Context, name string) (core.Plan, error)
	DeleteSchedule(ctx context.Context, name string) error
	RunSchedule(ctx context.Context, name string) (int, error)
	BackupKeySaved(ctx context.Context) (bool, error)
	TakeBackupKey(ctx context.Context) (string, error)
	SealState(ctx context.Context, to io.Writer) error
	BackupFiles(ctx context.Context, id, at string, start bool) (agent.Files, error)
	ReadBackupFiles(ctx context.Context, id, at string, begin func(b core.Backup, name string, size int64) io.Writer) error
	ReadExport(ctx context.Context, id string, begin func(b core.Backup, file string) io.Writer) error
	RegisterApp(ctx context.Context, name, organization, page string) (core.AppRegistration, error)
	FinishApp(ctx context.Context, state, code string) (core.Forge, error)
	Hook(ctx context.Context, name string) (string, error)
	Knock(ctx context.Context, hook string) error
	App(ctx context.Context, name string) (core.App, error)
	CreateApp(ctx context.Context, req core.AppRequest) (core.App, error)
	ChangeApp(ctx context.Context, req core.AppRequest) (core.App, error)
	PlanDeleteApp(ctx context.Context, name string, keepVolumes bool) (core.Plan, error)
	DeleteApp(ctx context.Context, name string, keepVolumes bool) (core.Operation, error)
	Deploy(ctx context.Context, name, commit string, accept bool) (core.Release, error)
	Catalog() ([]catalog.Template, error)
	InstallApp(ctx context.Context, req core.InstallRequest) (core.App, error)
	UpdateApp(ctx context.Context, req core.UpdateRequest) (core.Release, error)
	AppAccess(ctx context.Context, name string) (core.AppAccess, error)
	DatabaseUsers(ctx context.Context, app string) (core.DatabaseUsers, error)
	AddDatabaseUser(ctx context.Context, req core.DatabaseUserRequest) (core.DatabaseUser, error)
	ChangeDatabaseUser(ctx context.Context, req core.DatabaseUserRequest) (core.DatabaseUser, error)
	RenewDatabasePassword(ctx context.Context, app, name string) (core.DatabaseUser, error)
	DeleteDatabaseUser(ctx context.Context, app, name string, role bool, giveTo string) error
	Releases(ctx context.Context, name string) ([]core.Release, error)
	Restore(ctx context.Context, name string, number int) (core.Release, error)
	CancelRelease(ctx context.Context, name string, number int) (core.Release, error)
	ReleaseLog(ctx context.Context, name string, number int, after time.Time, follow bool) (iter.Seq2[instance.LogLine, error], error)
	// Loads returns the latest measure of the node and its instances.
	Loads(ctx context.Context) (core.Loads, error)
	NodeHistory(ctx context.Context, req core.HistoryRequest) (metrics.History, error)
	StorageHistory(ctx context.Context, name string, req core.HistoryRequest) (metrics.History, error)
	InstanceHistory(ctx context.Context, name string, kind instance.Kind, req core.HistoryRequest) (metrics.History, error)
	// Alerts lists the alerts that have not ended.
	Alerts(ctx context.Context) ([]core.Alert, error)
	MarkAlert(ctx context.Context, id string, seen bool) (core.Alert, error)
	Settings(ctx context.Context) (core.Settings, error)
	ChangeSettings(ctx context.Context, change core.SettingsChange) (core.Settings, error)
	Updates(ctx context.Context) (core.Updates, error)
	Security(ctx context.Context) (core.Security, error)
	NodeWall(ctx context.Context) (nodewall.State, error)
	PlanNodeWall(ctx context.Context, c nodewall.Config, revision string, v core.WallVisitor) (core.WallPlan, error)
	ChangeNodeWall(ctx context.Context, c nodewall.Config, revision string) (nodewall.State, error)
	SettleNodeWall(ctx context.Context, trial string, keep bool, opened time.Time) (nodewall.State, error)
	TranslateNodeWall(ctx context.Context, driver string) (nodewall.Config, []string, error)
	NodeWallLog(ctx context.Context) ([]nodewall.Refusal, error)
	AcceptRisk(ctx context.Context, id, reason string) (core.SecurityPoint, error)
	ReopenRisk(ctx context.Context, id string) (core.SecurityPoint, error)
	CheckUpdates(ctx context.Context) (core.Updates, error)
	Updating(ctx context.Context) bool
	PlanUpdate(ctx context.Context, version string) (core.Plan, error)
	InstallUpdate(ctx context.Context, version string) (core.Updates, error)
	Sharing(ctx context.Context) (core.Sharing, error)
	ChangeSharing(ctx context.Context, change core.SharingChange) (core.Sharing, error)
	DraftReport(ctx context.Context) (core.ReportDraft, error)
	SendReport(ctx context.Context, r sharing.Report) error
	NoteProblem(kind string, where ...string)
	Heartbeat(ctx context.Context) (core.Heartbeat, error)
	Interface(ctx context.Context) (core.InterfaceAccess, error)
	Entrypoints(ctx context.Context) (core.EntrypointList, error)
	Entrypoint(ctx context.Context, name string) (core.Entrypoint, error)
	PlanEntrypoint(ctx context.Context, req core.EntrypointRequest) (core.Plan, error)
	CreateEntrypoint(ctx context.Context, req core.EntrypointRequest) (core.Entrypoint, error)
	PlanChangeEntrypoint(ctx context.Context, req core.EntrypointRequest) (core.Plan, error)
	ChangeEntrypoint(ctx context.Context, req core.EntrypointRequest) (core.Entrypoint, error)
	PlanDeleteEntrypoint(ctx context.Context, name string) (core.Plan, error)
	DeleteEntrypoint(ctx context.Context, name string) error
	CheckEntrypoint(ctx context.Context, req core.EntrypointRequest) ([]core.CheckResult, error)
	RenewCertificate(ctx context.Context, name string) (core.Entrypoint, error)
	EntrypointHistory(ctx context.Context, name string, req core.HistoryRequest) (metrics.History, error)
	Visits(ctx context.Context, name string, period core.VisitPeriod) (core.VisitReport, error)
	VisitTrail(ctx context.Context, name, visitor string, period core.VisitPeriod) (core.VisitTrail, error)
	PlanEraseVisits(ctx context.Context, name string) (core.Plan, error)
	EraseVisits(ctx context.Context, name string) error
	// PauseInstance takes an instance out of an entrypoint, or puts it back.
	PauseInstance(ctx context.Context, entrypoint, name string, paused bool) (core.Entrypoint, error)
	Scaling(ctx context.Context, name string) (core.Scaling, error)
	PlanScale(ctx context.Context, req core.ScaleRequest) (core.Plan, error)
	Scale(ctx context.Context, req core.ScaleRequest) (core.Scaling, []core.Operation, error)
	// SecretValues gives the values that an AI agent must never read.
	SecretValues(ctx context.Context) ([]string, error)
	// ApprovalsChanged says that an AI agent asks for something, or got its answer.
	ApprovalsChanged()
	// Subscribe sends events until ctx ends, then closes the channel.
	Subscribe(ctx context.Context) <-chan core.Event
}

type handler struct {
	service  Service
	keeper   *accounts.Keeper
	sessions *session.Sessions
	log      *slog.Logger
	mux      http.Handler // the API itself, for what an agent asks for
}

// New returns the API. It refuses the requests whose context has no actor: see
// Protect and Local.
func New(service Service, keeper *accounts.Keeper, sessions *session.Sessions, log *slog.Logger) http.Handler {
	h := &handler{service: service, keeper: keeper, sessions: sessions, log: log}
	keeper.Cut = sessions.Cut
	mux := http.NewServeMux()
	h.mux = mux
	apiv1.HandlerWithOptions(h, apiv1.StdHTTPServerOptions{
		BaseURL:    BasePath,
		BaseRouter: guarded{mux, h},
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			h.fail(w, instance.Errorf(instance.CodeInvalid, "%s", err))
		},
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h.fail(w, instance.Errorf(instance.CodeNotFound, "no such endpoint: %s %s", r.Method, r.URL.Path))
	})
	return mux
}

func (h *handler) GetNode(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, toNode(h.service.Node(r.Context())))
}

func (h *handler) ListInstances(w http.ResponseWriter, r *http.Request, p apiv1.ListInstancesParams) {
	if err := errors.Join(checkType(p.Type), checkOwnership(p.Ownership)); err != nil {
		h.fail(w, err)
		return
	}
	list, err := h.service.Instances(r.Context(), core.Filter{
		Kind: instance.Kind(p.Type), Group: p.Group, Ownership: core.Ownership(p.Ownership),
	})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.InstanceList{Items: mapSlice(list.Items, toInstance), Warnings: list.Warnings})
}

func (h *handler) GetInstance(w http.ResponseWriter, r *http.Request, name string, p apiv1.GetInstanceParams) {
	if err := checkType(p.Type); err != nil {
		h.fail(w, err)
		return
	}
	details, err := h.service.Instance(r.Context(), name, instance.Kind(p.Type))
	if err != nil {
		h.fail(w, err)
		return
	}
	actor, _ := access.Of(r.Context())
	if !actor.Role.Allows(access.Operator) {
		details.Details.Consoles = nil
	}
	out := toDetail(details)
	if details.Spec != nil && actor.Role.Allows(access.Admin) { // they may hold secrets
		if out.Settings, err = toInstanceSettings(*details.Spec); err != nil {
			h.fail(w, err)
			return
		}
		if actor.Kind == access.Agent {
			maskSettings(out.Settings)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) CreateInstance(w http.ResponseWriter, r *http.Request, p apiv1.CreateInstanceParams) {
	var body apiv1.InstanceCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).details("type", string(body.Type))
	note(w).details("image", body.Image)
	if len(body.Inside) > 0 {
		note(w).details("inside", joinTypes(body.Inside))
	}
	if len(body.Scripts) > 0 {
		note(w).details("scripts", strings.Join(body.Scripts, " "))
	}
	if body.Privileged {
		note(w).details("privileged", "true")
	}
	req, err := fromCreate(body)
	if err != nil {
		h.fail(w, err)
		return
	}
	if p.DryRun {
		plan, err := h.service.PlanCreate(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	op, err := h.service.Create(r.Context(), req)
	h.answerOperation(w, op, err)
}

func joinTypes(list []apiv1.InstanceType) string {
	return strings.Join(mapSlice(list, func(t apiv1.InstanceType) string { return string(t) }), " ")
}

// GetSetupScript gives a script that runs in a VM, and holds no secret.
func (h *handler) GetSetupScript(w http.ResponseWriter, r *http.Request, name string) {
	script, err := h.service.SetupScript(r.Context(), name)
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, _ = io.WriteString(w, script)
}

func (h *handler) DeleteInstance(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteInstanceParams) {
	if p.KeepVolumes {
		note(w).details("volumes", "kept")
	}
	if p.Forget {
		note(w).details("engine", "untouched")
	}
	h.act(w, r, core.ActionRequest{
		Name: name, Kind: instance.Kind(p.Type), Action: instance.Delete, KeepVolumes: p.KeepVolumes, Forget: p.Forget,
	}, nil, p.DryRun)
}

func (h *handler) StartInstance(w http.ResponseWriter, r *http.Request, name string, p apiv1.StartInstanceParams) {
	h.act(w, r, core.ActionRequest{Name: name, Kind: instance.Kind(p.Type), Action: instance.Start}, nil, p.DryRun)
}

func (h *handler) StopInstance(w http.ResponseWriter, r *http.Request, name string, p apiv1.StopInstanceParams) {
	h.act(w, r, core.ActionRequest{Name: name, Kind: instance.Kind(p.Type), Action: instance.Stop}, p.Timeout, p.DryRun)
}

func (h *handler) RestartInstance(w http.ResponseWriter, r *http.Request, name string, p apiv1.RestartInstanceParams) {
	h.act(w, r, core.ActionRequest{Name: name, Kind: instance.Kind(p.Type), Action: instance.Restart}, p.Timeout, p.DryRun)
}

func (h *handler) act(w http.ResponseWriter, r *http.Request, req core.ActionRequest, timeout *int, dryRun bool) {
	if err := checkType(apiv1.InstanceType(req.Kind)); err != nil {
		h.fail(w, err)
		return
	}
	var err error
	if req.Timeout, err = gracePeriod(timeout); err != nil {
		h.fail(w, err)
		return
	}
	if dryRun {
		plan, err := h.service.PlanAction(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	op, err := h.service.Act(r.Context(), req)
	h.answerOperation(w, op, err)
}

func (h *handler) ListOperations(w http.ResponseWriter, r *http.Request, p apiv1.ListOperationsParams) {
	limit := listed
	if r.URL.Query().Has("limit") {
		limit = p.Limit
	}
	if limit < 1 || limit > maxListed {
		h.fail(w, instance.Errorf(instance.CodeInvalid, "limit must be between 1 and %d", maxListed))
		return
	}
	items, err := h.service.Operations(r.Context(), limit)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.OperationList{Items: mapSlice(items, toOperation)})
}

func (h *handler) GetOperation(w http.ResponseWriter, r *http.Request, id string, p apiv1.GetOperationParams) {
	if p.Wait < 0 || p.Wait > maxWait {
		h.fail(w, instance.Errorf(instance.CodeInvalid, "wait must be between 0 and %d seconds", maxWait))
		return
	}
	op, err := h.service.Operation(r.Context(), id, time.Duration(p.Wait)*time.Second)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toOperation(op))
}

func (h *handler) ListImages(w http.ResponseWriter, r *http.Request, p apiv1.ListImagesParams) {
	items, err := h.service.Images(r.Context(), instance.Kind(p.Type), p.Q)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.ImageList{Items: mapSlice(items, toImage)})
}

func (h *handler) GetLoad(w http.ResponseWriter, r *http.Request) {
	loads, err := h.service.Loads(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toLoad(loads))
}

func (h *handler) GetNodeHistory(w http.ResponseWriter, r *http.Request, p apiv1.GetNodeHistoryParams) {
	past, err := h.service.NodeHistory(r.Context(), fromPeriod(p.Period, p.Until))
	h.answerHistory(w, past, err)
}

func (h *handler) GetStorageHistory(w http.ResponseWriter, r *http.Request, p apiv1.GetStorageHistoryParams) {
	past, err := h.service.StorageHistory(r.Context(), p.Name, fromPeriod(p.Period, p.Until))
	h.answerHistory(w, past, err)
}

func (h *handler) GetInstanceHistory(w http.ResponseWriter, r *http.Request, name string, p apiv1.GetInstanceHistoryParams) {
	if err := checkType(p.Type); err != nil {
		h.fail(w, err)
		return
	}
	past, err := h.service.InstanceHistory(r.Context(), name, instance.Kind(p.Type), fromPeriod(p.Period, p.Until))
	h.answerHistory(w, past, err)
}

func (h *handler) answerHistory(w http.ResponseWriter, past metrics.History, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toHistory(past))
}

func (h *handler) ListAlerts(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Alerts(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.AlertList{Items: mapSlice(items, alertFor(r))})
}

// alertFor tells an alert to who asks: what the security page shows is for administrators,
// and not for their agents.
func alertFor(r *http.Request) func(core.Alert) apiv1.Alert {
	actor, _ := access.Of(r.Context())
	return func(a core.Alert) apiv1.Alert {
		if !actor.Role.Allows(access.Admin) || actor.Kind == access.Agent {
			a.Points = ""
		}
		return toAlert(a)
	}
}

func (h *handler) HideAlert(w http.ResponseWriter, r *http.Request, id string) {
	h.markAlert(w, r, id, true)
}

func (h *handler) ShowAlert(w http.ResponseWriter, r *http.Request, id string) {
	h.markAlert(w, r, id, false)
}

func (h *handler) markAlert(w http.ResponseWriter, r *http.Request, id string, seen bool) {
	alert, err := h.service.MarkAlert(r.Context(), id, seen)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, alertFor(r)(alert))
}

func (h *handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.service.Settings(r.Context())
	h.answerSettings(w, r, settings, err)
}

func (h *handler) ChangeSettings(w http.ResponseWriter, r *http.Request) {
	var body apiv1.SettingsChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	change, err := fromSettings(body)
	opens := change.Interface != nil && change.Interface.Open != nil && *change.Interface.Open
	if err == nil && opens {
		err = h.keeper.CanOpen(r.Context())
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	settings, err := h.service.ChangeSettings(r.Context(), change)
	h.answerSettings(w, r, settings, err)
	if err == nil && change.Interface != nil && !opens {
		h.closeOutside(r.Context())
	}
}

// closeOutside ends the consoles and the streams of those who came from the
// Internet, once nobody may.
func (h *handler) closeOutside(ctx context.Context) {
	if now, err := h.service.Interface(ctx); err == nil && !now.Open {
		h.sessions.Cut(outsideID)
	}
}

func (h *handler) answerSettings(w http.ResponseWriter, r *http.Request, settings core.Settings, err error) {
	var access core.InterfaceAccess
	var sign core.Heartbeat
	if err == nil {
		access, err = h.service.Interface(r.Context())
	}
	if err == nil {
		sign, err = h.service.Heartbeat(r.Context())
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toSettings(settings, access, sign))
}

func (h *handler) StreamEvents(w http.ResponseWriter, r *http.Request) {
	stream(w, h.service.Subscribe(r.Context()), func(e core.Event) (string, string, any) {
		return string(e.Kind), "", toEvent(e)
	})
}

func (h *handler) GetLogs(w http.ResponseWriter, r *http.Request, name string, p apiv1.GetLogsParams) {
	req := core.LogRequest{Name: name, Kind: instance.Kind(p.Type), LogOptions: instance.LogOptions{Tail: loggedLines, Follow: p.Follow}}
	if r.URL.Query().Has("tail") {
		req.Tail = p.Tail
	}
	if err := checkType(p.Type); err != nil {
		h.fail(w, err)
		return
	}
	if req.Tail < 1 || req.Tail > maxLogged {
		h.fail(w, instance.Errorf(instance.CodeInvalid, "tail must be between 1 and %d", maxLogged))
		return
	}
	if p.Download {
		if req.Follow {
			h.fail(w, instance.Errorf(instance.CodeInvalid, "download and follow cannot be used together"))
			return
		}
		req.Tail = instance.AllLines
	}
	if last := r.Header.Get("Last-Event-ID"); last != "" && req.Follow {
		at, err := time.Parse(time.RFC3339Nano, last)
		position, notNumber := strconv.ParseInt(last, 10, 64)
		if err != nil && (notNumber != nil || position < 1) {
			h.fail(w, instance.Errorf(instance.CodeInvalid, "Last-Event-ID does not come from these logs: %q", last))
			return
		}
		req.After, req.Position = at, position
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	lines, err := h.service.Logs(ctx, req)
	if err != nil {
		h.fail(w, err)
		return
	}
	if p.Download {
		h.sendLogs(w, name, lines)
		return
	}
	if !req.Follow {
		items := []apiv1.LogLine{}
		for line, err := range lines {
			if err != nil {
				h.fail(w, err)
				return
			}
			items = append(items, toLogLine(line))
		}
		writeJSON(w, http.StatusOK, apiv1.LogList{Items: items})
		return
	}
	sent := make(chan instance.LogLine, streamBuffer)
	go func() {
		defer close(sent)
		for line, err := range lines {
			if err != nil { // the client connects again and tells the user if it fails
				h.log.Warn("logs interrupted", "instance", name, "error", err)
				return
			}
			select {
			case sent <- line:
			case <-ctx.Done():
				return
			}
		}
	}()
	stream(w, sent, func(l instance.LogLine) (string, string, any) {
		id := ""
		switch {
		case !l.Time.IsZero():
			id = l.Time.Format(time.RFC3339Nano)
		case l.Position > 0:
			id = strconv.FormatInt(l.Position, 10)
		}
		return "log", id, toLogLine(l)
	})
}

// sendLogs writes the lines as they come: they may not fit in memory.
func (h *handler) sendLogs(w http.ResponseWriter, name string, lines iter.Seq2[instance.LogLine, error]) {
	file := name + "-" + time.Now().UTC().Format("20060102-150405") + ".log"
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": file}))
	w.Header().Set("Cache-Control", "no-store")
	for line, err := range lines {
		if err == nil {
			start := ""
			if !line.Time.IsZero() {
				start = line.Time.UTC().Format(time.RFC3339Nano) + " " + string(line.Source) + " "
			}
			_, err = fmt.Fprintln(w, start+line.Text)
		}
		if err != nil {
			h.log.Warn("logs download interrupted", "instance", name, "error", err)
			panic(http.ErrAbortHandler) // so that the browser does not take a part for the whole
		}
	}
}

// stream sends items as server-sent events until the channel closes or the
// client leaves. describe gives the kind, the id and the data of an event.
func stream[T any](w http.ResponseWriter, items <-chan T, describe func(T) (kind, id string, data any)) {
	out := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	// The comment tells the client that it is subscribed.
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil || out.Flush() != nil {
		return
	}
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		var err error
		select {
		case item, ok := <-items:
			if !ok {
				return
			}
			kind, id, body := describe(item)
			if id != "" {
				id = "id: " + id + "\n"
			}
			var data []byte
			if data, err = json.Marshal(body); err == nil {
				_, err = fmt.Fprintf(w, "event: %s\n%sdata: %s\n\n", kind, id, data)
			}
		case <-ping.C: // detects a client that has gone away
			_, err = fmt.Fprint(w, ": ping\n\n")
		}
		if err != nil {
			return
		}
		if len(items) == 0 && out.Flush() != nil { // bursts go together
			return
		}
	}
}

func (h *handler) answerPlan(w http.ResponseWriter, plan core.Plan, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	note(w).skip = true
	writeJSON(w, http.StatusOK, apiv1.Plan{
		Actions: plan.Actions, Changes: mapSlice(plan.Changes, toChange), Interrupts: plan.Interrupts, Unlisted: plan.Unlisted,
		Volumes: plan.Volumes, Warnings: plan.Warnings,
	})
}

func (h *handler) answerOperation(w http.ResponseWriter, op core.Operation, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Operation = op.ID
	writeJSON(w, http.StatusAccepted, toOperation(op))
}

// statusOf is the single place where error codes become HTTP statuses.
var statusOf = map[instance.Code]int{
	instance.CodeInvalid:       http.StatusBadRequest,
	instance.CodeReadOnly:      http.StatusForbidden,
	instance.CodeNotFound:      http.StatusNotFound,
	instance.CodeNameTaken:     http.StatusConflict,
	instance.CodeAmbiguous:     http.StatusConflict,
	instance.CodeBusy:          http.StatusConflict,
	instance.CodeUnavailable:   http.StatusServiceUnavailable,
	instance.CodePortInUse:     http.StatusConflict,
	instance.CodeDomainInUse:   http.StatusConflict,
	instance.CodeLocalState:    http.StatusConflict,
	instance.CodeRestart:       http.StatusConflict,
	instance.CodeProtected:     http.StatusConflict,
	instance.CodeInUse:         http.StatusConflict,
	instance.CodeRangeInUse:    http.StatusConflict,
	instance.CodeOutdated:      http.StatusConflict,
	instance.CodeOldConnection: http.StatusConflict,
	instance.CodeNoSpace:       http.StatusConflict,
	instance.CodeQuota:         http.StatusConflict,
	instance.CodeNoAgent:       http.StatusConflict,

	instance.CodeUnauthorized:    http.StatusUnauthorized,
	instance.CodeForbidden:       http.StatusForbidden,
	instance.CodeCodeRequired:    http.StatusUnauthorized,
	instance.CodeTooManyAttempts: http.StatusTooManyRequests,
	instance.CodeWeakPassword:    http.StatusBadRequest,
	instance.CodeLastAdmin:       http.StatusConflict,
	instance.CodeTOTPRequired:    http.StatusForbidden,
	instance.CodeLocalOnly:       http.StatusForbidden,

	instance.CodeApprovalRequired: http.StatusForbidden,
	instance.CodeApprovalClosed:   http.StatusConflict,
}

func (h *handler) fail(w http.ResponseWriter, err error) {
	note(w).failed(err)
	var known *instance.Error
	if errors.As(err, &known) && statusOf[known.Code] != 0 {
		writeJSON(w, statusOf[known.Code], apiv1.Error{
			Code: apiv1.ErrorCode(known.Code), Message: known.Message, Details: known.Details,
		})
		return
	}
	// The cause may hold paths or queries: it goes to the logs only.
	if !errors.Is(err, context.Canceled) { // else, the client has left: nothing is wrong
		h.log.Error("request failed", "error", err)
		if operation := note(w).entry.Action; operation != "" {
			h.service.NoteProblem(sharing.KindInternal, operation)
		}
	}
	writeJSON(w, http.StatusInternalServerError, apiv1.Error{
		Code: apiv1.Internal, Message: "internal error, see the server logs",
	})
}

func readJSON(w http.ResponseWriter, r *http.Request, body any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(body); err != nil {
		return instance.Errorf(instance.CodeInvalid, "invalid request body: %s", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the client has gone away
}
