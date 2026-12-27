package core

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/reconcile"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// lab is a group whose instances start in the order db, cache, web.
func (n *node) lab(isolated bool) {
	n.t.Helper()
	n.group(GroupRequest{Name: "lab", Isolated: &isolated})
	for name, spec := range map[string]instance.Spec{"lab-db": {}, "lab-cache": {}, "web": {}} {
		if err := n.put(name, "lab", spec); err != nil {
			n.t.Fatal(err)
		}
	}
	n.order("web", 0, "lab-cache", "lab-db")
	n.order("lab-cache", 0, "lab-db")
}

func (n *node) order(name string, delay int, after ...string) {
	n.t.Helper()
	n.wait(n.Change(n.t.Context(), ChangeRequest{Name: name, Edit: func(s instance.Spec) (instance.Spec, error) {
		s.After, s.Delay = after, delay
		return s, nil
	}}))
}

// all does an action on a group, and gives how each operation ended.
func (n *node) all(action instance.Action, group string) []Operation {
	n.t.Helper()
	list, err := n.ActOnGroup(n.t.Context(), GroupActionRequest{Name: group, Action: action})
	if err != nil {
		n.t.Fatal(err)
	}
	for at := range list {
		list[at] = n.wait(list[at], nil)
	}
	return list
}

func sequence(calls []string, action string) []string {
	var out []string
	for _, c := range calls {
		if name, found := strings.CutPrefix(c, action+" "); found {
			out = append(out, name)
		}
	}
	return out
}

func TestAGroupFollowsItsOrder(t *testing.T) {
	n := newNode(t)
	n.lab(false)
	order := []string{"lab-db", "lab-cache", "web"}
	for _, step := range []struct {
		action instance.Action
		call   string
		want   []string
	}{
		{instance.Restart, "stop", order}, {instance.Stop, "stop", []string{"web", "lab-cache", "lab-db"}}, {instance.Start, "start", order},
	} {
		before := len(n.ctrs.Calls())
		for _, op := range n.all(step.action, "lab") {
			if op.Status != store.Succeeded {
				t.Errorf("%s: %+v", step.action, op)
			}
		}
		if got := sequence(n.ctrs.Calls()[before:], step.call); !slices.Equal(got, step.want) {
			t.Errorf("%s: %v", step.action, got)
		}
	}
	if list := n.all(instance.Start, "lab"); len(list) != 0 {
		t.Errorf("they all run: %+v", list)
	}
	plan, err := n.PlanGroupAction(t.Context(), GroupActionRequest{Name: "lab", Action: instance.Stop})
	if err != nil || !slices.Equal(plan.Actions, []string{"stop container web", "stop container lab-cache, after web", "stop container lab-db, after web and lab-cache"}) {
		t.Errorf("plan = %q %v", plan.Actions, err)
	}
	_, err = n.ActOnGroup(t.Context(), GroupActionRequest{Name: "gone", Action: instance.Stop})
	n.refuses(instance.CodeNotFound, "gone", err)
}

func TestAGroupStopsAtAFailure(t *testing.T) {
	n := newNode(t)
	n.lab(false)
	if err := n.put("alone", "lab", instance.Spec{}); err != nil {
		t.Fatal(err)
	}
	n.all(instance.Stop, "lab")
	n.ctrs.OnRollout(func(instance.Rollout) error { return errors.New("not healthy") }) // only those that others need
	for _, op := range n.all(instance.Start, "lab") {
		want := map[string]string{"lab-db": "not healthy", "lab-cache": reconcile.NotTried + "the start of lab-db failed", "web": reconcile.NotTried, "alone": ""}[op.Instance]
		if (op.Error == "") != (want == "") || !strings.Contains(op.Error, want) {
			t.Errorf("%s: %q", op.Instance, op.Error)
		}
	}
	if n.stateOf("web") != instance.Stopped || n.stateOf("alone") != instance.Running {
		t.Error("only what needs it stays stopped")
	}
}

func TestADelayTakesNoPlace(t *testing.T) {
	n := newNode(t)
	n.group(GroupRequest{Name: "lab"})
	names := []string{"a", "b", "c", "d", "e"} // more than work at once
	for _, name := range names {
		if err := n.put(name, "lab", instance.Spec{}); err != nil {
			t.Fatal(err)
		}
		n.order(name, 2)
	}
	n.all(instance.Stop, "lab")
	list, err := n.ActOnGroup(t.Context(), GroupActionRequest{Name: "lab", Action: instance.Start})
	if err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	n.create("other")
	if waited := time.Since(began); waited > time.Second {
		t.Errorf("another operation waited %s", waited)
	}
	for _, op := range list {
		if op = n.wait(op, nil); op.Status != store.Succeeded {
			t.Errorf("operation = %+v", op)
		}
	}
	if waited := time.Since(began); waited < 1500*time.Millisecond || waited > 6*time.Second {
		t.Errorf("they started after %s", waited)
	}
}

func TestOrderMakesSense(t *testing.T) {
	n := newNode(t)
	n.lab(false)
	change := func(name string, spec instance.Spec) error {
		_, err := n.PlanChange(t.Context(), ChangeRequest{Name: name, Edit: func(s instance.Spec) (instance.Spec, error) {
			s.After, s.Delay = spec.After, spec.Delay
			return s, nil
		}})
		return err
	}
	for words, err := range map[string]error{
		"lab-db starts after web starts after": change("lab-db", instance.Spec{After: []string{"web"}}),
		"after itself":                         change("web", instance.Spec{After: []string{"web"}}),
		"no instance of this name":             change("web", instance.Spec{After: []string{"wbe"}}),
		"given twice":                          change("web", instance.Spec{After: []string{"lab-db", "lab-db"}}),
		"3600":                                 change("web", instance.Spec{Delay: 4000}),
	} {
		n.refuses(instance.CodeInvalid, words, err)
	}
	n.act(instance.Delete, "lab-cache") // the others do not mind
	if err := change("web", instance.Spec{After: []string{"lab-cache", "lab-db"}, Delay: 5}); err != nil {
		t.Error(err)
	}
	if err := n.put("lab-cache", "lab", instance.Spec{After: []string{"web"}}); err == nil {
		t.Error("web still waits for lab-cache")
	}
}

func TestVMsStartWithTheNodeInOrder(t *testing.T) {
	n := newNode(t)
	for _, name := range []string{"first", "second", "third", "manual", "usual"} {
		n.createVM(name)
	}
	n.create("db")
	n.order("first", 0, "db")
	n.order("second", 1, "first")
	n.order("third", 0, "second")
	n.order("manual", 0, "first")
	n.act(instance.Stop, "manual")
	n.shutdown()
	for _, name := range []string{"first", "second", "third", "usual"} {
		n.vms.Alter(name, func(o *instance.Observed) { o.State = instance.Stopped })
	}
	n.host.boot = "b2"
	n.vms.Fail(instance.Start, nil)
	before := len(n.vms.Calls())
	n.boot()
	n.eventually("the VMs start", func() bool { return n.stateOf("third") == instance.Running })
	if got := sequence(n.vms.Calls()[before:], "start"); !slices.Equal(got, []string{"first", "second", "third"}) { // libvirt has the usual one
		t.Errorf("started %v", got)
	}
	n.shutdown()
	n.vms.Alter("first", func(o *instance.Observed) { o.State = instance.Stopped })
	n.boot() // only the server: whoever stopped it had a reason
	time.Sleep(200 * time.Millisecond)
	if n.stateOf("first") != instance.Stopped {
		t.Error("the node did not start again")
	}
}

func TestCopyOfAGroup(t *testing.T) {
	n := newNode(t)
	n.lab(true)
	if err := n.put("side", "lab", instance.Spec{ShareNetwork: "web"}); err != nil {
		t.Fatal(err)
	}
	ask := GroupCopyRequest{Source: "lab", Name: "essai"}
	_, _, err := n.CopyGroup(t.Context(), ask)
	n.refuses(instance.CodeRestart, "Stop the group first", err)
	n.all(instance.Stop, "lab")
	plan, err := n.PlanGroupCopy(t.Context(), ask)
	if err != nil || len(plan.Warnings) != 0 || !slices.Contains(plan.Actions, "copy container web to essai-web, in the group essai") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	g, list, err := n.CopyGroup(t.Context(), ask)
	if err != nil || g.Instances != 4 || !g.Config.Isolated {
		t.Fatalf("copy = %+v %v", g, err)
	}
	for _, op := range list {
		if op = n.wait(op, nil); op.Status != store.Succeeded {
			t.Errorf("operation = %+v", op)
		}
	}
	web, side := n.get("essai-web"), n.get("essai-side")
	if web.State != instance.Running || web.Spec.Network != "group-essai" || !slices.Equal(web.Spec.After, []string{"essai-cache", "essai-db"}) ||
		!slices.Equal(web.Spec.Aliases, []string{"web"}) || side.Spec.ShareNetwork != "essai-web" {
		t.Errorf("web = %+v, side = %+v", web.Spec, side.Spec)
	}
	_, err = n.PlanGroupCopy(t.Context(), ask)
	n.refuses(instance.CodeNameTaken, "essai", err)
	_, err = n.PlanGroupCopy(t.Context(), GroupCopyRequest{Source: "lab", Name: "default"})
	n.refuses(instance.CodeNameTaken, "default", err)
}

func TestCopyOfAGroupThatFails(t *testing.T) {
	n := newNode(t)
	n.lab(false)
	n.all(instance.Stop, "lab")
	n.ctrs.Fail(instance.Clone, errors.New("no space"))
	plan, err := n.PlanGroupCopy(t.Context(), GroupCopyRequest{Source: "lab", Name: "essai"})
	if err != nil || len(plan.Warnings) != 1 || !strings.Contains(plan.Warnings[0], "not isolated") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	_, list, err := n.CopyGroup(t.Context(), GroupCopyRequest{Source: "lab", Name: "essai"})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range list {
		if op = n.wait(op, nil); op.Status != store.Failed {
			t.Errorf("operation = %+v", op)
		}
	}
	if g := n.describe("essai"); g.Instances != 0 {
		t.Errorf("group = %+v", g)
	}
}
