package api

import (
	"cmp"
	"math"
	"net/http"
	"slices"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func (h *handler) ListEntrypoints(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Entrypoints(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.EntrypointList{
		Items: mapSlice(list.Items, toEntrypoint), Authority: list.Authority, Warnings: list.Warnings,
		BusyPorts: mapSlice(list.Taken, func(p core.PortHolder) apiv1.BusyPort {
			return apiv1.BusyPort{Port: int(p.Port), Holder: p.Holder}
		}),
	})
}

func (h *handler) GetEntrypoint(w http.ResponseWriter, r *http.Request, name string) {
	e, err := h.service.Entrypoint(r.Context(), name)
	h.answerEntrypoint(w, http.StatusOK, e, err)
}

func (h *handler) answerEntrypoint(w http.ResponseWriter, status int, e core.Entrypoint, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, status, toEntrypoint(e))
}

func (h *handler) CreateEntrypoint(w http.ResponseWriter, r *http.Request, p apiv1.CreateEntrypointParams) {
	var body apiv1.EntrypointCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).changed(body.Entrypoint)
	req, err := fromEntrypoint(body.Name, body.Entrypoint)
	if err != nil {
		h.fail(w, err)
		return
	}
	if body.Scaling != nil {
		scale := fromScaling("", *body.Scaling)
		req.Scale = &scale
	}
	if p.DryRun {
		plan, err := h.service.PlanEntrypoint(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	e, err := h.service.CreateEntrypoint(r.Context(), req)
	h.answerEntrypoint(w, http.StatusCreated, e, err)
}

func (h *handler) ChangeEntrypoint(w http.ResponseWriter, r *http.Request, name string, p apiv1.ChangeEntrypointParams) {
	var body apiv1.EntrypointChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	req, err := fromEntrypoint(name, body)
	if err != nil {
		h.fail(w, err)
		return
	}
	if p.DryRun {
		plan, err := h.service.PlanChangeEntrypoint(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	e, err := h.service.ChangeEntrypoint(r.Context(), req)
	h.answerEntrypoint(w, http.StatusOK, e, err)
}

func (h *handler) DeleteEntrypoint(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteEntrypointParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteEntrypoint(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	if err := h.service.DeleteEntrypoint(r.Context(), name); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) CheckEntrypoint(w http.ResponseWriter, r *http.Request, p apiv1.CheckEntrypointParams) {
	var body apiv1.EntrypointChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	req, err := fromEntrypoint(p.Entrypoint, body)
	if err != nil {
		h.fail(w, err)
		return
	}
	list, err := h.service.CheckEntrypoint(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.CheckList{Items: mapSlice(list, func(c core.CheckResult) apiv1.CheckResult {
		return apiv1.CheckResult{
			Subject: apiv1.CheckResultSubject(c.Subject), Status: apiv1.CheckResultStatus(c.Status),
			Reason: apiv1.CheckResultReason(c.Reason), Details: c.Details,
		}
	})})
}

func (h *handler) RenewCertificate(w http.ResponseWriter, r *http.Request, name string) {
	e, err := h.service.RenewCertificate(r.Context(), name)
	h.answerEntrypoint(w, http.StatusAccepted, e, err)
}

func (h *handler) GetEntrypointHistory(w http.ResponseWriter, r *http.Request, name string, p apiv1.GetEntrypointHistoryParams) {
	past, err := h.service.EntrypointHistory(r.Context(), name, fromPeriod(p.Period, p.Until))
	h.answerHistory(w, past, err)
}

func (h *handler) PauseInstance(w http.ResponseWriter, r *http.Request, name, instance string) {
	note(w).details("entrypoint", name)
	e, err := h.service.PauseInstance(r.Context(), name, instance, true)
	h.answerEntrypoint(w, http.StatusOK, e, err)
}

func (h *handler) ResumeInstance(w http.ResponseWriter, r *http.Request, name, instance string) {
	note(w).details("entrypoint", name)
	e, err := h.service.PauseInstance(r.Context(), name, instance, false)
	h.answerEntrypoint(w, http.StatusOK, e, err)
}

func (h *handler) GetScaling(w http.ResponseWriter, r *http.Request, name string) {
	s, err := h.service.Scaling(r.Context(), name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toScaling(s))
}

func (h *handler) Scale(w http.ResponseWriter, r *http.Request, name string, p apiv1.ScaleParams) {
	var body apiv1.ScalingChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	req := fromScaling(name, body)
	if p.DryRun {
		plan, err := h.service.PlanScale(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	s, operations, err := h.service.Scale(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, apiv1.ScalingStarted{Scaling: toScaling(s), Operations: mapSlice(operations, toOperation)})
}

func toEntrypoint(e core.Entrypoint) apiv1.Entrypoint {
	s, r := e.Spec, e.Spec.Rules
	out := apiv1.Entrypoint{
		Name: e.Name, Target: e.Target, TargetPort: int(s.TargetPort), Protocol: apiv1.EntrypointProtocol(s.Protocol),
		Address: s.Address, Port: int(s.Port), Host: s.Host, From: s.From, Allow: s.Allow, Password: s.Password != "", Visits: s.Visits, Uncounted: s.Uncounted, Relays: s.Relays,
		Maintenance: s.Maintenance, Message: s.Message, VisitorLimit: s.VisitorLimit, Preview: e.Preview, Redirect: s.Redirect, RedirectProblem: e.RedirectProblem,
		Check: apiv1.HealthCheck{
			Kind: apiv1.HealthCheckKind(r.Check.Kind), Path: r.Check.Path, Every: int(r.Check.Every / time.Second),
		},
		Algorithm: apiv1.BalancingAlgorithm(r.Algorithm), OriginWeight: r.OriginWeight, ReplicaWeight: r.ReplicaWeight,
		MaxActive: r.MaxActive, Over: apiv1.Overflow(r.Over), Queue: r.Queue,
		State: apiv1.EntrypointState(e.State), Problem: e.Problem, Traffic: toTraffic(e.Traffic), CreatedAt: e.CreatedAt,
		Instances: mapSlice(e.Instances, func(i core.EntrypointInstance) apiv1.EntrypointInstance {
			return apiv1.EntrypointInstance{
				Name: i.Name, Replica: i.Replica, State: apiv1.EntrypointInstanceState(i.Role), Failure: i.Failure,
				Paused: i.Paused, Traffic: toTraffic(i.Traffic),
			}
		}),
	}
	out.Certificate, out.Dns = toCertificate(e.Certificate), s.DNS
	if e.Subdomain != nil {
		out.Subdomain = new(toSubdomain(*e.Subdomain))
	}
	out.Reach = toReach(e.Reach)
	return out
}

func toReach(r *core.Reach) *apiv1.EntrypointReach {
	if r == nil {
		return nil
	}
	return &apiv1.EntrypointReach{
		State: apiv1.EntrypointReachState(r.State), Addresses: list(r.Addresses), Found: apiv1.EntrypointReachFound(r.Found),
		ForwardTo: r.ForwardTo, Ports: mapSlice(r.Ports, func(p uint16) int { return int(p) }), VisitedAt: optionalTime(r.VisitedAt), CheckedAt: r.CheckedAt,
	}
}

func toCertificate(c *core.Certificate) *apiv1.EntrypointCertificate {
	if c == nil {
		return nil
	}
	return &apiv1.EntrypointCertificate{
		Auto: c.Auto, State: apiv1.EntrypointCertificateState(c.State), Issuer: c.Issuer, ExpiresAt: optionalTime(c.NotAfter),
		Reason: apiv1.EntrypointCertificateReason(c.Reason), Failure: c.Failure, NextTry: optionalTime(c.NextTry),
	}
}

func toTraffic(t core.Traffic) apiv1.Traffic {
	out := apiv1.Traffic{
		Requests: thousandth(t.Requests), Errors: thousandth(t.Errors), Active: t.Active, Waiting: t.Waiting,
		In: math.Round(t.In), Out: math.Round(t.Out),
	}
	if t.Latency != nil {
		out.Latency = new(math.Round(t.Latency.Seconds()*1e6) / 1e6)
	}
	return out
}

func thousandth(v float64) float64 { return math.Round(v*1000) / 1000 }

// measures gives the order of the thresholds.
var measures = []store.Measure{store.Active, store.CPU, store.Memory, store.Out, store.In, store.Latency}

func toScaling(s core.Scaling) apiv1.Scaling {
	out := apiv1.Scaling{
		Instance: s.Origin, Instances: s.Instances, Measures: []apiv1.Threshold{},
		LocalState: mapSlice(s.LocalState, func(v string) string { return v }), Problem: s.Problem,
		Databases: mapSlice(s.Databases, func(d core.DatabaseUse) apiv1.ScalingDatabase {
			return apiv1.ScalingDatabase{App: d.App, Used: d.Used, Limit: d.Limit, Own: d.Own, Pooled: d.Pooled}
		}),
	}
	for _, m := range measures {
		if v, ok := s.Measures[m]; ok {
			out.Measures = append(out.Measures, apiv1.Threshold{Measure: apiv1.Measure(m), Value: thousandth(v)})
		}
	}
	if a := s.Auto; a != nil {
		when := mapSlice(a.Thresholds, func(t store.Threshold) apiv1.Threshold {
			return apiv1.Threshold{Measure: apiv1.Measure(t.Measure), Value: t.Value}
		})
		slices.SortFunc(when, func(a, b apiv1.Threshold) int {
			return cmp.Compare(slices.Index(measures, store.Measure(a.Measure)), slices.Index(measures, store.Measure(b.Measure)))
		})
		out.Auto = &apiv1.ScalingRule{
			Min: a.Min, Max: a.Max, When: when, All: a.All, For: int(a.For / time.Second),
			Down: a.Down, DownFor: int(a.DownFor / time.Second),
		}
	}
	if e := s.Last; e != nil {
		out.LastChange = &apiv1.ScalingEvent{
			Time: e.Time, Instances: e.Instances, Added: e.Added, Cause: apiv1.ScalingEventCause(e.Cause),
			Measure: apiv1.Measure(e.Measure), Value: thousandth(e.Value), Threshold: e.Threshold,
		}
	}
	return out
}

func fromScaling(name string, c apiv1.ScalingChange) core.ScaleRequest {
	req := core.ScaleRequest{Name: name, Replicas: c.Replicas, Force: c.Force}
	if a := c.Auto; a != nil {
		req.Auto = &store.Scaling{
			Min: a.Min, Max: a.Max, All: a.All, Down: a.Down, For: seconds(a.For), DownFor: seconds(a.DownFor),
		}
		for _, t := range a.When {
			req.Auto.Thresholds = append(req.Auto.Thresholds, store.Threshold{Measure: store.Measure(t.Measure), Value: t.Value})
		}
	}
	return req
}

// seconds never overflows: what is too long is refused later.
func seconds(n int) time.Duration {
	const most = 1 << 30
	return time.Duration(min(max(n, -1), most)) * time.Second
}

// fromEntrypoint checks only what the core types cannot hold; the rules are in
// core.
func fromEntrypoint(name string, c apiv1.EntrypointChange) (core.EntrypointRequest, error) {
	out := core.EntrypointRequest{
		Name: name, Target: c.Target, Address: c.Address, Host: c.Host, OriginWeight: c.OriginWeight, ReplicaWeight: c.ReplicaWeight,
		MaxActive: c.MaxActive, Queue: c.Queue, Redirect: c.Redirect, DNS: c.Dns, From: c.From, Allow: c.Allow, Password: c.Password, Visits: c.Visits, Uncounted: c.Uncounted, Relays: c.Relays,
		Maintenance: c.Maintenance, Message: c.Message, VisitorLimit: c.VisitorLimit, Protocol: convert[traffic.Protocol](c.Protocol),
		Algorithm: convert[traffic.Algorithm](c.Algorithm), Over: convert[traffic.Over](c.Over),
	}
	var err error
	if out.Port, err = portNumber(c.Port); err != nil {
		return out, err
	}
	if out.TargetPort, err = portNumber(c.TargetPort); err != nil {
		return out, err
	}
	if c.Check != nil {
		out.Check = &traffic.Check{Kind: traffic.CheckKind(c.Check.Kind), Path: c.Check.Path, Every: seconds(c.Check.Every)}
	}
	if from := c.Certificate; from != nil {
		given := from.Chain != "" || from.Key != ""
		if given == from.Auto {
			return out, errTwoCertificates
		}
		if given {
			out.Keys = &traffic.KeyPair{Chain: []byte(from.Chain), Key: []byte(from.Key)}
		} else {
			out.AutoCertificate = new(true)
		}
	}
	return out, nil
}

func convert[B, A ~string](v *A) *B {
	if v == nil {
		return nil
	}
	return new(B(*v))
}

func portNumber(v *int) (*uint16, error) {
	if v == nil {
		return nil, nil //nolint:nilnil // nothing asked
	}
	if *v < 1 || *v > 65535 {
		return nil, instance.Errorf(instance.CodeInvalid, "port %d is out of range", *v)
	}
	return new(uint16(*v)), nil
}
