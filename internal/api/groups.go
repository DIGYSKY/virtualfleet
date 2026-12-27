package api

import (
	"net/http"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func toGroup(g core.Group) apiv1.Group {
	c := g.Config
	return apiv1.Group{
		Name: g.Name, Description: g.Description, Project: g.Project, CreatedAt: g.CreatedAt,
		ContainerNetwork: c.ContainerNetwork, VmNetwork: c.VMNetwork, Pool: c.Pool,
		MaxVcpu: c.Limits.VCPU, MaxMemory: c.Limits.Memory, MaxDisk: c.Limits.Disk, MaxInstances: c.Limits.Instances,
		Isolated: c.Isolated, Internet: !c.Offline, Previews: c.Previews,
		Usage:   apiv1.GroupUsage{Vcpu: g.Usage.VCPU, Memory: g.Usage.Memory, Disk: g.Usage.Disk, Instances: g.Usage.Instances},
		Running: g.Running, Unlimited: g.Unlimited, Outside: g.Outside,
		Networks: mapSlice(g.Networks, func(n core.GroupNetwork) apiv1.GroupNetwork {
			return apiv1.GroupNetwork{Name: n.Name, Type: apiv1.InstanceType(n.Kind)}
		}),
	}
}

// groupRequest reads the rules of a group.
func groupRequest(name string, c apiv1.GroupChange) core.GroupRequest {
	return core.GroupRequest{
		Name: name, Description: c.Description, ContainerNetwork: c.ContainerNetwork, VMNetwork: c.VmNetwork, Pool: c.Pool,
		VCPU: c.MaxVcpu, Memory: c.MaxMemory, Disk: c.MaxDisk, Instances: c.MaxInstances, Isolated: c.Isolated, Internet: c.Internet,
	}
}

func (h *handler) ListGroups(w http.ResponseWriter, r *http.Request) {
	list, err := h.service.Groups(r.Context())
	answer(h, w, http.StatusOK, list, err, func(list []core.Group) apiv1.GroupList {
		return apiv1.GroupList{Items: mapSlice(list, toGroup)}
	})
}

func (h *handler) CreateGroup(w http.ResponseWriter, r *http.Request) {
	var body apiv1.GroupCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).changed(body)
	g, err := h.service.CreateGroup(r.Context(), groupRequest(body.Name, apiv1.GroupChange{
		Description: body.Description, ContainerNetwork: body.ContainerNetwork, VmNetwork: body.VmNetwork, Pool: body.Pool,
		MaxVcpu: body.MaxVcpu, MaxMemory: body.MaxMemory, MaxDisk: body.MaxDisk, MaxInstances: body.MaxInstances,
		Isolated: body.Isolated, Internet: body.Internet,
	}))
	answer(h, w, http.StatusCreated, g, err, toGroup)
}

func (h *handler) GetGroup(w http.ResponseWriter, r *http.Request, name string) {
	g, err := h.service.Group(r.Context(), name)
	answer(h, w, http.StatusOK, g, err, toGroup)
}

func (h *handler) ChangeGroup(w http.ResponseWriter, r *http.Request, name string, p apiv1.ChangeGroupParams) {
	var body apiv1.GroupChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	req := groupRequest(name, body)
	req.Restart = p.Restart
	var err error
	if req.Timeout, err = gracePeriod(p.Timeout); err != nil {
		h.fail(w, err)
		return
	}
	if p.DryRun {
		plan, err := h.service.PlanGroup(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	g, operations, err := h.service.ChangeGroup(r.Context(), req)
	answer(h, w, http.StatusAccepted, g, err, func(g core.Group) apiv1.GroupChanged {
		return apiv1.GroupChanged{Group: toGroup(g), Operations: mapSlice(operations, toOperation)}
	})
}

func (h *handler) DeleteGroup(w http.ResponseWriter, r *http.Request, name string) {
	h.answerGone(w, h.service.DeleteGroup(r.Context(), name))
}

func (h *handler) StartGroup(w http.ResponseWriter, r *http.Request, name string, p apiv1.StartGroupParams) {
	h.actOnGroup(w, r, core.GroupActionRequest{Name: name, Action: instance.Start}, nil, p.DryRun)
}

func (h *handler) StopGroup(w http.ResponseWriter, r *http.Request, name string, p apiv1.StopGroupParams) {
	h.actOnGroup(w, r, core.GroupActionRequest{Name: name, Action: instance.Stop}, p.Timeout, p.DryRun)
}

func (h *handler) RestartGroup(w http.ResponseWriter, r *http.Request, name string, p apiv1.RestartGroupParams) {
	h.actOnGroup(w, r, core.GroupActionRequest{Name: name, Action: instance.Restart}, p.Timeout, p.DryRun)
}

func (h *handler) actOnGroup(w http.ResponseWriter, r *http.Request, req core.GroupActionRequest, timeout *int, dryRun bool) {
	var err error
	if req.Timeout, err = gracePeriod(timeout); err != nil {
		h.fail(w, err)
		return
	}
	if dryRun {
		plan, err := h.service.PlanGroupAction(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	operations, err := h.service.ActOnGroup(r.Context(), req)
	answer(h, w, http.StatusAccepted, operations, err, func(list []core.Operation) apiv1.OperationList {
		return apiv1.OperationList{Items: mapSlice(list, toOperation)}
	})
}

func (h *handler) CopyGroup(w http.ResponseWriter, r *http.Request, name string, p apiv1.CopyGroupParams) {
	var body apiv1.GroupCopy
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).changed(body)
	req := core.GroupCopyRequest{Source: name, Name: body.Name}
	if p.DryRun {
		plan, err := h.service.PlanGroupCopy(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	g, operations, err := h.service.CopyGroup(r.Context(), req)
	answer(h, w, http.StatusAccepted, g, err, func(g core.Group) apiv1.GroupChanged {
		return apiv1.GroupChanged{Group: toGroup(g), Operations: mapSlice(operations, toOperation)}
	})
}
