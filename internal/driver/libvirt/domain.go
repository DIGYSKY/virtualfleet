package libvirt

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"
)

// Domain is a virtual machine as libvirt reports it.
type Domain struct {
	UUID  string
	Name  string
	State golibvirt.DomainState
	// Crashed means that it did not stop by itself, nor because it was asked to.
	Crashed bool
	// Pending means that it will start with other settings than it runs with.
	Pending bool
	XML     *libvirtxml.Domain
	// Next is what a VM of VirtualFleet will be when it starts again.
	Next *libvirtxml.Domain
}

// Domains lists every domain, running or not.
func (c *Conn) Domains(ctx context.Context) ([]Domain, error) {
	return call(ctx, c, func(l *golibvirt.Libvirt) ([]Domain, error) {
		refs, _, err := l.ConnectListAllDomains(1, 0)
		if err != nil {
			return nil, fmt.Errorf("list domains: %w", err)
		}
		domains := make([]Domain, 0, len(refs))
		for _, ref := range refs {
			domain, err := describe(l, ref)
			if golibvirt.IsNotFound(err) {
				continue // deleted since the listing
			}
			if err != nil {
				return nil, fmt.Errorf("read domain %s: %w", ref.Name, err)
			}
			domains = append(domains, domain)
		}
		return domains, nil
	})
}

func describe(l *golibvirt.Libvirt, ref golibvirt.Domain) (Domain, error) {
	state, reason, err := l.DomainGetState(ref, 0)
	if err != nil {
		return Domain{}, err
	}
	raw, err := l.DomainGetXMLDesc(ref, 0)
	if err != nil {
		return Domain{}, err
	}
	parsed := &libvirtxml.Domain{}
	if err := parsed.Unmarshal(raw); err != nil {
		return Domain{}, fmt.Errorf("parse XML: %w", err)
	}
	nameNetworks(raw, parsed)
	// When the system kills QEMU, for lack of memory for example, libvirt says
	// that the domain is off because it crashed.
	why := golibvirt.DomainShutoffReason(reason)
	off := golibvirt.DomainState(state) == golibvirt.DomainShutoff
	pending, next := false, parsed
	if md := readMarker(parsed); md != nil && !off {
		if next, err = persistent(l, ref); err != nil {
			return Domain{}, err
		}
		other := readMarker(next)
		pending = other != nil && other.Revision != md.Revision
	}
	return Domain{
		UUID:    formatUUID(ref.UUID),
		Name:    ref.Name,
		State:   golibvirt.DomainState(state),
		Crashed: off && (why == golibvirt.DomainShutoffCrashed || why == golibvirt.DomainShutoffFailed),
		Pending: pending,
		XML:     parsed,
		Next:    next,
	}, nil
}

// persistent reads what a domain will be when it starts again.
func persistent(l *golibvirt.Libvirt, ref golibvirt.Domain) (*libvirtxml.Domain, error) {
	raw, err := l.DomainGetXMLDesc(ref, golibvirt.DomainXMLInactive|golibvirt.DomainXMLSecure)
	if err != nil {
		return nil, err
	}
	parsed := &libvirtxml.Domain{}
	if err := parsed.Unmarshal(raw); err != nil {
		return nil, fmt.Errorf("parse XML: %w", err)
	}
	return parsed, nil
}

// nameNetworks puts back the network of each card. Once a VM runs on a network
// that is a bridge, libvirt describes the bridge, and libvirtxml then drops the
// name of the network.
func nameNetworks(raw string, domain *libvirtxml.Domain) {
	var cards struct {
		List []struct {
			Source struct {
				Network string `xml:"network,attr"`
			} `xml:"source"`
		} `xml:"devices>interface"`
	}
	if domain.Devices == nil || xml.Unmarshal([]byte(raw), &cards) != nil || len(cards.List) != len(domain.Devices.Interfaces) {
		return
	}
	for i, card := range cards.List {
		if name := card.Source.Network; name != "" {
			domain.Devices.Interfaces[i].Source = &libvirtxml.DomainInterfaceSource{Network: &libvirtxml.DomainInterfaceSourceNetwork{Network: name}}
		}
	}
}

func formatUUID(u golibvirt.UUID) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}

// LifecycleEvent says that a domain was defined, started, stopped...
type LifecycleEvent struct {
	UUID string
	Name string
	Type golibvirt.DomainEventType
}

// errConnectionLost ends Watch when libvirt goes away.
var errConnectionLost = errors.New("connection to libvirt lost")

// Watch calls ready once subscribed, then handle for each lifecycle event. It
// returns nil when ctx ends, and an error if libvirt is or becomes unreachable:
// the caller must then list the domains again, since events may be missing.
func (c *Conn) Watch(ctx context.Context, ready func(), handle func(LifecycleEvent)) error {
	// The subscription must outlive call, so it does not use the result's scope.
	events, err := call(ctx, c, func(l *golibvirt.Libvirt) (<-chan golibvirt.DomainEventLifecycleMsg, error) {
		return l.LifecycleEvents(ctx)
	})
	if ctx.Err() != nil {
		return nil //nolint:nilerr // stopping is not a failure
	}
	if err != nil {
		return fmt.Errorf("subscribe to domain events: %w", err)
	}
	// The library blocks on its channel: drain it so its goroutine can end.
	defer func() {
		go func() {
			for range events { //nolint:revive // draining
			}
		}()
	}()

	ready()
	for {
		select {
		case <-ctx.Done():
			return nil
		case ev, ok := <-events:
			if !ok {
				if ctx.Err() != nil {
					return nil
				}
				return errConnectionLost
			}
			handle(LifecycleEvent{
				UUID: formatUUID(ev.Dom.UUID),
				Name: ev.Dom.Name,
				Type: golibvirt.DomainEventType(ev.Event),
			})
		}
	}
}
