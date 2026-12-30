package api

import (
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func mapSlice[A, B any](in []A, convert func(A) B) []B {
	out := make([]B, len(in)) // never nil: JSON must show [], not null
	for i, v := range in {
		out[i] = convert(v)
	}
	return out
}

func optionalTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func checkType(t apiv1.InstanceType) error {
	if t != "" && !t.Valid() {
		return instance.Errorf(instance.CodeInvalid, "unknown type %q: use vm or ctr", t)
	}
	return nil
}

func checkOwnership(o apiv1.Ownership) error {
	if o != "" && !o.Valid() {
		return instance.Errorf(instance.CodeInvalid, "unknown ownership %q: use managed, external or orphan", o)
	}
	return nil
}

func toNode(n core.Node) apiv1.Node {
	return apiv1.Node{
		Name: n.Name, Address: n.Address, Version: n.Version,
		Engines: mapSlice(n.Engines, func(e instance.EngineStatus) apiv1.EngineStatus {
			return apiv1.EngineStatus{
				Engine: apiv1.Engine(e.Engine), Available: e.Available, Installed: e.Installed, Version: e.Version, Error: e.Error,
			}
		}),
	}
}

func toInstance(i core.Instance) apiv1.Instance {
	return apiv1.Instance{
		Name: i.Name, Type: apiv1.InstanceType(i.Kind), Ownership: apiv1.Ownership(i.Ownership),
		State: apiv1.InstanceState(i.State), Group: i.Group, Id: i.ID, EngineId: i.EngineID,
		Project: i.Project, Image: i.Image, Vcpu: i.VCPU, Memory: i.Memory, Addresses: i.Addresses,
		Ports: mapSlice(i.Ports, toPort), Drift: i.Drift, Health: apiv1.InstanceHealth(i.Health), CreatedAt: optionalTime(i.CreatedAt),
		Origin: i.Origin, Description: i.Description, Tags: i.Tags, Protected: i.Protected, Pending: i.Pending, Holder: i.Holder, Parent: i.Within,
		Exportable: apiv1.DatabaseEngine(i.Exportable()),
		Inside:     mapSlice(i.Runs, func(k instance.Kind) apiv1.InstanceType { return apiv1.InstanceType(k) }),
	}
}

func toDetail(d core.InstanceDetails) apiv1.InstanceDetail {
	i := toInstance(d.Instance)
	out := apiv1.InstanceDetail{
		Name: i.Name, Type: i.Type, Ownership: i.Ownership, State: i.State, Group: i.Group, Id: i.Id,
		EngineId: i.EngineId, Project: i.Project, Image: i.Image, Vcpu: i.Vcpu, Memory: i.Memory,
		Addresses: i.Addresses, Ports: i.Ports, Drift: i.Drift, Health: apiv1.InstanceDetailHealth(i.Health), CreatedAt: i.CreatedAt,
		Origin: i.Origin, Description: i.Description, Tags: i.Tags, Protected: i.Protected, Pending: i.Pending, Holder: i.Holder, Parent: i.Parent, Inside: i.Inside, Exportable: i.Exportable, Engines: mapSlice(d.Inside, toInnerEngine),

		WantedState: apiv1.InstanceState(d.Wanted),
		StartedAt:   optionalTime(d.Details.StartedAt),
		Restart:     d.Details.Restart,
		Restarts:    d.Details.Restarts,
		Networks: mapSlice(d.Details.Networks, func(a instance.Attachment) apiv1.Attachment {
			return apiv1.Attachment{Name: a.Network, Address: a.Address, Mac: a.MAC, Reserved: a.Reserved, Fixed: a.Fixed}
		}),
		User:          d.Details.User,
		PasswordLogin: passwordLogin(d),
		GuestAgent:    apiv1.InstanceDetailGuestAgent(d.Details.Agent),
		Consoles:      mapSlice(d.Details.Consoles, func(m instance.ConsoleMode) apiv1.ConsoleMode { return apiv1.ConsoleMode(m) }),

		Volumes:    mapSlice(d.Details.Mounts, toMount),
		Scripts:    mapSlice(d.Scripts, toScriptRun),
		Operations: mapSlice(d.Operations, toOperation),
		Events:     mapSlice(d.Events, toEvent),
	}
	if u := d.Details.Usage; u != nil {
		out.Usage = &apiv1.Usage{CpuSeconds: u.CPUSeconds, Memory: u.Memory, Disk: u.Disk}
	}
	if e := d.Details.LastExit; e != nil {
		out.LastExit = &apiv1.Exit{Code: e.Code, OutOfMemory: e.OutOfMemory, At: e.At}
	}
	return out
}

// passwordLogin is nil when VirtualFleet does not know the accounts of the instance.
func passwordLogin(d core.InstanceDetails) *bool {
	if d.Kind != instance.VM || d.Spec == nil || d.Spec.Source != "" && d.Spec.Source != instance.SourceImage {
		return nil
	}
	return &d.PasswordLogin
}

func toInnerEngine(e core.EngineInside) apiv1.InnerEngine {
	out := apiv1.InnerEngine{Type: apiv1.InstanceType(e.Kind), Engine: apiv1.Engine(e.Engine), State: apiv1.InnerReady, Error: e.Failure}
	switch {
	case e.Off:
		out.State = apiv1.InnerOff
	case e.Failure != "":
		out.State = apiv1.InnerFailed
	}
	return out
}

func toLogLine(l instance.LogLine) apiv1.LogLine {
	return apiv1.LogLine{Time: optionalTime(l.Time), Source: apiv1.LogLineSource(l.Source), Text: l.Text}
}

func toPort(p instance.Port) apiv1.Port {
	return apiv1.Port{
		HostIp: p.HostIP, Host: int(p.Host), Container: int(p.Container), Protocol: apiv1.PortProtocol(p.Protocol),
	}
}

func toMount(m instance.Mount) apiv1.Mount {
	return apiv1.Mount{Source: m.Source, Target: m.Target, ReadOnly: m.ReadOnly}
}

func toOperation(o core.Operation) apiv1.Operation {
	var actor *apiv1.Actor
	if o.Actor.Kind != "" {
		actor = new(toActor(o.Actor))
	}
	return apiv1.Operation{
		Id: o.ID, Actor: actor, Action: apiv1.OperationAction(o.Action), Instance: o.Instance, Type: apiv1.InstanceType(o.Kind),
		Status: apiv1.OperationStatus(o.Status), Error: o.Error, CreatedAt: o.CreatedAt,
		FinishedAt: optionalTime(o.FinishedAt), Warnings: o.Warnings,
	}
}

func toEvent(e core.Event) apiv1.Event {
	return apiv1.Event{
		Time: e.Time, Kind: apiv1.EventKind(e.Kind), Action: e.Action, Instance: e.Instance,
		Type: apiv1.InstanceType(e.Type), Entrypoint: e.Entrypoint, App: e.App, Group: e.Group, Routine: e.Routine,
	}
}

func toImage(i instance.Image) apiv1.Image {
	return apiv1.Image{Name: i.Name, Title: i.Title, Description: i.Description, Official: i.Official, User: i.User}
}
