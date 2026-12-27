package libvirt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Console implements driver.Driver.
func (d *Driver) Console(ctx context.Context, m instance.Managed, opts instance.ConsoleOptions) (instance.Console, error) {
	if opts.Mode != instance.Screen && opts.Mode != instance.Serial {
		return nil, instance.Errorf(instance.CodeInvalid, "a VM has no %s: open its screen or its serial console", opts.Mode)
	}
	if opts.Mode == instance.Screen && d.inside {
		return nil, instance.Errorf(instance.CodeInvalid, "VirtualFleet cannot open the screen of a VM that runs in another one: use its serial console")
	}
	return d.enter(ctx, m, func(c *channel, ref golibvirt.Domain, domain *libvirtxml.Domain) (instance.Console, error) {
		if opts.Mode == instance.Serial {
			return openSerial(c, ref)
		}
		return openScreen(c, ref, screenIndex(domain))
	})
}

// Port implements driver.Guest.
func (d *Driver) Port(ctx context.Context, m instance.Managed, name string) (io.ReadWriteCloser, error) {
	return d.enter(ctx, m, func(c *channel, ref golibvirt.Domain, _ *libvirtxml.Domain) (instance.Console, error) {
		return openPort(c, ref, name)
	})
}

// enter opens something of a running VM over a connection of its own. ctx only
// limits the opening.
func (d *Driver) enter(ctx context.Context, m instance.Managed, open func(*channel, golibvirt.Domain, *libvirtxml.Domain) (instance.Console, error)) (instance.Console, error) {
	type found struct {
		ref    golibvirt.Domain
		domain Domain
	}
	vm, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (found, error) {
		ref, err := find(l, m)
		if err != nil {
			return found{}, err
		}
		if ref == nil {
			return found{}, instance.Errorf(instance.CodeNotFound, "the VM of %q no longer exists in libvirt", m.Name())
		}
		domain, err := describe(l, *ref)
		return found{*ref, domain}, err
	})
	if err != nil {
		return nil, translate(err)
	}
	if s := state(vm.domain.State); s != instance.Running && s != instance.Paused {
		return nil, instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	}
	c, err := openChannel(ctx, d.conn.dials)
	if err != nil {
		return nil, translate(err)
	}
	stop := context.AfterFunc(ctx, func() { _ = c.conn.Close() })
	console, err := open(c, vm.ref, vm.domain.XML)
	if !stop() && err == nil {
		_ = console.Close()
		err = ctx.Err()
	}
	if err != nil {
		_ = c.conn.Close()
		return nil, translate(err)
	}
	return console, nil
}

// consoles says which consoles a VM offers.
func (d *Driver) consoles(domain *libvirtxml.Domain) []instance.ConsoleMode {
	var out []instance.ConsoleMode
	if screenIndex(domain) >= 0 && !d.inside {
		out = append(out, instance.Screen)
	}
	if domain.Devices != nil && len(domain.Devices.Consoles)+len(domain.Devices.Serials) > 0 {
		out = append(out, instance.Serial)
	}
	return out
}

// screenIndex returns the position of the VNC screen of a VM, or -1.
func screenIndex(domain *libvirtxml.Domain) int {
	if domain.Devices != nil {
		for i, g := range domain.Devices.Graphics {
			if g.VNC != nil {
				return i
			}
		}
	}
	return -1
}

// openScreen asks QEMU for a VNC connection, which libvirt hands over. The VM
// needs no port, and nobody else can reach its screen.
func openScreen(c *channel, ref golibvirt.Domain, index int) (instance.Console, error) {
	if index < 0 {
		return nil, instance.Errorf(instance.CodeInvalid, "this VM has no screen: use its serial console")
	}
	args := xdrInt(xdrInt(xdrDomain(ref), uint32(index)), uint32(golibvirt.DomainOpenGraphicsSkipauth)) //nolint:gosec // small
	if _, err := c.call(procOpenGraphicsFD, args); err != nil {
		return nil, fmt.Errorf("open the screen: %w", err)
	}
	file, err := c.descriptor()
	if err != nil {
		return nil, fmt.Errorf("open the screen: %w", err)
	}
	link, err := net.FileConn(file)
	_ = file.Close() // FileConn has its own copy
	if err != nil {
		return nil, fmt.Errorf("open the screen: %w", err)
	}
	_ = c.conn.Close() // libvirt has nothing more to do
	return screen{link}, nil
}

type screen struct{ net.Conn }

func (s screen) Read(p []byte) (int, error) {
	n, err := s.Conn.Read(p)
	if err != nil {
		err = io.EOF // the VM or Close
	}
	return n, err
}

func (screen) Resize(int, int) error { return nil }

// serial is the stream of a serial console, or of a virtual serial port.
type serial struct {
	channel   *channel
	procedure uint32 // what opened it
	stream    uint32
	rest      []byte // received, not read yet
}

// openSerial takes the console, even from someone else: it only has room for one.
func openSerial(c *channel, ref golibvirt.Domain) (instance.Console, error) {
	args := xdrInt(xdrDomain(ref), 0) // no device name: the first console
	if _, err := c.call(procOpenConsole, xdrInt(args, uint32(golibvirt.DomainConsoleForce))); err != nil {
		return nil, fmt.Errorf("open the serial console: %w", err)
	}
	return &serial{channel: c, procedure: procOpenConsole, stream: c.calls}, nil
}

// openPort takes a virtual serial port, even from someone else.
func openPort(c *channel, ref golibvirt.Domain, name string) (instance.Console, error) {
	args := xdrString(xdrInt(xdrDomain(ref), 1), name)
	if _, err := c.call(procOpenChannel, xdrInt(args, uint32(golibvirt.DomainChannelForce))); err != nil {
		return nil, fmt.Errorf("open the port %s: %w", name, err)
	}
	return &serial{channel: c, procedure: procOpenChannel, stream: c.calls}, nil
}

func (s *serial) Read(p []byte) (int, error) {
	for len(s.rest) == 0 {
		in, err := s.channel.receive()
		if err != nil {
			return 0, io.EOF //nolint:nilerr // libvirt or Close
		}
		if in.kind != typeStream || in.serial != s.stream {
			continue
		}
		switch {
		case in.status == statusError:
			return 0, xdrError(in.payload)
		case in.status == statusOK || len(in.payload) == 0:
			return 0, io.EOF
		}
		s.rest = in.payload
	}
	n := copy(p, s.rest)
	s.rest = s.rest[n:]
	return n, nil
}

func (s *serial) Write(p []byte) (int, error) {
	sent := 0
	for sent < len(p) {
		part := p[sent:min(len(p), sent+maxStream)]
		err := s.channel.send(packet{procedure: s.procedure, kind: typeStream, serial: s.stream, status: statusContinue, payload: part})
		if err != nil {
			return sent, err
		}
		sent += len(part)
	}
	return sent, nil
}

// Close leaves libvirt, which frees the console.
func (s *serial) Close() error {
	if err := s.channel.conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}

// Resize does nothing: a serial line has no size.
func (s *serial) Resize(int, int) error { return nil }
