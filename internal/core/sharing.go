package core

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/doctor"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/release"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	sharingKey  = "sharing"
	problemsKey = "problems"

	// sharingPatience is how long a node serves before it asks: whoever has just installed
	// it cannot know yet whether to help.
	sharingPatience = 7 * 24 * time.Hour
	sharingRetry    = 6 * time.Hour // after a failure
	sharingCheck    = 10 * time.Minute
	week            = 7 * 24 * time.Hour

	mostProblems = 20 // for each version, so that a node in trouble does not send without end

	// crashFile is where Go writes the end of a server that crashes. The next one moves
	// it to lastCrashFile, for a report.
	crashFile, lastCrashFile = "crash.txt", "last-crash.txt"
	crashSize                = 1 << 20
	crashShown               = 6000                // characters of it in a report
	crashKept                = 30 * 24 * time.Hour // what is older says nothing of today

	maxMessage, maxDetails, maxEmail = 5000, 20000, 254
)

// Choice is an answer that may not have been given yet.
type Choice string

// The choices.
const (
	Undecided Choice = "undecided"
	Agreed    Choice = "on"
	Declined  Choice = "off"
)

// Sharing says what this node sends to the project, and what it would send.
type Sharing struct {
	Stats  Choice
	Errors bool
	// Ask says that it is time to ask about the statistics. It never comes back after an
	// answer, unless more is sent than what was agreed to.
	Ask       bool
	Published bool // a version built by hand sends nothing
	Site      string
	Report    sharing.Stats   // what would leave now
	Example   sharing.Problem // what an error looks like
	SentAt    time.Time
	Error     string // why the last report did not leave
	// Installations is how many nodes sent theirs in the last full week, 0 when it is not
	// known.
	Installations int
}

// SharingChange holds the new answers. What is nil does not change.
type SharingChange struct{ Stats, Errors *bool }

// ReportDraft is a report that nobody read yet.
type ReportDraft struct {
	sharing.Node
	Details string
}

// sharingState is what the node remembers.
type sharingState struct {
	Since time.Time `json:"since"` // when it began to serve
	Stats Choice    `json:"stats,omitempty"`
	// StatsFormat and ErrorsFormat are the lists that were agreed to.
	StatsFormat  int  `json:"stats_format,omitempty"`
	Errors       bool `json:"errors,omitempty"`
	ErrorsFormat int  `json:"errors_format,omitempty"`

	// Moment is when, in a week, this node sends its report: they must not all come at
	// once. It never leaves the node.
	Moment        time.Duration `json:"moment,omitempty"`
	Week          time.Time     `json:"week,omitzero"` // the last one with a report
	Counted       bool          `json:"counted,omitempty"`
	SentAt        time.Time     `json:"sent_at,omitzero"`
	TriedAt       time.Time     `json:"tried_at,omitzero"`
	Error         string        `json:"error,omitempty"`
	Installations int           `json:"installations,omitempty"`
}

func (s sharingState) choice() Choice {
	switch {
	case s.Stats == Agreed && s.StatsFormat >= sharing.StatsFormat:
		return Agreed
	case s.Stats == Declined:
		return Declined
	}
	return Undecided
}

func (s sharingState) sendsErrors() bool { return s.Errors && s.ErrorsFormat >= sharing.ProblemFormat }

// weekOf returns the Monday that begins a week, in UTC as on the site.
func weekOf(t time.Time) time.Time {
	t = t.UTC().Truncate(24 * time.Hour)
	return t.AddDate(0, 0, -(int(t.Weekday())+6)%7)
}

func (s sharingState) due(now time.Time) bool {
	this := weekOf(now)
	if s.choice() != Agreed || this.Equal(s.Week) {
		return false
	}
	if s.Error != "" && now.Sub(s.TriedAt) < sharingRetry && !s.TriedAt.After(now) {
		return false
	}
	return s.Week.IsZero() || !now.Before(this.Add(s.Moment))
}

// sentProblems are those that left, for one version only.
type sentProblems struct {
	Version string   `json:"version"`
	Keys    []string `json:"keys"`
}

// sharer sends what an administrator agreed to send, and nothing else.
type sharer struct {
	service *Service
	log     *slog.Logger
	early   chan struct{}
	lock    sync.Mutex // on what is remembered

	waiting sync.Mutex
	queue   []sharing.Problem
}

func newSharer(s *Service, log *slog.Logger) *sharer {
	return &sharer{service: s, log: log, early: make(chan struct{}, 1)}
}

func (h *sharer) run(ctx context.Context) {
	h.takeCrash()
	for ctx.Err() == nil {
		if err := h.turn(ctx); err != nil && ctx.Err() == nil {
			h.log.Error("cannot remember what is shared with the project", "error", err)
		}
		waitFor(ctx, h.early, sharingCheck)
	}
}

func (h *sharer) turn(ctx context.Context) error {
	return errors.Join(h.sendStats(ctx, time.Now().UTC()), h.sendProblems(ctx))
}

// silent says that nothing can leave, whatever was agreed.
func (h *sharer) silent() bool {
	return h.service.ReportSite == "" || !release.Published(h.service.version)
}

// change changes what is remembered, one at a time.
func (h *sharer) change(ctx context.Context, how func(*sharingState)) (sharingState, error) {
	h.lock.Lock()
	defer h.lock.Unlock()
	var state sharingState
	if err := h.service.store.Setting(ctx, sharingKey, &state); err != nil {
		return state, err
	}
	before := state
	how(&state)
	if state == before {
		return state, nil
	}
	return state, h.service.store.SetSetting(ctx, sharingKey, state)
}

func (h *sharer) sendStats(ctx context.Context, now time.Time) error {
	state, err := h.change(ctx, func(s *sharingState) {
		if s.Since.IsZero() {
			s.Since = now
		}
	})
	if err != nil || h.silent() || !state.due(now) || h.service.Updating(ctx) { // a return would send them twice
		return err
	}
	report, err := h.service.stats(ctx, state)
	if err != nil {
		return err
	}
	others, failure := sharing.SendStats(ctx, h.service.ReportSite, report)
	if ctx.Err() != nil {
		return ctx.Err() // nobody waits any more: this says nothing about the site
	}
	_, err = h.change(ctx, func(s *sharingState) {
		s.TriedAt, s.Error = now, ""
		if failure != nil {
			s.Error = failure.Error()
			return
		}
		s.Week, s.Counted, s.SentAt, s.Installations = weekOf(now), true, now, others
	})
	if failure != nil {
		h.log.Info("cannot send the statistics", "error", failure)
	}
	return err
}

// add keeps a problem until it can leave. Without an agreement, it is forgotten.
func (h *sharer) add(kind string, where []string) {
	if h.silent() {
		return
	}
	h.waiting.Lock()
	defer h.waiting.Unlock()
	if len(h.queue) >= mostProblems {
		return
	}
	h.queue = append(h.queue, sharing.Problem{Format: sharing.ProblemFormat, Node: h.service.origin(), Kind: kind, Where: where})
	signal(h.early)
}

func (h *sharer) sendProblems(ctx context.Context) error {
	h.waiting.Lock()
	problems := h.queue
	h.queue = nil
	h.waiting.Unlock()
	if len(problems) == 0 {
		return nil
	}
	var state sharingState
	if err := h.service.store.Setting(ctx, sharingKey, &state); err != nil || !state.sendsErrors() {
		return err
	}
	var sent sentProblems
	if err := h.service.store.Setting(ctx, problemsKey, &sent); err != nil {
		return err
	}
	if sent.Version != h.service.version {
		sent = sentProblems{Version: h.service.version}
	}
	known := map[string]bool{}
	for _, key := range sent.Keys {
		known[key] = true
	}
	for i, p := range problems {
		if known[p.Key()] || len(sent.Keys) >= mostProblems {
			continue
		}
		var refused *sharing.Refused
		if err := sharing.SendProblem(ctx, h.service.ReportSite, p); err != nil && !errors.As(err, &refused) {
			// Without the Internet, they wait for the next turn. A site that refuses one
			// would refuse it again.
			h.waiting.Lock()
			h.queue = append(problems[i:len(problems):len(problems)], h.queue...)
			h.waiting.Unlock()
			break
		}
		known[p.Key()] = true
		sent.Keys = append(sent.Keys, p.Key())
	}
	return h.service.store.SetSetting(ctx, problemsKey, sent)
}

// takeCrash looks at how the former server ended.
func (h *sharer) takeCrash() {
	if h.service.StateDir == "" {
		return
	}
	text := readStart(filepath.Join(h.service.StateDir, lastCrashFile))
	if kind, where, crashed := sharing.ReadCrash(text); crashed && h.service.Crashed {
		h.log.Warn("VirtualFleet crashed before this start", "kind", kind, "where", where)
		h.add(kind, where)
	}
}

func readStart(path string) string {
	f, err := os.Open(path) //nolint:gosec // in the directory of the state
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	data, _ := io.ReadAll(io.LimitReader(f, crashSize))
	return strings.ToValidUTF8(string(data), "")
}

// KeepCrash puts aside what the former server wrote when it crashed, and returns the
// file where this one would write. crashed says whether there was something.
func KeepCrash(stateDir string) (f *os.File, crashed bool, err error) {
	path := filepath.Join(stateDir, crashFile)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		if err := os.Rename(path, filepath.Join(stateDir, lastCrashFile)); err != nil {
			return nil, false, err
		}
		crashed = true
	}
	f, err = os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600) //nolint:gosec // in the directory of the state
	return f, crashed, err
}

// NoteProblem remembers an error of VirtualFleet itself, to send it if an administrator
// agreed. where holds places or names of the code, never a value.
func (s *Service) NoteProblem(kind string, where ...string) { s.sharer.add(kind, where) }

// origin is all that is told about the node.
func (s *Service) origin() sharing.Node {
	system := doctor.ReadSystem(os.DirFS("/"))
	return sharing.Node{Version: strings.TrimPrefix(s.version, "v"), System: sharing.System(system.ID, system.Version), Architecture: runtime.GOARCH}
}

// stats builds the weekly report.
func (s *Service) stats(ctx context.Context, state sharingState) (sharing.Stats, error) {
	out := sharing.Stats{Format: sharing.StatsFormat, Node: s.origin(), Features: []string{}, First: !state.Counted}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return out, err
	}
	count := map[instance.Kind]int{}
	for _, i := range instances {
		count[i.Kind]++
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return out, err
	}
	groups, err := s.store.Groups(ctx)
	if err != nil {
		return out, err
	}
	projects, err := s.store.Projects(ctx)
	if err != nil {
		return out, err
	}
	schedules, err := s.store.Schedules(ctx)
	if err != nil {
		return out, err
	}
	routines, err := s.store.Routines(ctx)
	if err != nil {
		return out, err
	}
	front, err := s.front(ctx)
	if err != nil {
		return out, err
	}
	out.VMs, out.Containers, out.Apps = sharing.Range(count[instance.VM]), sharing.Range(count[instance.Container]), sharing.Range(len(apps))
	uses := map[string]bool{
		"backups": len(schedules) > 0, "routines": len(routines) > 0, "internet": front != nil && front.Open,
	}
	for _, a := range apps {
		if a.Config.Serves != nil {
			continue
		}
		if a.Config.Template != "" {
			uses["catalog"] = true
		} else {
			uses["git"] = true
		}
	}
	for _, g := range groups { // a project makes its own, and one for its previews
		ofProject := slices.ContainsFunc(projects, func(p store.Project) bool { return p.Name == g.Name })
		uses["groups"] = uses["groups"] || g.Name != instance.DefaultGroup && !g.Config.Previews && !ofProject
	}
	for _, feature := range sharing.Features {
		if uses[feature] {
			out.Features = append(out.Features, feature)
		}
	}
	return out, nil
}

// Sharing tells what leaves the node, without sending anything.
func (s *Service) Sharing(ctx context.Context) (Sharing, error) {
	var state sharingState
	if err := s.store.Setting(ctx, sharingKey, &state); err != nil {
		return Sharing{}, err
	}
	report, err := s.stats(ctx, state)
	if err != nil {
		return Sharing{}, err
	}
	published := !s.sharer.silent()
	choice := state.choice()
	return Sharing{
		Stats: choice, Errors: state.sendsErrors(), Published: published, Site: strings.TrimPrefix(sharing.Site, "https://"),
		Ask:    choice == Undecided && published && !state.Since.IsZero() && time.Since(state.Since) >= sharingPatience,
		Report: report,
		Example: sharing.Problem{
			Format: sharing.ProblemFormat, Node: report.Node, Kind: "nil-pointer", Where: []string{"internal/core/groups.go:120"},
		},
		SentAt: state.SentAt, Error: state.Error, Installations: state.Installations,
	}, nil
}

// ChangeSharing records the answers of an administrator.
func (s *Service) ChangeSharing(ctx context.Context, change SharingChange) (Sharing, error) {
	_, err := s.sharer.change(ctx, func(state *sharingState) {
		if change.Stats != nil {
			state.Stats, state.StatsFormat, state.Error = Declined, sharing.StatsFormat, ""
			if *change.Stats {
				state.Stats = Agreed
			}
			if state.Moment == 0 {
				state.Moment = time.Duration(rand.Int64N(int64(week - 24*time.Hour))) //nolint:gosec // it only spreads the load
			}
		}
		if change.Errors != nil {
			state.Errors, state.ErrorsFormat = *change.Errors, sharing.ProblemFormat
		}
	})
	if err != nil {
		return Sharing{}, err
	}
	signal(s.sharer.early)
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: SettingsEvent, Action: "changed"})
	return s.Sharing(ctx)
}

// DraftReport prepares a report for a person to read, change and send. What is known to be
// private is hidden, but nothing can find it all.
func (s *Service) DraftReport(ctx context.Context) (ReportDraft, error) {
	names, err := s.givenNames(ctx)
	if err != nil {
		return ReportDraft{}, err
	}
	var parts []string
	if s.StateDir != "" {
		path := filepath.Join(s.StateDir, lastCrashFile)
		info, err := os.Stat(path)
		if crash := strings.TrimSpace(readStart(path)); crash != "" && err == nil && time.Since(info.ModTime()) < crashKept {
			if len(crash) > crashShown {
				crash = strings.ToValidUTF8(crash[:crashShown], "") + "\n…"
			}
			parts = append(parts, "Last crash, on "+info.ModTime().UTC().Format(time.RFC3339)+":\n"+crash)
		}
	}
	if s.Journal != nil {
		if lines := s.Journal.Lines(); len(lines) > 0 {
			parts = append(parts, "Last lines of the log:\n"+strings.Join(lines, "\n"))
		}
	}
	details := sharing.Mask(strings.Join(parts, "\n\n"), names)
	if len(details) > maxDetails { // the end is the most recent
		details = "…" + strings.ToValidUTF8(details[len(details)-maxDetails+len("…"):], "")
	}
	return ReportDraft{Node: s.origin(), Details: details}, nil
}

// givenNames are those that people chose on this node.
func (s *Service) givenNames(ctx context.Context) ([]string, error) {
	var names []string
	var failures []error
	add := func(err error, found ...string) {
		names, failures = append(names, found...), append(failures, err)
	}
	host, _ := os.Hostname()
	add(nil, host)
	instances, err := s.store.Instances(ctx)
	add(err, namesOf(instances, func(i store.Instance) string { return i.Name })...)
	groups, err := s.store.Groups(ctx)
	add(err, namesOf(groups, func(g store.Group) string {
		if g.Name == instance.DefaultGroup {
			return "" // everyone has it
		}
		return g.Name
	})...)
	apps, err := s.store.Apps(ctx)
	add(err, namesOf(apps, func(a store.App) string { return a.Name })...)
	entrypoints, err := s.store.Entrypoints(ctx)
	add(err, namesOf(entrypoints, func(e store.Entrypoint) string { return e.Name })...)
	networks, err := s.store.Networks(ctx)
	add(err, namesOf(networks, func(n store.Network) string { return n.Name })...)
	pools, err := s.store.Pools(ctx)
	add(err, namesOf(pools, func(p store.Pool) string { return p.Name })...)
	routines, err := s.store.Routines(ctx)
	add(err, namesOf(routines, func(r store.Routine) string { return r.Name })...)
	secrets, err := s.store.SharedSecrets(ctx)
	add(err, namesOf(secrets, func(s store.SharedSecret) string { return s.Name })...)
	accounts, err := s.store.Accounts(ctx)
	add(err, namesOf(accounts, func(a store.Account) string { return a.Name })...)
	return names, errors.Join(failures...)
}

func namesOf[T any](list []T, name func(T) string) []string {
	out := make([]string, len(list))
	for i, one := range list {
		out[i] = name(one)
	}
	return out
}

// SendReport sends what a person read.
func (s *Service) SendReport(ctx context.Context, r sharing.Report) error {
	r.Message, r.Details, r.Email = strings.TrimSpace(r.Message), strings.TrimSpace(r.Details), strings.TrimSpace(r.Email)
	switch {
	case len(r.Message) < 10:
		return invalid("say what happened, in one sentence at least")
	case len(r.Message) > maxMessage || len(r.Details) > maxDetails:
		return invalid("the report is too long: %d characters at most for the message, and %d for the details", maxMessage, maxDetails)
	case r.Email != "" && (len(r.Email) > maxEmail || !strings.Contains(r.Email, "@")):
		return invalid("%q is not an email address", r.Email)
	case s.ReportSite == "":
		return invalid("this server sends no report")
	}
	r.Node = s.origin()
	if r.Language != "fr" {
		r.Language = "en"
	}
	if err := sharing.SendReport(ctx, s.ReportSite, r); err != nil {
		return instance.Errorf(instance.CodeUnavailable, "the report did not leave: %s", err)
	}
	return nil
}
