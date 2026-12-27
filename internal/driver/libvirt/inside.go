package libvirt

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"

	"github.com/DIGYSKY/virtualfleet/internal/inside"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/vsock"
)

// patience is short, but a VM that starts has much to do.
const patience = 10 * time.Second

// NewInside prepares a driver for the libvirt of a VM, which dial reaches.
func NewInside(tempDir string, dial func(ctx context.Context) (net.Conn, error)) *Driver {
	guarded := func(ctx context.Context) (net.Conn, error) {
		conn, err := dial(ctx)
		if err != nil {
			return nil, err
		}
		return &bounded{Conn: conn}, nil
	}
	d := newDriver(&Conn{dials: []dialer{guarded}, patience: patience}, tempDir)
	d.inside = true
	return d
}

// Dial connects to an engine that runs in a VM.
func (d *Driver) Dial(ctx context.Context, m instance.Managed, kind instance.Kind) (net.Conn, error) {
	return d.door(ctx, m, inside.Port(kind))
}

// Cross connects to a program that a VM reaches: the node may have no way to it.
func (d *Driver) Cross(ctx context.Context, m instance.Managed, address string) (net.Conn, error) {
	conn, err := d.door(ctx, m, inside.CrossPort)
	if err != nil {
		return nil, err
	}
	if err := inside.Cross(conn, address); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func (d *Driver) door(ctx context.Context, m instance.Managed, port uint32) (net.Conn, error) {
	var number uint64
	err := d.write(ctx, m, func(l *golibvirt.Libvirt, ref golibvirt.Domain) error { // nobody else may be asked
		domain, err := describe(l, ref)
		if err != nil {
			return err
		}
		running := active(domain)
		if state(domain.State) != instance.Running || running == nil {
			return instance.Errorf(instance.CodeUnavailable, "the VM %q does not run", m.Name())
		}
		if running.Devices == nil || running.Devices.VSock == nil || running.Devices.VSock.CID == nil {
			return instance.Errorf(instance.CodeUnavailable, "the VM %q must restart before VirtualFleet can reach what runs in it", m.Name())
		}
		number, err = strconv.ParseUint(running.Devices.VSock.CID.Address, 10, 32)
		return err
	})
	if err != nil {
		return nil, err
	}
	conn, err := vsock.Dial(ctx, uint32(number), port)
	if err != nil {
		if errors.Is(err, vsock.ErrForbidden) {
			return nil, instance.Errorf(instance.CodeUnavailable, "%s", err)
		}
		return nil, instance.Errorf(instance.CodeUnavailable, "the VM is still starting, or its setup script never ran (%s)", err)
	}
	return conn, nil
}

// bounded is a connection to a libvirt that nobody vouches for. The library
// trusts the size that each packet announces, and would run out of memory.
type bounded struct {
	net.Conn
	size []byte // the first bytes of a packet, until its size is known
	left uint32 // in this packet
}

func (b *bounded) Read(p []byte) (int, error) {
	n, err := b.Conn.Read(p)
	for rest := p[:n]; len(rest) > 0; {
		if b.left == 0 {
			b.size, rest = append(b.size, rest[0]), rest[1:]
			if len(b.size) < 4 {
				continue
			}
			size := binary.BigEndian.Uint32(b.size)
			if size < rpcHeader || size > maxPacket {
				_ = b.Close()
				return 0, fmt.Errorf("libvirt sent a packet of %d bytes", size)
			}
			b.size, b.left = b.size[:0], size-4
			continue
		}
		skipped := min(b.left, uint32(len(rest))) //nolint:gosec // the size of a buffer
		b.left -= skipped
		rest = rest[skipped:]
	}
	return n, err
}
