package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// Volume is a container volume or a VM disk.
type Volume struct {
	instance.Volume
	Ownership Ownership
	MadeFor   string // the instance, which may be gone
	Path      string // the directory of the node, in a pool of containers
}

// VolumeRequest names a volume. The disks of the VMs have a pool, and so may the
// volumes that no instance owns.
type VolumeRequest struct {
	Name string
	Pool string
}

// Pool is a storage pool for VMs.
type Pool struct {
	instance.Pool
	Ownership Ownership
}

// Volumes lists the volumes and disks of every engine.
func (s *Service) Volumes(ctx context.Context) ([]Volume, []string, error) {
	owners, err := s.store.Owners(ctx)
	if err != nil {
		return nil, nil, err
	}
	instances, err := s.onNode(ctx)
	if err != nil {
		return nil, nil, err
	}
	shared, err := s.store.Volumes(ctx)
	if err != nil {
		return nil, nil, err
	}
	list, failures := s.agent.Volumes(ctx, instance.Managed{})
	if failures[instance.Docker] == "" {
		for _, v := range shared { // docker lost it, which can come back
			if !slices.ContainsFunc(list, func(l instance.Volume) bool { return l.Engine == instance.Docker && l.Name == v.Name }) {
				list = append(list, instance.Volume{Engine: instance.Docker, Name: v.Name, Kind: instance.VolumeData, Owner: v.ID})
			}
		}
	}
	disks := map[string]bool{} // the VMs that have one
	for _, v := range list {
		for _, name := range v.UsedBy {
			disks[name] = disks[name] || v.Engine == instance.Libvirt
		}
	}
	out := make([]Volume, 0, len(list))
	for _, v := range list {
		item := Volume{Volume: v, Ownership: External}
		if i := slices.IndexFunc(shared, func(o store.Volume) bool { return v.Engine == instance.Docker && o.ID == v.Owner && o.Name == v.Name }); i >= 0 {
			item.Ownership, item.Pool, item.Path = Managed, shared[i].Pool, shared[i].Path
		} else if owner, known := owners[v.Owner]; known && instance.EngineOf(owner.Managed.Kind()) == v.Engine {
			item.Ownership, item.MadeFor = Managed, owner.Managed.Name()
			if owner.App {
				if len(item.UsedBy) == 0 { // its next version needs it
					item.UsedBy = append(item.UsedBy, item.MadeFor)
				}
			} else if v.Engine == instance.Libvirt && !owner.Former && !disks[item.MadeFor] { // libvirt lost the VM, which can come back
				item.UsedBy = append(item.UsedBy, item.MadeFor)
			}
		} else if v.Owner != "" && v.Engine == instance.Docker { // the name of a disk alone proves nothing
			item.Ownership = Orphan
		}
		for _, i := range instances { // those that its engine lost, or does not have yet
			if instance.EngineOf(i.Kind) == v.Engine && names(i.Spec, v) && !slices.Contains(item.UsedBy, i.Name) {
				item.UsedBy = append(item.UsedBy, i.Name)
			}
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b Volume) int {
		return cmp.Or(cmp.Compare(a.Engine, b.Engine), cmp.Compare(a.Pool, b.Pool), cmp.Compare(a.Name, b.Name))
	})
	return out, warnings(ctx, s.agent, instances, failures), nil
}

// names says whether the settings of an instance name a volume.
func names(spec instance.Spec, v instance.Volume) bool {
	if v.Engine == instance.Docker {
		return slices.ContainsFunc(spec.Mounts, func(m instance.Mount) bool { return m.Source == v.Name })
	}
	return spec.Source == instance.SourceDisk && spec.Image == v.Pool+"/"+v.Name
}

// checkDeleteVolume finds a volume that can go.
func (s *Service) checkDeleteVolume(ctx context.Context, req VolumeRequest) (Volume, error) {
	list, failures, err := s.Volumes(ctx)
	if err != nil {
		return Volume{}, err
	}
	i := slices.IndexFunc(list, func(v Volume) bool {
		return v.Name == req.Name && (v.Pool == req.Pool || req.Pool == "" && v.Engine == instance.Docker)
	})
	if i < 0 {
		what := "volume"
		if req.Pool != "" {
			what = "volume of the pool " + req.Pool
		}
		err := instance.Errorf(instance.CodeNotFound, "no %s is named %q", what, req.Name)
		if len(failures) > 0 {
			err.Message += " (but some engines do not answer: " + strings.Join(failures, ", ") + ")"
		}
		return Volume{}, err
	}
	v := list[i]
	switch {
	case v.Kind == instance.VolumeImage:
		return v, invalid("%s is an image for new VMs: delete it as an image", v.Name)
	case v.Ownership != Managed:
		return v, instance.Errorf(instance.CodeReadOnly, "the volume %s was not created by VirtualFleet: it is read-only", v.Name)
	case len(v.UsedBy) > 0:
		return v, inUse(v.UsedBy, "the volume %s is used by %s", v.Name, strings.Join(v.UsedBy, ", "))
	case v.Base:
		return v, instance.Errorf(instance.CodeInUse, "another disk only holds its differences with %s", v.Name)
	}
	open, err := s.store.Open(ctx)
	if err != nil {
		return v, err
	}
	for _, op := range open { // a creation or a copy may need it
		if op.InstanceID == v.Owner || op.Params.Source == v.Owner {
			return v, instance.Errorf(instance.CodeBusy, "an operation is in progress on %q", op.Instance)
		}
	}
	return v, nil
}

// PlanDeleteVolume says what DeleteVolume would do.
func (s *Service) PlanDeleteVolume(ctx context.Context, req VolumeRequest) (Plan, error) {
	v, err := s.checkDeleteVolume(ctx, req)
	if err != nil {
		return Plan{}, err
	}
	if v.Path != "" {
		return Plan{Actions: []string{fmt.Sprintf("forget the volume %s: its files stay in %s", v.Name, v.Path)}}, nil
	}
	what := "delete the volume " + v.Name
	if v.Used != nil {
		what += fmt.Sprintf(" and what it holds (%s)", units.FormatSize(*v.Used))
	}
	return Plan{Actions: []string{what}}, nil
}

// DeleteVolume deletes a volume that VirtualFleet made and that nothing uses.
func (s *Service) DeleteVolume(ctx context.Context, req VolumeRequest) error {
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	v, err := s.checkDeleteVolume(ctx, req)
	if err != nil {
		return err
	}
	target, err := s.store.ManagedVolume(ctx, v.Owner)
	shared := err == nil
	if errors.Is(err, store.ErrNotFound) {
		var owners map[string]store.Owner
		owners, err = s.store.Owners(ctx)
		target = owners[v.Owner].Managed
	}
	if err != nil {
		return err
	}
	if err := s.agent.DeleteVolume(ctx, target, v.Pool, v.Name); err != nil {
		return err
	}
	if shared {
		if err := s.store.DeleteVolume(ctx, v.Owner); err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
	}
	s.publish(StorageEvent, "volume deleted")
	return nil
}

// checkVolume says where a new volume would go.
func (s *Service) checkVolume(ctx context.Context, req VolumeRequest) (instance.VolumePlace, error) {
	place := instance.VolumePlace{Name: req.Name, Pool: req.Pool}
	if err := checkName("name", req.Name); err != nil {
		return place, err
	}
	list, failures := s.agent.Volumes(ctx, instance.Managed{})
	if failure := failures[instance.Docker]; failure != "" {
		return place, instance.Errorf(instance.CodeUnavailable, "docker does not answer: %s", failure)
	}
	known, err := s.store.Volumes(ctx)
	if err != nil {
		return place, err
	}
	if slices.ContainsFunc(list, func(v instance.Volume) bool { return v.Engine == instance.Docker && v.Name == req.Name }) ||
		slices.ContainsFunc(known, func(v store.Volume) bool { return v.Name == req.Name }) {
		return place, instance.Errorf(instance.CodeNameTaken, "there is already a volume named %q", req.Name)
	}
	if req.Pool == "" {
		return place, nil
	}
	pools, err := s.agent.Pools(ctx)
	if err != nil {
		return place, err
	}
	i := slices.IndexFunc(pools, func(p instance.Pool) bool { return p.Name == req.Pool })
	switch {
	case i < 0:
		return place, instance.Errorf(instance.CodeNotFound, "this node has no storage pool named %q", req.Pool)
	case pools[i].Path == "":
		return place, invalid("the pool %q is not a directory of the node: it cannot have container volumes", req.Pool)
	case !pools[i].Active:
		return place, instance.Errorf(instance.CodeUnavailable, "the pool %q is stopped: start it first with \"virsh pool-start %s\"", req.Pool, req.Pool)
	}
	place.Path = path.Join(pools[i].Path, instance.VolumesDir, req.Name)
	return place, nil
}

// PlanVolume says what CreateVolume would do.
func (s *Service) PlanVolume(ctx context.Context, req VolumeRequest) (Plan, error) {
	place, err := s.checkVolume(ctx, req)
	what := "make the volume " + req.Name + ", where docker keeps its own"
	if place.Path != "" {
		what = fmt.Sprintf("make the volume %s in %s, with the files that are already there, if any", req.Name, place.Path)
	}
	return Plan{Actions: []string{what}}, err
}

// CreateVolume makes a container volume that no instance owns, in a pool or not
// (EF-62). Several containers can use it, and it stays after them.
func (s *Service) CreateVolume(ctx context.Context, req VolumeRequest) (Volume, error) {
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	place, err := s.checkVolume(ctx, req)
	if err != nil {
		return Volume{}, err
	}
	record := store.Volume{ID: uuid.NewV4().String(), VolumePlace: place, CreatedAt: time.Now().UnixMilli()}
	if err := s.store.PutVolume(ctx, record); err != nil {
		return Volume{}, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), makeTimeout) // docker would finish without us
	defer cancel()
	target, err := s.store.ManagedVolume(ctx, record.ID)
	if err == nil {
		err = s.agent.AddVolume(ctx, target, place)
	}
	if err != nil {
		after := context.WithoutCancel(ctx)
		if list, lost := s.agent.Volumes(after, instance.Managed{}); lost[instance.Docker] != "" || slices.ContainsFunc(list, func(v instance.Volume) bool { return v.Owner == record.ID }) {
			return Volume{}, err // it may be there: remember that it is ours
		}
		return Volume{}, errors.Join(err, s.store.DeleteVolume(after, record.ID))
	}
	s.publish(StorageEvent, "volume created")
	made := instance.Volume{Engine: instance.Docker, Name: place.Name, Pool: place.Pool, Kind: instance.VolumeData, Owner: record.ID}
	return Volume{Volume: made, Ownership: Managed, Path: place.Path}, nil
}

// Pools lists the storage pools for VMs.
func (s *Service) Pools(ctx context.Context) ([]Pool, error) {
	list, err := s.agent.Pools(ctx)
	if err != nil {
		return nil, err
	}
	known, err := s.store.Pools(ctx)
	if err != nil {
		return nil, err
	}
	shared, err := s.store.Volumes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Pool, 0, len(list))
	for _, p := range list {
		item := Pool{Pool: p, Ownership: External}
		if p.Default || slices.ContainsFunc(known, func(k store.Pool) bool { return k.ID == p.ID }) {
			item.Ownership = Managed
		}
		for _, v := range shared {
			if v.Pool == p.Name {
				item.Volumes++
			}
		}
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b Pool) int { return cmp.Compare(a.Name, b.Name) })
	return out, nil
}

// reserved are the directories that a pool must not touch, with what they hold.
var reserved = []string{
	"/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/tmp", "/usr",
	"/var/lib/virtualfleet", "/var/lib/containerd", "/var/lib/docker", "/var/run", "/var/tmp",
}

func (s *Service) checkPool(ctx context.Context, name, dir string) error {
	if err := checkName("name", name); err != nil {
		return err
	}
	if !path.IsAbs(dir) || path.Clean(dir) != dir || dir == "/" || strings.ContainsAny(dir, "\x00\n") {
		return invalid("invalid directory %q: use a full path such as /srv/vm", dir)
	}
	if slices.ContainsFunc(reserved, func(r string) bool { return dir == r || strings.HasPrefix(dir, r+"/") }) {
		return invalid("the system uses %s: choose another directory", dir)
	}
	list, err := s.agent.Pools(ctx)
	if err != nil {
		return err
	}
	for _, p := range list {
		if p.Name == name {
			return instance.Errorf(instance.CodeNameTaken, "libvirt already has a storage pool named %q", name)
		}
		if p.Path != "" && (p.Path == dir || strings.HasPrefix(dir, p.Path+"/") || strings.HasPrefix(p.Path, dir+"/")) {
			return instance.Errorf(instance.CodeInUse, "the pool %q already uses %s", p.Name, p.Path)
		}
	}
	return nil
}

// PlanPool says what CreatePool would do.
func (s *Service) PlanPool(ctx context.Context, name, dir string) (Plan, error) {
	return Plan{Actions: []string{fmt.Sprintf("keep disks of VMs in %s, under the name %s", dir, name)}}, s.checkPool(ctx, name, dir)
}

// CreatePool makes a storage pool of a directory of the node (EF-60).
func (s *Service) CreatePool(ctx context.Context, name, dir string) (Pool, error) {
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	if err := s.checkPool(ctx, name, dir); err != nil {
		return Pool{}, err
	}
	record := store.Pool{ID: uuid.NewV4().String(), Name: name, Path: dir, CreatedAt: time.Now().UTC()}
	if err := s.store.PutPool(ctx, record); err != nil {
		return Pool{}, err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), makeTimeout) // libvirt would finish without us
	defer cancel()
	target, err := s.store.ManagedPool(ctx, record.ID)
	if err == nil {
		err = s.agent.AddPool(ctx, target, dir)
	}
	if err != nil {
		after := context.WithoutCancel(ctx)
		if list, lost := s.agent.Pools(after); lost != nil || slices.ContainsFunc(list, func(p instance.Pool) bool { return p.ID == record.ID }) {
			return Pool{}, err // it may be there: remember that it is ours
		}
		return Pool{}, errors.Join(err, s.store.DeletePool(after, record.ID))
	}
	s.monitor.wake()
	s.publish(StorageEvent, "pool created")
	return s.pool(ctx, name)
}

func (s *Service) pool(ctx context.Context, name string) (Pool, error) {
	list, err := s.Pools(ctx)
	if err != nil {
		return Pool{}, err
	}
	i := slices.IndexFunc(list, func(p Pool) bool { return p.Name == name })
	if i < 0 {
		return Pool{}, instance.Errorf(instance.CodeNotFound, "libvirt has no storage pool named %q", name)
	}
	return list[i], nil
}

func (s *Service) checkDeletePool(ctx context.Context, name string) (Pool, error) {
	p, err := s.pool(ctx, name)
	if err != nil {
		return p, err
	}
	if p.Default {
		return p, invalid("VirtualFleet keeps its images in the pool %q: it cannot go", name)
	}
	if p.Ownership != Managed {
		return p, instance.Errorf(instance.CodeReadOnly, "the pool %q was not created by VirtualFleet: it is read-only", name)
	}
	if !p.Active {
		return p, instance.Errorf(instance.CodeInUse, "the pool %q is stopped, and may still have volumes: start it first with \"virsh pool-start %s\"", name, name)
	}
	if p.Volumes > 0 {
		return p, instance.Errorf(instance.CodeInUse, "the pool %q still has volumes: %d", name, p.Volumes)
	}
	instances, err := s.onNode(ctx)
	if err != nil {
		return p, err
	}
	for _, i := range instances {
		if i.Kind == instance.VM && slices.Contains(poolsOf(i.Spec), name) {
			return p, inUse([]string{i.Name}, "the VM %q uses the pool %q", i.Name, name)
		}
	}
	return p, nil
}

// PlanDeletePool says what DeletePool would do.
func (s *Service) PlanDeletePool(ctx context.Context, name string) (Plan, error) {
	p, err := s.checkDeletePool(ctx, name)
	return Plan{Actions: []string{fmt.Sprintf("forget the pool %s: its directory %s stays", name, p.Path)}}, err
}

// DeletePool forgets an empty pool that VirtualFleet made.
func (s *Service) DeletePool(ctx context.Context, name string) error {
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	p, err := s.checkDeletePool(ctx, name)
	if err != nil {
		return err
	}
	target, err := s.store.ManagedPool(ctx, p.ID)
	if err != nil {
		return err
	}
	if err := s.agent.DeletePool(ctx, target); err != nil {
		return err
	}
	if err := s.store.DeletePool(ctx, p.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.monitor.wake()
	s.publish(StorageEvent, "pool deleted")
	return nil
}

// room gives what the disks of a VM may take, by pool. VirtualFleet's own is "".
func (s *Service) room(ctx context.Context, spec instance.Spec) map[string]int64 {
	out := map[string]int64{}
	for _, d := range spec.Disks {
		out[d.Pool] += d.Size
	}
	if spec.Source != instance.SourceDisk {
		out[spec.Pool] += spec.Disk
		return out
	}
	// An existing disk stays where it is, and may be larger than what was asked.
	pool, _, _ := strings.Cut(spec.Image, "/")
	size := spec.Disk
	list, _ := s.agent.Volumes(ctx, instance.Managed{})
	for _, v := range list {
		if v.Engine == instance.Libvirt && v.Pool+"/"+v.Name == spec.Image {
			size = max(size, v.Capacity)
		}
	}
	out[pool] += size
	return out
}

// poolsOf names those that the settings of a VM ask for.
func poolsOf(spec instance.Spec) []string {
	out := []string{spec.Pool}
	if spec.Source == instance.SourceDisk {
		pool, _, _ := strings.Cut(spec.Image, "/")
		out = []string{pool}
	}
	for _, d := range spec.Disks {
		out = append(out, d.Pool)
	}
	return out
}

// checkSpace refuses the disks that would not fit once full (EF-63). Those of
// before are already there.
func (s *Service) checkSpace(ctx context.Context, kind instance.Kind, before, after instance.Spec) error {
	if kind != instance.VM {
		return nil
	}
	pools, err := s.agent.Pools(ctx)
	if err != nil {
		return err
	}
	had := map[string]int64{}
	for name, size := range s.room(ctx, before) {
		had[poolIn(pools, name)] += size
	}
	wants := map[string]int64{}
	for name, size := range s.room(ctx, after) {
		wants[poolIn(pools, name)] += size
	}
	for name, size := range wants {
		i := slices.IndexFunc(pools, func(p instance.Pool) bool { return p.Name == name })
		if i < 0 || !pools[i].Active || size <= had[name] {
			continue // VirtualFleet's own is only made for the first VM
		}
		if more := size - had[name]; more > pools[i].Available {
			err := instance.Errorf(instance.CodeNoSpace, "the pool %q only has %s left, and the disks may take %s more",
				pools[i].Name, units.FormatSize(pools[i].Available), units.FormatSize(more))
			err.Details = map[string]string{"pool": pools[i].Name, "available": fmt.Sprint(pools[i].Available), "asked": fmt.Sprint(more)}
			return err
		}
	}
	return nil
}

// poolIn gives its name to the pool of the disks that name none.
func poolIn(pools []instance.Pool, name string) string {
	if name == "" {
		for _, p := range pools {
			if p.Default {
				return p.Name
			}
		}
	}
	return name
}
