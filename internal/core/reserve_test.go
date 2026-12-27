package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func TestKeepTheAddressOfAVM(t *testing.T) {
	n := newNode(t)
	n.createVM("web")
	n.createVM("db")
	reserve := func(name, address string) ChangeRequest {
		return ChangeRequest{Name: name, Edit: edit(func(s *instance.Spec) { s.ReservedIP = address })}
	}
	_, err := n.PlanChange(t.Context(), reserve("web", "current"))
	n.refuses(instance.CodeInvalid, "is not known yet", err)
	n.vms.Plug("web", instance.Attachment{Network: "default", Address: "10.0.0.9, 2001:db8::9", MAC: "52:54:00:00:00:01"})

	plan, err := n.PlanChange(t.Context(), reserve("web", "current"))
	if err != nil || len(plan.Interrupts) > 0 || !slices.Equal(plan.Actions, []string{"change reserved_ip from the default to 10.0.0.9, at once"}) {
		t.Errorf("plan = %+v %v", plan, err)
	}
	if op := n.wait(n.Change(t.Context(), reserve("web", "current"))); op.Status != store.Succeeded {
		t.Fatalf("change: %+v", op)
	}
	if d := n.get("web"); d.Spec.ReservedIP != "10.0.0.9" || d.Pending || d.Details.Networks[0].Reserved != "10.0.0.9" {
		t.Errorf("after: %+v %+v", d.Spec, d.Details.Networks)
	}
	_, err = n.PlanChange(t.Context(), reserve("db", "10.0.0.9"))
	n.refuses(instance.CodeInvalid, `10.0.0.9 is the address of "web"`, err)
	_, err = n.PlanChange(t.Context(), reserve("db", "10.0.0.66"))
	n.refuses(instance.CodeInvalid, "something has the address", err)
	_, err = n.PlanChange(t.Context(), reserve("db", "10.0.0.9/24"))
	n.refuses(instance.CodeInvalid, "without its mask", err)
	_, err = n.PlanChange(t.Context(), reserve("db", "fd00::9"))
	n.refuses(instance.CodeInvalid, "an IPv4 address", err)

	// It is about this VM and this network.
	n.wait(n.Act(t.Context(), ActionRequest{Name: "web", Action: instance.Stop}))
	if copied, err := n.PlanClone(t.Context(), CloneRequest{Source: "web", Name: "copy"}); err != nil || !slices.Contains(copied.Actions, "leave the reserved address to the original") {
		t.Errorf("clone = %+v %v", copied, err)
	}
	plan, err = n.PlanChange(t.Context(), ChangeRequest{Name: "web", Edit: edit(func(s *instance.Spec) { s.Network = "lab" })})
	if err != nil || !slices.ContainsFunc(plan.Actions, func(a string) bool { return strings.HasPrefix(a, "change reserved_ip from 10.0.0.9 to the default") }) {
		t.Errorf("another network: %+v %v", plan, err)
	}
	_, err = n.PlanChange(t.Context(), reserve("web", "current"))
	n.refuses(instance.CodeInvalid, "does not run", err)

	if op := n.wait(n.Change(t.Context(), reserve("web", ""))); op.Status != store.Succeeded || n.get("web").Spec.ReservedIP != "" {
		t.Errorf("cancel: %+v", op)
	}
}

func TestReserveTheAddressOfANewVM(t *testing.T) {
	n := newNode(t)
	create := func(kind instance.Kind, change func(*instance.Spec)) error {
		spec := instance.Spec{Image: "debian-13", Disk: 10 << 30, ReservedIP: "10.0.0.20"}
		if kind == instance.Container {
			spec.Image, spec.Disk = "nginx", 0
		}
		change(&spec)
		_, err := n.PlanCreate(t.Context(), CreateRequest{Name: "web", Kind: kind, Spec: spec})
		return err
	}
	if err := create(instance.VM, func(*instance.Spec) {}); err != nil {
		t.Error(err)
	}
	n.refuses(instance.CodeInvalid, "no address yet", create(instance.VM, func(s *instance.Spec) { s.ReservedIP = "current" }))
	n.refuses(instance.CodeInvalid, "has a fixed address", create(instance.VM, func(s *instance.Spec) { s.IP = "10.0.0.20/24" }))
	n.refuses(instance.CodeInvalid, "reserved_ip only applies to a VM", create(instance.Container, func(*instance.Spec) {}))
}

func TestAVMThatComesBackKeepsItsAddress(t *testing.T) {
	now := instance.Spec{ReservedIP: "10.0.0.9"}
	for name, c := range map[string]struct {
		then instance.Spec
		want string
	}{
		"same network":   {instance.Spec{Network: "default", ReservedIP: "10.0.0.7"}, "10.0.0.9"},
		"other network":  {instance.Spec{Network: "lab", ReservedIP: "10.0.0.7"}, ""},
		"fixed since":    {instance.Spec{IP: "10.0.0.5/24"}, ""},
		"nothing before": {instance.Spec{}, "10.0.0.9"},
	} {
		if keepReserved(now, &c.then); c.then.ReservedIP != c.want {
			t.Errorf("%s: %q", name, c.then.ReservedIP)
		}
	}
}
