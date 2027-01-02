package core

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// exposed looks at once at a node with these ports.
func (n *node) exposed(ports ...nodeguard.Port) Security {
	n.t.Helper()
	return n.exposes(nodeguard.State{Ports: ports}, nil)
}

func (n *node) exposes(state nodeguard.State, fail error) Security {
	n.t.Helper()
	n.host.guard.SetExposure(state, fail)
	n.lookout.lock.Lock()
	n.lookout.at = time.Time{}
	n.lookout.lock.Unlock()
	s, err := n.Security(n.t.Context())
	if err != nil {
		n.t.Fatal(err)
	}
	return s
}

// toCorrect tells the points in a few words, the accepted ones between brackets.
func toCorrect(s Security) string {
	var out []string
	for _, p := range s.Points {
		text := string(p.Severity) + " " + string(p.Kind) + " " + p.Subject()
		if !p.open() {
			text = "(" + text + ")"
		}
		out = append(out, strings.TrimSpace(text))
	}
	return strings.Join(out, "; ")
}

func answering(port uint16, zone nodeguard.Zone, program string) nodeguard.Port {
	return nodeguard.Port{Protocol: "tcp", Port: port, Addresses: []string{"0.0.0.0"}, Program: program, Zone: zone}
}

func TestPortOfTheInterface(t *testing.T) {
	s := &Service{ListenPort: 7443, interfacePort: 443}
	port := func(protocol string, n uint16) ExposedPort {
		return s.recognize(nodeguard.Port{Protocol: protocol, Port: n, Program: "vfctl"}, view{}, nil, InterfaceAccess{})
	}
	if !port("tcp", 7443).Interface || port("udp", 7443).Interface || port("tcp", 443).Interface || port("tcp", 80).Interface {
		t.Error("the port of the interface is not told apart")
	}
	if role, _ := wallRole(port("tcp", 7443)); role != WallInterface {
		t.Errorf("role = %s", role)
	}
}

func TestDatabasesThatOthersReach(t *testing.T) {
	n := newNode(t)
	n.create("db")
	n.ctrs.Alter("db", func(o *instance.Observed) {
		o.Ports = []instance.Port{{HostIP: "0.0.0.0", Host: 15432, Container: 5432, Protocol: "tcp"}}
	})
	n.create("web")
	n.ctrs.Alter("web", func(o *instance.Observed) {
		o.Ports = []instance.Port{{HostIP: "0.0.0.0", Host: 3306, Container: 80, Protocol: "tcp"}}
	})
	behind := answering(15432, nodeguard.Internet, "docker-proxy")
	behind.To = "172.18.0.2:5432"
	page := answering(3306, nodeguard.Internet, "docker-proxy") // not a database, whatever its port
	page.To = "172.18.0.3:80"
	half := answering(6379, nodeguard.Internet, "redis-server")
	half.Partly = true
	s := n.exposed(behind, page, half,
		answering(27017, nodeguard.Node, "mongod"), answering(3307, nodeguard.Local, "mariadbd"), answering(5433, nodeguard.Internet, "nginx"),
		answering(2375, nodeguard.Local, "dockerd"), answering(9200, nodeguard.Internet, "java"))
	want := "high database_exposed db; high database_exposed java; high docker_exposed dockerd; medium database_exposed mariadbd; medium database_exposed redis-server"
	if got := toCorrect(s); got != want {
		t.Errorf("points = %s\nwant %s", got, want)
	}
	if p := s.Ports[0]; p.Instance != "db" || p.Database != "PostgreSQL" {
		t.Errorf("port = %+v", p)
	}
	if p := s.Ports[1]; p.Instance != "web" || p.Database != "" {
		t.Errorf("port = %+v", p)
	}
	if p := s.Points[0]; !slices.Equal(p.Ports, []string{"15432/tcp"}) || p.Zone != nodeguard.Internet {
		t.Errorf("point = %+v", p)
	}
}

func TestContainersThatControlTheNode(t *testing.T) {
	n := newNode(t)
	for _, name := range []string{"ci", "panel", "plain"} {
		n.create(name)
	}
	n.ctrs.Put(instance.Observed{Kind: instance.Container, EngineID: "x1", Name: "stopped", State: instance.Stopped, Power: instance.Privileged})
	n.ctrs.Put(instance.Observed{Kind: instance.Container, EngineID: "x2", Name: "watcher", State: instance.Running, Power: instance.HoldsDocker})
	n.ctrs.Alter("ci", func(o *instance.Observed) { o.Power = instance.Privileged })
	var id string
	n.ctrs.Alter("panel", func(o *instance.Observed) { o.Power, id = instance.HoldsDocker, o.EngineID })
	open := answering(9443, nodeguard.Internet, "portainer")
	open.Container = id
	s := n.exposed(open)
	if got := toCorrect(s); got != "high container_control panel; medium container_control ci; medium container_control watcher" {
		t.Errorf("points = %s", got)
	}
	if s.Ports[0].Instance != "panel" {
		t.Errorf("port = %+v", s.Ports[0])
	}
}

func TestVMsWithoutAFirewall(t *testing.T) {
	n := newNode(t)
	n.vms.SetNetworks(instance.Network{Engine: instance.Libvirt, Name: "lan", Kind: instance.Bridge, Interface: "br0", OnBridge: true},
		instance.Network{Engine: instance.Libvirt, Name: "default", Kind: instance.NAT, Default: true})
	no, yes := false, true
	for name, firewall := range map[string]*bool{"bare": &no, "safe": &yes} {
		op := n.wait(n.Create(t.Context(), CreateRequest{Name: name, Kind: instance.VM, Spec: instance.Spec{Image: "debian-13", Disk: 10 << 30, Network: "lan", Firewall: firewall}}))
		if op.Status != store.Succeeded {
			t.Fatalf("create: %+v", op)
		}
	}
	n.createVM("inner")
	s := n.exposed()
	if got := toCorrect(s); got != "medium vm_unguarded bare" {
		t.Errorf("points = %s", got)
	}
	if len(s.VMs) != 3 || s.VMs[0].Guarded || !s.VMs[2].Guarded || len(s.VMs[1].Networks) != 0 {
		t.Errorf("VMs = %+v", s.VMs)
	}
	n.vms.Alter("bare", func(o *instance.Observed) { o.Addresses = []string{"203.0.113.8"} })
	if got := toCorrect(n.exposed()); got != "high vm_unguarded bare" {
		t.Errorf("points = %s", got)
	}
}

func TestEntrypointsWithoutHTTPS(t *testing.T) {
	n := newNode(t)
	port := n.site(hello)
	n.create("web")
	for name, allow := range map[string][]string{"all": {}, "few": {"203.0.113.7"}} {
		n.open(EntrypointRequest{Name: name, Target: new("web"), Protocol: new(traffic.HTTP), Port: new(freePort(t)), TargetPort: &port, Allow: &allow})
	}
	all, few := n.entrypoint("all").Spec.Port, n.entrypoint("few").Spec.Port
	s := n.exposed(answering(all, nodeguard.Internet, "vfctl"), answering(few, nodeguard.Internet, "vfctl"))
	if got := toCorrect(s); got != "medium entrypoint_plain all" {
		t.Errorf("points = %s", got)
	}
	if !slices.Equal(s.Ports[0].Entrypoints, []string{"all"}) {
		t.Errorf("port = %+v", s.Ports[0])
	}
	if got := toCorrect(n.exposed(answering(all, nodeguard.Local, "vfctl"))); got != "" {
		t.Errorf("on the local network: %s", got)
	}
}

func TestPointsOfTheNodeAndItsAccounts(t *testing.T) {
	n := newNode(t)
	now := time.Now().UTC()
	for _, a := range []store.Account{
		{ID: "1", Name: "dana", Role: access.Admin, Password: "x"},
		{ID: "2", Name: "vic", Role: access.Viewer, Password: "x"},
		{ID: "3", Name: "guest", Role: access.Admin, InvitedUntil: now.Add(time.Hour)},
	} {
		a.CreatedAt = now
		if err := n.state.CreateAccount(t.Context(), a, a.Name, false); err != nil {
			t.Fatal(err)
		}
	}
	for _, token := range []store.Token{
		{ID: "a", Name: "ci", Role: access.Admin},
		{ID: "b", Name: "short", Role: access.Admin, ExpiresAt: now.Add(time.Hour)},
		{ID: "c", Name: "reader", Role: access.Viewer},
		{ID: "d", Name: "weak", Role: access.Admin, OwnerID: "2"},
	} {
		token.CreatedAt = now
		if err := n.state.CreateToken(t.Context(), token, token.ID); err != nil {
			t.Fatal(err)
		}
	}
	card := nodeguard.Link{Name: "eth0", Kind: nodeguard.Card, Addresses: []netip.Prefix{netip.MustParsePrefix("203.0.113.5/24")}}
	state := nodeguard.State{Links: []nodeguard.Link{card}, Firewall: nodeguard.Firewall{V4: nodeguard.Open}}
	s := n.exposes(state, nil)
	if got := toCorrect(s); got != "medium admin_without_totp dana; medium node_unfiltered; medium token_endless ci" {
		t.Errorf("points = %s", got)
	}
	if !slices.Equal(s.Public, []string{"203.0.113.5"}) {
		t.Errorf("public = %v", s.Public)
	}
	state.Firewall.V4 = nodeguard.Closed
	if got := toCorrect(n.exposes(state, nil)); strings.Contains(got, "node_unfiltered") {
		t.Errorf("behind a firewall: %s", got)
	}
}

func TestAcceptARisk(t *testing.T) {
	n := newNode(t)
	ctx := access.With(t.Context(), access.Actor{Kind: access.Account, Name: "dana", Role: access.Admin})
	db := answering(5432, nodeguard.Local, "postgres")
	id := n.exposed(db).Points[0].ID
	_, err := n.AcceptRisk(ctx, id, "  ")
	n.refuses(instance.CodeInvalid, "say why", err)
	_, err = n.AcceptRisk(ctx, "none", "mine")
	n.refuses(instance.CodeNotFound, "no point", err)
	p, err := n.AcceptRisk(ctx, id, "only my own network")
	if err != nil || p.Accepted == nil || !p.Accepted.Current || p.Accepted.By.Name != "dana" {
		t.Fatalf("accepted = %+v %v", p.Accepted, err)
	}
	if got := toCorrect(n.exposed(db)); got != "(medium database_exposed postgres)" {
		t.Errorf("points = %s", got)
	}
	// It went away for a while, then came back the same.
	n.exposed()
	if got := toCorrect(n.exposed(db)); got != "(medium database_exposed postgres)" {
		t.Errorf("points = %s", got)
	}
	// Now everybody reaches it: this is not what was accepted.
	db.Zone = nodeguard.Internet
	s := n.exposed(db)
	if got := toCorrect(s); got != "high database_exposed postgres" || s.Points[0].ID != id || s.Points[0].Accepted.Reason != "only my own network" {
		t.Errorf("points = %s", got)
	}
	if p, err := n.ReopenRisk(ctx, id); err != nil || p.Accepted != nil {
		t.Errorf("reopened = %+v %v", p, err)
	}
}

func TestAlertOfASeriousPoint(t *testing.T) {
	n := newNode(t)
	n.vms.SetMissing(errors.New("libvirt is not available")) // a node for containers only has alerts too
	n.quiet()
	n.look()
	n.none("before the first look")
	db, cache := answering(5432, nodeguard.Internet, "postgres"), answering(6379, nodeguard.Internet, "redis-server")
	n.exposed(db, answering(3307, nodeguard.Local, "mysqld"))
	n.look()
	a := n.one(SecurityAlert)
	if a.Points != "database_exposed postgres" {
		t.Fatalf("alert = %+v", a)
	}
	if _, text := a.tell(notify.French); text != "Tout Internet peut joindre la base de données postgres." {
		t.Errorf("text = %s", text)
	}
	n.mark(a, true)
	n.exposed(db, cache) // one more is news
	n.look()
	if a := n.one(SecurityAlert); !a.SeenAt.IsZero() || !strings.Contains(a.Points, "redis-server") {
		t.Errorf("alert = %+v", a)
	}
	// A look that fails says nothing about what is exposed.
	if s := n.exposes(nodeguard.State{}, errors.New("no answer")); s.Problem != "no answer" {
		t.Errorf("problem = %q", s.Problem)
	}
	n.look()
	n.one(SecurityAlert)
	s := n.exposed(db)
	if _, err := n.AcceptRisk(t.Context(), s.Points[0].ID, "a test"); err != nil {
		t.Fatal(err)
	}
	n.look()
	n.none("once it is accepted")
}
