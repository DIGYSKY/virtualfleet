package core

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/inside"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// An instance may run others, on engines of its own: containers in a VM, VMs in
// a VM, and containers in a container (ADR-0023). One level, and no more.

const (
	dockerData     = "/var/lib/docker"
	dockerSuffix   = "-docker"
	dockerInDocker = "docker:29-dind"
)

// EngineInside is an engine that an instance runs, for VirtualFleet to use.
type EngineInside struct {
	Kind    instance.Kind // what it runs
	Engine  instance.Engine
	Off     bool   // the instance is stopped
	Failure string // why it does not answer, if it does not
}

// checkInstanceName applies the rules to a name that may have a parent.
func checkInstanceName(full string) error {
	parent, name := instance.SplitName(full)
	if parent != "" || strings.HasPrefix(full, "/") {
		if err := checkName("name", parent); err != nil {
			return err
		}
	}
	return checkName("name", name)
}

// parent finds the instance that a name says to look in. It returns nothing for
// a name of the node.
func (v view) parent(full string, kind instance.Kind) (*Instance, error) {
	name, _ := instance.SplitName(full)
	if name == "" {
		return nil, nil //nolint:nilnil // the node is an answer
	}
	p, err := v.own(name)
	switch {
	case err != nil:
		return nil, err
	case p.Parent != "":
		return nil, invalid("%q already runs in another instance: nothing can be created inside it", name)
	case !slices.Contains(p.record.Spec.Inside, kind):
		return nil, invalid("%q does not run instances of type %s: turn that on in its settings first", name, kind)
	}
	return &p, v.answers(p, kind)
}

// answers says why an engine inside an instance cannot be used now.
func (v view) answers(parent Instance, kind instance.Kind) error {
	in, known := v.inside[parent.ID]
	failure := in.Failures[instance.EngineOf(kind)]
	switch {
	case in.Off:
		return instance.Errorf(instance.CodeUnavailable, "%q does not run: start it first", parent.Name)
	case failure != "":
		return instance.Errorf(instance.CodeUnavailable, "%s does not answer in %q: %s", instance.EngineOf(kind), parent.Name, failure)
	case !known:
		return instance.Errorf(instance.CodeUnavailable, "%s does not answer in %q yet", instance.EngineOf(kind), parent.Name)
	}
	return nil
}

// reachable makes sure that an instance can receive orders: one inside another
// needs it to run.
func (s *Service) reachable(ctx context.Context, i store.Instance) error {
	if i.ParentID == "" {
		return nil
	}
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	p := slices.IndexFunc(v.instances, func(p Instance) bool { return p.ID == i.ParentID })
	if p < 0 {
		return instance.Errorf(instance.CodeNotFound, "%q has just been deleted", i.Name)
	}
	return v.answers(v.instances[p], i.Kind)
}

// checkForget only lets go of what cannot be deleted for good.
func (s *Service) checkForget(ctx context.Context, i store.Instance) error {
	v, err := s.look(ctx)
	if err != nil {
		return err
	}
	if !v.silent(i.Name, i.Kind) {
		return invalid("%q can be deleted for good: only an instance whose engine does not answer, inside another one, can be forgotten", i.Name)
	}
	return nil
}

// within gives the right to look in the parent of an instance, if it has one.
func (s *Service) within(ctx context.Context, parentID string) (instance.Managed, error) {
	if parentID == "" {
		return instance.Managed{}, nil
	}
	return s.store.Managed(ctx, parentID)
}

// onNode lists the instances that use the engines of the node itself.
func (s *Service) onNode(ctx context.Context) ([]store.Instance, error) {
	list, err := s.store.Instances(ctx)
	return slices.DeleteFunc(list, func(i store.Instance) bool { return i.ParentID != "" }), err
}

// children lists what runs inside an instance, managed or not.
func (v view) children(parentID string) []Instance {
	var out []Instance
	for _, i := range v.instances {
		if parentID != "" && i.Parent == parentID {
			out = append(out, i)
		}
	}
	return out
}

// silent says whether an instance runs inside another whose engine does not
// answer: that it is missing from the view means nothing.
func (v view) silent(name string, kind instance.Kind) bool {
	parent, _ := instance.SplitName(name)
	if parent == "" {
		return false
	}
	p, err := v.own(parent)
	return err == nil && v.inside[p.ID].Failures[instance.EngineOf(kind)] != ""
}

// mute says whether the engine of an instance does not answer.
func (v view) mute(i Instance) bool {
	failures := v.failures
	if i.Parent != "" {
		failures = v.inside[i.Parent].Failures
	}
	return failures[instance.EngineOf(i.Kind)] != ""
}

// engines describes the engines inside an instance.
func (v view) engines(i Instance) []EngineInside {
	if i.record == nil {
		return nil
	}
	in := v.inside[i.ID]
	var out []EngineInside
	for _, kind := range i.record.Spec.Inside {
		engine := instance.EngineOf(kind)
		out = append(out, EngineInside{Kind: kind, Engine: engine, Off: in.Off, Failure: in.Failures[engine]})
	}
	return out
}

// touched tells what an action on an instance does to what runs inside it: the
// lines of the plan, the names of those that stop, and whether there may be
// others (EF-136).
func (v view) touched(parent Instance, action instance.Action) (lines, stops []string, unlisted bool) {
	verb := map[instance.Action]string{instance.Stop: "stop", instance.Delete: "delete"}[action]
	if verb == "" {
		verb = "restart"
	}
	for _, i := range v.children(parent.ID) {
		if action != instance.Delete && !i.runs() {
			continue
		}
		line := fmt.Sprintf("%s %s %s, which runs inside it", verb, describeKind(i.Kind), i.Name)
		if i.Ownership != Managed {
			line += ", and which VirtualFleet does not manage"
		}
		lines = append(lines, line)
		if i.runs() {
			stops = append(stops, i.Name)
		}
	}
	for _, e := range v.engines(parent) {
		if e.Failure != "" {
			unlisted = true
			lines = append(lines, fmt.Sprintf("%s everything else that %s runs in it: it does not answer, so nobody can list it", verb, e.Engine))
		}
	}
	return lines, stops, unlisted
}

// protectedChild refuses to delete an instance with one that is protected.
func (v view) protectedChild(parentID string) error {
	for _, i := range v.children(parentID) {
		if i.record != nil && i.record.Spec.Protected {
			return instance.Errorf(instance.CodeProtected, "%q runs inside it, and is protected against deletion: remove the protection first", i.Name)
		}
	}
	return nil
}

// fillInside gives an instance what it takes to run others.
func fillInside(kind instance.Kind, name string, s *instance.Spec) {
	if kind == instance.VM && slices.Contains(s.Inside, instance.VM) {
		s.Nested = true
	}
	if kind != instance.Container || !slices.Contains(s.Inside, instance.Container) || strings.Contains(name, "/") {
		return
	}
	if s.Image == "" {
		s.Image = dockerInDocker
	}
	s.Privileged, s.NoNewPrivileges = true, nil
	if !slices.ContainsFunc(s.Mounts, func(m instance.Mount) bool { return path.Clean(m.Target) == dockerData }) {
		s.Mounts = append(slices.Clone(s.Mounts), instance.Mount{Source: name + dockerSuffix, Target: dockerData})
	}
}

// checkInside checks what an instance may run.
func checkInside(kind instance.Kind, s *instance.Spec) error {
	for _, k := range s.Inside {
		switch {
		case k != instance.VM && k != instance.Container:
			return invalid("unknown type %q: use vm or ctr", k)
		case kind == instance.Container && k == instance.VM:
			return invalid("a container cannot run VMs: use a VM with nested virtualization")
		}
	}
	if len(s.Inside) > 0 && s.OS != "" {
		return invalid("VirtualFleet only knows how to use the engines of a Linux system")
	}
	if kind == instance.Container && len(s.Inside) > 0 && s.User != "" {
		return invalid("Docker needs to be root in its container: leave the user empty")
	}
	return nil
}

// checkNested refuses what an instance inside another cannot have.
func checkNested(parent Instance, kind instance.Kind, s instance.Spec) error {
	for _, refused := range []struct {
		set bool
		why string
	}{
		{len(s.Inside) > 0, "it cannot run others: only one level works everywhere"},
		{s.Nested, "it cannot have nested virtualization: only one level works everywhere"},
		{kind == instance.VM && len(s.Ports) > 0, "the ports of the node do not lead to it"},
		{len(s.PCI)+len(s.USB) > 0, "it cannot use the devices of the node"},
	} {
		if refused.set {
			return invalid("this instance runs inside %q: %s", parent.Name, refused.why)
		}
	}
	if kind == instance.VM && parent.Memory > 0 && s.Memory >= parent.Memory {
		return invalid("%q has %s of memory: a VM inside it needs less than that", parent.Name, units.FormatSize(parent.Memory))
	}
	return nil
}

// keepsChildren refuses to leave instances without the engine they run on.
func (v view) keepsChildren(parent Instance, after instance.Spec) error {
	for _, i := range v.children(parent.ID) {
		if i.Ownership == Managed && !slices.Contains(after.Inside, i.Kind) {
			return invalid("%s runs inside %s: delete it before you give up managing its engine, or forget it if that engine is gone", i.Name, parent.Name)
		}
	}
	return nil
}

// SetupScript returns what must run once, as root, in a VM that did not get it
// when it was created.
func (s *Service) SetupScript(ctx context.Context, name string) (string, error) {
	i, err := s.checkAction(ctx, ActionRequest{Name: name})
	switch {
	case err != nil:
		return "", err
	case i.Kind != instance.VM:
		return "", invalid("%q is a container: Docker is already in its image", name)
	case len(i.Spec.Inside) == 0:
		return "", invalid("%q does not run other instances: turn that on in its settings first", name)
	}
	return inside.Script(i.Spec.Inside), nil
}

// insideFailures tells which engines do not answer in the instances that have
// managed ones: the others only show it in their details.
func insideFailures(managed []store.Instance, in map[string]agent.Inside) []string {
	var out []string
	for _, p := range managed {
		for _, kind := range p.Spec.Inside {
			failure := in[p.ID].Failures[instance.EngineOf(kind)]
			if failure != "" && slices.ContainsFunc(managed, func(c store.Instance) bool { return c.ParentID == p.ID && c.Kind == kind }) {
				out = append(out, fmt.Sprintf("%s in %s: %s", instance.EngineOf(kind), p.Name, failure))
			}
		}
	}
	return out
}
