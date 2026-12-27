package core

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// done waits for the success of an operation.
func (n *node) done(op Operation, err error) {
	n.t.Helper()
	if op = n.wait(op, err); op.Status != store.Succeeded {
		n.t.Fatalf("operation = %+v", op)
	}
}

func (n *node) snapshots(name string) []Snapshot {
	n.t.Helper()
	list, err := n.Snapshots(n.t.Context(), name)
	if err != nil {
		n.t.Fatal(err)
	}
	return list
}

func (n *node) alter(name string, change func(*instance.Spec)) error {
	n.t.Helper()
	op, err := n.Change(n.t.Context(), ChangeRequest{Name: name, Restart: true, Edit: edit(change)})
	if err == nil {
		n.done(op, nil)
	}
	return err
}

func TestGoingBackToASnapshot(t *testing.T) {
	n := newNode(t)
	n.createVM("web")
	n.vms.Write("web", "version 1")
	before := SnapshotRequest{Instance: "web", Name: "before"}
	n.done(n.AddSnapshot(t.Context(), before))
	if n.get("web").State != instance.Running || n.vms.Data("web") != "version 1" {
		t.Fatal("a snapshot changed the VM")
	}
	n.vms.Write("web", "version 2")
	if err := n.alter("web", func(s *instance.Spec) { s.VCPU, s.Description = 4, "the shop" }); err != nil {
		t.Fatal(err)
	}

	plan, err := n.PlanRevert(t.Context(), before)
	if err != nil || !slices.Equal(plan.Interrupts, []string{"web"}) || !strings.Contains(strings.Join(plan.Actions, "\n"), "keep what it holds now") || len(plan.Changes) != 1 {
		t.Fatalf("plan = %+v %v", plan, err)
	}
	if _, err := n.RevertSnapshot(t.Context(), before); instance.CodeOf(err) != instance.CodeRestart {
		t.Fatalf("a return that stops something = %v", err)
	}
	if n.vms.Data("web") != "version 2" || len(n.snapshots("web")) != 1 {
		t.Fatal("a refused return changed something")
	}
	before.Restart = true
	n.done(n.RevertSnapshot(t.Context(), before))
	got := n.get("web")
	if n.vms.Data("web") != "version 1" || got.Spec.VCPU == 4 || got.Description != "the shop" || got.State != instance.Running {
		t.Errorf("after the return: %q %+v", n.vms.Data("web"), got)
	}

	// What it had is still there, and can come back.
	list := n.snapshots("web")
	if len(list) != 2 || !list[0].Auto || list[0].Status != SnapshotReady || !list[0].Off || list[0].ExpiresAt.Before(time.Now().Add(6*day)) {
		t.Fatalf("snapshots = %+v", list)
	}
	n.done(n.RevertSnapshot(t.Context(), SnapshotRequest{Instance: "web", Name: list[0].Name, Restart: true, NoSafety: true}))
	if n.vms.Data("web") != "version 2" || n.get("web").Spec.VCPU != 4 || len(n.snapshots("")) != 2 {
		t.Errorf("the other snapshot gave %q", n.vms.Data("web"))
	}
}

func TestWhatHasNoSnapshot(t *testing.T) {
	n := newNode(t)
	n.destinationAt("nas")
	n.create("ctr")
	n.createVM("web")
	n.vms.Put(instance.Observed{EngineID: "x", Name: "other", State: instance.Running})
	add := func(name, snapshot string) error {
		_, err := n.AddSnapshot(t.Context(), SnapshotRequest{Instance: name, Name: snapshot})
		return err
	}
	if err := add("ctr", "one"); err == nil || !strings.Contains(err.Error(), "make a backup") {
		t.Errorf("a container = %v", err)
	}
	if err := add("other", "one"); instance.CodeOf(err) != instance.CodeNotFound {
		t.Errorf("what VirtualFleet does not manage = %v", err)
	}
	if err := add("web", "Not a name"); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a bad name = %v", err)
	}
	b := n.backup("web")
	if err := n.alter("web", func(s *instance.Spec) { s.Disks = []*instance.Disk{{Name: "data", Size: 1 << 30}} }); err != nil {
		t.Fatal(err)
	}
	n.done(n.AddSnapshot(t.Context(), SnapshotRequest{Instance: "web", Name: "one"}))
	if err := add("web", "one"); instance.CodeOf(err) != instance.CodeNameTaken {
		t.Errorf("a name taken = %v", err)
	}

	// The files that it needs stay.
	if err := n.alter("web", func(s *instance.Spec) { s.Disks = nil }); err == nil || !strings.Contains(err.Error(), "snapshots") {
		t.Errorf("a disk that leaves = %v", err)
	}
	if _, err := n.PlanRestoreBackup(t.Context(), RestoreRequest{ID: b.ID}); err == nil || !strings.Contains(err.Error(), "snapshots") {
		t.Errorf("a restore in place = %v", err)
	}
	if _, err := n.PlanRestoreBackup(t.Context(), RestoreRequest{ID: b.ID, As: "web2"}); err != nil {
		t.Errorf("a restore beside = %v", err)
	}
	if plan, err := n.PlanAction(t.Context(), ActionRequest{Name: "web", Action: instance.Delete}); err != nil || !slices.Contains(plan.Actions, "delete its snapshots (1)") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.done(n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Delete}))
	if list := n.snapshots(""); len(list) != 0 {
		t.Errorf("the VM is gone, and its snapshots stay: %+v", list)
	}
}

func TestFailuresOfSnapshots(t *testing.T) {
	n := newNode(t)
	n.createVM("web")
	n.vms.Write("web", "good")
	one := SnapshotRequest{Instance: "web", Name: "one", Restart: true}

	n.vms.Fail(instance.Snapshot, errors.New("no room"))
	op, err := n.AddSnapshot(t.Context(), one)
	if err != nil {
		t.Fatal(err)
	}
	if op = n.wait(op, nil); op.Status != store.Failed || len(n.snapshots("web")) != 0 {
		t.Errorf("operation = %+v, snapshots = %+v", op, n.snapshots("web"))
	}
	n.vms.Fail(instance.Snapshot, nil)
	n.done(n.AddSnapshot(t.Context(), one))
	n.vms.Write("web", "better")

	// Nothing is lost when what is there cannot be kept first.
	n.vms.Fail(instance.Snapshot, errors.New("no room"))
	if op, err = n.RevertSnapshot(t.Context(), one); err != nil {
		t.Fatal(err)
	}
	if op = n.wait(op, nil); op.Status != store.Failed || !strings.Contains(op.Error, "nothing was changed") {
		t.Errorf("operation = %+v", op)
	}
	if n.vms.Data("web") != "better" || n.get("web").State != instance.Running {
		t.Errorf("after a failure: %q %s", n.vms.Data("web"), n.get("web").State)
	}
	n.eventually("the one that was never made is forgotten", func() bool { return len(n.snapshots("web")) == 1 })
	n.vms.Fail(instance.Snapshot, nil)

	n.vms.Fail(instance.Revert, errors.New("no luck"))
	if op, err = n.RevertSnapshot(t.Context(), one); err != nil {
		t.Fatal(err)
	}
	if op = n.wait(op, nil); op.Status != store.Failed || n.vms.Data("web") != "better" || n.get("web").State != instance.Running {
		t.Errorf("operation = %+v, data = %q", op, n.vms.Data("web"))
	}
	n.vms.Fail(instance.Revert, nil)

	// libvirt lost it, or does not answer.
	n.vms.Fail("snapshots", errors.New("silence"))
	if list := n.snapshots("web"); list[0].Status != SnapshotUnknown {
		t.Errorf("snapshots = %+v", list)
	}
	if _, err := n.RevertSnapshot(t.Context(), one); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("without an answer = %v", err)
	}
	n.vms.Fail("snapshots", nil)
}

func TestDeletingSnapshots(t *testing.T) {
	n := newNode(t)
	n.createVM("web")
	req := func(name string) SnapshotRequest { return SnapshotRequest{Instance: "web", Name: name, Restart: true} }
	n.vms.Write("web", "1")
	n.done(n.AddSnapshot(t.Context(), req("one")))
	n.vms.Write("web", "2")
	n.done(n.AddSnapshot(t.Context(), req("two")))
	n.vms.Write("web", "3")
	n.done(n.RevertSnapshot(t.Context(), SnapshotRequest{Instance: "web", Name: "one", Restart: true, NoSafety: true}))
	if _, err := n.DeleteSnapshot(t.Context(), req("one")); err == nil || !strings.Contains(err.Error(), "(two)") {
		t.Errorf("a snapshot that two others need = %v", err)
	}
	n.done(n.DeleteSnapshot(t.Context(), req("two")))
	n.vms.Fail("check-drop-snapshot", instance.Errorf(instance.CodeInvalid, "AppArmor says no"))
	_, planned := n.PlanDeleteSnapshot(t.Context(), req("one"))
	if _, err := n.DeleteSnapshot(t.Context(), req("one")); instance.CodeOf(err) != instance.CodeInvalid || instance.CodeOf(planned) != instance.CodeInvalid {
		t.Errorf("a snapshot that cannot be merged = %v, planned %v", err, planned)
	}
	if list := n.snapshots("web"); len(list) != 1 || list[0].Status != SnapshotReady {
		t.Errorf("after a refusal, snapshots = %+v", list)
	}
	n.vms.Fail("check-drop-snapshot", nil)
	n.done(n.DeleteSnapshot(t.Context(), req("one")))
	if n.vms.Data("web") != "1" || len(n.snapshots("web")) != 0 {
		t.Errorf("data = %q, snapshots = %+v", n.vms.Data("web"), n.snapshots("web"))
	}

	// Those made before a return leave by themselves.
	i, err := n.state.InstanceByName(t.Context(), "web")
	if err != nil {
		t.Fatal(err)
	}
	old := store.Snapshot{ID: "01a2a59a-b157-7974-b4f6-141a57d01e35", InstanceID: i.ID, Name: "before-x", Auto: true, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(-time.Minute)}
	op := newOperation(t.Context(), i, instance.Snapshot, store.Params{Snapshot: old.ID}, time.Now())
	n.done(n.beginSnapshot(t.Context(), &old, store.Step{Operation: op}))
	n.eventually("the old snapshot is deleted", func() bool { return len(n.snapshots("web")) == 0 })
	target, err := n.state.Managed(t.Context(), i.ID)
	if err != nil {
		t.Fatal(err)
	}
	if left, err := n.local.Snapshots(t.Context(), target); err != nil || len(left) != 0 {
		t.Errorf("libvirt still has %+v %v", left, err)
	}
}
