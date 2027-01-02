package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/dockerfile"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/source"
)

// keptReleases bounds the history of an app. The ones that can still be put
// online are always kept.
const keptReleases = 200

// ErrNotEmpty refuses to delete what others still use: a project that has apps, or
// a destination of a schedule.
var ErrNotEmpty = errors.New("not empty")

// Project gathers the apps that work together.
type Project struct {
	ID          string
	Name        string // also the group of its instances
	Description string
	Rights      []string // what its files of Compose may ask for
	VMID        string   // where everything of it runs, empty on the node
	CreatedAt   time.Time
}

// App is what VirtualFleet deploys from one repository.
type App struct {
	ID         string
	ProjectID  string
	Project    string // its name
	ProjectVM  string // the ID of the VM where the project runs, empty on the node
	Name       string
	Config     AppConfig
	InstanceID string // empty until the first release is online
	CreatedAt  time.Time
}

// Group is the one of its instances. The previews of a project are apart, unless its
// own VM already keeps them there.
func (a App) Group() string {
	if p := a.Config.Preview; p != nil && a.ProjectVM == "" {
		return p.Group
	}
	if s := a.Config.Serves; s != nil && a.ProjectVM == "" {
		return s.Group
	}
	return a.Project
}

// AppConfig says what to deploy, and how. It holds secrets.
type AppConfig struct {
	Repository source.Repository `json:"repository"`
	Forge      string            `json:"forge,omitempty"` // the ID of the one that opens it
	Branch     string            `json:"branch"`
	// Trigger says what is deployed. Before it existed, it was a commit that someone
	// asked for: an empty one is manual.
	Trigger Trigger `json:"trigger,omitempty"`
	Pattern string  `json:"pattern,omitempty"` // of the tags, and of those of the releases
	Approve bool    `json:"approve,omitempty"` // a new version waits for someone
	Hook    string  `json:"hook,omitempty"`    // the secret of the address that says to look at once
	// Compose is the file that describes the services, instead of a Dockerfile. The
	// app then has several instances, and Args and Secrets are its variables.
	Compose  string       `json:"compose,omitempty"`
	Service  string       `json:"service,omitempty"` // the one to publish
	Services []AppService `json:"services,omitempty"`
	// Script sets up a VM for each version, instead of a Dockerfile. Args and Secrets
	// are its variables.
	Script   string        `json:"script,omitempty"`
	Machine  Machine       `json:"machine,omitzero"`  // what its VMs have, whatever the script asks for
	Accepted recipe.Recipe `json:"accepted,omitzero"` // the most that the script may ask for
	VMs      []AppVM       `json:"vms,omitempty"`     // those of the versions that are kept
	// Held is the ID of the VM that gave way to the version being put online, and
	// starts again if that one fails.
	Held string `json:"held,omitempty"`
	// Template is the app of the catalog that it comes from, instead of a repository.
	// Branch is then its line, Args are the answers and Secrets its passwords.
	Template   string            `json:"template,omitempty"`
	Update     AppUpdate         `json:"update,omitzero"`
	Links      []AppLink         `json:"links,omitempty"`
	Given      AppGiven          `json:"given,omitzero"`
	Dockerfile string            `json:"dockerfile,omitempty"`
	Context    string            `json:"context,omitempty"`
	Target     string            `json:"target,omitempty"`
	Args       map[string]string `json:"args,omitempty"`
	Secrets    map[string]string `json:"secrets,omitempty"` // of the build
	// Shared are more of Secrets, whose values are those of secrets of its group: it
	// gives the name of the secret of each variable (ADR-0042).
	Shared map[string]string `json:"shared,omitempty"`
	Port   uint16            `json:"port,omitempty"`
	Keep   int               `json:"keep"` // how many versions can be put back
	// Domain is where to publish the first version. Published says that it was done:
	// the entrypoint then has a life of its own.
	Domain    string `json:"domain,omitempty"`
	HTTPS     bool   `json:"https,omitempty"`
	Published bool   `json:"published,omitempty"`
	// Needs is what the Dockerfile asked for in the last version, and Answered what
	// someone knows of it. The rest is a suggestion.
	Needs    *Needs `json:"needs,omitempty"`
	Answered *Needs `json:"answered,omitempty"`
	Next     Next   `json:"next,omitzero"`
	// Previews says how to preview the pull requests of the repository, and Preview
	// what this app is the preview of.
	Previews *AppPreviews `json:"previews,omitempty"`
	Preview  *AppPreview  `json:"preview,omitempty"`
	// Serves says that this app of the catalog was made for a preview.
	Serves *AppServes `json:"serves,omitempty"`
	// Spec has the settings of its instance, for the time when there is none.
	Spec instance.Spec `json:"spec"`
}

// AppPreviews says how to preview the pull requests of an app (ADR-0043).
type AppPreviews struct {
	On     bool   `json:"on,omitempty"`
	Domain string `json:"domain"` // their addresses are under it
	Most   int    `json:"most"`   // at the same time
	Days   int    `json:"days"`   // without a commit before one goes away
	// Values are their own variables, with those of the build. What the app has is
	// never given to a preview.
	Values map[string]string `json:"values,omitempty"`
	// Left holds the commit of each pull request whose preview went away before it was
	// closed: only another commit brings it back.
	Left map[string]string `json:"left,omitempty"`
	PreviewTriggers
	// Databases says how to fill those of the previews. The key is LinkedDatabase or
	// ComposeDatabase. One that is not there begins empty.
	Databases map[string]PreviewDatabase `json:"databases,omitempty"`
}

// PreviewTriggers says what gets a preview. The zero value is each pull request, which
// follows its commits.
type PreviewTriggers struct {
	NoPulls  bool     `json:"no_pulls,omitempty"`
	NoDrafts bool     `json:"no_drafts,omitempty"`
	Label    string   `json:"label,omitempty"`     // that a pull request must have
	Branches []string `json:"branches,omitempty"`  // patterns
	Tags     string   `json:"tags,omitempty"`      // a pattern, of which the newest tag counts
	OnDemand bool     `json:"on_demand,omitempty"` // a new commit waits for someone
}

// PreviewKind is what a preview shows.
type PreviewKind string

// The kinds. A pull request has none, as before there were others.
const (
	PullPreview   PreviewKind = ""
	BranchPreview PreviewKind = "branch"
	TagPreview    PreviewKind = "tag"
	CommitPreview PreviewKind = "commit"
)

const (
	maxSlug = 20 // the name of an instance has little room
	slugSum = 4
)

var notInSlug = regexp.MustCompile("[^a-z0-9]+")

// PreviewKey names a preview among those of its app: the number of a pull request, or the
// start of the kind and what remains of a name in an address. Two names never have the
// same one, but by chance.
func PreviewKey(kind PreviewKind, number int, ref string) string {
	switch kind {
	case PullPreview:
		return strconv.Itoa(number)
	case CommitPreview:
		return "c-" + ref[:min(len(ref), 12)]
	}
	slug := strings.Trim(notInSlug.ReplaceAllString(strings.ToLower(ref), "-"), "-")
	if slug != ref || len(slug) > maxSlug {
		sum := sha256.Sum256([]byte(ref))
		slug = strings.Trim(slug[:min(len(slug), maxSlug-slugSum-1)], "-")
		slug = strings.TrimPrefix(slug+"-", "-") + hex.EncodeToString(sum[:])[:slugSum]
	}
	return string(kind[:1]) + "-" + slug
}

// Key names it among the previews of its app.
func (p AppPreview) Key() string { return PreviewKey(p.Kind, p.Number, p.Ref) }

// PreviewData is what the database of a preview begins with.
type PreviewData string

// The ways to fill the database of a preview.
const (
	EmptyData      PreviewData = "empty"
	ProductionData PreviewData = "production"   // a copy of the one of the app
	StagingData    PreviewData = "staging"      // the one of all the previews, which stays
	StagingCopy    PreviewData = "staging-copy" // a copy of it for each preview
	ScriptData     PreviewData = "script"       // of the repository, in SQL
)

// PreviewDatabase says how to fill a database of the previews.
type PreviewDatabase struct {
	Mode PreviewData `json:"mode"`
	From string      `json:"from,omitempty"` // the ID of the app that holds the staging data
	// Renew begins again with each version. When nobody chose, a copy stays.
	Renew  *bool  `json:"renew,omitempty"`
	Script string `json:"script,omitempty"` // where it is in the repository
	Clean  string `json:"clean,omitempty"`  // the SQL that a copy goes through before use
	Limit  int64  `json:"limit,omitempty"`  // of what is copied, in bytes
}

// Copies says whether it takes the data of another database.
func (d PreviewDatabase) Copies() bool { return d.Mode == ProductionData || d.Mode == StagingCopy }

// Renews says whether each version begins again.
func (d PreviewDatabase) Renews() bool {
	if d.Renew != nil {
		return *d.Renew
	}
	return !d.Copies()
}

// LinkedDatabase names a database that an app is linked to.
func LinkedDatabase(appID string) string { return "app " + appID }

// ComposeDatabase names a database that is a service of the file of an app.
func ComposeDatabase(service string) string { return "service " + service }

// AppServes is the preview that an app of the catalog works for.
type AppServes struct {
	AppID  string `json:"app_id"` // the preview
	Origin string `json:"origin"` // the app that it stands for
	Group  string `json:"group"`
}

// AppPreview is the pull request that an app shows.
type AppPreview struct {
	Kind PreviewKind `json:"kind,omitempty"`
	Ref  string      `json:"ref,omitempty"` // the branch, the tag or the commit
	// Manual says that someone asked for it: only they, or time, take it away.
	Manual   bool      `json:"manual,omitempty"`
	AppID    string    `json:"app_id"` // the app that it is a preview of
	Group    string    `json:"group"`
	Number   int       `json:"number"`
	Title    string    `json:"title"`
	Author   string    `json:"author,omitempty"`
	URL      string    `json:"url,omitempty"`
	Commit   string    `json:"commit,omitempty"` // the last one that was asked for
	PushedAt time.Time `json:"pushed_at"`        // when it was seen
	// Filled says how each of its databases was filled, and Fresh that all must be again.
	Filled map[string]string `json:"filled,omitempty"`
	Fresh  bool              `json:"fresh,omitempty"`
}

// Needs is what a Dockerfile, and the example of variables next to it, ask of an app.
type Needs struct {
	File      string                `json:"file"`
	Port      uint16                `json:"port,omitempty"`
	Args      []string              `json:"args,omitempty"` // without a default
	Volumes   []string              `json:"volumes,omitempty"`
	Example   string                `json:"example,omitempty"` // the file that gives Variables
	Variables []dockerfile.Variable `json:"variables,omitempty"`
}

// Clone returns a copy that shares nothing.
func (n Needs) Clone() Needs {
	n.Args, n.Volumes, n.Variables = slices.Clone(n.Args), slices.Clone(n.Volumes), slices.Clone(n.Variables)
	return n
}

// Next is what the container of an app gets with its next version. It never replaces
// what the container has.
type Next struct {
	Env map[string]string `json:"env,omitempty"`
	// EnvSecrets are the variables that are secrets of its group.
	EnvSecrets map[string]string `json:"env_secrets,omitempty"`
	Mounts     []instance.Mount  `json:"mounts,omitempty"`
	// Port is the one that the app had: its entrypoints still lead to it.
	Port uint16 `json:"port,omitempty"`
}

// Clone returns a copy that shares nothing, and that can be filled.
func (n Next) Clone() Next {
	n.Env, n.EnvSecrets, n.Mounts = maps.Clone(n.Env), maps.Clone(n.EnvSecrets), slices.Clone(n.Mounts)
	if n.Env == nil {
		n.Env = map[string]string{}
	}
	if n.EnvSecrets == nil {
		n.EnvSecrets = map[string]string{}
	}
	return n
}

// PutIn adds what a container does not have.
func (n Next) PutIn(spec *instance.Spec) {
	for name, value := range n.Env {
		if spec.HasVariable(name) {
			continue
		}
		if spec.Env == nil {
			spec.Env = map[string]string{}
		}
		spec.Env[name] = value
	}
	for name, secret := range n.EnvSecrets {
		if spec.HasVariable(name) {
			continue
		}
		if spec.EnvSecrets == nil {
			spec.EnvSecrets = map[string]string{}
		}
		spec.EnvSecrets[name] = secret
	}
	for _, m := range n.Mounts {
		if !slices.ContainsFunc(spec.Mounts, func(o instance.Mount) bool { return o.Target == m.Target }) {
			spec.Mounts = append(spec.Mounts, m)
		}
	}
}

// Without gives what a container still does not have.
func (n Next) Without(spec instance.Spec) Next {
	out := n.Clone()
	has := func(name, _ string) bool { return spec.HasVariable(name) }
	maps.DeleteFunc(out.Env, has)
	maps.DeleteFunc(out.EnvSecrets, has)
	out.Mounts = slices.DeleteFunc(out.Mounts, func(m instance.Mount) bool {
		return slices.ContainsFunc(spec.Mounts, func(o instance.Mount) bool { return o.Target == m.Target })
	})
	if len(out.Env) == 0 {
		out.Env = nil
	}
	if len(out.EnvSecrets) == 0 {
		out.EnvSecrets = nil
	}
	return out
}

// AppUpdate says how to save the data before going to a version.
type AppUpdate struct {
	Version     string `json:"version,omitempty"`
	Destination string `json:"destination,omitempty"`
	Unsaved     bool   `json:"unsaved,omitempty"` // someone accepted to do without
}

// AppLink is another app, whose address and passwords this one receives.
type AppLink struct {
	AppID  string `json:"app_id"`
	Prefix string `json:"prefix,omitempty"` // of the names of the variables
	User   string `json:"user,omitempty"`   // of the database, instead of its main one
}

// AppGiven is what the links put in the settings of the instance of an app that has a
// Dockerfile: it goes away with them.
type AppGiven struct {
	Env      map[string]string `json:"env,omitempty"`
	Networks []string          `json:"networks,omitempty"`
	After    []string          `json:"after,omitempty"`
}

// AppService is a service of a file of Compose, and its instance.
type AppService struct {
	Name       string `json:"name"`
	InstanceID string `json:"instance_id"`
	// Spec is what the file asked for in the last version that went online. It has no
	// image until then.
	Spec instance.Spec `json:"spec"`
	// Before is what the instance had, while a version is being put online.
	Before *instance.Spec `json:"before,omitempty"`
}

// Machine is what someone chose for the VMs of an app. The script decides on the
// rest.
type Machine struct {
	recipe.Recipe

	Network string   `json:"network,omitempty"`
	SSHKeys []string `json:"ssh_keys,omitempty"`
}

// AppVM is the VM of one version of an app.
type AppVM struct {
	Name       string `json:"name"`
	InstanceID string `json:"instance_id"`
	Port       uint16 `json:"port,omitempty"`  // of the app in this version
	Ready      bool   `json:"ready,omitempty"` // its script succeeded
}

// Manual says whether nothing is deployed by itself.
func (c AppConfig) Manual() bool { return c.Trigger == Manual || c.Trigger == "" }

// OnBranch says whether the last commit of the branch is what to deploy.
func (c AppConfig) OnBranch() bool { return c.Trigger != OnTag && c.Trigger != OnRelease }

// ReleaseStatus is the progress of a release.
type ReleaseStatus string

// The statuses of a release.
const (
	ReleaseWaiting   ReleaseStatus = "waiting"
	ReleaseBuilding  ReleaseStatus = "building"
	ReleaseDeploying ReleaseStatus = "deploying"
	ReleaseLive      ReleaseStatus = "live"
	ReleasePrevious  ReleaseStatus = "previous" // it was live
	ReleaseFailed    ReleaseStatus = "failed"
	ReleaseSkipped   ReleaseStatus = "skipped" // a later one took its place
	ReleaseCanceled  ReleaseStatus = "canceled"
)

// Done says whether nothing more will happen to the release by itself.
func (s ReleaseStatus) Done() bool {
	return s != ReleaseWaiting && s != ReleaseBuilding && s != ReleaseDeploying
}

// Release is one version of an app.
type Release struct {
	ID         string
	AppID      string
	Number     int
	Status     ReleaseStatus
	Branch     string
	Tag        string
	Commit     source.Commit
	Restores   int // the number of the release that it puts back, or 0
	Image      string
	Operation  string // that puts it online
	Error      string
	Missing    []string     // the rights that it asks for and does not have
	Bundle     []byte       // only to write it: see Store.Bundle
	Actor      access.Actor // only its kind and its name
	CreatedAt  time.Time
	StartedAt  time.Time
	FinishedAt time.Time
}

func appUse(id string) string     { return "app " + id }
func releaseUse(id string) string { return "release " + id }

func words(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, ",")
}

func (s *SQLite) sealBundle(r Release) string {
	if len(r.Bundle) == 0 {
		return ""
	}
	return s.vault.Seal(releaseUse(r.ID), r.Bundle)
}

func milli(t time.Time) sql.NullInt64 {
	return sql.NullInt64{Int64: t.UnixMilli(), Valid: !t.IsZero()}
}

func fromMilli(v sql.NullInt64) time.Time {
	if !v.Valid {
		return time.Time{}
	}
	return time.UnixMilli(v.Int64).UTC()
}

// Projects implements Store.
func (s *SQLite) Projects(ctx context.Context) ([]Project, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Project, error) {
		var p Project
		var rights string
		var created int64
		err := rows.Scan(&p.ID, &p.Name, &p.Description, &rights, &p.VMID, &created)
		p.Rights, p.CreatedAt = words(rights), time.UnixMilli(created).UTC()
		return p, err
	}, `SELECT id, name, description, rights, vm_id, created_at FROM projects ORDER BY name`)
}

// PutProject implements Store.
func (s *SQLite) PutProject(ctx context.Context, p Project) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO projects (id, name, description, rights, vm_id, created_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET description = excluded.description, rights = excluded.rights`,
			p.ID, p.Name, p.Description, strings.Join(p.Rights, ","), p.VMID, p.CreatedAt.UnixMilli())
		if isUnique(err) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO instance_groups (name, created_at) VALUES (?, ?)`, p.Name, p.CreatedAt.UnixMilli())
		return err
	})
}

// DeleteProject implements Store.
func (s *SQLite) DeleteProject(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := one(tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id))
		if isForeign(err) {
			return ErrNotEmpty
		}
		return err
	})
}

// Apps implements Store.
func (s *SQLite) Apps(ctx context.Context) ([]App, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (App, error) {
		var a App
		var sealed string
		var created int64
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.Project, &a.ProjectVM, &a.Name, &sealed, &a.InstanceID, &created); err != nil {
			return a, err
		}
		a.CreatedAt = time.UnixMilli(created).UTC()
		config, err := s.vault.Open(appUse(a.ID), sealed)
		if err != nil {
			return a, err
		}
		return a, json.Unmarshal(config, &a.Config)
	}, `SELECT apps.id, project_id, projects.name, projects.vm_id, apps.name, config, instance_id, apps.created_at
		FROM apps JOIN projects ON projects.id = project_id ORDER BY apps.name`)
}

// PutApp implements Store.
func (s *SQLite) PutApp(ctx context.Context, a App) error {
	config, err := json.Marshal(a.Config)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO apps (id, project_id, name, config, instance_id, created_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET config = excluded.config, instance_id = excluded.instance_id`,
			a.ID, a.ProjectID, a.Name, s.vault.Seal(appUse(a.ID), config), a.InstanceID, a.CreatedAt.UnixMilli())
		if isUnique(err) {
			return ErrNameTaken
		}
		if isForeign(err) {
			return ErrNotFound
		}
		return err
	})
}

// DeleteApp implements Store.
func (s *SQLite) DeleteApp(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		// A data disk may outlive it.
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO former_instances (id, kind, name, group_name)
			SELECT a.id, 'vm', a.name, p.name FROM apps a JOIN projects p ON p.id = a.project_id WHERE a.id = ?`, id)
		if err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, `DELETE FROM apps WHERE id = ?`, id))
	})
}

const releaseColumns = `SELECT id, app_id, number, status, branch, tag, commit_hash, commit_message, commit_author, commit_at, restores, image,
	operation, error, missing, actor_kind, actor, created_at, started_at, finished_at FROM releases `

func scanRelease(rows *sql.Rows) (Release, error) {
	var r Release
	var missing string
	var committed, created, started, finished sql.NullInt64
	err := rows.Scan(&r.ID, &r.AppID, &r.Number, &r.Status, &r.Branch, &r.Tag, &r.Commit.Hash, &r.Commit.Message, &r.Commit.Author, &committed,
		&r.Restores, &r.Image, &r.Operation, &r.Error, &missing, &r.Actor.Kind, &r.Actor.Name, &created, &started, &finished)
	r.Missing = words(missing)
	r.Commit.Time, r.CreatedAt, r.StartedAt, r.FinishedAt = fromMilli(committed), fromMilli(created), fromMilli(started), fromMilli(finished)
	return r, err
}

// Releases implements Store.
func (s *SQLite) Releases(ctx context.Context, appID string) ([]Release, error) {
	return queryAll(ctx, s.db, scanRelease, releaseColumns+`WHERE app_id = ? ORDER BY number DESC`, appID)
}

// CurrentReleases implements Store.
func (s *SQLite) CurrentReleases(ctx context.Context) ([]Release, error) {
	return queryAll(ctx, s.db, scanRelease, releaseColumns+`WHERE status IN ('waiting', 'building', 'deploying', 'live')
		OR number = (SELECT max(number) FROM releases AS other WHERE other.app_id = releases.app_id AND status NOT IN ('skipped', 'canceled'))
		ORDER BY created_at, number`)
}

// AddRelease implements Store.
func (s *SQLite) AddRelease(ctx context.Context, r Release) (Release, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE releases SET status = 'skipped', finished_at = ? WHERE app_id = ? AND status = 'waiting'`,
			r.CreatedAt.UnixMilli(), r.AppID)
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(number), 0) + 1 FROM releases WHERE app_id = ?`, r.AppID).Scan(&r.Number); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO releases (id, app_id, number, status, branch, tag, commit_hash, commit_message, commit_author,
			commit_at, restores, image, bundle, actor_kind, actor, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.ID, r.AppID, r.Number, r.Status, r.Branch, r.Tag, r.Commit.Hash, r.Commit.Message, r.Commit.Author, milli(r.Commit.Time), r.Restores,
			r.Image, s.sealBundle(r), r.Actor.Kind, r.Actor.Name, r.CreatedAt.UnixMilli())
		if isForeign(err) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM releases WHERE app_id = ? AND number <= ? AND status IN ('failed', 'skipped', 'canceled', 'previous')
			AND image = ''`, r.AppID, r.Number-keptReleases)
		return err
	})
	return r, err
}

// UpdateRelease implements Store.
func (s *SQLite) UpdateRelease(ctx context.Context, r Release, from ...ReleaseStatus) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var now ReleaseStatus
		err := tx.QueryRowContext(ctx, `SELECT status FROM releases WHERE id = ?`, r.ID).Scan(&now)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if len(from) > 0 && !slices.Contains(from, now) {
			return ErrBusy
		}
		if r.Status == ReleaseLive {
			_, err := tx.ExecContext(ctx, `UPDATE releases SET status = 'previous' WHERE app_id = ? AND status = 'live' AND id <> ?`, r.AppID, r.ID)
			if err != nil {
				return err
			}
		}
		bundle := s.sealBundle(r)
		_, err = tx.ExecContext(ctx, `UPDATE releases SET status = ?, tag = ?, commit_hash = ?, commit_message = ?, commit_author = ?, commit_at = ?,
			image = ?, operation = ?, error = ?, missing = ?, started_at = ?, finished_at = ?, bundle = iif(? = '', bundle, ?) WHERE id = ?`,
			r.Status, r.Tag, r.Commit.Hash, r.Commit.Message, r.Commit.Author, milli(r.Commit.Time), r.Image, r.Operation, r.Error,
			strings.Join(r.Missing, ","), milli(r.StartedAt), milli(r.FinishedAt), bundle, bundle, r.ID)
		return err
	})
}

// ForgetImage implements Store.
func (s *SQLite) ForgetImage(ctx context.Context, image string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE releases SET image = '', bundle = '' WHERE image = ?`, image)
		return err
	})
}

// Bundle implements Store.
func (s *SQLite) Bundle(ctx context.Context, releaseID string) ([]byte, error) {
	sealed, err := first(queryAll(ctx, s.db, func(rows *sql.Rows) (string, error) {
		var out string
		return out, rows.Scan(&out)
	}, `SELECT bundle FROM releases WHERE id = ?`, releaseID))
	if err != nil || sealed == "" {
		return nil, err
	}
	return s.vault.Open(releaseUse(releaseID), sealed)
}
