package libvirt

import (
	"context"
	"fmt"
	"slices"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// changeAccess gives a running VM other SSH keys, or another password, through
// its guest agent. The keys that VirtualFleet does not know stay.
func (d *Driver) changeAccess(ctx context.Context, m instance.Managed, c driver.Change) error {
	return d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error {
		domain, err := describe(l, ref)
		if err != nil {
			return err
		}
		if agent := agentOf(domain); agent != instance.AgentReady {
			return instance.NoAgent(m.Name(), agent)
		}
		user := c.After.User
		if user == "" {
			user = accountOf(observe(domain).Image)
		}
		if user == "" {
			return instance.Errorf(instance.CodeInvalid, "the account of the image of %q is unknown", m.Name())
		}
		added, removed := missing(c.After.SSHKeys, c.Before.SSHKeys), missing(c.Before.SSHKeys, c.After.SSHKeys)
		if len(added) > 0 {
			if err := l.DomainAuthorizedSshKeysSet(ref, user, added, uint32(golibvirt.DomainAuthorizedSSHKeysSetAppend)); err != nil {
				return refusedByGuest(m, err)
			}
		}
		if c.After.PasswordHash != c.Before.PasswordHash && c.After.PasswordHash != "" {
			err := l.DomainSetUserPassword(ref, golibvirt.OptString{user}, golibvirt.OptString{c.After.PasswordHash}, golibvirt.DomainPasswordEncrypted)
			if err != nil {
				return refusedByGuest(m, err)
			}
		}
		if len(removed) > 0 {
			if err := l.DomainAuthorizedSshKeysSet(ref, user, removed, uint32(golibvirt.DomainAuthorizedSSHKeysSetRemove)); err != nil {
				return refusedByGuest(m, err)
			}
		}
		return nil
	})
}

// missing gives what is in a list and not in another.
func missing(from, in []string) []string {
	return slices.DeleteFunc(slices.Clone(from), func(s string) bool { return slices.Contains(in, s) })
}

func refusedByGuest(m instance.Managed, err error) error {
	for _, code := range []golibvirt.ErrorNumber{
		golibvirt.ErrAgentUnresponsive, golibvirt.ErrAgentUnsynced, golibvirt.ErrAgentCommandTimeout,
	} {
		if hasCode(err, code) {
			return instance.NoAgent(m.Name(), instance.AgentSilent)
		}
	}
	return fmt.Errorf("the guest agent of %s refused: %w", m.Name(), err)
}

// accountOf gives the account of an image of the catalog, or "".
func accountOf(name string) string {
	name, _ = splitVersion(name)
	if i := slices.IndexFunc(images, func(i image) bool { return i.name == name }); i >= 0 {
		return images[i].user
	}
	return ""
}

// agentOf says whether the guest agent of a VM listens. It is empty when the VM
// does not run.
func agentOf(d Domain) instance.GuestAgent {
	running := active(d)
	if running == nil {
		return ""
	}
	if running.Devices != nil {
		i := slices.IndexFunc(running.Devices.Channels, isAgentChannel)
		if i >= 0 {
			return agentState(running.Devices.Channels[i])
		}
	}
	return instance.AgentNone
}

func agentState(c libvirtxml.DomainChannel) instance.GuestAgent {
	if c.Target.VirtIO.State == "connected" {
		return instance.AgentReady
	}
	return instance.AgentSilent
}
