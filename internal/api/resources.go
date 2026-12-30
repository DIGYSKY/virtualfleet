package api

import (
	"net/http"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func toNetwork(n core.Network) apiv1.Network {
	return apiv1.Network{
		Name: n.Name, Engine: apiv1.Engine(n.Engine), Ownership: apiv1.Ownership(n.Ownership), Kind: apiv1.NetworkKind(n.Kind),
		Default: n.Default, Driver: n.Driver, Subnets: n.Subnets, Interface: n.Interface, Project: n.Project, Group: n.Group,
		Members: mapSlice(n.Members, func(m instance.Member) apiv1.NetworkMember {
			return apiv1.NetworkMember{Name: m.Name, Type: apiv1.InstanceType(m.Kind), Address: m.Address}
		}),
	}
}

func toCard(l instance.Link) apiv1.NetworkCard {
	return apiv1.NetworkCard{Name: l.Name, Addresses: l.Addresses, Gateway: l.Gateway, Bridge: l.Bridge, Wireless: l.Wireless}
}

func toVolume(v core.Volume) apiv1.Volume {
	return apiv1.Volume{
		Name: v.Name, Engine: apiv1.Engine(v.Engine), Kind: apiv1.VolumeKind(v.Kind), Ownership: apiv1.Ownership(v.Ownership),
		Pool: v.Pool, Capacity: v.Capacity, Used: v.Used, Project: v.Project, MadeFor: v.MadeFor, UsedBy: list(v.UsedBy), Base: v.Base, Path: v.Path,
	}
}

func toPool(p core.Pool) apiv1.Pool {
	return apiv1.Pool{
		Name: p.Name, Ownership: apiv1.Ownership(p.Ownership), Path: p.Path, Active: p.Active, Default: p.Default,
		Capacity: p.Capacity, Available: p.Available, Volumes: p.Volumes,
	}
}

func toStoredImage(i core.StoredImage) apiv1.StoredImage {
	return apiv1.StoredImage{
		Type: apiv1.InstanceType(i.Kind), Id: i.ID, Name: i.Name, Title: i.Title, Version: i.Version, Verified: i.Verified,
		Size: i.Size, CreatedAt: optionalTime(i.CreatedAt), UsedBy: list(i.UsedBy),
		State: apiv1.StoredImageState(i.State), Update: apiv1.StoredImageUpdate(i.Update), Error: i.Error,
		Outdated: i.Outdated,
	}
}

// list makes JSON show [] rather than null.
func list(in []string) []string { return append([]string{}, in...) }

func (h *handler) ListNetworks(w http.ResponseWriter, r *http.Request) {
	found, err := h.service.Networks(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.NetworkList{
		Items: mapSlice(found.Items, toNetwork), Cards: mapSlice(found.Links, toCard), FreeRange: found.FreeRange, FreeRange6: found.FreeRange6, Warnings: found.Warnings,
	})
}

func (h *handler) CreateNetwork(w http.ResponseWriter, r *http.Request, p apiv1.CreateNetworkParams) {
	var body apiv1.NetworkCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).changed(body)
	req := core.NetworkRequest{
		Name: body.Name, Kind: instance.Kind(body.Type),
		Spec: instance.NetworkSpec{Kind: instance.NetworkKind(body.Kind), Range: body.Range, Range6: body.Range6, Interface: body.Interface},
	}
	if p.DryRun {
		plan, err := h.service.PlanNetwork(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	n, err := h.service.CreateNetwork(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toNetwork(n))
}

func (h *handler) DeleteNetwork(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteNetworkParams) {
	if err := checkType(p.Type); err != nil {
		h.fail(w, err)
		return
	}
	if p.Type != "" {
		note(w).details("type", string(p.Type))
	}
	if p.DryRun {
		plan, err := h.service.PlanDeleteNetwork(r.Context(), name, instance.Kind(p.Type))
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteNetwork(r.Context(), name, instance.Kind(p.Type)))
}

func (h *handler) answerGone(w http.ResponseWriter, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) ListVolumes(w http.ResponseWriter, r *http.Request) {
	items, warnings, err := h.service.Volumes(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.VolumeList{Items: mapSlice(items, toVolume), Warnings: warnings})
}

func (h *handler) CreateVolume(w http.ResponseWriter, r *http.Request, p apiv1.CreateVolumeParams) {
	var body apiv1.VolumeCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	if body.Pool != "" {
		note(w).details("pool", body.Pool)
	}
	req := core.VolumeRequest{Name: body.Name, Pool: body.Pool}
	if p.DryRun {
		plan, err := h.service.PlanVolume(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	volume, err := h.service.CreateVolume(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toVolume(volume))
}

func (h *handler) DeleteVolume(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteVolumeParams) {
	if p.Pool != "" {
		note(w).details("pool", p.Pool)
	}
	req := core.VolumeRequest{Name: name, Pool: p.Pool}
	if p.DryRun {
		plan, err := h.service.PlanDeleteVolume(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteVolume(r.Context(), req))
}

func (h *handler) ListPools(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Pools(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.PoolList{Items: mapSlice(items, toPool)})
}

func (h *handler) CreatePool(w http.ResponseWriter, r *http.Request, p apiv1.CreatePoolParams) {
	var body apiv1.PoolCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	note(w).details("path", body.Path)
	if p.DryRun {
		plan, err := h.service.PlanPool(r.Context(), body.Name, body.Path)
		h.answerPlan(w, plan, err)
		return
	}
	pool, err := h.service.CreatePool(r.Context(), body.Name, body.Path)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toPool(pool))
}

func (h *handler) DeletePool(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeletePoolParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeletePool(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeletePool(r.Context(), name))
}

func (h *handler) answerStored(w http.ResponseWriter, items []core.StoredImage, warnings []string, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.StoredImageList{Items: mapSlice(items, toStoredImage), Warnings: warnings})
}

func (h *handler) ListStoredImages(w http.ResponseWriter, r *http.Request) {
	items, warnings, err := h.service.StoredImages(r.Context())
	h.answerStored(w, items, warnings, err)
}

func (h *handler) CheckImages(w http.ResponseWriter, r *http.Request) {
	items, warnings, err := h.service.CheckImages(r.Context())
	h.answerStored(w, items, warnings, err)
}

func (h *handler) UpdateImage(w http.ResponseWriter, r *http.Request, p apiv1.UpdateImageParams) {
	var body apiv1.ImageRenewal
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	if p.DryRun {
		plan, err := h.service.PlanUpdateImage(r.Context(), body.Name)
		h.answerPlan(w, plan, err)
		return
	}
	operations, err := h.service.UpdateImage(r.Context(), body.Name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, apiv1.OperationList{Items: mapSlice(operations, toOperation)})
}

func (h *handler) FetchImage(w http.ResponseWriter, r *http.Request) {
	var body apiv1.ImageFetch
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = body.Name
	if err := h.service.FetchImage(r.Context(), core.ImageRequest{Kind: instance.Kind(body.Type), Name: body.Name}); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *handler) DeleteImage(w http.ResponseWriter, r *http.Request, p apiv1.DeleteImageParams) {
	note(w).entry.Target = p.Id
	if err := checkType(p.Type); err != nil {
		h.fail(w, err)
		return
	}
	req := core.ImageRequest{Kind: instance.Kind(p.Type), Name: p.Id}
	if p.DryRun {
		plan, err := h.service.PlanDeleteImage(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteImage(r.Context(), req))
}

func (h *handler) DeleteOldImages(w http.ResponseWriter, r *http.Request, p apiv1.DeleteOldImagesParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteOldImages(r.Context())
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteOldImages(r.Context()))
}

func (h *handler) ListBuildCache(w http.ResponseWriter, r *http.Request) {
	items, warnings, err := h.service.BuildCaches(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	settings, err := h.service.Settings(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.BuildCacheList{Limit: settings.BuildCacheLimit, Warnings: warnings, Items: mapSlice(items, func(c core.BuildCache) apiv1.BuildCache {
		return apiv1.BuildCache{Project: c.Project, Size: c.Size, Own: c.Own, Discard: c.Discard}
	})})
}

func (h *handler) ClearBuildCache(w http.ResponseWriter, r *http.Request, p apiv1.ClearBuildCacheParams) {
	note(w).entry.Target = p.Project
	req := core.CacheRequest{Project: p.Project, All: p.All}
	if p.DryRun {
		plan, err := h.service.PlanClearBuildCache(r.Context(), req)
		h.answerPlan(w, plan, err)
		return
	}
	going, err := h.service.ClearBuildCache(r.Context(), req)
	if err == nil && going {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	h.answerGone(w, err)
}

func toRegistry(r core.Registry) apiv1.Registry {
	return apiv1.Registry{Host: r.Host, Username: r.Username, ChangedAt: r.ChangedAt}
}

func (h *handler) ListRegistries(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Registries(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.RegistryList{Items: mapSlice(items, toRegistry)})
}

func (h *handler) SetRegistry(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.RegistryChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("username", body.Username) // the rest is a secret
	kept, err := h.service.SetRegistry(r.Context(), instance.RegistryAccount{Host: name, Username: body.Username, Password: body.Password})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toRegistry(kept))
}

func (h *handler) DeleteRegistry(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteRegistryParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteRegistry(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteRegistry(r.Context(), name))
}
