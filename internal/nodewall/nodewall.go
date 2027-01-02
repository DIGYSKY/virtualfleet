// Package nodewall manages the firewall of the node itself, whatever program applies it
// (ADR-0070). Only its helper runs as root. Each change is a trial first: it is undone
// unless someone confirms it through a new connection.
package nodewall

import (
	"cmp"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Where the helper and the server meet.
const (
	Socket   = "/run/virtualfleet-nodewall.sock"
	RunDir   = "/run/virtualfleet-nodewall"
	StateDir = "/var/lib/virtualfleet-nodewall"

	// Patience is how long a trial waits for someone to confirm it.
	Patience = 2 * time.Minute

	maxRules   = 500
	maxComment = 120
	maxPorts   = 15 // what iptables takes in one rule
)

// Action is what happens to what a rule matches.
type Action string

// The actions.
const (
	Allow  Action = "allow"
	Deny   Action = "deny"   // without an answer
	Reject Action = "reject" // with one
	Limit  Action = "limit"  // allow, unless an address comes back too often
)

// Passes says whether what the action applies to goes on.
func (a Action) Passes() bool { return a == Allow || a == Limit }

// Direction is where the traffic goes, seen from the node.
type Direction string

// The directions.
const (
	In      Direction = "in"
	Out     Direction = "out"
	Forward Direction = "forward" // through the node
)

// Family is a version of the Internet protocol, or both when it is empty.
type Family string

// The families.
const (
	Both Family = ""
	IPv4 Family = "ipv4"
	IPv6 Family = "ipv6"
)

// What a rule writes in the journal.
const (
	LogNew = "new" // the connections that begin
	LogAll = "all" // every packet
)

// Rule is a line of the firewall. What is empty matches everything.
type Rule struct {
	Action    Action    `json:"action"`
	Direction Direction `json:"direction"`
	Protocol  string    `json:"protocol,omitempty"`
	// Ports are those of the destination: 22, 8000:8010, or several with commas.
	Ports       string `json:"ports,omitempty"`
	SourcePorts string `json:"source_ports,omitempty"`
	From        string `json:"from,omitempty"` // an address or a network
	To          string `json:"to,omitempty"`
	Enter       string `json:"enter,omitempty"` // the interface it comes through
	Leave       string `json:"leave,omitempty"`
	Family      Family `json:"family,omitempty"`
	Comment     string `json:"comment,omitempty"`
	// Log is LogNew or LogAll to write what matches in the journal of the node.
	Log      string `json:"log,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	// App is the profile of UFW that the ports come from, such as OpenSSH.
	App string `json:"app,omitempty"`

	// Foreign is a rule of the driver that cannot be told with the other fields. It can
	// be moved or deleted, not changed.
	Foreign string `json:"foreign,omitempty"`
}

// Redirect sends what comes to a port of the node to another one.
type Redirect struct {
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	// To is a port of the node, or an address with a port.
	To       string `json:"to"`
	From     string `json:"from,omitempty"`
	Enter    string `json:"enter,omitempty"`
	Comment  string `json:"comment,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// Defaults is what happens to what no rule matches.
type Defaults struct {
	In      Action `json:"in"`
	Out     Action `json:"out"`
	Forward Action `json:"forward"`
	// Published is for the ports that containers publish, and that no rule names.
	Published Action `json:"published"`
}

// Config is all that a firewall applies.
type Config struct {
	Driver    string     `json:"driver"`
	Enabled   bool       `json:"enabled"`
	Defaults  Defaults   `json:"defaults"`
	Logging   string     `json:"logging"` // one of those of the driver
	Rules     []Rule     `json:"rules,omitempty"`
	Redirects []Redirect `json:"redirects,omitempty"`
}

// Capabilities is what a driver can do. Nothing else may be asked of it.
type Capabilities struct {
	Protocols []string `json:"protocols"`
	Logging   []string `json:"logging"` // what the whole firewall may log, from nothing
	Redirects bool     `json:"redirects"`
	LogAll    bool     `json:"log_all"`
}

// Driver is a program that can apply a firewall.
type Driver struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	// Package is what to install to have it.
	Package string `json:"package"`
	Capabilities
}

// Others holds rules that other programs made, and that VirtualFleet never changes.
type Others struct {
	// Owner is the program, when its names tell: docker, libvirt, fail2ban, virtualfleet.
	Owner string   `json:"owner,omitempty"`
	Table string   `json:"table"`
	Lines []string `json:"lines"`
}

// State is the firewall of the node.
type State struct {
	Config
	// Revision changes with the rules, whoever changed them.
	Revision string   `json:"revision"`
	Drivers  []Driver `json:"drivers"`
	// Managed says that VirtualFleet applied a change already.
	Managed bool     `json:"managed"`
	Others  []Others `json:"others,omitempty"`
	// Blocker is a firewall that no driver knows, and that must be stopped first.
	Blocker string `json:"blocker,omitempty"`
	Trial   *Trial `json:"trial,omitempty"`
}

// Phase is where a trial is.
type Phase string

// The phases.
const (
	Applying Phase = "applying"
	Waiting  Phase = "waiting" // for someone to confirm
	Undoing  Phase = "undoing"
	Undone   Phase = "undone"
	Broken   Phase = "broken" // it could not be undone
)

// Cause says why a trial was undone.
type Cause string

// The causes.
const (
	Expired  Cause = "expired"
	Canceled Cause = "canceled"
	Failed   Cause = "failed"
)

// Trial is a change that someone must confirm.
type Trial struct {
	ID       string    `json:"id"`
	Phase    Phase     `json:"phase"`
	Cause    Cause     `json:"cause,omitempty"`
	Reason   string    `json:"reason,omitempty"`
	Started  time.Time `json:"started"`
	Applied  time.Time `json:"applied,omitzero"` // what connects after that proves something
	Deadline time.Time `json:"deadline,omitzero"`
}

// Active says whether the trial still changes something.
func (t *Trial) Active() bool {
	return t != nil && (t.Phase == Applying || t.Phase == Waiting || t.Phase == Undoing)
}

var (
	interfaceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,14}$`)
	appName       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._+-]{0,63}$`)
	portList      = regexp.MustCompile(`^\d{1,5}(:\d{1,5})?(,\d{1,5}(:\d{1,5})?)*$`)
)

// Protocols with ports.
func ported(protocol string) bool { return protocol == "tcp" || protocol == "udp" }

// PortRange is a range of ports, its ends included.
type PortRange struct{ First, Last uint16 }

// ParsePorts reads 22, 8000:8010 or several with commas. Nothing means every port.
func ParsePorts(text string) ([]PortRange, error) {
	if text == "" {
		return nil, nil
	}
	wrong := fmt.Errorf("invalid ports %q: use such as 22, 80,443 or 8000:8010", text)
	if !portList.MatchString(text) {
		return nil, wrong
	}
	var out []PortRange
	count := 0
	for part := range strings.SplitSeq(text, ",") {
		first, last, ranged := strings.Cut(part, ":")
		count++
		if !ranged {
			last = first
		} else {
			count++ // iptables counts both ends
		}
		a, err := strconv.ParseUint(first, 10, 16)
		b, err2 := strconv.ParseUint(last, 10, 16)
		if err != nil || err2 != nil || a == 0 || b < a || ranged && a == b {
			return nil, wrong
		}
		out = append(out, PortRange{uint16(a), uint16(b)})
	}
	if count > maxPorts {
		return nil, fmt.Errorf("a rule takes at most %d ports, a range being two: make several rules", maxPorts)
	}
	return out, nil
}

// tidyPorts writes ports in order.
func tidyPorts(text string) (string, error) {
	list, err := ParsePorts(strings.NewReplacer(" ", "", "-", ":").Replace(text)) // as people write them
	if err != nil {
		return text, err
	}
	slices.SortFunc(list, func(a, b PortRange) int { return cmp.Or(cmp.Compare(a.First, b.First), cmp.Compare(a.Last, b.Last)) })
	words := make([]string, 0, len(list))
	for _, r := range slices.Compact(list) {
		words = append(words, r.String())
	}
	return strings.Join(words, ","), nil
}

func (r PortRange) String() string {
	if r.First == r.Last {
		return strconv.Itoa(int(r.First))
	}
	return fmt.Sprintf("%d:%d", r.First, r.Last)
}

func holds(list []PortRange, port uint16) bool {
	return len(list) == 0 || slices.ContainsFunc(list, func(r PortRange) bool { return r.First <= port && port <= r.Last })
}

// ParseNetwork reads an address or a network. Nothing means everybody.
func ParseNetwork(text string) (netip.Prefix, error) {
	if text == "" {
		return netip.Prefix{}, nil
	}
	p, err := netip.ParsePrefix(text)
	if a, err2 := netip.ParseAddr(text); err2 == nil && a.Zone() == "" {
		p, err = netip.PrefixFrom(a, a.BitLen()), nil
	}
	if err != nil || p.Addr().Is4In6() {
		return netip.Prefix{}, fmt.Errorf("invalid address %q: use such as 192.168.1.20, 192.168.1.0/24 or 2001:db8::/32", text)
	}
	return p.Masked(), nil
}

// tidyNetwork writes a network as the firewalls do.
func tidyNetwork(text string) (string, error) {
	p, err := ParseNetwork(text)
	switch {
	case err != nil || !p.IsValid():
		return "", err
	case p.IsSingleIP():
		return p.Addr().String(), nil
	}
	return p.String(), nil
}

func familyOf(p netip.Prefix) Family {
	switch {
	case !p.IsValid():
		return Both
	case p.Addr().Is4():
		return IPv4
	}
	return IPv6
}

func checkComment(text string) error {
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxComment || strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) || r == '\'' || r == '"' || r == '\\' }) {
		return fmt.Errorf("a comment has at most %d characters, without quotes or backslashes", maxComment)
	}
	return nil
}

// tidy checks a rule, and writes it in the only way that two equal rules share.
func (r Rule) tidy() (Rule, error) {
	if r.Foreign != "" {
		return Rule{Foreign: r.Foreign, Action: r.Action, Direction: r.Direction, Family: r.Family}, nil
	}
	r.Comment = strings.TrimSpace(r.Comment)
	if err := checkComment(r.Comment); err != nil {
		return r, err
	}
	if !slices.Contains([]Action{Allow, Deny, Reject, Limit}, r.Action) {
		return r, fmt.Errorf("unknown action %q: use allow, deny, reject or limit", r.Action)
	}
	if !slices.Contains([]Direction{In, Out, Forward}, r.Direction) {
		return r, fmt.Errorf("unknown direction %q: use in, out or forward", r.Direction)
	}
	if !slices.Contains([]Family{Both, IPv4, IPv6}, r.Family) {
		return r, fmt.Errorf("unknown family %q: use ipv4 or ipv6", r.Family)
	}
	for _, name := range []string{r.Enter, r.Leave} {
		if name != "" && !interfaceName.MatchString(name) {
			return r, fmt.Errorf("invalid interface %q", name)
		}
	}
	if r.Direction == In && r.Leave != "" || r.Direction == Out && r.Enter != "" {
		return r, errors.New("what comes in has no interface to leave by, and what goes out none to enter by")
	}
	if r.Log != "" && r.Log != LogNew && r.Log != LogAll {
		return r, fmt.Errorf("unknown log %q: use new or all", r.Log)
	}
	if r.App != "" && (!appName.MatchString(r.App) || r.Ports == "") {
		return r, fmt.Errorf("invalid application %q", r.App)
	}
	for _, text := range []*string{&r.Ports, &r.SourcePorts} {
		var err error
		if *text, err = tidyPorts(*text); err != nil {
			return r, err
		}
		ports, _ := ParsePorts(*text)
		if len(ports) > 0 && r.Protocol != "" && !ported(r.Protocol) {
			return r, fmt.Errorf("%s has no ports", r.Protocol)
		}
		if r.Protocol == "" && (len(ports) > 1 || len(ports) == 1 && ports[0].First != ports[0].Last) {
			return r, errors.New("several ports need a protocol: tcp or udp")
		}
	}
	var err error
	if r.From, err = tidyNetwork(r.From); err != nil {
		return r, err
	}
	if r.To, err = tidyNetwork(r.To); err != nil {
		return r, err
	}
	for _, text := range []string{r.From, r.To} {
		p, _ := ParseNetwork(text)
		family := familyOf(p)
		if family == Both {
			continue
		}
		if r.Family != Both && r.Family != family {
			return r, errors.New("the addresses of a rule must all be in IPv4, or all in IPv6")
		}
		r.Family = family
	}
	// "0.0.0.0/0" is everybody in IPv4.
	everybody := func(text string) string {
		if p, _ := ParseNetwork(text); p.IsValid() && p.Bits() == 0 {
			return ""
		}
		return text
	}
	r.From, r.To = everybody(r.From), everybody(r.To)
	return r, nil
}

// key tells two rules apart, whether they are on or not.
func (r Rule) key() Rule {
	r.Disabled = false
	return r
}

func (r Redirect) tidy() (Redirect, error) {
	r.Comment = strings.TrimSpace(r.Comment)
	if err := checkComment(r.Comment); err != nil {
		return r, err
	}
	if !ported(r.Protocol) {
		return r, errors.New("a redirection is for tcp or udp")
	}
	if r.Port < 1 || r.Port > 65535 {
		return r, fmt.Errorf("invalid port %d", r.Port)
	}
	if r.Enter != "" && !interfaceName.MatchString(r.Enter) {
		return r, fmt.Errorf("invalid interface %q", r.Enter)
	}
	address, port, err := r.target()
	if err != nil {
		return r, err
	}
	r.To = strconv.Itoa(int(port))
	if address.IsValid() {
		r.To = netip.AddrPortFrom(address, port).String()
	} else if int(port) == r.Port {
		return r, errors.New("this redirection leads to where it comes from")
	}
	if r.From, err = tidyNetwork(r.From); err != nil {
		return r, err
	}
	if from, _ := ParseNetwork(r.From); from.IsValid() && address.IsValid() && from.Addr().Is4() != address.Is4() {
		return r, errors.New("the addresses of a redirection must all be in IPv4, or all in IPv6")
	}
	return r, nil
}

// target reads where a redirection leads. The address is not valid when it is the node.
func (r Redirect) target() (netip.Addr, uint16, error) {
	if port, err := strconv.ParseUint(r.To, 10, 16); err == nil && port > 0 {
		return netip.Addr{}, uint16(port), nil
	}
	to, err := netip.ParseAddrPort(r.To)
	if a := to.Addr(); err != nil || to.Port() == 0 || a.Zone() != "" || a.Is4In6() || a.IsUnspecified() || a.IsMulticast() || a.IsLoopback() {
		return netip.Addr{}, 0, fmt.Errorf("invalid target %q: use a port of the node, or an address and a port such as 192.168.1.20:80", r.To)
	}
	return to.Addr(), to.Port(), nil
}

// Tidy checks what someone asks for, and writes it in a single way.
func (c Config) Tidy() (Config, error) {
	d, err := driverNamed(c.Driver)
	if err != nil {
		return c, err
	}
	can := d.can()
	if len(c.Rules) > maxRules || len(c.Redirects) > maxRules {
		return c, fmt.Errorf("a firewall has at most %d rules here", maxRules)
	}
	for _, one := range []struct {
		name string
		is   Action
	}{{"in", c.Defaults.In}, {"out", c.Defaults.Out}, {"forward", c.Defaults.Forward}, {"published", c.Defaults.Published}} {
		if !slices.Contains([]Action{Allow, Deny, Reject}, one.is) || one.name == "published" && one.is == Reject {
			return c, fmt.Errorf("invalid default for %s: %q", one.name, one.is)
		}
	}
	if !slices.Contains(can.Logging, c.Logging) {
		return c, fmt.Errorf("%s has no logging %q: use %s", c.Driver, c.Logging, strings.Join(can.Logging, ", "))
	}
	rules := make([]Rule, 0, len(c.Rules))
	for i, r := range c.Rules {
		tidied, err := r.tidy()
		if err == nil {
			err = d.supports(tidied)
		}
		if err != nil {
			return c, fmt.Errorf("rule %d: %w", i+1, err)
		}
		if slices.ContainsFunc(rules, func(o Rule) bool { return o.same(tidied) }) {
			return c, fmt.Errorf("rule %d: there is another one like it", i+1)
		}
		rules = append(rules, tidied)
	}
	if len(c.Redirects) > 0 && !can.Redirects {
		return c, fmt.Errorf("%s cannot redirect ports here", c.Driver)
	}
	redirects := make([]Redirect, 0, len(c.Redirects))
	for i, r := range c.Redirects {
		tidied, err := r.tidy()
		if err != nil {
			return c, fmt.Errorf("redirection %d: %w", i+1, err)
		}
		redirects = append(redirects, tidied)
	}
	c.Rules, c.Redirects = rules, redirects
	return c, nil
}

// same says whether two rules match the same traffic in the same way: a firewall would
// keep only one of them.
func (r Rule) same(o Rule) bool {
	r, o = r.key(), o.key()
	r.Comment, o.Comment, r.Log, o.Log, r.App, o.App = "", "", "", "", "", ""
	return r == o
}

// Translate says what another driver would apply of a configuration, and what it cannot.
func (c Config) Translate(driver string) (Config, []string, error) {
	d, err := driverNamed(driver)
	if err != nil || driver == c.Driver {
		return c, nil, err
	}
	var lost []string
	out := c
	out.Driver, out.Rules, out.Redirects = driver, nil, nil
	can := d.can()
	for _, r := range c.Rules {
		moved := r
		if moved.App = ""; !can.LogAll && moved.Log == LogAll {
			moved.Log = LogNew
		}
		if r.Foreign == "" && d.supports(moved) == nil {
			out.Rules = append(out.Rules, moved)
			continue
		}
		lost = append(lost, r.String())
	}
	if can.Redirects {
		out.Redirects = c.Redirects
	} else {
		for _, r := range c.Redirects {
			lost = append(lost, r.String())
		}
	}
	if !slices.Contains(can.Logging, out.Logging) {
		out.Logging = can.Logging[min(1, len(can.Logging)-1)]
	}
	return out, lost, nil
}

// String tells a rule in a few words.
func (r Rule) String() string {
	if r.Foreign != "" {
		return r.Foreign
	}
	words := []string{string(r.Action), string(r.Direction)}
	add := func(name, value string) {
		if value != "" {
			words = append(words, name, value)
		}
	}
	add("on", r.Enter)
	add("to interface", r.Leave)
	add("from", r.From)
	add("source port", r.SourcePorts)
	add("to", r.To)
	add("port", r.Ports)
	add("proto", r.Protocol)
	add("only", string(r.Family))
	if r.Disabled {
		words = append(words, "(off)")
	}
	return strings.Join(words, " ")
}

// String tells a redirection in a few words.
func (r Redirect) String() string {
	text := fmt.Sprintf("redirect %d/%s to %s", r.Port, r.Protocol, r.To)
	if r.From != "" {
		text += " from " + r.From
	}
	if r.Enter != "" {
		text += " on " + r.Enter
	}
	return text
}
