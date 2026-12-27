package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// GroupCopyRequest asks for a new group like another one, instances included.
type GroupCopyRequest struct {
	Source string
	Name   string
}

type groupCopy struct {
	group    store.Group
	sources  map[string]string // by name of the copy, the ID of the original
	copies   []store.Instance
	secrets  []store.SharedSecret
	actions  []string
	warnings []string
}

// copyName gives lab-web the name essai-web in the group essai, and web too. What is
// inside an instance stays there.
func copyName(name, from, to string) string {
	parent, own := instance.SplitName(name)
	own = to + "-" + strings.TrimPrefix(own, from+"-")
	if parent != "" {
		return instance.JoinName(parent, own)
	}
	return own
}

// follow makes a copy rely on the copies of the others, instead of the originals. On
// a network of their own, it also answers to the name of its original: the programs
// find each other as before.
func follow(out *CreateRequest, source Instance, names map[string]string) {
	spec := &out.Spec
	for i, name := range spec.After {
		if to := names[name]; to != "" {
			spec.After[i] = to
		}
	}
	if to := names[spec.ShareNetwork]; to != "" && source.Parent == "" {
		spec.ShareNetwork = to
	}
	if source.Kind == instance.Container && source.Parent == "" && out.group.Config.Isolated && spec.Network == groupNetworkName(out.group) {
		spec.Aliases = slices.Clone(source.record.Spec.Aliases)
		if !slices.Contains(spec.Aliases, source.Name) {
			spec.Aliases = append(spec.Aliases, source.Name)
		}
	}
}

// planGroupCopy checks the copy of a group. It changes nothing.
func (s *Service) planGroupCopy(ctx context.Context, req GroupCopyRequest) (groupCopy, error) {
	var out groupCopy
	if err := checkName("group", req.Name); err != nil {
		return out, err
	}
	source, err := s.Group(ctx, req.Source)
	if err != nil {
		return out, err
	}
	if source.Project {
		return out, invalid("%q is the group of a project: its apps come from their repositories. Make another project with them", req.Source)
	}
	if _, err := s.findGroup(ctx, req.Name); err == nil {
		return out, groupTaken(req.Name)
	} else if instance.CodeOf(err) != instance.CodeNotFound {
		return out, err
	}
	out.group = store.Group{Name: req.Name, Description: source.Description, Config: source.Config}
	out.group.Config.Previews = false // it would go away with them
	v, err := s.look(ctx)
	if err != nil {
		return out, err
	}
	var list []store.Instance
	var running []string
	names := map[string]string{}
	for _, i := range v.members(req.Source) {
		if i.record.OriginID != "" {
			continue // the original is enough to make others
		}
		if i.doing != "" {
			return out, busy(nil, i.Name)
		}
		if i.actual != instance.Stopped {
			running = append(running, i.Name)
		}
		names[i.Name] = copyName(i.Name, req.Source, req.Name)
		list = append(list, *i.record)
	}
	if len(running) > 0 {
		err := instance.Errorf(instance.CodeRestart, "%s not stopped: what they write during the copy would be damaged. Stop the group first", strings.Join(running, ", "))
		err.Details = map[string]string{"instances": strings.Join(running, ", ")}
		return out, err
	}
	out.actions = []string{fmt.Sprintf("create the group %s, with the rules of %s", req.Name, req.Source)}
	out.sources = map[string]string{}
	secrets, err := s.secretsOf(ctx, req.Source)
	if err != nil {
		return out, err
	}
	for _, name := range slices.Sorted(maps.Keys(secrets)) {
		one := secrets[name]
		one.Group = req.Name
		out.secrets = append(out.secrets, one)
	}
	if len(out.secrets) > 0 {
		out.actions = append(out.actions, "give it its own copy of the secrets "+strings.Join(slices.Sorted(maps.Keys(secrets)), ", "))
	}
	for _, i := range inOrder(list) {
		name := names[i.Name]
		if out.sources[name] != "" {
			return out, invalid("two instances of the group %q would both have a copy named %q: copy one of them by itself", req.Source, name)
		}
		_, one, actions, err := s.planClone(ctx, CloneRequest{Source: i.Name, Name: name, Group: req.Name, into: &out.group, names: names})
		if err != nil {
			return out, fmt.Errorf("%s: %w", i.Name, err)
		}
		out.sources[name] = i.ID
		out.copies = append(out.copies, one.record())
		out.actions = append(out.actions, actions...)
		out.warnings = append(out.warnings, one.warnings...)
	}
	if len(out.copies) > 1 && !out.group.Config.Isolated {
		out.warnings = append(out.warnings, fmt.Sprintf(
			"the group is not isolated: a program that looks for another by its name, such as %s, still finds the original. Give it the new name", out.copies[0].Name))
	}
	return out, checkQuota(req.Name, out.group.Config.Limits, nil, out.copies)
}

// PlanGroupCopy says what CopyGroup would do.
func (s *Service) PlanGroupCopy(ctx context.Context, req GroupCopyRequest) (Plan, error) {
	p, err := s.planGroupCopy(ctx, req)
	return Plan{Actions: p.actions, Warnings: p.warnings}, err
}

// CopyGroup makes a group like another one, with a copy of each of its instances,
// which start in order. The originals must be stopped.
func (s *Service) CopyGroup(ctx context.Context, req GroupCopyRequest) (Group, []Operation, error) {
	p, err := s.planGroupCopy(ctx, req)
	if err != nil {
		return Group{}, nil, err
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	p.group.CreatedAt = now
	copies := map[string]store.Instance{}
	for at := range p.copies {
		i := &p.copies[at]
		i.ID, i.CreatedAt = uuid.NewV4().String(), now
		copies[i.ID] = *i
	}
	operations := chain(ctx, p.copies, instance.Clone, func(i store.Instance) store.Params {
		return store.Params{Source: p.sources[i.Name], Delay: i.Spec.Delay}
	}, now)
	made := make([]store.Creation, len(operations))
	for at, op := range operations {
		made[at] = store.Creation{Instance: copies[op.InstanceID], Operation: op}
	}
	if err := s.recordCopy(ctx, p, made); err != nil {
		return Group{}, nil, err
	}
	for at, op := range operations {
		op.Warnings = nil
		if at == 0 {
			op.Warnings = p.warnings
		}
		operations[at] = op
		s.recorded(op)
	}
	s.publishGroup("created", req.Name)
	out, err := s.Group(ctx, req.Name)
	return out, operations, err
}

// recordCopy records everything at once, with the network that the copies go to.
func (s *Service) recordCopy(ctx context.Context, p groupCopy, made []store.Creation) error {
	s.groupLock.Lock()
	defer s.groupLock.Unlock()
	err := error(nil)
	for _, c := range made {
		if c.Instance.ParentID == "" && err == nil {
			err = s.ensureNetwork(ctx, p.group, c.Instance.Kind, c.Instance.Spec)
		}
	}
	if err == nil {
		err = s.store.CreateGroup(ctx, p.group, p.secrets, made...)
	}
	if err != nil {
		s.collectGroupNetworks(ctx) // of a group that does not exist
	}
	switch {
	case errors.Is(err, store.ErrNameTaken):
		return instance.Errorf(instance.CodeNameTaken, "the name %q, or the one of a copy, has just been taken", p.group.Name)
	case errors.Is(err, store.ErrBusy):
		return instance.Errorf(instance.CodeBusy, "another operation is in progress on what holds an instance of the group: nothing was copied")
	case errors.Is(err, store.ErrNotFound):
		return instance.Errorf(instance.CodeNotFound, "what holds an instance of the group has just been deleted: nothing was copied")
	}
	return err
}
