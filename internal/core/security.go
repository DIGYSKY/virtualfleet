package core

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/nodenet"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	securityKey = "security" // in the settings of the store

	securityEvery = 5 * time.Minute
	// securityFirst lets the entrypoints listen before the first look.
	securityFirst = 30 * time.Second
	// nodeFresh is how long a look at the node is good enough for who asks again.
	nodeFresh = 15 * time.Second

	maxReason = 500
	// acceptedKept is how long a point that is gone is still accepted if it comes back.
	acceptedKept = 365 * 24 * time.Hour
)

// PointKind says what should be corrected.
type PointKind string

// The kinds of points.
const (
	DatabaseExposed  PointKind = "database_exposed"  // others than the node reach it
	DockerExposed    PointKind = "docker_exposed"    // idem, and it gives orders to the node
	VMUnguarded      PointKind = "vm_unguarded"      // every port of a VM can be reached
	ContainerControl PointKind = "container_control" // it is as strong as the root of the node
	EntrypointPlain  PointKind = "entrypoint_plain"  // it is public, without HTTPS
	AdminWithoutTOTP PointKind = "admin_without_totp"
	TokenEndless     PointKind = "token_endless" // of an administrator, without an end
	UpdateAvailable  PointKind = "update_available"
	ImagesBehind     PointKind = "images_behind"
	NodeUnfiltered   PointKind = "node_unfiltered" // it has a public address, and no firewall
)

// Severity says how bad a point is.
type Severity string

// The severities.
const (
	High   Severity = "high"
	Medium Severity = "medium"
	Low    Severity = "low"
)

func (s Severity) rank() int { return slices.Index([]Severity{High, Medium, Low}, s) }

// Security is what the node is exposed to.
type Security struct {
	nodeguard.State
	// Problem says why the node could not be looked at: its ports are then missing.
	Problem   string
	CheckedAt time.Time // of the node
	Public    []string  // addresses of the node that the whole Internet may reach
	Ports     []ExposedPort
	Networks  []ExposedNetwork
	VMs       []GuardedVM
	// GuardProblem says why the firewall of the VMs does not work, if it does not.
	GuardProblem string
	Points       []SecurityPoint // the worst first, and those that are accepted last
	Warnings     []string
}

// ExposedPort is a port of the node, with what VirtualFleet knows of it.
type ExposedPort struct {
	nodeguard.Port
	Instance    string   // the container that answers, if it is one
	Database    string   // the one that answers, if it is one
	Entrypoints []string // those of VirtualFleet on this port
	Interface   bool     // the web interface of VirtualFleet
}

// ExposedNetwork is a network of the instances.
type ExposedNetwork struct {
	Name   string
	Engine instance.Engine
	Kind   instance.NetworkKind
	// Direct says that its instances may be reached without going through the node.
	Direct bool
}

// GuardedVM says what protects a VM of the node.
type GuardedVM struct {
	Name     string
	Managed  bool
	Guarded  bool
	Open     []string // ports that its firewall lets in
	Networks []string // where others may reach it directly
	Public   bool     // it has an IPv4 address of the Internet
}

// SecurityPoint is something to correct. Only what suits its kind is set.
type SecurityPoint struct {
	ID       string
	Kind     PointKind
	Severity Severity

	Instance   string
	Type       instance.Kind
	Entrypoint string
	Account    string
	Token      string
	Program    string // that answers, when it is not in an instance
	Database   string
	Ports      []string // such as 5432/tcp
	Zone       nodeguard.Zone
	Partly     bool // not everybody of the zone, or it is not sure
	Networks   []string
	Power      instance.Power
	Version    string // that can be installed
	Images     []string

	Accepted *Acceptance // nil when nobody accepted it

	print string // changes with the situation
}

// Acceptance says that someone lives with a point.
type Acceptance struct {
	Reason string
	By     access.Actor
	At     time.Time
	// Current is false once the situation changed: the point is there again.
	Current bool
}

// accepted is how an acceptance is kept.
type accepted struct {
	Reason string       `json:"reason"`
	By     access.Actor `json:"by"`
	At     time.Time    `json:"at"`
	Print  string       `json:"print"`
}

// Subject names what a point is about.
func (p SecurityPoint) Subject() string {
	return cmp.Or(p.Instance, p.Entrypoint, p.Account, p.Token, p.Program, p.Database)
}

// key is the same as long as the point is about the same thing.
func (p SecurityPoint) key() string {
	what := "node"
	switch {
	case p.Instance != "":
		what = string(p.Type)
	case p.Entrypoint != "":
		what = "entrypoint"
	}
	return string(p.Kind) + " " + what + " " + p.Subject()
}

func (p SecurityPoint) open() bool { return p.Accepted == nil || !p.Accepted.Current }

// digest shortens a few texts.
func digest(size int, texts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(texts, "\x00")))
	return hex.EncodeToString(sum[:size])
}

// lookout looks at the security of the node from time to time.
type lookout struct {
	service *Service
	log     *slog.Logger
	first   time.Duration
	early   chan struct{}
	undone  time.Time // the last change of the firewall that the audit log knows

	lock sync.Mutex // one look at the node at a time
	node nodeguard.State
	fail string
	at   time.Time

	mu      sync.Mutex
	serious []string // high points that nobody accepted
	known   bool
}

func newLookout(s *Service, log *slog.Logger) *lookout {
	return &lookout{service: s, log: log, first: securityFirst, early: make(chan struct{}, 1)}
}

func (l *lookout) run(ctx context.Context) {
	waitFor(ctx, l.early, l.first)
	for ctx.Err() == nil {
		if !l.service.Updating(ctx) { // the services of the node are about to change
			if _, err := l.service.Security(ctx); err != nil && ctx.Err() == nil {
				l.log.Error("cannot look at the security of the node", "error", err)
			}
			l.service.followWall(ctx)
		}
		waitFor(ctx, l.early, securityEvery)
	}
}

// found returns the high points of the last look. known is false when nothing is sure.
func (l *lookout) found() (points []string, known bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.serious, l.known
}

// look returns what the node is exposed to. Who asks while it looks waits for the answer.
func (l *lookout) look(ctx context.Context) (state nodeguard.State, problem string, at time.Time) {
	l.lock.Lock()
	defer l.lock.Unlock()
	if since := time.Since(l.at); since >= 0 && since < nodeFresh {
		return l.node, l.fail, l.at
	}
	state, err := l.service.agent.Exposure(ctx)
	if ctx.Err() != nil {
		return state, ctx.Err().Error(), time.Now().UTC() // it says nothing about the node
	}
	if err != nil {
		if l.fail == "" {
			l.log.Error("cannot look at the ports of the node", "error", err)
		}
		state = nodeguard.State{}
	}
	l.node, l.fail, l.at = state, "", time.Now().UTC()
	if err != nil {
		l.fail = err.Error()
	}
	return l.node, l.fail, l.at
}

// Security tells what the node is exposed to, and what should be corrected. It changes
// nothing.
func (s *Service) Security(ctx context.Context) (Security, error) {
	var out Security
	out.State, out.Problem, out.CheckedAt = s.lookout.look(ctx)
	if err := ctx.Err(); err != nil {
		return out, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return out, err
	}
	out.Warnings = v.warnings()
	all, err := s.store.Entrypoints(ctx)
	if err != nil {
		return out, err
	}
	entrypoints, err := s.describeEntrypoints(ctx, v, all)
	if err != nil {
		return out, err
	}
	web, err := s.Interface(ctx)
	if err != nil {
		return out, err
	}
	for _, l := range out.Links {
		for _, a := range l.Addresses {
			if l.Kind == nodeguard.Card && nodenet.IsPublic(a.Addr()) {
				out.Public = append(out.Public, a.Addr().String())
			}
		}
	}
	for _, p := range out.State.Ports {
		out.Ports = append(out.Ports, s.recognize(p, v, entrypoints, web))
	}
	out.GuardProblem = s.router.firewallProblem()
	if err := s.networksAndVMs(ctx, &out, v); err != nil {
		return out, err
	}
	exposed := reached(out.Ports, entrypoints)
	points := slices.Concat(
		databasePoints(out.Ports, entrypoints, exposed), vmPoints(out), containerPoints(v, exposed),
		entrypointPoints(entrypoints, exposed), nodePoints(out),
	)
	more, err := s.ownPoints(ctx)
	if err != nil {
		return out, err
	}
	out.Points, err = s.finish(ctx, append(points, more...))
	if err != nil {
		return out, err
	}
	s.lookout.keep(out.Points, out.Problem == "" && len(v.down) == 0)
	return out, nil
}

func (l *lookout) keep(points []SecurityPoint, sure bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !sure {
		l.known = false // what is missing may still be there
		return
	}
	l.known, l.serious = true, nil
	for _, p := range points {
		if p.Severity == High && p.open() {
			l.serious = append(l.serious, strings.TrimSpace(string(p.Kind)+" "+p.Subject()))
		}
	}
	slices.Sort(l.serious)
	l.serious = slices.Compact(l.serious)
}

// finish names the points, sorts them, and says which ones are accepted.
func (s *Service) finish(ctx context.Context, points []SecurityPoint) ([]SecurityPoint, error) {
	known := map[string]accepted{}
	if err := s.store.Setting(ctx, securityKey, &known); err != nil {
		return nil, err
	}
	for i := range points {
		p := &points[i]
		p.ID = digest(4, p.key())
		p.print = digest(8, string(p.Severity), p.print)
		if a, ok := known[p.ID]; ok {
			p.Accepted = &Acceptance{Reason: a.Reason, By: a.By, At: a.At, Current: a.Print == p.print}
		}
	}
	slices.SortStableFunc(points, func(a, b SecurityPoint) int {
		if a.open() != b.open() {
			if a.open() {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Severity.rank(), b.Severity.rank()), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Subject(), b.Subject()))
	})
	return points, nil
}

// recognize says what answers on a port.
func (s *Service) recognize(p nodeguard.Port, v view, entrypoints []Entrypoint, web InterfaceAccess) ExposedPort {
	out := ExposedPort{Port: p}
	inner := p.Port
	for _, i := range v.instances {
		if i.Kind != instance.Container || i.Parent != "" {
			continue
		}
		at := slices.IndexFunc(i.Ports, func(o instance.Port) bool {
			return p.Container == "" && o.Host == p.Port && o.Protocol == p.Protocol && (p.To != "" || p.Program == "docker-proxy" || p.Program == "" && i.State == instance.Running)
		})
		if p.Container != "" && p.Container == i.EngineID || at >= 0 {
			out.Instance = i.Name
			if at >= 0 {
				inner = i.Ports[at].Container
			}
			break
		}
	}
	if to, err := netip.ParseAddrPort(p.To); err == nil {
		inner = to.Port()
	}
	if p.Protocol == "tcp" {
		out.Database = database(p.Program, inner)
	}
	if out.Instance != "" || p.Container != "" || p.To != "" {
		return out
	}
	for _, e := range entrypoints {
		if e.Spec.Port == p.Port && e.Spec.Protocol.Network() == p.Protocol && e.State != Closed && listensOn(e.Spec.Address, p.Addresses) {
			out.Entrypoints = append(out.Entrypoints, e.Name)
		}
	}
	byDomain := web.Host != "" && web.Problem == "" && p.Port == s.interfacePort
	out.Interface = p.Protocol == "tcp" && (byDomain || p.Port == s.ListenPort && p.Port != 0)
	if len(out.Entrypoints) > 0 || out.Interface {
		out.Database = "" // the entrypoint tells what is behind it
	}
	return out
}

// listensOn says whether an entrypoint is one of those that answer at some addresses.
func listensOn(address string, all []string) bool {
	return address == "" || slices.Contains(all, address) || slices.Contains(all, "0.0.0.0") || slices.Contains(all, "::")
}

// The databases, by the name of their programs and by their usual ports.
var (
	databasePrograms = map[string]string{
		"postgres": "PostgreSQL", "postmaster": "PostgreSQL", "pgbouncer": "PostgreSQL", "mysqld": "MySQL", "mariadbd": "MariaDB",
		"mongod": "MongoDB", "mongos": "MongoDB", "redis-server": "Redis", "valkey-server": "Valkey", "keydb-server": "KeyDB",
		"dragonfly": "Dragonfly", "memcached": "Memcached", "influxd": "InfluxDB", "clickhouse-serv": "ClickHouse", "clickhouse": "ClickHouse",
		"sqlservr": "SQL Server", "etcd": "etcd", "cockroach": "CockroachDB", "couchdb": "CouchDB",
	}
	databasePorts = map[uint16]string{
		5432: "PostgreSQL", 3306: "MySQL", 27017: "MongoDB", 6379: "Redis", 11211: "Memcached", 9200: "Elasticsearch", 9300: "Elasticsearch",
		9042: "Cassandra", 8086: "InfluxDB", 1433: "SQL Server", 1521: "Oracle", 5984: "CouchDB", 2379: "etcd", 26257: "CockroachDB", 7687: "Neo4j",
	}
)

// database names the one that answers, or nothing. Its program tells, unless it is one that
// runs many things, or that only passes on what comes.
func database(program string, port uint16) string {
	if name := databasePrograms[program]; name != "" {
		return name
	}
	switch program {
	case "", "docker-proxy", "java", "beam.smp":
		return databasePorts[port]
	}
	return ""
}

// networksAndVMs says which instances may be reached without going through the node.
func (s *Service) networksAndVMs(ctx context.Context, out *Security, v view) error {
	list, failures := s.agent.Networks(ctx)
	var managed []store.Instance
	for _, i := range v.instances {
		if i.record != nil {
			managed = append(managed, *i.record)
		}
	}
	out.Warnings = append(out.Warnings, warnings(ctx, s.agent, managed, failures)...)
	slices.Sort(out.Warnings)
	out.Warnings = slices.Compact(out.Warnings)
	for _, n := range list {
		out.Networks = append(out.Networks, ExposedNetwork{Name: n.Name, Engine: n.Engine, Kind: n.Kind, Direct: n.Direct()})
	}
	slices.SortFunc(out.Networks, func(a, b ExposedNetwork) int {
		return cmp.Or(cmp.Compare(a.Engine, b.Engine), cmp.Compare(a.Name, b.Name))
	})
	for _, i := range v.instances {
		if i.Kind != instance.VM || i.Parent != "" || i.record == nil && !i.runs() {
			continue
		}
		vm := GuardedVM{Name: i.Name, Managed: i.record != nil}
		vm.Public = slices.ContainsFunc(i.Addresses, func(text string) bool {
			a, err := netip.ParseAddr(text)
			return err == nil && a.Is4() && nodenet.IsPublic(a)
		})
		if i.record != nil {
			vm.Guarded = i.record.Spec.Guarded() && out.GuardProblem == ""
			if i.record.Spec.Guarded() {
				vm.Open = i.record.Spec.Open
			}
		}
		for _, n := range list {
			on := slices.ContainsFunc(n.Members, func(m instance.Member) bool { return m.Kind == i.Kind && m.Name == i.Name })
			if i.record != nil {
				on = onNetwork(i.record.Spec, n)
			}
			if n.Engine == instance.Libvirt && n.Direct() && on {
				vm.Networks = append(vm.Networks, n.Name)
			}
		}
		out.VMs = append(out.VMs, vm)
	}
	slices.SortFunc(out.VMs, func(a, b GuardedVM) int { return cmp.Compare(a.Name, b.Name) })
	return ctx.Err()
}

// reach is how far someone can be and still come in.
type reach struct {
	zone   nodeguard.Zone
	partly bool
}

func (r reach) wider(o reach) bool {
	a, b := r.zone.Rank(), o.zone.Rank()
	return a > b || a == b && o.partly && !r.partly
}

// outreach says from where each instance and each entrypoint can be reached.
type outreach struct{ instances, entrypoints map[string]reach }

func reached(ports []ExposedPort, entrypoints []Entrypoint) outreach {
	out := outreach{instances: map[string]reach{}, entrypoints: map[string]reach{}}
	widen := func(m map[string]reach, name string, r reach) {
		if r.zone.Rank() > 0 && (m[name].zone == "" || r.wider(m[name])) {
			m[name] = r
		}
	}
	for _, p := range ports {
		r := reach{p.Zone, p.Partly}
		if p.Instance != "" {
			widen(out.instances, p.Instance, r)
		}
		for _, name := range p.Entrypoints {
			widen(out.entrypoints, name, r)
		}
	}
	for _, e := range entrypoints {
		switch {
		case len(e.Spec.From) > 0 && len(e.Spec.Allow) == 0:
			delete(out.entrypoints, e.Name) // only some instances of the node may
			continue
		case e.Reach != nil && e.Reach.State == ReachConfirmed: // whatever stands before the node
			widen(out.entrypoints, e.Name, reach{zone: nodeguard.Internet})
		}
		r, ok := out.entrypoints[e.Name]
		if !ok {
			continue
		}
		if len(e.Spec.Allow) > 0 {
			r.partly = true
			out.entrypoints[e.Name] = r
		}
		widen(out.instances, e.Target, r)
	}
	return out
}

func exposedSeverity(r reach) Severity {
	if r.zone == nodeguard.Internet && !r.partly {
		return High
	}
	return Medium
}

func portName(port uint16, protocol string) string { return fmt.Sprintf("%d/%s", port, protocol) }

func databasePoints(ports []ExposedPort, entrypoints []Entrypoint, exposed outreach) []SecurityPoint {
	var out []SecurityPoint
	add := func(p SecurityPoint, r reach) {
		p.Zone, p.Partly = r.zone, r.partly
		at := slices.IndexFunc(out, func(o SecurityPoint) bool { return o.key() == p.key() })
		if at < 0 {
			out = append(out, p)
			return
		}
		o := &out[at]
		if r.wider(reach{o.Zone, o.Partly}) {
			o.Zone, o.Partly = r.zone, r.partly
		}
		o.Ports = append(o.Ports, p.Ports...)
	}
	for _, p := range ports {
		if p.Zone.Rank() == 0 {
			continue
		}
		point := SecurityPoint{Kind: DatabaseExposed, Instance: p.Instance, Database: p.Database, Ports: []string{portName(p.Port.Port, p.Protocol)}}
		if p.Instance != "" {
			point.Type = instance.Container
		} else {
			point.Program = p.Program
		}
		switch {
		case p.Protocol == "tcp" && (p.Program == "dockerd" || p.Port.Port == 2375 && p.Program == ""):
			point.Kind, point.Program = DockerExposed, "dockerd"
			add(point, reach{p.Zone, p.Partly})
		case p.Database != "":
			add(point, reach{p.Zone, p.Partly})
		}
	}
	for _, e := range entrypoints {
		r, ok := exposed.entrypoints[e.Name]
		if name := databasePorts[e.Spec.TargetPort]; ok && name != "" && e.Spec.Protocol == traffic.TCP {
			add(SecurityPoint{
				Kind: DatabaseExposed, Entrypoint: e.Name, Database: name, Ports: []string{portName(e.Spec.Port, "tcp")},
			}, r)
		}
	}
	for i := range out {
		p := &out[i]
		slices.Sort(p.Ports)
		p.Ports = slices.Compact(p.Ports)
		p.Severity = exposedSeverity(reach{p.Zone, p.Partly})
		if p.Kind == DockerExposed {
			p.Severity = High // it is the root of the node, even for the neighbors
		}
		p.print = strings.Join(append([]string{string(p.Zone), fmt.Sprint(p.Partly)}, p.Ports...), " ")
	}
	return out
}

func vmPoints(s Security) []SecurityPoint {
	var out []SecurityPoint
	for _, vm := range s.VMs {
		if vm.Guarded || len(vm.Networks) == 0 {
			continue
		}
		p := SecurityPoint{Kind: VMUnguarded, Severity: Medium, Instance: vm.Name, Type: instance.VM, Networks: vm.Networks, print: strings.Join(vm.Networks, " ")}
		if vm.Public { // in IPv6, most routers refuse what nobody asked for
			p.Severity = High
		}
		out = append(out, p)
	}
	return out
}

func containerPoints(v view, exposed outreach) []SecurityPoint {
	var out []SecurityPoint
	for _, i := range v.instances {
		if i.Kind != instance.Container || i.Parent != "" || i.Power == "" || i.record == nil && !i.runs() {
			continue
		}
		p := SecurityPoint{Kind: ContainerControl, Severity: Medium, Instance: i.Name, Type: i.Kind, Power: i.Power, print: string(i.Power)}
		if r := exposed.instances[i.Name]; r.zone != "" {
			p.Zone, p.Partly, p.Severity = r.zone, r.partly, exposedSeverity(r)
		}
		out = append(out, p)
	}
	return out
}

func entrypointPoints(list []Entrypoint, exposed outreach) []SecurityPoint {
	var out []SecurityPoint
	for _, e := range list {
		if r := exposed.entrypoints[e.Name]; e.Spec.Protocol == traffic.HTTP && r.zone == nodeguard.Internet && !r.partly {
			out = append(out, SecurityPoint{
				Kind: EntrypointPlain, Severity: Medium, Entrypoint: e.Name, Zone: r.zone, Ports: []string{portName(e.Spec.Port, "tcp")},
			})
		}
	}
	return out
}

func nodePoints(s Security) []SecurityPoint {
	if s.Problem != "" || s.Firewall.Problem != "" {
		return nil
	}
	for _, text := range s.Public {
		a, err := netip.ParseAddr(text)
		verdict := s.Firewall.V4
		if a.Is6() {
			verdict = s.Firewall.V6
		}
		if err == nil && verdict == nodeguard.Open {
			return []SecurityPoint{{Kind: NodeUnfiltered, Severity: Medium, Zone: nodeguard.Internet}}
		}
	}
	return nil
}

// ownPoints is about VirtualFleet itself: who may use it, and what is late.
func (s *Service) ownPoints(ctx context.Context) ([]SecurityPoint, error) {
	var out []SecurityPoint
	accounts, err := s.store.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		if a.Role.Allows(access.Admin) && a.Password != "" && !a.TOTPOn {
			out = append(out, SecurityPoint{Kind: AdminWithoutTOTP, Severity: Medium, Account: a.Name})
		}
	}
	tokens, err := s.store.Tokens(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tokens {
		if t.Role.Allows(access.Admin) && (t.OwnerID == "" || t.OwnerRole.Allows(access.Admin)) && t.ExpiresAt.IsZero() {
			out = append(out, SecurityPoint{Kind: TokenEndless, Severity: Medium, Token: t.Name, print: t.ID})
		}
	}
	updates, err := s.Updates(ctx)
	if err != nil {
		return nil, err
	}
	if updates.Available {
		out = append(out, SecurityPoint{Kind: UpdateAvailable, Severity: Medium, Version: updates.Latest, print: updates.Latest})
	}
	if behind, known := s.freshness.found(); known && len(behind) > 0 {
		state, err := s.imagesState(ctx)
		if err != nil {
			return nil, err
		}
		p := SecurityPoint{Kind: ImagesBehind, Severity: Low, Images: slices.Sorted(maps.Keys(behind))}
		for _, name := range p.Images {
			p.print += name + " " + state.Published[name].Version + "\n"
		}
		out = append(out, p)
	}
	return out, nil
}

// AcceptRisk says that someone lives with a point, and why. It is no longer shown among
// those to correct, until the situation changes.
func (s *Service) AcceptRisk(ctx context.Context, id, reason string) (SecurityPoint, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return SecurityPoint{}, invalid("say why this is accepted")
	}
	if len([]rune(reason)) > maxReason {
		return SecurityPoint{}, invalid("the reason must have at most %d characters", maxReason)
	}
	return s.changeRisk(ctx, id, func(known map[string]accepted, p SecurityPoint) {
		actor, ok := access.Of(ctx)
		if !ok {
			actor.Kind = access.VirtualFleet
		}
		known[id] = accepted{Reason: reason, By: access.Actor{Kind: actor.Kind, Name: actor.Name}, At: time.Now().UTC(), Print: p.print}
	})
}

// ReopenRisk puts a point back among those to correct.
func (s *Service) ReopenRisk(ctx context.Context, id string) (SecurityPoint, error) {
	return s.changeRisk(ctx, id, func(known map[string]accepted, _ SecurityPoint) { delete(known, id) })
}

func (s *Service) changeRisk(ctx context.Context, id string, change func(map[string]accepted, SecurityPoint)) (SecurityPoint, error) {
	now, err := s.Security(ctx)
	if err != nil {
		return SecurityPoint{}, err
	}
	find := func(list []SecurityPoint) int {
		return slices.IndexFunc(list, func(p SecurityPoint) bool { return p.ID == id })
	}
	at := find(now.Points)
	if at < 0 {
		return SecurityPoint{}, instance.Errorf(instance.CodeNotFound, "no point %q: it may have been corrected", id)
	}
	s.settingsLock.Lock()
	known := map[string]accepted{}
	err = s.store.Setting(ctx, securityKey, &known)
	if err == nil {
		maps.DeleteFunc(known, func(id string, a accepted) bool {
			gone := !slices.ContainsFunc(now.Points, func(p SecurityPoint) bool { return p.ID == id })
			return gone && time.Since(a.At) > acceptedKept
		})
		change(known, now.Points[at])
		err = s.store.SetSetting(ctx, securityKey, known)
	}
	s.settingsLock.Unlock()
	if err != nil {
		return SecurityPoint{}, err
	}
	if now, err = s.Security(ctx); err != nil { // for the alert too
		return SecurityPoint{}, err
	}
	s.monitor.wake()
	if at = find(now.Points); at < 0 {
		return SecurityPoint{}, instance.Errorf(instance.CodeNotFound, "no point %q: it was just corrected", id)
	}
	return now.Points[at], nil
}
