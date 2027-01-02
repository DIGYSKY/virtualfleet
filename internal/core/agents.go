package core

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// judgeApprovals tells what the AI agents ask for, until someone answers.
func judgeApprovals(f *findings, waiting []store.Approval) {
	now := time.Now()
	for _, a := range waiting {
		if !now.Before(a.ExpiresAt) {
			continue
		}
		key := alertSubject(ApprovalAlert, a.ID)
		f.found[key] = AlertData{Kind: ApprovalAlert, Agent: a.Agent, Approval: a.ID, Request: a.Action, Target: a.Target}
		f.since[key] = a.CreatedAt
	}
}

// ApprovalsChanged says that an AI agent asks for something, or got its answer.
func (s *Service) ApprovalsChanged() {
	s.hub.publish(Event{Time: time.Now().UTC(), Kind: ApprovalEvent, Action: "changed"})
	s.monitor.wake() // for the alerts
}

// namesSecret matches the variables whose values are often secrets.
var namesSecret = regexp.MustCompile(`(?i)pass|pwd|secret|token|credential|private|api_?key|access_?key|_key$|^key$`)

// SecretValues gives every secret that VirtualFleet knows and that a program may write in its
// log: those of the groups, of the apps, of the scripts and of the instances. An AI agent
// must never read them (ADR-0069).
func (s *Service) SecretValues(ctx context.Context) ([]string, error) {
	var out []string
	all := func(values map[string]string) {
		for _, value := range values {
			out = append(out, value)
		}
	}
	likely := func(values, linked map[string]string) {
		for name, value := range values {
			if linked[name] != "" || namesSecret.MatchString(name) && !strings.HasSuffix(strings.ToUpper(name), "_FILE") {
				out = append(out, value)
			}
			if !strings.Contains(value, "://") {
				continue
			}
			if address, err := url.Parse(value); err == nil && address.User != nil {
				if password, ok := address.User.Password(); ok {
					out = append(out, password)
				}
			}
		}
	}
	ofSpec := func(spec instance.Spec) {
		likely(spec.Env, spec.EnvSecrets)
		all(spec.FileValues)
	}
	shared, err := s.store.SharedSecrets(ctx)
	if err != nil {
		return nil, err
	}
	for _, one := range shared {
		out = append(out, one.Value)
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		c := a.Config
		all(c.Secrets)
		likely(c.Args, nil)
		ofSpec(c.Spec)
		if c.Previews != nil {
			likely(c.Previews.Values, nil)
		}
	}
	runs, err := s.store.Runs(ctx, "")
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		all(r.Work.Secrets)
	}
	routines, err := s.store.Routines(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range routines {
		all(r.Work.Secrets)
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return nil, err
	}
	for _, i := range instances {
		ofSpec(i.Spec)
	}
	return out, nil
}
