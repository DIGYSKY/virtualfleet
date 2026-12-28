package core

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	minRangeBits   = 16
	maxRangeBits   = 28 // a dozen instances
	usualRangeBits = 24
	maxTaken       = 30 // addresses of the local network, for containers
	minRouteBits   = 8  // a VPN may cut the default route in two halves

	minRoute6Bits = 16 // the same, or every private range at once

	minRange6Bits = 48
	maxRange6Bits = 112 // the addresses that the VMs get by themselves need the last 16
	auto          = "auto"

	makeTimeout = 2 * time.Minute
)

// ownRanges is where VirtualFleet picks a range when nobody names one.
var ownRanges = netip.MustParsePrefix("10.84.0.0/16")

// global6 holds every address of the Internet in IPv6.
var global6 = netip.MustParsePrefix("2000::/3")

// Network is a network of an engine.
type Network struct {
	instance.Network
	Group     string // the only one that may use it, if any
	Ownership Ownership
}

// NetworkList is the networks, and what a new one may use.
type NetworkList struct {
	Items     []Network
	Links     []instance.Link
	FreeRange string
	// FreeRange6 is a private range, empty when the node cannot have one.
	FreeRange6 string
	Warnings   []string
}

// NetworkRequest asks for a network.
type NetworkRequest struct {
	Name string
	Kind instance.Kind // of the instances that will be on it
	Spec instance.NetworkSpec

	appID string
	group string
	bits  int // the size of the range that VirtualFleet picks, when it is not usualRangeBits
}

// Networks lists the networks of every engine.
func (s *Service) Networks(ctx context.Context) (NetworkList, error) {
	list, failures := s.agent.Networks(ctx)
	out := NetworkList{Items: make([]Network, 0, len(list))}
	known, err := s.store.Networks(ctx)
	if err != nil {
		return out, err
	}
	instances, err := s.onNode(ctx)
	if err != nil {
		return out, err
	}
	out.Warnings = warnings(ctx, s.agent, instances, failures)
	groups, err := s.groupNetworks(ctx)
	if err != nil {
		return out, err
	}
	for _, n := range list {
		item := Network{Network: n, Ownership: External}
		if i := slices.IndexFunc(groups, func(g groupNetwork) bool { return g.ID == n.ID && instance.EngineOf(g.Kind) == n.Engine }); i >= 0 {
			item.Group = groups[i].group
		}
		if slices.ContainsFunc(known, func(k store.Network) bool { return k.ID == n.ID && instance.EngineOf(k.Kind) == n.Engine }) {
			item.Ownership = Managed
		} else if n.Engine == instance.Docker && n.ID != "" {
			item.Ownership = Orphan
		}
		for _, i := range instances { // those that its engine lost, or does not have yet
			if instance.EngineOf(i.Kind) == n.Engine && onNetwork(i.Spec, n) &&
				!slices.ContainsFunc(item.Members, func(m instance.Member) bool { return m.Name == i.Name }) {
				item.Members = append(item.Members, instance.Member{Kind: i.Kind, Name: i.Name})
			}
		}
		out.Items = append(out.Items, item)
	}
	slices.SortFunc(out.Items, func(a, b Network) int {
		return cmp.Or(cmp.Compare(a.Engine, b.Engine), cmp.Compare(a.Name, b.Name))
	})
	links, err := s.agent.Links(ctx)
	if err != nil {
		out.Warnings = append(out.Warnings, err.Error())
		return out, nil
	}
	out.Links, out.FreeRange = links.Links, freeRange(links, list, usualRangeBits)
	out.FreeRange6 = freeRange6(s.agent.Info(ctx).Node, links, list)
	return out, nil
}

// freeRange6 returns a private IPv6 range that nothing uses. It is made from the
// name of the node, so that two nodes that are linked one day do not have the same.
func freeRange6(node string, links instance.Links, networks []instance.Network) string {
	taken := ranges(links, networks)
	sum := sha256.Sum256([]byte("virtualfleet/" + node))
	var base [16]byte
	base[0] = 0xfd
	copy(base[1:6], sum[:])
	for i := range 256 {
		base[7] = byte(i)
		if p := netip.PrefixFrom(netip.AddrFrom16(base), 64); !slices.ContainsFunc(taken, p.Overlaps) {
			return p.String()
		}
	}
	return ""
}

func onNetwork(spec instance.Spec, n instance.Network) bool {
	return spec.ShareNetwork == "" && (spec.Network == n.Name || spec.Network == "" && n.Default || slices.Contains(spec.NICs, n.Name))
}

func ranges(links instance.Links, networks []instance.Network) []netip.Prefix {
	var out []netip.Prefix
	add := func(s string) {
		if p, err := netip.ParsePrefix(s); err == nil {
			out = append(out, p.Masked())
		}
	}
	for _, r := range links.Ranges {
		if p, err := netip.ParsePrefix(r); err == nil && (p.Bits() >= minRouteBits && p.Addr().Is4() || p.Bits() >= minRoute6Bits) {
			add(r)
		}
	}
	for _, n := range networks {
		for _, r := range n.Subnets {
			add(r)
		}
	}
	return out
}

// freeRange returns a range of this size that nothing uses, or "". bits is between 16 and 24.
func freeRange(links instance.Links, networks []instance.Network, bits int) string {
	taken := ranges(links, networks)
	base := ownRanges.Addr().As4()
	for i := 0; i < 256; i += 1 << (24 - bits) {
		base[2] = byte(i)
		p := netip.PrefixFrom(netip.AddrFrom4(base), bits)
		if !slices.ContainsFunc(taken, p.Overlaps) {
			return p.String()
		}
	}
	return ""
}

// draftNetwork checks a new network and fills in what it leaves out.
func (s *Service) draftNetwork(ctx context.Context, req NetworkRequest) (NetworkRequest, error) {
	if req.Kind != instance.VM && req.Kind != instance.Container {
		return req, invalid("unknown type %q: use vm or ctr", req.Kind)
	}
	if err := checkName("name", req.Name); err != nil {
		return req, err
	}
	if req.Kind == instance.Container && req.Name == "default" {
		return req, invalid("docker keeps the name %q for itself", req.Name)
	}
	list, failures := s.agent.Networks(ctx)
	engine := instance.EngineOf(req.Kind)
	if failure, down := failures[engine]; down {
		return req, instance.Errorf(instance.CodeUnavailable, "%s: %s", engine, failure)
	}
	if slices.ContainsFunc(list, func(n instance.Network) bool { return n.Engine == engine && n.Name == req.Name }) {
		return req, instance.Errorf(instance.CodeNameTaken, "%s already has a network named %q", engine, req.Name)
	}
	links, err := s.agent.Links(ctx)
	if err != nil {
		return req, err
	}
	switch req.Spec.Kind {
	case instance.NAT, instance.Isolated:
		if req.Spec.Interface != "" {
			return req, invalid("a network card of the node only counts for a bridge")
		}
		if req.bits != 0 {
			fill(&req.Spec.Range, freeRange(links, list, req.bits))
		}
		fill(&req.Spec.Range, freeRange(links, list, usualRangeBits))
		if err := checkRange(&req.Spec, links, list); err != nil {
			return req, err
		}
		if req.Spec.Range6 == auto {
			req.Spec.Range6 = freeRange6(s.agent.Info(ctx).Node, links, list)
		}
		return req, checkRange6(&req, links, list)
	case instance.Bridge:
		if req.Spec.Range6 != "" {
			return req, invalid("the local network gives their IPv6 addresses to the instances of a bridge: leave the range out")
		}
		return req, checkBridge(&req, links)
	default:
		return req, invalid("unknown kind of network %q: use nat, isolated or bridge", req.Spec.Kind)
	}
}

func readRange(s string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(s)
	switch {
	case err != nil || !p.Addr().Is4():
		return p, invalid("invalid range %q: use one such as 10.84.1.0/24", s)
	case p != p.Masked():
		return p, invalid("invalid range %q: it starts at %s", s, p.Masked())
	}
	return p, nil
}

// checkRange refuses the addresses that something already uses: the node could
// lose its own network.
func checkRange(spec *instance.NetworkSpec, links instance.Links, networks []instance.Network) error {
	if spec.Range == "" {
		return invalid("no range is free: give one")
	}
	p, err := readRange(spec.Range)
	if err != nil {
		return err
	}
	if p.Bits() < minRangeBits || p.Bits() > maxRangeBits {
		return invalid("the range %s must be between /%d and /%d", p, minRangeBits, maxRangeBits)
	}
	if !p.Addr().IsPrivate() {
		return invalid("the range %s is not private: use one inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16", p)
	}
	taken := func(by, what string) error {
		err := instance.Errorf(instance.CodeRangeInUse, "the range %s is already the one of %s", p, what)
		err.Details = map[string]string{"by": by}
		return err
	}
	for _, link := range links.Links {
		for _, a := range link.Addresses {
			if own, err := netip.ParsePrefix(a); err == nil && own.Overlaps(p) {
				return taken("lan", "the local network, on "+link.Name)
			}
		}
	}
	for _, n := range networks {
		if slices.ContainsFunc(ranges(instance.Links{}, []instance.Network{n}), p.Overlaps) {
			err := taken("network", fmt.Sprintf("the network %q", n.Name))
			var known *instance.Error
			if errors.As(err, &known) {
				known.Details["network"] = n.Name
			}
			return err
		}
	}
	if slices.ContainsFunc(ranges(links, nil), p.Overlaps) {
		return taken("route", "a network that the node reaches")
	}
	return nil
}

// checkRange6 checks the optional IPv6 range.
func checkRange6(req *NetworkRequest, links instance.Links, networks []instance.Network) error {
	spec := &req.Spec
	if spec.Range6 == "" {
		return nil
	}
	p, err := netip.ParsePrefix(spec.Range6)
	switch {
	case err != nil || !p.Addr().Is6() || p.Addr().Is4In6():
		return invalid("invalid IPv6 range %q: use one such as fd12:3456:789a:1::/64, or auto", spec.Range6)
	case p != p.Masked():
		return invalid("invalid IPv6 range %q: it starts at %s", spec.Range6, p.Masked())
	case p.Bits() < minRange6Bits || p.Bits() > maxRange6Bits:
		return invalid("the range %s must be between /%d and /%d", p, minRange6Bits, maxRange6Bits)
	case !p.Addr().IsPrivate() && !global6.Contains(p.Addr()):
		return invalid("the range %s is neither private, inside fd00::/8, nor one of the Internet", p)
	case spec.Kind == instance.Isolated && !p.Addr().IsPrivate():
		return invalid("an isolated network needs a private range, inside fd00::/8")
	}
	spec.Range6 = p.String()
	for _, n := range networks {
		if slices.ContainsFunc(ranges(instance.Links{}, []instance.Network{n}), p.Overlaps) {
			err := instance.Errorf(instance.CodeRangeInUse, "the range %s is already the one of the network %q", p, n.Name)
			err.Details = map[string]string{"by": "network", "network": n.Name, "range6": p.String()}
			return err
		}
	}
	if slices.ContainsFunc(ranges(links, nil), p.Overlaps) {
		err := instance.Errorf(instance.CodeRangeInUse, "the node already reaches %s by itself: use a range that nothing else has. A public one must be another that your provider sends to this node", p)
		err.Details = map[string]string{"by": "route", "range6": p.String()}
		return err
	}
	if forwards6(*req) && links.Fragile6 != "" {
		return instance.Errorf(instance.CodeInvalid,
			"with an IPv6 network, the node would lose its own way to the Internet in IPv6, which %s learns from the router: first set net.ipv6.conf.%s.accept_ra to 2 on the node", links.Fragile6, links.Fragile6)
	}
	return nil
}

// forwards6 reports whether the engine makes the node pass IPv6 on for this network.
// Docker does not look at its kind.
func forwards6(req NetworkRequest) bool {
	return req.Spec.Range6 != "" && (req.Spec.Kind == instance.NAT || req.Kind == instance.Container)
}

func checkBridge(req *NetworkRequest, links instance.Links) error {
	spec := &req.Spec
	wired := slices.DeleteFunc(slices.Clone(links.Links), func(l instance.Link) bool { return l.Wireless })
	if spec.Interface == "" && len(wired) == 1 {
		spec.Interface = wired[0].Name
	}
	if spec.Interface == "" {
		return invalid("name the network card of the node that leads to the local network")
	}
	i := slices.IndexFunc(links.Links, func(l instance.Link) bool { return l.Name == spec.Interface })
	if i < 0 {
		return invalid("the node has no network card named %q", spec.Interface)
	}
	link := links.Links[i]
	if link.Wireless {
		return invalid("%s is a Wi-Fi card: it only lets the node itself through", link.Name)
	}
	spec.OnBridge = link.Bridge
	if req.Kind == instance.VM {
		if spec.Range != "" {
			return invalid("the local network gives their addresses to the VMs: leave the range out")
		}
		return nil
	}
	if spec.Range == "" {
		return invalid("name the addresses of the local network that the containers may take, outside those that its router gives")
	}
	p, err := readRange(spec.Range)
	if err != nil {
		return err
	}
	if link.Gateway == "" {
		return invalid("%s has no gateway: its containers would reach nothing", link.Name)
	}
	gateway, err := netip.ParseAddr(link.Gateway)
	if err != nil {
		return err
	}
	for _, a := range link.Addresses {
		own, err := netip.ParsePrefix(a)
		if err != nil || !own.Contains(p.Addr()) || own.Bits() > p.Bits() {
			continue
		}
		switch {
		case p.Bits() > maxTaken || p == own.Masked():
			return invalid("the range %s must be a part of %s, of at least 4 addresses", p, own.Masked())
		case p.Contains(own.Addr()) || p.Contains(gateway):
			return invalid("the range %s holds the address of the node or of the router: choose another part of %s", p, own.Masked())
		}
		spec.Subnet, spec.Gateway = own.Masked().String(), link.Gateway
		return nil
	}
	return invalid("the range %s is not a part of the local network of %s", p, link.Name)
}

func describeNetwork(req NetworkRequest) []string {
	who := "VMs"
	if req.Kind == instance.Container {
		who = "containers"
	}
	out := fmt.Sprintf("create the network %s for %s: ", req.Name, who)
	switch req.Spec.Kind {
	case instance.NAT:
		lines := []string{out + req.Spec.Range + ", with access to the Internet through the node"}
		switch {
		case instance.PublicRange(req.Spec.Range6):
			lines = append(lines, "give its instances an address of the Internet in "+req.Spec.Range6+", which your router or your provider must send to this node: only the ports that they open or publish can be reached")
		case req.Spec.Range6 != "":
			lines = append(lines, "give its instances an address in "+req.Spec.Range6+" too, hidden behind the one of the node")
		}
		return lines
	case instance.Isolated:
		if req.Spec.Range6 != "" {
			req.Spec.Range += " and " + req.Spec.Range6
		}
		return []string{out + req.Spec.Range + ", without access to the Internet"}
	}
	out += "on the local network, through " + req.Spec.Interface
	if req.Spec.Range != "" {
		out += ", with the addresses of " + req.Spec.Range
	}
	if req.Spec.OnBridge && req.Kind == instance.VM {
		return []string{out}
	}
	return []string{out, "the node itself will not reach these instances, nor they the node: no entrypoint can lead to them"}
}

// PlanNetwork says what CreateNetwork would do.
func (s *Service) PlanNetwork(ctx context.Context, req NetworkRequest) (Plan, error) {
	req, err := s.draftNetwork(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	actions := describeNetwork(req)
	if forwards6(req) {
		if links, err := s.agent.Links(ctx); err == nil && !links.Forwards6 {
			actions = append(actions, "let the node pass IPv6 on between its networks, which it does not do now")
		}
	}
	return Plan{Actions: actions}, nil
}

// CreateNetwork makes a network. The configuration of the node does not change.
func (s *Service) CreateNetwork(ctx context.Context, req NetworkRequest) (Network, error) {
	s.resourceLock.Lock() // two networks must not get the same range
	defer s.resourceLock.Unlock()
	req, err := s.draftNetwork(ctx, req)
	if err != nil {
		return Network{}, err
	}
	record := store.Network{ID: uuid.NewV4().String(), Kind: req.Kind, Name: req.Name, Spec: req.Spec, AppID: req.appID, Group: req.group, CreatedAt: time.Now().UTC()}
	if err := s.store.PutNetwork(ctx, record); err != nil {
		return Network{}, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), makeTimeout) // the engine would finish without us
	defer cancel()
	target, err := s.store.ManagedNetwork(ctx, record.ID)
	if err == nil {
		err = s.agent.AddNetwork(ctx, target, req.Spec)
	}
	if err != nil {
		after := context.WithoutCancel(ctx)
		list, failures := s.agent.Networks(after)
		if _, lost := failures[instance.EngineOf(req.Kind)]; lost || slices.ContainsFunc(list, func(n instance.Network) bool { return n.ID == record.ID }) {
			return Network{}, err // it may be there: remember that it is ours
		}
		return Network{}, errors.Join(err, s.store.DeleteNetwork(after, record.ID))
	}
	s.publish(NetworkEvent, "created")
	return s.network(ctx, req.Name, req.Kind)
}

func (s *Service) publish(kind EventKind, action string) {
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: kind, Action: action})
}

// network finds a network. kind may be empty when a single engine has the name.
func (s *Service) network(ctx context.Context, name string, kind instance.Kind) (Network, error) {
	list, err := s.Networks(ctx)
	if err != nil {
		return Network{}, err
	}
	found := slices.DeleteFunc(list.Items, func(n Network) bool {
		return n.Name != name || kind != "" && instance.EngineOf(kind) != n.Engine
	})
	switch len(found) {
	case 0:
		err := instance.Errorf(instance.CodeNotFound, "no network is named %q", name)
		if len(list.Warnings) > 0 {
			err.Message += " (but some engines do not answer: " + strings.Join(list.Warnings, ", ") + ")"
		}
		return Network{}, err
	case 1:
		return found[0], nil
	default:
		return Network{}, instance.Errorf(instance.CodeAmbiguous, "both docker and libvirt have a network named %q: give the type", name)
	}
}

func (s *Service) checkDeleteNetwork(ctx context.Context, name string, kind instance.Kind) (Network, error) {
	n, err := s.network(ctx, name, kind)
	if err != nil {
		return n, err
	}
	if n.Ownership != Managed {
		return n, instance.Errorf(instance.CodeReadOnly, "the network %q was not created by VirtualFleet: it is read-only", name)
	}
	if len(n.Members) > 0 {
		names := make([]string, len(n.Members))
		for i, m := range n.Members {
			names[i] = m.Name
		}
		return n, inUse(names, "the network %q is used by %s", name, strings.Join(names, ", "))
	}
	return n, nil
}

func inUse(by []string, format string, args ...any) error {
	err := instance.Errorf(instance.CodeInUse, format, args...)
	err.Details = map[string]string{"by": strings.Join(by, ", ")}
	return err
}

// PlanDeleteNetwork says what DeleteNetwork would do.
func (s *Service) PlanDeleteNetwork(ctx context.Context, name string, kind instance.Kind) (Plan, error) {
	n, err := s.checkDeleteNetwork(ctx, name, kind)
	return Plan{Actions: []string{fmt.Sprintf("delete the network %s of %s", n.Name, n.Engine)}}, err
}

// DeleteNetwork deletes a network that VirtualFleet made and that nobody uses.
func (s *Service) DeleteNetwork(ctx context.Context, name string, kind instance.Kind) error {
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	n, err := s.checkDeleteNetwork(ctx, name, kind)
	if err != nil {
		return err
	}
	target, err := s.store.ManagedNetwork(ctx, n.ID)
	if err != nil {
		return err
	}
	if err := s.agent.DeleteNetwork(ctx, target); err != nil {
		return err
	}
	if err := s.store.DeleteNetwork(ctx, n.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.publish(NetworkEvent, "deleted")
	return nil
}
