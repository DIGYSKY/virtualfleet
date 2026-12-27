package core

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// house is a Compose project whose media only goes out through a VPN.
func house(n *node) {
	n.ctrs.Put(instance.Observed{EngineID: "v", Name: "maison_vpn_1", Project: "maison", Image: "gluetun", State: instance.Running})
	n.ctrs.Put(instance.Observed{EngineID: "m", Name: "maison_media_1", Project: "maison", Image: "jellyfin", State: instance.Running, NetworkOf: "v"})
	n.ctrs.Put(instance.Observed{EngineID: "d", Name: "db", Project: "maison", Image: "postgres", State: instance.Stopped})
	for name, service := range map[string]string{"maison_vpn_1": "vpn", "maison_media_1": "media"} {
		n.ctrs.SetAdoptable(name, func(a *instance.Adoptable) { a.Service, a.Files = service, []string{"/srv/maison/docker-compose.yml"} })
	}
}

func choose(names ...string) AdoptionRequest {
	req := AdoptionRequest{Group: "home", Restart: true}
	for _, name := range names {
		req.Instances = append(req.Instances, AdoptionChoice{Name: name})
	}
	return req
}

func (n *node) ended(a Adoption, err error, status AdoptionStatus) Adoption {
	n.t.Helper()
	if err != nil {
		n.t.Fatal(err)
	}
	n.eventually("the adoption is "+string(status), func() bool {
		a, err = n.Adoption(n.t.Context(), a.ID)
		return err == nil && a.Status == status
	})
	return a
}

func (n *node) external(name string) bool {
	list, err := n.Instances(n.t.Context(), Filter{Ownership: External})
	return err == nil && slices.ContainsFunc(list.Items, func(i Instance) bool { return i.Name == name })
}

func TestAdoptionPlan(t *testing.T) {
	n := newNode(t)
	house(n)
	plan, err := n.PlanAdoption(t.Context(), choose("maison_media_1", "db", "maison_vpn_1"))
	if err != nil || len(plan.Problems) != 0 {
		t.Fatalf("plan = %+v %v", plan, err)
	}
	var order []string
	for _, i := range plan.Items {
		order = append(order, i.As)
	}
	if !slices.Equal(order, []string{"db", "vpn", "media"}) {
		t.Errorf("order = %v", order)
	}
	vpn, media := plan.Items[1], plan.Items[2]
	if !slices.Equal(vpn.Sharers, []string{"media"}) || media.Holder != "vpn" || media.Spec.ShareNetwork != "vpn" {
		t.Errorf("network: %+v %+v", vpn.Sharers, media)
	}
	if plan.Items[0].Pause != 0 || vpn.Pause != 10*time.Second || media.Pause != 20*time.Second || plan.Pause != media.Pause {
		t.Errorf("pauses = %v %v %v", plan.Items[0].Pause, vpn.Pause, media.Pause)
	}
	if len(plan.Projects) != 1 || len(plan.Projects[0].Rest) != 0 {
		t.Errorf("projects = %+v", plan.Projects)
	}
	if len(n.ctrs.Calls()) != 0 {
		t.Errorf("a plan changed something: %v", n.ctrs.Calls())
	}

	for name, code := range map[string]string{"maison_media_1": ProblemHolder, "maison_vpn_1": ProblemSharer} {
		plan, err := n.PlanAdoption(t.Context(), choose(name))
		if err != nil || len(plan.Problems) != 1 || plan.Problems[0].Code != code {
			t.Errorf("%s alone: %+v %v", name, plan.Problems, err)
		}
		if _, err := n.Adopt(t.Context(), choose(name)); instance.CodeOf(err) != instance.CodeInvalid {
			t.Errorf("%s alone was adopted: %v", name, err)
		}
	}
	req := choose("maison_vpn_1", "maison_media_1")
	req.Restart = false
	if _, err := n.Adopt(t.Context(), req); instance.CodeOf(err) != instance.CodeRestart {
		t.Errorf("without an agreement: %v", err)
	}
}

func TestNamesOfAdopted(t *testing.T) {
	names := newNames{"db": "", "web": "other", "my-app": "other"}
	for _, c := range []struct{ name, service, want string }{
		{"nginx", "", "nginx"},
		{"maison-vpn-1", "vpn", "maison-vpn-1"},
		{"maison_vpn_1", "vpn", "vpn"},
		{"site_db_1", "db", "site-db-1"},
		{"Web", "", "web-2"},
		{"my_app", "", "my-app-2"}, // the other one still has it
		{"3proxy", "", "i-3proxy"},
		{"_", "", "instance"},
		{"a_-replica-_b", "", "a-b"},
		{strings.Repeat("A", 80), "", strings.Repeat("a", 50)},
	} {
		got := names.propose(Instance{Name: c.name, EngineID: "this"}, c.service)
		if got != c.want || checkName("name", got) != nil {
			t.Errorf("%q (%s) becomes %q, want %q", c.name, c.service, got, c.want)
		}
	}
}

func TestAdoption(t *testing.T) {
	n := newNode(t)
	house(n)
	release := n.ctrs.Block()
	a, err := n.Adopt(t.Context(), choose("maison_vpn_1", "maison_media_1", "db"))
	if err != nil {
		t.Fatal(err)
	}
	n.eventually("the first step begins", func() bool { return len(n.ctrs.Calls()) == 1 })
	if n.external("maison_media_1") || n.external("db") {
		t.Error("an instance shows twice during its adoption")
	}
	if i := n.get("media"); i.State != instance.Running || i.Drift != "" || i.Holder != "vpn" {
		t.Errorf("media waits: %+v", i.Instance)
	}
	_, err = n.Act(t.Context(), ActionRequest{Name: "db", Action: instance.Delete})
	if instance.CodeOf(err) != instance.CodeBusy {
		t.Errorf("deleted during its adoption: %v", err)
	}
	release()
	n.ended(a, nil, AdoptionDone)
	if got, want := n.ctrs.Calls(), []string{"adopt vpn", "adopt media", "adopt db", "settle vpn", "settle media", "settle db"}; !slices.Equal(got, want) {
		t.Errorf("steps = %v", got)
	}
	media := n.get("media")
	if media.Ownership != Managed || media.Group != "home" || media.State != instance.Running || media.Spec.ShareNetwork != "vpn" || media.Drift != "" {
		t.Errorf("media = %+v", media.Instance)
	}
	if db := n.get("db"); db.State != instance.Stopped || db.Drift != "" || db.Wanted != instance.Stopped {
		t.Errorf("db = %+v", db.Instance)
	}
	if n.ctrs.Get("vpn-vf-old") != nil {
		t.Error("the old container is still there")
	}
	n.act(instance.Stop, "media") // it is an instance like the others
	if _, err := n.UndoAdoption(t.Context(), a.ID); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("undone after the end: %v", err)
	}
}

func TestAdoptionFails(t *testing.T) {
	n := newNode(t)
	house(n)
	n.ctrs.Fail(instance.Adopt, errors.New("no answer"))
	a, err := n.Adopt(t.Context(), choose("maison_vpn_1", "maison_media_1"))
	a = n.ended(a, err, AdoptionPaused)
	if !strings.Contains(a.Items[0].Failure, "no answer") || a.Items[1].Failure != "" || !a.CanUndo {
		t.Errorf("paused = %+v", a)
	}
	n.shutdown() // a pause outlives the server
	n.boot()
	n.ctrs.Fail(instance.Adopt, nil)
	n.ctrs.Fail(instance.Settle, errors.New("in use"))
	a, err = n.RetryAdoption(t.Context(), a.ID)
	a = n.ended(a, err, AdoptionPaused)
	if a.Items[0].Step != instance.Adopt || a.Items[1].Step != instance.Adopt || a.Items[0].Failure == "" {
		t.Errorf("paused again = %+v", a)
	}

	a, err = n.UndoAdoption(t.Context(), a.ID)
	n.ended(a, err, AdoptionUndone)
	if !n.external("maison_vpn_1") || !n.external("maison_media_1") {
		t.Error("the instances are not back")
	}
	if o := n.ctrs.Get("maison_media_1"); o == nil || o.State != instance.Running || o.Marker != nil {
		t.Errorf("media = %+v", o)
	}
	if list, err := n.state.Instances(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("VirtualFleet still manages %v %v", list, err)
	}
	a, err = n.Adopt(t.Context(), choose("maison_vpn_1", "maison_media_1")) // nothing keeps from trying again
	n.ctrs.Fail(instance.Settle, nil)
	n.ended(a, err, AdoptionDone)
}

// Someone removes the original while the adoption is on hold: the copy is all that
// is left, and an undo must end nevertheless.
func TestUndoWithoutTheOriginal(t *testing.T) {
	n := newNode(t)
	house(n)
	a, err := n.Adopt(t.Context(), choose("maison_vpn_1", "maison_media_1"))
	if err != nil {
		t.Fatal(err)
	}
	n.ctrs.Fail(instance.Settle, errors.New("in use"))
	a = n.ended(a, nil, AdoptionPaused)
	n.ctrs.Remove("vpn-vf-old")
	a, err = n.UndoAdoption(t.Context(), a.ID)
	a = n.ended(a, err, AdoptionUndone)
	if a.Items[0].Step != instance.Settle || a.Items[1].Step != instance.Release {
		t.Errorf("steps = %+v", a.Items)
	}
	if vpn := n.get("vpn"); vpn.Ownership != Managed {
		t.Errorf("vpn = %+v", vpn.Instance)
	}
	n.act(instance.Stop, "vpn") // nothing holds it any more
}

// An orphan is not recreated: it would stay on the network of a container that
// is gone.
func TestAnOrphanKeepsItsNetwork(t *testing.T) {
	n := newNode(t)
	n.ctrs.Put(instance.Observed{EngineID: "h", Name: "holder", State: instance.Running})
	n.ctrs.Put(instance.Observed{EngineID: "o", Name: "lost", State: instance.Running, NetworkOf: "h", Marker: &instance.Marker{ID: "old-id"}})
	for _, req := range []AdoptionRequest{choose("holder"), choose("holder", "lost")} {
		plan, err := n.PlanAdoption(t.Context(), req)
		if err != nil || len(plan.Problems) != 1 || plan.Problems[0].Code != ProblemOccupied || plan.Problems[0].Other != "lost" {
			t.Errorf("problems = %+v %v", plan.Problems, err)
		}
	}
}

// A setting that VirtualFleet would refuse keeps none of the others from changing.
func TestChangeWhatBreaksARule(t *testing.T) {
	before := instance.Spec{Image: "x", Hostname: "my_app"}
	after := before
	after.Memory = 1 << 30
	if err := checkChanged(instance.Container, before, &after); err != nil {
		t.Errorf("another setting: %v", err)
	}
	after.Hostname = "your_app"
	if err := checkChanged(instance.Container, before, &after); err == nil {
		t.Error("the setting itself was accepted")
	}
}

func TestAdoptVMAndOrphan(t *testing.T) {
	n := newNode(t)
	id := "6d2f3f3e-1b5a-4c58-9f43-0a2f6a2f1c11"
	n.vms.Put(instance.Observed{EngineID: id, Name: "nas", State: instance.Running, VCPU: 2, Memory: 1 << 30})
	n.ctrs.Put(instance.Observed{EngineID: "o", Name: "lost", State: instance.Running, Marker: &instance.Marker{ID: "old-id"}})
	req := choose("nas", "lost")
	req.Restart = false // nothing stops
	a, err := n.Adopt(t.Context(), req)
	n.ended(a, err, AdoptionDone)
	if vm := n.get("nas"); vm.ID != id || vm.Ownership != Managed || vm.Drift != "" {
		t.Errorf("nas = %+v", vm.Instance)
	}
	if lost := n.get("lost"); lost.ID != "old-id" || lost.EngineID != "o" || lost.Drift != "" {
		t.Errorf("lost = %+v", lost.Instance)
	}
}
