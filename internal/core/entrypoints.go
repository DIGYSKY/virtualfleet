package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/certs"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	defaultQueue         = 100
	defaultEvery         = 10 * time.Second
	defaultOriginWeight  = 2
	defaultReplicaWeight = 1
	maxWeight            = 100
	maxActive            = 100_000
	maxEvery             = time.Hour
	maxHost              = 253
	hostNetwork          = "host"
	noNetwork            = "none"
	bridgeNetwork        = "bridge" // where docker puts a container without a choice
)

var hostPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

// EntrypointState says whether an entrypoint does its work.
type EntrypointState string

// The states of an entrypoint.
const (
	Serving       EntrypointState = "serving"
	Unavailable   EntrypointState = "unavailable" // no instance can answer
	Closed        EntrypointState = "closed"      // it cannot listen
	InMaintenance EntrypointState = "maintenance" // a page says so instead of the site
)

// Entrypoint is an entrypoint with what happens on it.
type Entrypoint struct {
	store.Entrypoint
	Target  string // name of the origin
	State   EntrypointState
	Problem string // why it is closed
	// RedirectProblem says why nothing is redirected to it.
	RedirectProblem string
	Certificate     *Certificate
	Preview         bool       // VirtualFleet made it, for a preview
	Subdomain       *Subdomain // that VirtualFleet looks after for it
	Reach           *Reach     // nil when the Internet does not matter, or is not known yet
	Traffic         Traffic
	Instances       []EntrypointInstance // the origin first
}

// Traffic is what goes through, on average over the last seconds.
type Traffic struct {
	Requests float64 // per second
	Errors   float64 // per second
	Latency  *time.Duration
	Active   int
	Waiting  int
	Flow
}

// InstanceRole says what an entrypoint does with an instance.
type InstanceRole string

// What it can do.
const (
	Receiving InstanceRole = "receiving"
	Starting  InstanceRole = "starting"
	Failing   InstanceRole = "failing"
	Draining  InstanceRole = "draining" // it finishes what it has
	Paused    InstanceRole = "paused"
	Down      InstanceRole = "down" // the instance does not run
)

// EntrypointInstance is an instance behind an entrypoint.
type EntrypointInstance struct {
	Name    string
	Replica bool
	Role    InstanceRole
	Failure string // why it is failing
	Paused  bool   // the user took it out
	Traffic Traffic
}

// EntrypointList may be incomplete: Warnings names the engines that failed.
type EntrypointList struct {
	Items     []Entrypoint
	Taken     []PortHolder // web ports that another program has
	Authority string       // who issues the automatic certificates
	Warnings  []string
}

// PortHolder is a port of the node, with the program that has it.
type PortHolder struct {
	Port   uint16
	Holder string // empty when it is not known
}

// EntrypointRequest asks for a new entrypoint, or for changes to one. What is
// nil has its default value, or does not change.
type EntrypointRequest struct {
	Name          string
	Target        *string
	TargetPort    *uint16
	Protocol      *traffic.Protocol
	Address       *string
	Port          *uint16
	Host          *string
	Algorithm     *traffic.Algorithm
	OriginWeight  *int
	ReplicaWeight *int
	MaxActive     *int
	Over          *traffic.Over
	Queue         *int
	Check         *traffic.Check
	// AutoCertificate is true for a certificate from the authority. Keys is one
	// that the user has.
	AutoCertificate *bool
	Keys            *traffic.KeyPair
	Redirect        *bool         // from HTTP, by default on the usual port of HTTPS
	DNS             *bool         // make the domain lead to the node, by default when VirtualFleet manages it
	Scale           *ScaleRequest // only for a creation
	From            *[]string     // the only groups that may use it, everybody when empty
	Allow           *[]string     // the same, for addresses and networks
	Password        *string       // the one that visitors must give, none when empty
	Visits          *bool         // count the visitors
	Uncounted       *[]string     // the addresses and networks that are not
	Relays          *[]string     // those believed about the address of the visitors
	Maintenance     *bool         // show a page instead of the site
	Message         *string       // what this page says, the usual words when empty
	VisitorLimit    *int          // requests in a minute from one address, 0 for no limit

	shared *string // the domain whose certificate it uses, with others
	hash   *string // of the password of the previews
}

// draft is a request with everything it needs to be carried out.
type draft struct {
	store.Entrypoint
	target Instance
	keys   *traffic.KeyPair
}

// apply puts a request on what exists, or on nothing.
func (s *Service) apply(e store.Entrypoint, req EntrypointRequest, v view) (draft, error) {
	out := draft{Entrypoint: e, keys: req.Keys}
	target := ""
	if req.Target == nil {
		i := slices.IndexFunc(v.instances, func(i Instance) bool { return i.ID == e.TargetID && i.ID != "" })
		if i < 0 {
			return out, invalid("the target is missing: give the name of a container or of a VM")
		}
		target = v.instances[i].Name
	} else {
		target = *req.Target
	}
	var err error
	if out.target, err = v.target(target); err != nil {
		return out, err
	}
	if out.TargetID != out.target.ID {
		out.TargetID, out.Spec.Paused = out.target.ID, nil
	}

	spec := &out.Spec
	set(&spec.Protocol, req.Protocol)
	set(&spec.Address, req.Address)
	set(&spec.Host, req.Host)
	set(&spec.Port, req.Port)
	set(&spec.TargetPort, req.TargetPort)
	set(&spec.Rules.Algorithm, req.Algorithm)
	set(&spec.Rules.OriginWeight, req.OriginWeight)
	set(&spec.Rules.ReplicaWeight, req.ReplicaWeight)
	set(&spec.Rules.MaxActive, req.MaxActive)
	set(&spec.Rules.Over, req.Over)
	set(&spec.Rules.Queue, req.Queue)
	set(&spec.Rules.Check, req.Check)
	set(&spec.AutoCertificate, req.AutoCertificate)
	set(&spec.Shared, req.shared)
	set(&spec.Password, req.hash)
	if req.Password != nil {
		if spec.Password, err = visitorsPassword(*req.Password); err != nil {
			return out, err
		}
	}
	if req.Allow != nil {
		if spec.Allow, err = allowed(*req.Allow); err != nil {
			return out, err
		}
	}
	set(&spec.Visits, req.Visits)
	if req.Uncounted != nil {
		if spec.Uncounted, err = uncounted(*req.Uncounted); err != nil {
			return out, err
		}
	}
	if req.Relays != nil {
		if spec.Relays, err = trusted(*req.Relays); err != nil {
			return out, err
		}
	}
	set(&spec.Maintenance, req.Maintenance)
	set(&spec.Message, req.Message)
	set(&spec.VisitorLimit, req.VisitorLimit)
	if req.From != nil {
		spec.From = slices.Compact(slices.Sorted(slices.Values(*req.From)))
	}
	if (e.Spec.Protocol == traffic.UDP) != (spec.Protocol == traffic.UDP) && req.Check == nil {
		spec.Rules.Check.Kind = "" // the usual one of the new protocol
	}
	secured := e.Spec.Protocol != traffic.HTTPS && spec.Protocol == traffic.HTTPS
	if req.Keys != nil {
		spec.AutoCertificate = false
	} else if req.Protocol != nil && spec.Protocol == traffic.HTTPS && req.AutoCertificate == nil {
		spec.AutoCertificate = true
	} else if req.Protocol != nil && spec.Protocol != traffic.HTTPS && req.AutoCertificate == nil {
		spec.AutoCertificate = false // it has nothing to certify any more
	}
	if err := normalizeEntrypoint(spec, out.target, req.TargetPort, s.router.webPort); err != nil {
		return out, err
	}
	if spec.Protocol == traffic.UDP && out.target.Parent != "" {
		return out, invalid("%q runs inside %q, which the node only reaches in TCP: publish its port in %q, then give this VM as the target", out.target.Name, out.target.Within, out.target.Within)
	}
	if parent, _ := strings.CutPrefix(spec.Host, firstLabel(spec.Host)+"."); !spec.AutoCertificate || parent != spec.Shared {
		spec.Shared = ""
	}
	if spec.Password != "" && spec.Protocol != traffic.HTTPS {
		return out, invalid("%q asks for a password, that only HTTPS keeps secret: use HTTPS, or remove the password too", out.Name)
	}
	if !spec.Protocol.Web() && len(spec.Relays) > 0 {
		if req.Relays != nil {
			return out, invalid("only HTTP says for whom a relay speaks: a %s entrypoint has none", strings.ToUpper(string(spec.Protocol)))
		}
		spec.Relays = nil
	}
	if err := normalizeWelcome(spec, req); err != nil {
		return out, err
	}
	switch {
	case req.Redirect != nil && *req.Redirect && spec.Protocol != traffic.HTTPS:
		return out, invalid("only an HTTPS entrypoint can have a redirect from HTTP")
	case req.Redirect != nil:
		spec.Redirect = *req.Redirect
	case spec.Protocol != traffic.HTTPS:
		spec.Redirect = false
	case secured:
		spec.Redirect = spec.Port == 443
	}
	if spec.Redirect && spec.Port == s.router.webPort {
		return out, invalid("port %d cannot both serve HTTPS and redirect to it: use another port, or no redirect", spec.Port)
	}
	if out.keys != nil {
		if err := certs.Covers(*out.keys, spec.Host); err != nil {
			return out, invalid("%s", err)
		}
	}
	return out, nil
}

// normalizeWelcome checks what only a site has: a page of maintenance, and a limit for
// each visitor.
func normalizeWelcome(s *store.EntrypointSpec, req EntrypointRequest) error {
	s.Message = strings.TrimSpace(strings.ReplaceAll(s.Message, "\r\n", "\n"))
	strange := func(r rune) bool { return unicode.IsControl(r) && r != '\n' }
	switch {
	case !s.Protocol.Web() && (req.Maintenance != nil && *req.Maintenance || req.VisitorLimit != nil && *req.VisitorLimit != 0):
		return invalid("only a site, in HTTP or HTTPS, can have a maintenance page or a limit for each visitor")
	case !s.Protocol.Web():
		s.Maintenance, s.Message, s.VisitorLimit = false, "", 0
	case utf8.RuneCountInString(s.Message) > maxWords || strings.ContainsFunc(s.Message, strange):
		return invalid("the message of the maintenance page is a plain text of %d characters at most", maxWords)
	case s.VisitorLimit != 0 && (s.VisitorLimit < minVisitorLimit || s.VisitorLimit > maxVisitorLimit):
		return invalid("the limit for each visitor must be between %d and %d requests a minute, or 0 for none: a single page often takes dozens", minVisitorLimit, maxVisitorLimit)
	}
	return nil
}

func firstLabel(host string) string {
	first, _, _ := strings.Cut(host, ".")
	return first
}

// target finds an instance that can be behind an entrypoint.
func (v view) target(name string) (Instance, error) {
	i, err := v.find(name, "")
	switch {
	case err != nil:
		return i, err
	case i.Ownership != Managed:
		return i, instance.Errorf(instance.CodeReadOnly, "%q was not created by VirtualFleet: an entrypoint only leads to a managed instance", name)
	case i.Parent != "" && !v.crosses(i):
		return i, invalid("%q runs inside the container %q: publish its port there, since an entrypoint only leads to an instance of the node, or to one inside a VM", name, i.Within)
	case i.record.OriginID != "":
		return i, invalid("%q is a replica: give its origin instead", name)
	case i.Kind == instance.Container && i.record.Spec.Network == noNetwork:
		return i, invalid("%q has no network", name)
	}
	return i, nil
}

// crosses says whether the node reaches what runs in the parent of an instance.
func (v view) crosses(i Instance) bool {
	return slices.ContainsFunc(v.instances, func(p Instance) bool { return p.ID == i.Parent && p.Kind == instance.VM })
}

func normalizeEntrypoint(s *store.EntrypointSpec, target Instance, port *uint16, webPort uint16) error {
	switch s.Protocol {
	case traffic.HTTPS, traffic.HTTP:
	case traffic.TCP, traffic.UDP:
		if s.Host != "" {
			return invalid("a %s entrypoint cannot be sorted by domain", strings.ToUpper(string(s.Protocol)))
		}
	default:
		return invalid("unknown protocol %q: use http, https, tcp or udp", s.Protocol)
	}
	if s.Protocol != traffic.HTTPS && s.AutoCertificate {
		return invalid("a certificate only applies to HTTPS")
	}
	if s.Address != "" {
		address, err := netip.ParseAddr(s.Address)
		if err != nil {
			return invalid("invalid address %q: use an IP address of the node", s.Address)
		}
		if s.Address = address.String(); address.IsUnspecified() {
			s.Address = ""
		}
	}
	if s.Port == 0 {
		switch s.Protocol {
		case traffic.HTTPS:
			s.Port = 443
		case traffic.HTTP:
			s.Port = webPort
		default:
			return invalid("the port to listen on is missing")
		}
	}
	if err := normalizeHost(s); err != nil {
		return err
	}
	if s.TargetPort == 0 || port != nil && *port == 0 {
		found, err := portOf(target, s.Protocol.Network())
		if err != nil {
			return err
		}
		s.TargetPort = found
	}
	return normalizeTrafficRules(&s.Rules, s.Protocol)
}

func normalizeHost(s *store.EntrypointSpec) error {
	s.Host = strings.ToLower(strings.TrimSuffix(s.Host, "."))
	if s.Host == "" {
		if s.AutoCertificate {
			return invalid("an automatic certificate needs a domain, such as host=shop.example.org")
		}
		return nil
	}
	_, notIP := netip.ParseAddr(s.Host)
	if len(s.Host) > maxHost || !hostPattern.MatchString(s.Host) || notIP == nil {
		return invalid("invalid domain %q: use a full name such as shop.example.org, in its xn-- form if it has accents", s.Host)
	}
	if s.AutoCertificate && !strings.Contains(s.Host, ".") {
		return invalid("no public authority certifies %q: use a full domain, or your own certificate", s.Host)
	}
	return nil
}

// portOf guesses the port of an instance, when it has only one.
func portOf(target Instance, network string) (uint16, error) {
	found := map[uint16]bool{}
	for _, p := range target.Ports {
		if p.Protocol == network {
			found[p.Container] = true
		}
	}
	if len(found) == 1 {
		for port := range found {
			return port, nil
		}
	}
	return 0, invalid("give the port of the %s, such as target=%s:80", describeKind(target.Kind), target.Name)
}

func normalizeTrafficRules(r *traffic.Rules, protocol traffic.Protocol) error {
	usual, check := traffic.LeastConn, traffic.CheckTCP
	if protocol == traffic.UDP {
		// Who comes back from another port, after a cut, must find the same instance.
		usual, check = traffic.Sticky, traffic.CheckUDP
	}
	fill(&r.Algorithm, usual)
	fill(&r.OriginWeight, defaultOriginWeight)
	fill(&r.ReplicaWeight, defaultReplicaWeight)
	fill(&r.Over, traffic.Queue)
	fill(&r.Queue, defaultQueue)
	fill(&r.Check.Kind, check)
	fill(&r.Check.Every, defaultEvery)
	switch {
	case !slices.Contains([]traffic.Algorithm{traffic.LeastConn, traffic.RoundRobin, traffic.Weighted, traffic.Sticky}, r.Algorithm):
		return invalid("unknown algorithm %q: use least-conn, round-robin, weighted or sticky", r.Algorithm)
	case min(r.OriginWeight, r.ReplicaWeight) < 1 || max(r.OriginWeight, r.ReplicaWeight) > maxWeight:
		return invalid("a weight must be between 1 and %d", maxWeight)
	case r.MaxActive < 0 || r.MaxActive > maxActive:
		return invalid("the limit of each instance must be between 1 and %d, or 0 for none", maxActive)
	case r.Over != traffic.Queue && r.Over != traffic.Reject:
		return invalid("unknown value %q for what is over the limit: use queue or reject", r.Over)
	case r.Queue < 1 || r.Queue > maxActive:
		return invalid("the queue must hold between 1 and %d requests", maxActive)
	case r.Check.Every < time.Second || r.Check.Every > maxEvery:
		return invalid("a health check must run between every second and every hour")
	}
	switch r.Check.Kind {
	case traffic.CheckTCP: // also in UDP: a DNS server listens to both, for instance
		r.Check.Path = ""
	case traffic.CheckUDP:
		if protocol != traffic.UDP {
			return invalid("only a UDP entrypoint can check a port in UDP")
		}
		r.Check.Path = ""
	case traffic.CheckHTTP:
		if !protocol.Web() {
			return invalid("a %s entrypoint can only check a port, not a page", strings.ToUpper(string(protocol)))
		}
		fill(&r.Check.Path, "/")
		if !path.IsAbs(r.Check.Path) || strings.ContainsAny(r.Check.Path, " \t\r\n#") {
			return invalid("invalid page %q for the health check: use a path such as /health", r.Check.Path)
		}
	default:
		return invalid("unknown health check %q: use http, tcp or udp", r.Check.Kind)
	}
	return nil
}

func fill[T comparable](field *T, value T) {
	var zero T
	if *field == zero {
		*field = value
	}
}

// conflict finds the entrypoint that keeps another from listening.
func conflict(e store.Entrypoint, others []store.Entrypoint) error {
	for _, o := range others {
		if o.ID == e.ID || o.Spec.Protocol.Network() != e.Spec.Protocol.Network() || o.Spec.Port != e.Spec.Port ||
			o.Spec.Address != e.Spec.Address && o.Spec.Address != "" && e.Spec.Address != "" {
			continue
		}
		shared := o.Spec.Address == e.Spec.Address && o.Spec.Protocol == e.Spec.Protocol && e.Spec.Protocol.Web()
		if shared && o.Spec.Host != e.Spec.Host {
			continue
		}
		code, message := instance.CodePortInUse, fmt.Sprintf("port %d is already used by %s", e.Spec.Port, listenerCalled(o))
		if o.Spec.Protocol != e.Spec.Protocol && o.Spec.Protocol.Web() && e.Spec.Protocol.Web() {
			message += fmt.Sprintf(", in %s: a port is shared by domains in one protocol only", o.Spec.Protocol)
		}
		if shared {
			code = instance.CodeDomainInUse
			message = fmt.Sprintf("%s already leads to %s", e.Spec.Host, listenerCalled(o))
			if e.Spec.Host == "" {
				message = fmt.Sprintf("the entrypoint %q already gets every domain of port %d: give a domain", o.Name, e.Spec.Port)
			}
		}
		err := instance.Errorf(code, "%s", message)
		err.Details = map[string]string{"entrypoint": o.Name, "port": strconv.Itoa(int(e.Spec.Port))}
		return err
	}
	return nil
}

// checkPort makes sure that no other program has the port.
func (s *Service) checkPort(ctx context.Context, spec store.EntrypointSpec, v view) error {
	if err := v.checkOtherVMs("", spec); err != nil {
		return err
	}
	use := s.agent.PortUse(ctx, spec.Protocol.Network(), spec.Address, spec.Port, true)
	if use.Free {
		return nil
	}
	holder := v.publisher(spec.Protocol.Network(), spec.Port)
	if holder == "" {
		holder = use.Holder
	}
	var err *instance.Error
	switch {
	case use.Denied:
		err = instance.Errorf(instance.CodePortInUse, "VirtualFleet is not allowed to listen on port %d: it needs the CAP_NET_BIND_SERVICE capability", spec.Port)
	case holder != "":
		err = instance.Errorf(instance.CodePortInUse, "port %d is already used by %s", spec.Port, holder)
	default:
		err = instance.Errorf(instance.CodePortInUse, "port %d is already used by another program", spec.Port)
	}
	err.Details = map[string]string{"holder": holder, "port": strconv.Itoa(int(spec.Port))}
	if use.Denied {
		err.Details["denied"] = "true"
	}
	return err
}

// checkRedirect says whether the visitors in HTTP could be sent to an entrypoint.
func (s *Service) checkRedirect(ctx context.Context, e store.Entrypoint, all []store.Entrypoint, v view) (reason string, details map[string]string) {
	port := s.router.webPort
	details = map[string]string{"port": strconv.Itoa(int(port))}
	e.Spec.Protocol, e.Spec.Port = traffic.HTTP, port
	var problem *instance.Error
	switch err := conflict(e, slices.DeleteFunc(slices.Clone(all), func(o store.Entrypoint) bool { return o.ID == e.ID })); {
	case instance.CodeOf(err) == instance.CodeDomainInUse && errors.As(err, &problem):
		details["holder"] = problem.Details["entrypoint"]
		return "redirect_answered", details
	case errors.As(err, &problem):
		details["holder"] = problem.Details["entrypoint"]
		return "redirect_taken", details
	}
	if errors.As(s.checkPort(ctx, e.Spec, v), &problem) {
		if problem.Details["denied"] != "" {
			return "redirect_denied", details
		}
		details["holder"] = problem.Details["holder"]
		return "redirect_taken", details
	}
	return "redirect_ready", details
}

// publisher names the container that publishes a port of the node.
func (v view) publisher(network string, port uint16) string {
	for _, i := range v.instances {
		if i.Parent == "" && slices.ContainsFunc(i.Ports, func(p instance.Port) bool { return p.Host == port && p.Protocol == network }) {
			return i.Name
		}
	}
	return ""
}

// draftNew checks a creation. It changes nothing.
func (s *Service) draftNew(ctx context.Context, req EntrypointRequest) (draft, *scalePlan, error) {
	if err := checkName("name", req.Name); err != nil {
		return draft{}, nil, err
	}
	others, err := s.listeners(ctx)
	if err != nil {
		return draft{}, nil, err
	}
	if slices.ContainsFunc(others, func(o store.Entrypoint) bool { return o.Name == req.Name && o.ID != interfaceID }) {
		return draft{}, nil, entrypointTaken(req.Name)
	}
	v, err := s.look(ctx)
	if err != nil {
		return draft{}, nil, err
	}
	d, err := s.apply(store.Entrypoint{
		ID: uuid.NewV4().String(), Name: req.Name, CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}, req, v)
	if err != nil {
		return d, nil, err
	}
	if err := s.checkDraft(ctx, d, others, v, nil); err != nil {
		return d, nil, err
	}
	if err := s.chooseDNS(ctx, &d, store.EntrypointSpec{}, req.DNS); err != nil {
		return d, nil, err
	}
	if d.Spec.Protocol == traffic.HTTPS && !d.Spec.AutoCertificate && d.keys == nil {
		return d, nil, invalid("HTTPS needs a certificate: an automatic one, or yours")
	}
	if req.Scale == nil {
		return d, nil, nil
	}
	scale := *req.Scale
	scale.Name = d.target.Name
	plan, err := s.planScale(ctx, scale, v)
	return d, &plan, err
}

// checkReach refuses a VM that the node does not reach, on some networks. To
// publish the port would take the same.
func (s *Service) checkReach(ctx context.Context, d draft) error {
	if d.target.Kind != instance.VM || d.target.Parent != "" || d.target.actual == instance.Absent {
		return nil
	}
	before := d.target.record.Spec.Clone()
	before.Source, before.Image, before.Ports = instance.SourceNetwork, "", nil // what it was created from no longer matters
	after := before.Clone()
	after.Ports = []instance.Port{{Host: d.Spec.TargetPort, Container: d.Spec.TargetPort, Protocol: "tcp"}}
	return s.agent.Validate(ctx, instance.Managed{}, instance.VM, after, &before)
}

func entrypointTaken(name string) error {
	return instance.Errorf(instance.CodeNameTaken, "the name %q is already taken by an entrypoint", name)
}

func (s *Service) checkDraft(ctx context.Context, d draft, others []store.Entrypoint, v view, before *store.EntrypointSpec) error {
	if err := s.checkReach(ctx, d); err != nil {
		return err
	}
	for _, name := range d.Spec.From {
		if g, err := s.findGroup(ctx, name); err != nil {
			return err
		} else if !g.Config.Isolated {
			return invalid("the group %q is not isolated: nothing tells its instances from the others. Isolate it first", name)
		}
	}
	if d.keys != nil && d.Spec.Protocol != traffic.HTTPS {
		return invalid("a certificate only applies to HTTPS")
	}
	if err := conflict(d.Entrypoint, others); err != nil {
		return err
	}
	if before != nil && before.Address == d.Spec.Address && before.Port == d.Spec.Port {
		return nil
	}
	return s.checkPort(ctx, d.Spec, v)
}

// PlanEntrypoint says what CreateEntrypoint would do.
func (s *Service) PlanEntrypoint(ctx context.Context, req EntrypointRequest) (Plan, error) {
	d, scale, err := s.draftNew(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Actions: []string{fmt.Sprintf("listen on %s and lead to %s:%d", listening(d.Spec), d.target.Name, d.Spec.TargetPort)}}
	plan.Actions = append(plan.Actions, protecting(d.Spec)...)
	if d.Spec.Redirect {
		plan.Actions = append(plan.Actions, fmt.Sprintf("redirect port %d, in HTTP, to it", s.router.webPort))
	}
	if d.Spec.DNS {
		plan.Actions = append(plan.Actions, fmt.Sprintf("make %s lead to this node, with records at its DNS provider", d.Spec.Host))
	}
	if d.Spec.AutoCertificate {
		plan.Actions = append(plan.Actions, fmt.Sprintf("ask %s for a certificate for %s, and accept its terms", s.certifier.authorityName(), d.Spec.Host))
	}
	if scale != nil {
		plan.Actions = append(plan.Actions, scale.actions()...)
	}
	return plan, nil
}

func listening(s store.EntrypointSpec) string {
	host := s.Host
	if host == "" {
		host = s.Address
	}
	if host == "" {
		host = "*"
	}
	return fmt.Sprintf("%s://%s", s.Protocol, net.JoinHostPort(host, strconv.Itoa(int(s.Port))))
}

// CreateEntrypoint opens an entrypoint.
func (s *Service) CreateEntrypoint(ctx context.Context, req EntrypointRequest) (Entrypoint, error) {
	s.entrypointLock.Lock() // two entrypoints must not get the same port
	defer s.entrypointLock.Unlock()
	d, scale, err := s.draftNew(ctx, req)
	if err != nil {
		return Entrypoint{}, err
	}
	if err := s.store.CreateEntrypoint(ctx, d.Entrypoint, d.keys); errors.Is(err, store.ErrNameTaken) {
		return Entrypoint{}, entrypointTaken(req.Name)
	} else if errors.Is(err, store.ErrBusy) {
		return Entrypoint{}, targetBusy(d.Entrypoint)
	} else if err != nil {
		return Entrypoint{}, err
	}
	if scale != nil {
		if _, err := s.carryOut(ctx, *scale); err != nil {
			return Entrypoint{}, errors.Join(err, s.store.DeleteEntrypoint(ctx, d.ID))
		}
	}
	return s.entrypointChanged(ctx, d.Name, "created")
}

func targetBusy(e store.Entrypoint) error {
	return instance.Errorf(instance.CodeBusy, "the target of %q is being adopted: wait for the end", e.Name)
}

// entrypointChanged applies a change at once and returns the result.
func (s *Service) entrypointChanged(ctx context.Context, name, action string) (Entrypoint, error) {
	s.router.sync(ctx)
	s.registrar.wake()
	s.certifier.wake()
	s.scout.wake()
	signal(s.counter.places)
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: EntrypointEvent, Action: action, Entrypoint: name})
	return s.Entrypoint(ctx, name)
}

func (s *Service) findEntrypoint(ctx context.Context, name string) (store.Entrypoint, []store.Entrypoint, error) {
	all, err := s.listeners(ctx)
	if err != nil {
		return store.Entrypoint{}, nil, err
	}
	i := slices.IndexFunc(all, func(e store.Entrypoint) bool { return e.Name == name && e.ID != interfaceID })
	if i < 0 {
		return store.Entrypoint{}, nil, instance.Errorf(instance.CodeNotFound, "no entrypoint is named %q", name)
	}
	return all[i], all, nil
}

func (s *Service) draftChange(ctx context.Context, req EntrypointRequest) (draft, store.Entrypoint, error) {
	before, all, err := s.findEntrypoint(ctx, req.Name)
	if err != nil {
		return draft{}, before, err
	}
	if req.Password != nil {
		if ours, err := s.openedPreviews(ctx, []store.Entrypoint{before}); err != nil {
			return draft{}, before, err
		} else if ours[before.ID] {
			return draft{}, before, invalid("%q is a preview: its password is the one of all the previews of the project, change it there", req.Name)
		}
	}
	v, err := s.look(ctx)
	if err != nil {
		return draft{}, before, err
	}
	d, err := s.apply(before, req, v)
	if err != nil {
		return d, before, err
	}
	if err := s.checkDraft(ctx, d, all, v, &before.Spec); err != nil {
		return d, before, err
	}
	if err := s.chooseDNS(ctx, &d, before.Spec, req.DNS); err != nil {
		return d, before, err
	}
	if d.Spec.Protocol == traffic.HTTPS && !d.Spec.AutoCertificate && d.keys == nil {
		pairs, err := s.store.Certificates(ctx)
		if err != nil {
			return d, before, err
		}
		pair, ok := pairs[d.ID]
		if !ok || before.Spec.AutoCertificate {
			return d, before, invalid("HTTPS needs a certificate: an automatic one, or yours")
		}
		if err := certs.Covers(pair, d.Spec.Host); err != nil {
			return d, before, invalid("%s", err)
		}
	}
	return d, before, nil
}

// PlanChangeEntrypoint says what ChangeEntrypoint would do.
func (s *Service) PlanChangeEntrypoint(ctx context.Context, req EntrypointRequest) (Plan, error) {
	d, _, err := s.draftChange(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	actions := []string{fmt.Sprintf("listen on %s and lead to %s:%d with the new rules", listening(d.Spec), d.target.Name, d.Spec.TargetPort)}
	return Plan{Actions: append(actions, protecting(d.Spec)...)}, nil
}

// ChangeEntrypoint changes some of an entrypoint. The requests in progress go on.
func (s *Service) ChangeEntrypoint(ctx context.Context, req EntrypointRequest) (Entrypoint, error) {
	s.entrypointLock.Lock()
	defer s.entrypointLock.Unlock()
	d, before, err := s.draftChange(ctx, req)
	if err != nil {
		return Entrypoint{}, err
	}
	stale := before.Spec.AutoCertificate != d.Spec.AutoCertificate || d.Spec.AutoCertificate && before.Spec.Host != d.Spec.Host ||
		d.Spec.Protocol != traffic.HTTPS
	if stale || d.keys != nil {
		if d.Spec.Former = ""; d.keys == nil && d.Spec.AutoCertificate {
			if d.keys, err = s.usable(ctx, d.Entrypoint); err != nil {
				return Entrypoint{}, err
			}
			if d.keys != nil {
				d.Spec.Former = fingerprint(*d.keys)
			}
		}
		stale = true
	}
	if err := s.store.UpdateEntrypoint(ctx, d.Entrypoint); errors.Is(err, store.ErrBusy) {
		return Entrypoint{}, targetBusy(d.Entrypoint)
	} else if err != nil {
		return Entrypoint{}, err
	}
	if stale {
		if err := s.store.SetCertificate(ctx, d.ID, d.keys); err != nil {
			return Entrypoint{}, err
		}
		s.certifier.forget(d.ID)
	}
	return s.entrypointChanged(ctx, d.Name, "changed")
}

// usable returns the certificate that an entrypoint already has, if visitors can go
// on with it while an automatic one is on its way.
func (s *Service) usable(ctx context.Context, e store.Entrypoint) (*traffic.KeyPair, error) {
	pairs, err := s.store.Certificates(ctx)
	if err != nil {
		return nil, err
	}
	if pair, ok := pairs[e.ID]; ok && certs.Covers(pair, e.Spec.Host) == nil {
		return &pair, nil
	}
	return nil, nil
}

// PlanDeleteEntrypoint says what DeleteEntrypoint would do.
func (s *Service) PlanDeleteEntrypoint(ctx context.Context, name string) (Plan, error) {
	e, _, err := s.findEntrypoint(ctx, name)
	return Plan{Actions: []string{closing(e)}}, err
}

func closing(e store.Entrypoint) string {
	out := fmt.Sprintf("delete the entrypoint %s, which stops listening on %s", e.Name, listening(e.Spec))
	if e.Spec.Protocol == traffic.HTTPS {
		out += ", and its certificate"
	}
	if e.Spec.DNS {
		out += ", and its subdomain unless something else needs it"
	}
	if e.Spec.Visits {
		out += ", and the visits that it counted"
	}
	return out
}

// DeleteEntrypoint closes an entrypoint. The instances stay.
func (s *Service) DeleteEntrypoint(ctx context.Context, name string) error {
	s.entrypointLock.Lock()
	defer s.entrypointLock.Unlock()
	e, _, err := s.findEntrypoint(ctx, name)
	if err != nil {
		return err
	}
	if err := s.store.DeleteEntrypoint(ctx, e.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.certifier.forget(e.ID)
	s.router.sync(ctx)
	if err := s.counter.forget(ctx, e.ID); err != nil { // the next cleaning does it
		s.counter.log.Warn("cannot erase the visits of an entrypoint yet", "entrypoint", name, "error", err)
	}
	s.registrar.wake()
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: EntrypointEvent, Action: "deleted", Entrypoint: name})
	return nil
}

// PauseInstance takes an instance out of an entrypoint, once it has finished
// what it is doing, or puts it back.
func (s *Service) PauseInstance(ctx context.Context, entrypoint, name string, paused bool) (Entrypoint, error) {
	s.entrypointLock.Lock()
	defer s.entrypointLock.Unlock()
	e, err := s.Entrypoint(ctx, entrypoint)
	if err != nil {
		return e, err
	}
	at := slices.IndexFunc(e.Instances, func(i EntrypointInstance) bool { return i.Name == name })
	if at < 0 {
		return e, instance.Errorf(instance.CodeNotFound, "%q is not behind the entrypoint %q", name, entrypoint)
	}
	if paused == e.Instances[at].Paused {
		return e, nil
	}
	record, err := s.store.InstanceByName(ctx, name)
	if err != nil {
		return e, err
	}
	if paused {
		if !slices.ContainsFunc(e.Instances, func(i EntrypointInstance) bool { return i.Name != name && i.Role == Receiving }) {
			return e, invalid("%q is the only instance that receives traffic: nobody would answer", name)
		}
		e.Spec.Paused = append(e.Spec.Paused, record.ID)
	} else {
		e.Spec.Paused = slices.DeleteFunc(e.Spec.Paused, func(id string) bool { return id == record.ID })
	}
	if err := s.store.UpdateEntrypoint(ctx, e.Entrypoint); err != nil {
		return e, err
	}
	return s.entrypointChanged(ctx, entrypoint, "changed")
}

// Entrypoint describes one entrypoint.
func (s *Service) Entrypoint(ctx context.Context, name string) (Entrypoint, error) {
	e, _, err := s.findEntrypoint(ctx, name)
	if err != nil {
		return Entrypoint{}, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return Entrypoint{}, err
	}
	list, err := s.describeEntrypoints(ctx, v, []store.Entrypoint{e})
	if err != nil {
		return Entrypoint{}, err
	}
	return list[0], nil
}

// Entrypoints lists the entrypoints of the node.
func (s *Service) Entrypoints(ctx context.Context) (EntrypointList, error) {
	all, err := s.store.Entrypoints(ctx)
	if err != nil {
		return EntrypointList{}, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return EntrypointList{}, err
	}
	out := EntrypointList{Warnings: v.down}
	out.Authority = s.certifier.authorityName()
	used, err := s.listeners(ctx)
	if err != nil {
		return out, err
	}
	out.Taken = s.router.takenWebPorts(ctx, v, used)
	out.Items, err = s.describeEntrypoints(ctx, v, all)
	return out, err
}

func (s *Service) describeEntrypoints(ctx context.Context, v view, list []store.Entrypoint) ([]Entrypoint, error) {
	pairs, err := s.store.Certificates(ctx)
	if err != nil {
		return nil, err
	}
	subdomains, err := s.Subdomains(ctx)
	if err != nil {
		return nil, err
	}
	previews, err := s.openedPreviews(ctx, list)
	if err != nil {
		return nil, err
	}
	now := s.router.measure(ctx)
	out := make([]Entrypoint, 0, len(list))
	for _, e := range list {
		item := Entrypoint{Entrypoint: e, State: Serving, Preview: previews[e.ID]}
		m := now[e.ID]
		item.Traffic, item.Problem = m.Traffic, m.problem
		if e.Spec.Redirect {
			item.RedirectProblem = m.redirect
		}
		if e.Spec.DNS {
			if at := slices.IndexFunc(subdomains, func(d Subdomain) bool { return d.Host == e.Spec.Host }); at >= 0 {
				item.Subdomain = &subdomains[at]
			}
		}
		up := false
		for _, i := range v.group(e.TargetID) {
			b := EntrypointInstance{Name: i.Name, Replica: i.record.OriginID != "", Paused: slices.Contains(e.Spec.Paused, i.ID)}
			if !b.Replica {
				item.Target = i.Name
			}
			b.Role, b.Failure, b.Traffic = m.role(i, b.Paused)
			up = up || b.Role == Receiving
			item.Instances = append(item.Instances, b)
		}
		switch {
		case item.Problem != "":
			item.State = Closed
		case e.Spec.Maintenance:
			item.State = InMaintenance
		case !up:
			item.State = Unavailable
		}
		item.Reach = s.scout.reach(e, m)
		if e.Spec.Protocol == traffic.HTTPS {
			var pair *traffic.KeyPair
			if p, ok := pairs[e.ID]; ok {
				pair = &p
			}
			item.Certificate = s.certifier.describe(e, pair)
		}
		out = append(out, item)
	}
	return out, nil
}

// group returns an origin, then its replicas in order.
func (v view) group(originID string) []Instance {
	var out []Instance
	for _, i := range v.instances {
		if i.record != nil && (i.ID == originID || i.record.OriginID == originID) {
			out = append(out, i)
		}
	}
	slices.SortFunc(out, func(a, b Instance) int {
		return replicaNumber(a.Name, a.record.OriginID) - replicaNumber(b.Name, b.record.OriginID)
	})
	return out
}

// replicaNumber returns -1 for an origin.
func replicaNumber(name, originID string) int {
	if originID == "" {
		return -1
	}
	n, err := strconv.Atoi(name[strings.LastIndexByte(name, '-')+1:])
	if err != nil {
		return 0
	}
	return n
}

// role says what an entrypoint does with an instance.
func (m measured) role(i Instance, paused bool) (InstanceRole, string, Traffic) {
	b, known := m.backends[i.ID]
	switch {
	case i.State == instance.Creating:
		return Starting, "", b.Traffic
	case known && (b.Draining || paused && b.Active > 0):
		return Draining, "", b.Traffic
	case paused:
		return Paused, "", b.Traffic
	case !known, i.actual != instance.Running && i.actual != instance.Unknown:
		return Down, "", b.Traffic
	case b.Health == traffic.Ready:
		return Receiving, "", b.Traffic
	case b.Health == traffic.Checking:
		return Starting, b.Failure, b.Traffic
	default:
		return Failing, b.Failure, b.Traffic
	}
}

// CheckResult says whether a part of an entrypoint would work.
type CheckResult struct {
	Subject string // port, domain, target or state
	Status  string // ok, warning or failed
	Reason  string // a stable word that says why
	Details map[string]string
}

// CheckEntrypoint tries what an entrypoint would need, without changing
// anything. The name is the one of an entrypoint to change, or empty.
func (s *Service) CheckEntrypoint(ctx context.Context, req EntrypointRequest) ([]CheckResult, error) {
	all, err := s.listeners(ctx)
	if err != nil {
		return nil, err
	}
	v, err := s.look(ctx)
	if err != nil {
		return nil, err
	}
	before := store.Entrypoint{ID: "new"}
	if req.Name != "" {
		if before, _, err = s.findEntrypoint(ctx, req.Name); err != nil {
			return nil, err
		}
	}
	d, err := s.apply(before, req, v)
	if err != nil {
		return nil, err
	}
	var out []CheckResult
	add := func(subject, status, reason string, details map[string]string) {
		out = append(out, CheckResult{subject, status, reason, details})
	}
	port := map[string]string{"port": strconv.Itoa(int(d.Spec.Port))}
	var problem *instance.Error
	taken := conflict(d.Entrypoint, all)
	switch {
	case errors.As(taken, &problem) && problem.Code == instance.CodePortInUse:
		add("port", "failed", "port_taken", map[string]string{"port": port["port"], "holder": problem.Details["entrypoint"]})
	case errors.As(s.checkPort(ctx, d.Spec, v), &problem):
		reason := "port_taken"
		if problem.Details["denied"] != "" {
			reason = "port_denied"
		}
		add("port", "failed", reason, problem.Details)
	case d.Spec.Protocol.Web() && slices.ContainsFunc(all, func(e store.Entrypoint) bool {
		return e.Spec.Port == d.Spec.Port && e.Spec.Protocol.Web() && e.ID != d.ID
	}):
		add("port", "ok", "port_shared", port)
	default:
		add("port", "ok", "port_free", port)
	}
	if d.Spec.Redirect {
		reason, details := s.checkRedirect(ctx, d.Entrypoint, all, v)
		status := "ok"
		if reason != "redirect_ready" {
			status = "warning" // the entrypoint works without it
		}
		add("redirect", status, reason, details)
	}
	if err := s.chooseDNS(ctx, &d, before.Spec, req.DNS); err != nil && instance.CodeOf(err) != instance.CodeDomainInUse {
		return nil, err // else, what follows says where the domain leads
	}
	if host := d.Spec.Host; host != "" {
		details := map[string]string{"host": host}
		to := s.agent.Resolve(ctx, host)
		switch {
		case instance.CodeOf(taken) == instance.CodeDomainInUse:
			details["holder"] = problem.Details["entrypoint"]
			add("domain", "failed", "domain_taken", details)
		case d.Spec.DNS:
			add("domain", "ok", "domain_managed", details)
		case to.Here:
			add("domain", "ok", "domain_here", details)
		case len(to.Addresses) == 0:
			add("domain", "warning", "domain_unknown", details)
		default: // a router may forward the port to this node
			details["addresses"] = strings.Join(to.Addresses, ", ")
			add("domain", "warning", "domain_elsewhere", details)
		}
	}
	details := map[string]string{"target": d.target.Name, "port": strconv.Itoa(int(d.Spec.TargetPort)), "path": d.Spec.Rules.Check.Path}
	if address := addressOf(d.target); d.target.actual != instance.Running || address == "" {
		add("target", "warning", "target_stopped", details)
	} else {
		at := net.JoinHostPort(address, details["port"])
		in, err := s.within(ctx, d.target.Parent)
		if err != nil {
			return nil, err
		}
		first, answers := traffic.CheckTCP, "target_answers"
		if d.Spec.Protocol == traffic.UDP {
			first, answers = traffic.CheckUDP, "target_listens"
		}
		failure := s.agent.Probe(ctx, traffic.Check{Kind: first}, in, at, "")
		if failure == "" && first != traffic.CheckTCP && d.Spec.Rules.Check.Kind == traffic.CheckTCP {
			failure = s.agent.Probe(ctx, d.Spec.Rules.Check, in, at, "")
		}
		if failure == "" && d.Spec.Rules.Check.Kind == traffic.CheckHTTP {
			if failure = s.agent.Probe(ctx, d.Spec.Rules.Check, in, at, d.Spec.Host); failure != "" {
				details["failure"] = failure
				add("target", "failed", "target_unhealthy", details)
			}
		} else if failure != "" {
			details["failure"] = failure
			add("target", "failed", "target_silent", details)
		}
		if failure == "" {
			add("target", "ok", answers, details)
		}
	}
	if d.target.Kind == instance.VM {
		if err := s.checkReach(ctx, d); err != nil {
			return nil, err
		}
		return out, nil // it has no replicas to share its data with
	}
	if kept := s.localState(ctx, d.target); len(kept) > 0 {
		state := maps.Clone(details)
		state["volumes"] = strings.Join(kept, ", ")
		add("state", "warning", "local_state", state)
	}
	return out, nil
}

// addressOf returns where the node reaches a container.
func addressOf(i Instance) string {
	if i.record != nil && i.record.Spec.Network == hostNetwork {
		return "127.0.0.1"
	}
	if len(i.Addresses) == 0 {
		return ""
	}
	return i.Addresses[0]
}
