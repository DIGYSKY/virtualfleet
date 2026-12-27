package libvirt

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"syscall"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
)

// The parts of libvirt's RPC protocol that a channel needs, from
// https://libvirt.org/kbase/internals/rpc.html.
const (
	rpcProgram = 0x20008086
	rpcVersion = 1

	procConnectOpen    = 1
	procAuthList       = 66
	procAuthPolkit     = 70
	procOpenConsole    = 201
	procOpenChannel    = 296
	procOpenGraphicsFD = 343

	typeCall         = 0
	typeReply        = 1
	typeStream       = 3
	typeReplyWithFDs = 5

	statusOK       = 0
	statusError    = 1
	statusContinue = 2

	authPolkit = 2

	rpcHeader = 28       // bytes, with the size
	maxPacket = 32 << 20 // libvirt's own limit
	maxStream = 64 << 10
)

// channel is a connection of its own to libvirt, for the two things that the
// library cannot do: write to a stream while it reads it, and receive a file
// descriptor.
type channel struct {
	conn    net.Conn
	calls   uint32
	writing sync.Mutex
}

type packet struct {
	procedure, kind, serial, status uint32
	payload                         []byte
}

// openChannel connects to qemu:///system.
func openChannel(ctx context.Context, dials []dialer) (*channel, error) {
	var errs []error
	for _, dial := range dials {
		dialing, cancel := context.WithTimeout(ctx, dialTimeout)
		conn, err := dial(dialing)
		cancel()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		c := &channel{conn: conn}
		if err := c.login(); err != nil {
			_ = conn.Close()
			errs = append(errs, err)
			continue
		}
		return c, nil
	}
	return nil, fmt.Errorf("%w: %w", ErrUnavailable, errors.Join(errs...))
}

func (c *channel) login() error {
	_ = c.conn.SetDeadline(time.Now().Add(dialTimeout))
	defer func() { _ = c.conn.SetDeadline(time.Time{}) }()
	methods, err := c.call(procAuthList, nil) // libvirt wants it, even without authentication
	if err != nil {
		return err
	}
	if len(methods) >= 8 && binary.BigEndian.Uint32(methods[4:]) == authPolkit { // the first of the list
		if _, err := c.call(procAuthPolkit, nil); err != nil {
			return err
		}
	}
	args := xdrString(xdrInt(nil, 1), string(golibvirt.QEMUSystem)) // an optional string that is there
	_, err = c.call(procConnectOpen, xdrInt(args, 0))
	return err
}

// call sends a request and returns the answer. Nothing else must be reading.
func (c *channel) call(procedure uint32, args []byte) ([]byte, error) {
	c.calls++
	if err := c.send(packet{procedure: procedure, kind: typeCall, serial: c.calls, payload: args}); err != nil {
		return nil, err
	}
	for {
		p, err := c.receive()
		if err != nil {
			return nil, err
		}
		if p.serial != c.calls || p.kind != typeReply && p.kind != typeReplyWithFDs {
			continue
		}
		if p.status == statusError {
			return nil, xdrError(p.payload)
		}
		return p.payload, nil
	}
}

func (c *channel) send(p packet) error {
	out := make([]byte, 0, rpcHeader+len(p.payload))
	for _, n := range []uint32{uint32(rpcHeader + len(p.payload)), rpcProgram, rpcVersion, p.procedure, p.kind, p.serial, p.status} { //nolint:gosec // see maxStream
		out = binary.BigEndian.AppendUint32(out, n)
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	_, err := c.conn.Write(append(out, p.payload...))
	return err
}

// receive reads exactly one packet: a buffer would swallow the descriptors that
// may come next.
func (c *channel) receive() (packet, error) {
	var head [rpcHeader]byte
	if _, err := io.ReadFull(c.conn, head[:]); err != nil {
		return packet{}, err
	}
	field := func(i int) uint32 { return binary.BigEndian.Uint32(head[4*i:]) }
	size := field(0)
	if size < rpcHeader || size > maxPacket {
		return packet{}, fmt.Errorf("libvirt sent a packet of %d bytes", size)
	}
	p := packet{procedure: field(3), kind: field(4), serial: field(5), status: field(6), payload: make([]byte, size-rpcHeader)}
	_, err := io.ReadFull(c.conn, p.payload)
	return p, err
}

// descriptor receives one file descriptor. libvirt sends it after the answer,
// along with one byte.
func (c *channel) descriptor() (*os.File, error) {
	conn, local := c.conn.(*net.UnixConn)
	if !local {
		return nil, errors.New("libvirt only hands over a descriptor on its own machine")
	}
	var data [1]byte
	control := make([]byte, syscall.CmsgSpace(4))
	_, n, _, _, err := conn.ReadMsgUnix(data[:], control)
	if err != nil {
		return nil, err
	}
	messages, err := syscall.ParseSocketControlMessage(control[:n])
	if err != nil {
		return nil, fmt.Errorf("read a descriptor: %w", err)
	}
	for _, m := range messages {
		if fds, err := syscall.ParseUnixRights(&m); err == nil && len(fds) == 1 {
			return os.NewFile(uintptr(fds[0]), "console"), nil //nolint:gosec // never negative
		}
	}
	return nil, errors.New("libvirt sent no descriptor")
}

func xdrInt(to []byte, n uint32) []byte { return binary.BigEndian.AppendUint32(to, n) }

func xdrString(to []byte, s string) []byte {
	to = append(xdrInt(to, uint32(len(s))), s...) //nolint:gosec // short
	for len(to)%4 != 0 {
		to = append(to, 0)
	}
	return to
}

func xdrDomain(d golibvirt.Domain) []byte {
	return xdrInt(append(xdrString(nil, d.Name), d.UUID[:]...), uint32(d.ID)) //nolint:gosec // only its bits matter
}

// xdrError reads the start of a remote_error: code, domain, optional message.
func xdrError(data []byte) error {
	if len(data) < 16 {
		return errors.New("libvirt failed without a reason")
	}
	field := func(i int) uint32 { return binary.BigEndian.Uint32(data[4*i:]) }
	e := golibvirt.Error{Code: field(0), Message: "unknown error"}
	if size := int64(field(3)); field(2) == 1 && size <= int64(len(data)-16) {
		e.Message = string(data[16 : 16+size])
	}
	return e
}
