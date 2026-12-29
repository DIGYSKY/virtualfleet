package libvirt

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/host"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	defaultNetwork = "default" // libvirt's own NAT network (EF-70)

	stopPoll  = 500 * time.Millisecond
	stopAgain = 5 * time.Second // a guest that is still booting misses the first request

	agentPatience = 1500 * time.Millisecond // for an answer that only informs
)

// Driver pilots KVM virtual machines.
type Driver struct {
	conn   *Conn
	images *imageCache
	inside bool // in a VM of the node
}

var _ driver.Driver = (*Driver)(nil)

// New prepares a driver. Images are downloaded to tempDir before they enter the
// storage pool. Nothing is opened before the first call.
func New(tempDir string, sockets ...string) *Driver {
	return newDriver(NewConn(sockets...), tempDir)
}

func newDriver(conn *Conn, tempDir string) *Driver {
	return &Driver{conn: conn, images: &imageCache{shelf: &poolShelf{conn: conn}, http: newHTTPClient(), tempDir: tempDir}}
}

// Engine implements driver.Driver.
func (d *Driver) Engine() instance.Engine { return instance.Libvirt }

// Kind implements driver.Driver.
func (d *Driver) Kind() instance.Kind { return instance.VM }

// Close implements driver.Driver.
func (d *Driver) Close() error { return d.conn.Close() }

// Installed implements driver.Driver.
func (d *Driver) Installed() bool {
	return d.inside || host.HasAny(append(slices.Clone(d.conn.paths), Programs...)...)
}

// Status implements driver.Driver.
func (d *Driver) Status(ctx context.Context) instance.EngineStatus {
	status := instance.EngineStatus{Engine: instance.Libvirt, Installed: d.Installed()}
	version, err := d.conn.Version(ctx)
	if err != nil {
		status.Error = translate(err).Error()
		return status
	}
	status.Available, status.Version = true, version
	return status
}

// List implements driver.Driver.
func (d *Driver) List(ctx context.Context) ([]instance.Observed, error) {
	domains, err := d.conn.Domains(ctx)
	if err != nil {
		return nil, translate(err)
	}
	out := make([]instance.Observed, 0, len(domains))
	for _, domain := range domains {
		o := observe(domain)
		if o.Marker != nil {
			o.Settings = settingsOf(domain.Next, o.Marker.ID)
		}
		if o.State == instance.Running {
			leases, err := d.addresses(ctx, domain.UUID)
			if err != nil {
				return nil, translate(err)
			}
			for _, list := range leases {
				o.Addresses = append(o.Addresses, list...)
			}
			o.Addresses = instance.SortAddresses(o.Addresses)
		}
		out = append(out, o)
	}
	return out, nil
}

func observe(domain Domain) instance.Observed {
	o := instance.Observed{
		Kind: instance.VM, EngineID: domain.UUID, Name: domain.Name,
		State: state(domain.State), Memory: memoryBytes(domain.XML.Memory), Crashed: domain.Crashed, Pending: domain.Pending,
	}
	if c := domain.XML.CurrentMemory; c != nil { // less than the most it can have
		o.Memory = memoryBytes(&libvirtxml.DomainMemory{Value: c.Value, Unit: c.Unit})
	}
	if v := domain.XML.VCPU; v != nil {
		o.VCPU = float64(v.Value)
		if v.Current != 0 {
			o.VCPU = float64(v.Current)
		}
	}
	o.MACs = macs(domain.XML, domain.Next)
	if found := readMarker(domain.XML); found != nil {
		o.Marker = &instance.Marker{ID: found.ID, Group: found.Group}
		o.Image = found.Image
	}
	return o
}

// macs lists the addresses of the cards of a VM, now and when it starts again.
func macs(versions ...*libvirtxml.Domain) []string {
	var out []string
	for _, xml := range versions {
		if xml == nil || xml.Devices == nil {
			continue
		}
		for _, card := range xml.Devices.Interfaces {
			if card.MAC != nil && !slices.Contains(out, card.MAC.Address) {
				out = append(out, card.MAC.Address)
			}
		}
	}
	return out
}

// Cards implements driver.Carded.
func (d *Driver) Cards(ctx context.Context, m instance.Managed) ([]string, error) {
	out, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) ([]string, error) {
		ref, err := find(l, m)
		if err != nil {
			return nil, err
		}
		if ref == nil {
			return nil, instance.Errorf(instance.CodeNotFound, "the VM %q no longer exists", m.Name())
		}
		domain, err := describe(l, *ref)
		if err != nil {
			return nil, err
		}
		next, err := persistent(l, *ref)
		if err != nil {
			return nil, err
		}
		return macs(domain.XML, next), nil
	})
	return out, translate(err)
}

func state(s golibvirt.DomainState) instance.State {
	switch s {
	case golibvirt.DomainRunning, golibvirt.DomainBlocked:
		return instance.Running
	case golibvirt.DomainPaused, golibvirt.DomainPmsuspended:
		return instance.Paused
	case golibvirt.DomainShutdown:
		return instance.Stopping
	case golibvirt.DomainShutoff:
		return instance.Stopped
	case golibvirt.DomainCrashed:
		return instance.Failed
	default:
		return instance.Unknown
	}
}

// addresses reads the DHCP leases of a VM, by MAC address. A VM on a network
// that libvirt does not run has none.
func (d *Driver) addresses(ctx context.Context, id string) (map[string][]string, error) {
	return call(ctx, d.conn, func(l *golibvirt.Libvirt) (map[string][]string, error) {
		uuid, err := parseUUID(id)
		if err != nil {
			return nil, err
		}
		ref := golibvirt.Domain{UUID: uuid}
		interfaces, err := l.DomainInterfaceAddresses(ref, uint32(golibvirt.DomainInterfaceAddressesSrcLease), 0)
		if err != nil {
			if !l.IsConnected() {
				return nil, err
			}
			return nil, nil //nolint:nilerr // stopped meanwhile: no address
		}
		if len(interfaces) == 0 {
			// A fixed address, or a network with its own DHCP: the node learned it from
			// the traffic of the VM.
			interfaces, err = l.DomainInterfaceAddresses(ref, uint32(golibvirt.DomainInterfaceAddressesSrcArp), 0)
			if err != nil && !l.IsConnected() {
				return nil, err
			}
		}
		out := map[string][]string{}
		for _, i := range interfaces {
			if len(i.Hwaddr) == 0 {
				continue
			}
			for _, a := range i.Addrs {
				out[i.Hwaddr[0]] = append(out[i.Hwaddr[0]], a.Addr)
			}
		}
		for mac, list := range out {
			out[mac] = instance.SortAddresses(list)
		}
		return out, nil
	})
}

// told asks the VM itself for the addresses of a card, when the node cannot see
// them: on the local network. A VM may lie: this is to be shown, never to send
// traffic there.
func (d *Driver) told(ctx context.Context, id, mac string) []string {
	ctx, cancel := context.WithTimeout(ctx, agentPatience)
	defer cancel()
	uuid, err := parseUUID(id)
	if err != nil {
		return nil
	}
	out, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) ([]string, error) {
		cards, err := l.DomainInterfaceAddresses(golibvirt.Domain{UUID: uuid}, uint32(golibvirt.DomainInterfaceAddressesSrcAgent), 0)
		if err != nil {
			return nil, nil //nolint:nilerr // no agent answers there
		}
		for _, card := range cards {
			if len(card.Hwaddr) == 0 || !strings.EqualFold(card.Hwaddr[0], mac) {
				continue
			}
			var list []string
			for _, a := range card.Addrs {
				list = append(list, a.Addr)
			}
			return instance.SortAddresses(list), nil
		}
		return nil, nil
	})
	if err != nil {
		return nil
	}
	return out
}

// complete adds what the VM says of the kind of address, IPv4 or IPv6, that the
// node does not know.
func complete(known, told []string) string {
	has := map[bool]bool{}
	for _, a := range known {
		has[strings.Contains(a, ":")] = true
	}
	out := slices.Clone(known)
	for _, a := range instance.SortAddresses(told) {
		if v6 := strings.Contains(a, ":"); !has[v6] {
			has[v6], out = true, append(out, a) // a system may have many in IPv6: one is enough
		}
	}
	return strings.Join(instance.SortAddresses(out), ", ")
}

func parseUUID(s string) (golibvirt.UUID, error) {
	var u golibvirt.UUID
	raw, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(raw) != len(u) {
		return u, fmt.Errorf("invalid domain UUID %q", s)
	}
	copy(u[:], raw)
	return u, nil
}

// Describe implements driver.Driver.
func (d *Driver) Describe(ctx context.Context, engineID string) (instance.Details, error) {
	uuid, err := parseUUID(engineID)
	if err != nil {
		return instance.Details{}, err
	}
	domain, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (Domain, error) {
		ref, err := l.DomainLookupByUUID(uuid)
		if err != nil {
			return Domain{}, err
		}
		return describe(l, ref)
	})
	if golibvirt.IsNotFound(err) {
		return instance.Details{}, instance.Errorf(instance.CodeNotFound, "VM %s no longer exists", engineID)
	}
	if err != nil {
		return instance.Details{}, translate(err)
	}
	out := instance.Details{Observed: observe(domain)}
	leases := map[string][]string{}
	if out.State == instance.Running {
		if leases, err = d.addresses(ctx, engineID); err != nil {
			return instance.Details{}, translate(err)
		}
	}
	if devices := domain.XML.Devices; devices != nil {
		for _, i := range devices.Interfaces {
			a := instance.Attachment{Network: interfaceSource(i)}
			if i.MAC != nil {
				a.MAC = i.MAC.Address
				a.Address = strings.Join(leases[a.MAC], ", ")
				if out.State == instance.Running && (!strings.Contains(a.Address, ":") || !strings.Contains(a.Address, ".")) {
					a.Address = complete(leases[a.MAC], d.told(ctx, engineID, a.MAC))
				}
				out.Addresses = append(out.Addresses, leases[a.MAC]...)
			}
			out.Networks = append(out.Networks, a)
		}
		d.reserved(ctx, out.Networks)
		for _, disk := range devices.Disks {
			m := instance.Mount{Source: diskSource(disk), ReadOnly: disk.ReadOnly != nil}
			if disk.Target != nil {
				m.Target = disk.Target.Dev
			}
			out.Mounts = append(out.Mounts, m)
		}
	}
	out.Usage = d.usage(ctx, uuid, out)
	out.Consoles = d.consoles(domain.XML)
	out.User, out.Agent = accountOf(out.Image), agentOf(domain)
	return out, nil
}

func interfaceSource(i libvirtxml.DomainInterface) string {
	switch s := i.Source; {
	case s == nil:
		return "unknown"
	case s.Network != nil:
		return s.Network.Network
	case s.Bridge != nil:
		return "bridge " + s.Bridge.Bridge
	case s.Direct != nil:
		return "direct " + s.Direct.Dev
	default:
		return "other"
	}
}

// usage leaves out what cannot be read: it must not hide the description.
func (d *Driver) usage(ctx context.Context, uuid golibvirt.UUID, details instance.Details) *instance.Usage {
	usage, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (*instance.Usage, error) {
		ref := golibvirt.Domain{UUID: uuid}
		var out instance.Usage
		if details.State == instance.Running {
			if _, _, _, _, cpu, err := l.DomainGetInfo(ref); err == nil {
				out.CPUSeconds = float64(cpu) / 1e9
			}
			if stats, err := l.DomainMemoryStats(ref, uint32(golibvirt.DomainMemoryStatNr), 0); err == nil {
				for _, s := range stats {
					if s.Tag == int32(golibvirt.DomainMemoryStatRss) {
						out.Memory = int64(s.Val) << 10 //nolint:gosec // far below 2^63
					}
				}
			}
		}
		for _, m := range details.Mounts {
			if m.ReadOnly || m.Source == "" {
				continue
			}
			if allocation, _, _, err := l.DomainGetBlockInfo(ref, m.Target, 0); err == nil {
				out.Disk += int64(allocation) //nolint:gosec // far below 2^63
			}
		}
		return &out, nil
	})
	if err != nil {
		return nil
	}
	return usage
}

func subnetOf(ip libvirtxml.NetworkIP) (string, bool) {
	address, err := netip.ParseAddr(ip.Address)
	if err != nil {
		return "", false
	}
	bits := int(ip.Prefix)
	if mask, err := netip.ParseAddr(ip.Netmask); err == nil {
		bits = 0
		for _, b := range mask.AsSlice() {
			for ; b != 0; b <<= 1 {
				bits++
			}
		}
	}
	prefix, err := address.Prefix(bits)
	return prefix.String(), err == nil
}

// find returns the domain of a managed instance, or nil. It reads the marker
// again and refuses a domain without it (ADR-0008).
func find(l *golibvirt.Libvirt, m instance.Managed) (*golibvirt.Domain, error) {
	if err := m.Check(); err != nil {
		return nil, err
	}
	uuid, err := parseUUID(m.ID())
	if err != nil {
		return nil, err
	}
	ref, err := l.DomainLookupByUUID(uuid)
	if golibvirt.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look up %s: %w", m.Name(), err)
	}
	domain, err := describe(l, ref)
	if golibvirt.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", m.Name(), err)
	}
	if found := readMarker(domain.XML); found == nil || found.ID != m.ID() {
		return nil, instance.Errorf(instance.CodeReadOnly, "the VM %q does not carry VirtualFleet's marker: it will not be touched", ref.Name)
	}
	return &ref, nil
}

// write runs fn on the domain of a managed instance, which must exist.
func (d *Driver) write(ctx context.Context, m instance.Managed, fn func(*golibvirt.Libvirt, golibvirt.Domain) error) error {
	_, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		ref, err := find(l, m)
		if err != nil {
			return struct{}{}, err
		}
		if ref == nil {
			return struct{}{}, instance.Errorf(instance.CodeNotFound, "the VM of %q no longer exists in libvirt", m.Name())
		}
		return struct{}{}, fn(l, *ref)
	})
	return translate(err)
}

// Create implements driver.Driver.
func (d *Driver) Create(ctx context.Context, m instance.Managed, spec instance.Spec) error {
	existing, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (*golibvirt.Domain, error) { return find(l, m) })
	if err != nil || existing != nil {
		return translate(err) // nil when it already exists: nothing left to do
	}
	var base, iso *golibvirt.StorageVol
	switch {
	case spec.Source == "" || spec.Source == instance.SourceImage:
		volume, err := d.images.get(ctx, spec.Image, "qcow2")
		if err != nil {
			return translate(err)
		}
		base = &volume
	case spec.Source == instance.SourceISO && strings.Contains(spec.Image, "://"):
		volume, err := d.images.get(ctx, spec.Image, "iso")
		if err != nil {
			return translate(err)
		}
		iso = &volume
	}
	_, err = call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		if spec.Source == instance.SourceISO && iso == nil {
			volume, err := volumeAt(l, spec.Image)
			if err != nil {
				return struct{}{}, err
			}
			iso = &volume
		}
		disks, err := createDisks(ctx, l, m, spec, base, iso)
		if err != nil {
			return struct{}{}, err
		}
		return struct{}{}, define(l, newDomain(m, spec, disks, d.virtualization()))
	})
	return translate(err)
}

// define records a domain. libvirt itself refuses a name that another one has.
func define(l *golibvirt.Libvirt, domain *libvirtxml.Domain) error {
	text, err := domain.Marshal()
	if err != nil {
		return err
	}
	if _, err := l.DomainDefineXMLFlags(text, golibvirt.DomainDefineValidate); err != nil {
		return fmt.Errorf("define %s: %w", domain.Name, err)
	}
	return nil
}

// Start implements driver.Driver.
func (d *Driver) Start(ctx context.Context, m instance.Managed) error {
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		current, _, err := l.DomainGetState(ref, 0)
		if err != nil {
			return err
		}
		switch golibvirt.DomainState(current) {
		case golibvirt.DomainRunning, golibvirt.DomainBlocked:
		case golibvirt.DomainPaused:
			err = l.DomainResume(ref)
		default:
			if domain, err := persistent(l, ref); err == nil {
				// Someone may have changed the network. The VM starts without this address
				// sooner than not at all: what it has is there to see.
				_ = reserve(l, reservation{}, reservationOf(domain))
			}
			err = d.boot(l, ref, m.ID())
		}
		if err != nil {
			return fmt.Errorf("start %s: %w", m.Name(), err)
		}
		// Like a container: it comes back with the host unless it was stopped.
		domain, err := persistent(l, ref)
		if err != nil {
			return err
		}
		return setAutostart(l, ref, readMarker(domain))
	})
}

func setAutostart(l *golibvirt.Libvirt, ref golibvirt.Domain, md *metadata) error {
	if md != nil && md.Autostart == stateOff {
		return l.DomainSetAutostart(ref, 0)
	}
	return l.DomainSetAutostart(ref, 1)
}

// Stop implements driver.Driver.
func (d *Driver) Stop(ctx context.Context, m instance.Managed, timeout time.Duration) error {
	if err := d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		return l.DomainSetAutostart(ref, 0)
	}); err != nil {
		return err
	}
	giveUp := time.Now().Add(timeout)
	var asked time.Time
	for {
		off := false
		err := d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
			current, _, err := l.DomainGetState(ref, 0)
			if err != nil {
				return err
			}
			switch {
			case golibvirt.DomainState(current) == golibvirt.DomainShutoff:
				off = true
				return nil
			case !time.Now().Before(giveUp):
				off = true
				return destroy(l, ref)
			case time.Since(asked) >= stopAgain:
				asked = time.Now()
				// A paused guest cannot answer: it will be forced in the end.
				if err := l.DomainShutdown(ref); err != nil && !hasCode(err, golibvirt.ErrOperationInvalid) {
					return fmt.Errorf("stop %s: %w", m.Name(), err)
				}
			}
			return nil
		})
		if err != nil || off {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(min(stopPoll, max(time.Until(giveUp), 0))):
		}
	}
}

func destroy(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
	err := l.DomainDestroy(ref)
	if hasCode(err, golibvirt.ErrOperationInvalid) {
		return nil // already off
	}
	return err
}

// Delete implements driver.Driver.
func (d *Driver) Delete(ctx context.Context, m instance.Managed, keepVolumes bool) error {
	_, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (struct{}, error) {
		ref, err := find(l, m)
		if err != nil {
			return struct{}{}, err
		}
		if ref != nil {
			if err := findDisks(ctx, l, *ref); err != nil {
				return struct{}{}, err
			}
			if err := destroy(l, *ref); err != nil {
				return struct{}{}, fmt.Errorf("stop %s: %w", m.Name(), err)
			}
			if domain, err := persistent(l, *ref); err == nil {
				if err := reserve(l, reservationOf(domain), reservation{}); err != nil {
					return struct{}{}, err
				}
			}
			const flags = golibvirt.DomainUndefineManagedSave | golibvirt.DomainUndefineSnapshotsMetadata |
				golibvirt.DomainUndefineCheckpointsMetadata | golibvirt.DomainUndefineNvram
			if err := l.DomainUndefineFlags(*ref, flags); err != nil && !golibvirt.IsNotFound(err) {
				return struct{}{}, fmt.Errorf("undefine %s: %w", m.Name(), err)
			}
		}
		volumes, err := ownedVolumes(l, m.ID())
		if err != nil {
			return struct{}{}, err
		}
		for _, v := range volumes {
			if keepVolumes && !isSeed(m, v.Name) {
				continue
			}
			if err := deleteVolume(l, v); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	if err == nil {
		d.forget(m.ID())
	}
	return translate(err)
}

// Watch implements driver.Driver.
func (d *Driver) Watch(ctx context.Context, ready func(), handle func(instance.Event)) error {
	return translate(d.conn.Watch(ctx, ready, func(e LifecycleEvent) {
		handle(instance.Event{Time: time.Now().UTC(), Kind: instance.VM, Name: e.Name, Action: eventAction(e.Type)})
	}))
}

func eventAction(t golibvirt.DomainEventType) string {
	switch t {
	case golibvirt.DomainEventDefined:
		return "define"
	case golibvirt.DomainEventUndefined:
		return "undefine"
	case golibvirt.DomainEventStarted:
		return "start"
	case golibvirt.DomainEventSuspended:
		return "pause"
	case golibvirt.DomainEventResumed:
		return "unpause"
	case golibvirt.DomainEventStopped:
		return "stop"
	case golibvirt.DomainEventShutdown:
		return "shutdown"
	case golibvirt.DomainEventPmsuspended:
		return "suspend"
	case golibvirt.DomainEventCrashed:
		return "crash"
	default:
		return "change"
	}
}

func hasCode(err error, code golibvirt.ErrorNumber) bool {
	var e golibvirt.Error
	return errors.As(err, &e) && golibvirt.ErrorNumber(e.Code) == code //nolint:gosec // a small enumeration
}

// translate gives the errors of libvirt the codes of VirtualFleet.
func translate(err error) error {
	var known *instance.Error
	switch {
	case err == nil:
		return nil
	case errors.As(err, &known):
		if known.Code == instance.CodeUnavailable { // from a VM that cannot be reached
			return known
		}
		return err
	case errors.Is(err, ErrUnavailable):
		return instance.Errorf(instance.CodeUnavailable, "libvirt does not answer: %s", err)
	default:
		return fmt.Errorf("libvirt: %w", err)
	}
}
