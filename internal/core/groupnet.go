package core

import (
	"cmp"
	"context"
	"net/netip"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	// commonNetwork is where a new container goes when nothing else is chosen. Docker
	// resolves no name on its own default network.
	commonNetwork     = "virtualfleet"
	commonNetworkBits = 20 // four thousand containers

	groupNetworkPrefix = "group-"
	offlineSuffix      = "-offline"
)

// groupNetworkName is the network of an isolated group. One that does not lead to
// the Internet is another network: an instance moves from one to the other.
func groupNetworkName(g store.Group) string {
	if g.Config.Offline {
		return groupNetworkPrefix + g.Name + offlineSuffix
	}
	return groupNetworkPrefix + g.Name
}

// appNetworkName is the network that the services of an app share.
func appNetworkName(g store.Group, app string) string {
	if g.Config.Isolated && g.Config.Offline {
		return app + offlineSuffix
	}
	return app
}

func groupNetworkKind(g store.Group) instance.NetworkKind {
	if g.Config.Isolated && g.Config.Offline {
		return instance.Isolated
	}
	return instance.NAT
}

// usualNetwork is the network of a new instance that names none, in a group that is
// not isolated. It is empty for the one of the engine.
func usualNetwork(g store.Group, kind instance.Kind) string {
	if kind == instance.VM {
		return g.Config.VMNetwork
	}
	return cmp.Or(g.Config.ContainerNetwork, commonNetwork)
}

// groupNetworks knows which group a network of VirtualFleet is for. Those that are for
// everybody are not there.
type groupNetworks []groupNetwork

type groupNetwork struct {
	store.Network
	group string
	app   string // the app that it was made for, if any
	// guests is the group of the previews that share the staging data of the app.
	guests string
}

func (s *Service) groupNetworks(ctx context.Context) (groupNetworks, error) {
	list, err := s.store.Networks(ctx)
	if err != nil {
		return nil, err
	}
	var apps []store.App
	if slices.ContainsFunc(list, func(n store.Network) bool { return n.AppID != "" }) {
		if apps, err = s.store.Apps(ctx); err != nil {
			return nil, err
		}
	}
	groups, err := s.store.Groups(ctx)
	if err != nil {
		return nil, err
	}
	var out groupNetworks
	for _, n := range list {
		one := groupNetwork{Network: n, group: n.Group}
		if i := slices.IndexFunc(apps, func(a store.App) bool { return a.ID == n.AppID }); i >= 0 {
			if sharesStaging(apps[i].ID, apps) {
				one.guests = apps[i].Project + previewsSuffix
			}
			// The network of an app is only closed to others in an isolated group.
			if slices.ContainsFunc(groups, func(g store.Group) bool { return g.Name == apps[i].Group() && g.Config.Isolated }) {
				one.group, one.app = apps[i].Group(), apps[i].Name
			}
		}
		if one.group != "" || one.guests != "" {
			out = append(out, one)
		}
	}
	return out, nil
}

func (l groupNetworks) find(kind instance.Kind, name string) (groupNetwork, bool) {
	i := slices.IndexFunc(l, func(n groupNetwork) bool { return n.group != "" && n.Kind == kind && n.Name == name })
	if i < 0 {
		return groupNetwork{}, false
	}
	return l[i], true
}

func (l groupNetworks) of(group string) []GroupNetwork {
	var out []GroupNetwork
	for _, n := range l {
		if n.group == group {
			out = append(out, GroupNetwork{Name: n.Name, Kind: n.Kind})
		}
	}
	return out
}

// invites says whether a group of previews may use the network of the staging data.
func (l groupNetworks) invites(group string, kind instance.Kind, name string) bool {
	return slices.ContainsFunc(l, func(n groupNetwork) bool {
		return n.guests != "" && n.guests == group && n.Kind == kind && n.Name == name
	})
}

// checkForeign refuses a network that is for another group.
func (l groupNetworks) checkForeign(group string, kind instance.Kind, name string) error {
	n, found := l.find(kind, name)
	if !found || n.group == group || l.invites(group, kind, name) {
		return nil
	}
	return invalid("the network %q is only for the group %q", name, n.group)
}

// allows says whether a network is one of those of an isolated group.
func (l groupNetworks) allows(g store.Group, kind instance.Kind, name string) bool {
	if name == groupNetworkName(g) || kind == instance.Container && name == noNetwork || g.Config.Previews && l.invites(g.Name, kind, name) {
		return true
	}
	n, found := l.find(kind, name)
	return found && n.group == g.Name && n.app != "" && n.Name == appNetworkName(g, n.app)
}

// holds says whether an instance is where its isolated group wants it.
func (l groupNetworks) holds(g store.Group, i store.Instance, v view) bool {
	if i.Spec.ShareNetwork != "" {
		holder, err := v.own(i.Spec.ShareNetwork)
		return err == nil && holder.Group == g.Name && l.holds(g, *holder.record, v)
	}
	return l.allows(g, i.Kind, i.Spec.Network) && !slices.ContainsFunc(i.Spec.NICs, func(name string) bool { return !l.allows(g, i.Kind, name) })
}

// place gives a new instance the network and the pool of its group, unless it asks
// for others that it may have.
func (l groupNetworks) place(g store.Group, kind instance.Kind, spec *instance.Spec, v view) error {
	if spec.ShareNetwork == "" {
		usual := usualNetwork(g, kind)
		if kind == instance.VM {
			fill(&spec.Pool, g.Config.Pool)
		}
		if g.Config.Isolated {
			usual = groupNetworkName(g)
		}
		fill(&spec.Network, usual)
	}
	return l.check(g, kind, *spec, v)
}

// check applies the isolation of the groups to the networks of an instance.
func (l groupNetworks) check(g store.Group, kind instance.Kind, spec instance.Spec, v view) error {
	if spec.ShareNetwork != "" {
		holder, err := v.own(spec.ShareNetwork)
		if err != nil {
			if g.Config.Isolated {
				return invalid("the group %q is isolated: %q is not in it, so its network cannot be shared", g.Name, spec.ShareNetwork)
			}
			return nil // the engine tells whether it exists
		}
		return l.checkShared(g, spec.ShareNetwork, holder)
	}
	for _, name := range append([]string{spec.Network}, spec.NICs...) {
		if err := l.checkForeign(g.Name, kind, name); err != nil {
			return err
		}
	}
	switch {
	case !g.Config.Isolated:
		return nil
	case slices.ContainsFunc(spec.NICs, func(name string) bool { return !l.allows(g, kind, name) }):
		return invalid("the group %q is isolated: a second network would open it. Take away the other network cards", g.Name)
	case !l.allows(g, kind, spec.Network):
		return invalid("the group %q is isolated: its instances are on the network %q, and no other", g.Name, groupNetworkName(g))
	}
	return nil
}

// checkShared refuses to share a network across the border of an isolated group.
func (l groupNetworks) checkShared(g store.Group, name string, holder Instance) error {
	if holder.Group == g.Name || !g.Config.Isolated && !l.within(holder) {
		return nil
	}
	return invalid("%q is in the group %q, whose network is not the one of the group %q: they cannot share one", name, holder.Group, g.Name)
}

// within says whether an instance is on a network that only its group has.
func (l groupNetworks) within(i Instance) bool {
	if i.record == nil {
		return false
	}
	_, found := l.find(i.Kind, i.record.Spec.Network)
	return found
}

// move gives an instance that exists the network that its group wants. What it was
// on stays, when the group lets it.
func (l groupNetworks) move(g store.Group, target Instance, before instance.Spec, after *instance.Spec, v view) error {
	closed := g.Config.Isolated || l.within(target)
	for _, i := range v.instances {
		if closed && i.Ownership == Managed && i.Kind == target.Kind && i.Parent == target.Parent && i.record.Spec.ShareNetwork == target.Name && i.Group != g.Name {
			return invalid("%q uses the network of %q, and is in the group %q: give it another network first", i.Name, target.Name, i.Group)
		}
	}
	return l.settle(g, target, before, after, v)
}

func (l groupNetworks) settle(g store.Group, target Instance, before instance.Spec, after *instance.Spec, v view) error {
	if target.Parent != "" { // its networks are those of the instance around it
		return nil
	}
	if after.ShareNetwork != "" {
		return l.check(g, target.Kind, *after, v)
	}
	kept := after.Network == "" || after.Network == before.Network
	switch owner, found := l.find(target.Kind, after.Network); {
	case g.Config.Isolated && kept && !l.allows(g, target.Kind, after.Network):
		after.Network = groupNetworkName(g)
	case !g.Config.Isolated && kept && found && (owner.app == "" || owner.group != g.Name):
		after.Network = usualNetwork(g, target.Kind)
	}
	if g.Config.Isolated && target.Kind == instance.Container && slices.Equal(before.NICs, after.NICs) {
		// Those of the apps of the group stay. The others go: what they led to has come
		// to the network of the group, or is not in it.
		after.NICs = slices.DeleteFunc(slices.Clone(after.NICs), func(name string) bool { return name == after.Network || !l.allows(g, target.Kind, name) })
	}
	if after.Network != before.Network && kept {
		for _, ip := range [][2]string{{before.IP, after.IP}, {before.IP6, after.IP6}} {
			if ip[1] != "" && ip[1] == ip[0] {
				return invalid("%q has the fixed address %s, which the network of the group %q does not have: take it away first", target.Name, ip[1], g.Name)
			}
		}
	}
	return l.check(g, target.Kind, *after, v)
}

// bringBack gives the settings of a backup a network that the instance may have now:
// its group may have changed since, or be gone.
func (l groupNetworks) bringBack(g store.Group, kind instance.Kind, name string, spec *instance.Spec, v view) error {
	before := spec.Clone()
	_, found := l.find(kind, spec.Network)
	gone := !found && strings.HasPrefix(spec.Network, groupNetworkPrefix)
	if gone {
		spec.Network, before.Network = "", ""
	}
	if err := l.settle(g, Instance{Kind: kind, Name: name}, before, spec, v); err != nil {
		return err
	}
	// What was on the default network of Docker stays there, unless the group has another.
	stays := kind == instance.Container && !gone && g.Config.ContainerNetwork == ""
	if !g.Config.Isolated && spec.Network == "" && !stays {
		return l.place(g, kind, spec, v)
	}
	return nil
}

// clients gives the addresses of the isolated groups that some entrypoints let in.
// An engine that does not answer gives none: nobody comes in meanwhile.
func (s *Service) clients(ctx context.Context, entrypoints []store.Entrypoint) (map[string][]netip.Prefix, error) {
	if !slices.ContainsFunc(entrypoints, func(e store.Entrypoint) bool { return len(e.Spec.From) > 0 }) {
		return nil, nil //nolint:nilnil // nobody asks
	}
	nets, err := s.groupNetworks(ctx)
	if err != nil {
		return nil, err
	}
	list, _ := s.agent.Networks(ctx)
	out := map[string][]netip.Prefix{}
	for _, n := range nets {
		i := slices.IndexFunc(list, func(o instance.Network) bool { return o.ID == n.ID && o.Engine == instance.EngineOf(n.Kind) })
		if i < 0 {
			continue
		}
		for _, subnet := range list[i].Subnets {
			if p, err := netip.ParsePrefix(subnet); err == nil {
				out[n.group] = append(out[n.group], p.Masked())
			}
		}
	}
	return out, nil
}

// checkUnused refuses to open or to delete a group that entrypoints let in.
func (s *Service) checkUnused(ctx context.Context, group string) error {
	list, err := s.store.Entrypoints(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range list {
		if slices.Contains(e.Spec.From, group) {
			names = append(names, e.Name)
		}
	}
	if len(names) > 0 {
		return inUse(names, "the group %q is the one that %s lets in: change that first", group, strings.Join(names, ", "))
	}
	return nil
}

// madeNetwork gives the network that VirtualFleet makes with the first instance on it,
// if this one goes there: the one of an isolated group, or the one of everybody.
func madeNetwork(g store.Group, kind instance.Kind, spec instance.Spec) (NetworkRequest, bool) {
	switch {
	case g.Config.Isolated && spec.Network == groupNetworkName(g):
		return NetworkRequest{Name: spec.Network, Kind: kind, Spec: instance.NetworkSpec{Kind: groupNetworkKind(g)}, group: g.Name}, true
	case !g.Config.Isolated && kind == instance.Container && spec.Network == commonNetwork:
		return NetworkRequest{Name: spec.Network, Kind: kind, Spec: instance.NetworkSpec{Kind: instance.NAT}, bits: commonNetworkBits}, true
	}
	return NetworkRequest{}, false
}

// existing is a spec that the engine can check: some networks are only made with
// their first instance.
func (s *Service) existing(ctx context.Context, g store.Group, kind instance.Kind, spec instance.Spec) (instance.Spec, error) {
	made, ours := madeNetwork(g, kind, spec)
	if !ours {
		return spec, nil
	}
	list, _ := s.agent.Networks(ctx)
	if slices.ContainsFunc(list, func(n instance.Network) bool { return n.Engine == instance.EngineOf(kind) && n.Name == spec.Network }) {
		return spec, nil
	}
	if spec.IP != "" || spec.IP6 != "" || spec.ReservedIP != "" {
		return spec, invalid("the network %q does not exist yet: create a first instance without choosing its address", made.Name)
	}
	if kind == instance.Container && made.Spec.Kind == instance.Isolated && len(spec.Ports) > 0 {
		return spec, invalid("the group %q has no access to the outside: docker publishes no port there. Use an entrypoint instead", g.Name)
	}
	spec.Network = ""
	return spec, nil
}

// ensureNetwork makes the network of an isolated group, or the one of everybody, for its
// first instance.
func (s *Service) ensureNetwork(ctx context.Context, g store.Group, kind instance.Kind, spec instance.Spec) error {
	made, ours := madeNetwork(g, kind, spec)
	if !ours {
		return nil
	}
	s.groupNetworkLock.Lock() // two first instances may come together
	defer s.groupNetworkLock.Unlock()
	n, err := s.network(ctx, made.Name, kind)
	if instance.CodeOf(err) == instance.CodeNotFound {
		if _, err = s.CreateNetwork(ctx, made); err != nil && made.group == "" {
			if _, again := s.network(ctx, made.Name, kind); again == nil {
				return nil // someone else has just made it
			}
		}
		return err
	}
	if err != nil {
		return err
	}
	if made.group == "" {
		return nil // whoever made it, the engine has checked the instance against it
	}
	known, err := s.store.Networks(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(known, func(k store.Network) bool { return k.ID == n.ID && k.Group == g.Name }) {
		return nil
	}
	return instance.Errorf(instance.CodeNameTaken, "%s already has a network named %q, which is not the one of the group: delete it first", n.Engine, made.Name)
}

// collectGroupNetworks deletes the networks of the groups that are gone, or that
// have another one now. Those that still have an instance stay for now. The caller
// holds groupLock.
func (s *Service) collectGroupNetworks(ctx context.Context) {
	s.groupNetworkLock.Lock()
	defer s.groupNetworkLock.Unlock()
	list, err := s.store.Networks(ctx)
	if err != nil || !slices.ContainsFunc(list, func(n store.Network) bool { return n.Group != "" }) {
		return
	}
	groups, err := s.store.Groups(ctx)
	if err != nil {
		return
	}
	for _, n := range list {
		if n.Group == "" || slices.ContainsFunc(groups, func(g store.Group) bool {
			return g.Name == n.Group && g.Config.Isolated && n.Name == groupNetworkName(g)
		}) {
			continue
		}
		if err := s.dropNetwork(ctx, n); err != nil && ctx.Err() == nil {
			s.monitor.log.Debug("a network stays for now", "network", n.Name, "error", err)
		}
	}
}

// dropNetwork deletes a network that VirtualFleet made, or forgets it when someone else
// deleted it.
func (s *Service) dropNetwork(ctx context.Context, n store.Network) error {
	err := s.DeleteNetwork(ctx, n.Name, n.Kind)
	if instance.CodeOf(err) == instance.CodeNotFound {
		_, failures := s.agent.Networks(ctx)
		if _, down := failures[instance.EngineOf(n.Kind)]; !down {
			err = s.store.DeleteNetwork(ctx, n.ID)
		}
	}
	return err
}

// tidyGroups deletes the networks that a group left, once its instances are on
// another one.
func (s *Service) tidyGroups(ctx context.Context) {
	for {
		s.groupLock.Lock()
		s.collectGroupNetworks(ctx)
		s.groupLock.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-s.groupWork:
		}
	}
}
