package libvirt

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// fakeLibvirt answers the calls of one channel. It gives the serial console an
// echo, and the screen a banner.
type fakeLibvirt struct {
	c     *channel
	calls []uint32
	polk  bool
	fail  string
	held  []int
}

func (f *fakeLibvirt) serve() {
	defer func() {
		_ = f.c.conn.Close()
		for _, fd := range f.held {
			_ = syscall.Close(fd)
		}
	}()
	for {
		in, err := f.c.receive()
		if err != nil {
			return
		}
		if in.kind == typeStream {
			if string(in.payload) == "exit" {
				in.status, in.payload = statusOK, nil
			}
			_ = f.c.send(in)
			continue
		}
		f.calls = append(f.calls, in.procedure)
		out := packet{procedure: in.procedure, kind: typeReply, serial: in.serial}
		switch in.procedure {
		case procAuthList:
			out.payload = xdrInt(nil, 0)
			if f.polk {
				out.payload = xdrInt(xdrInt(nil, 1), authPolkit)
			}
		case procOpenConsole, procOpenChannel, procOpenGraphicsFD:
			if f.fail != "" {
				out.status = statusError
				out.payload = xdrString(xdrInt(xdrInt(xdrInt(nil, uint32(golibvirt.ErrOperationInvalid)), 10), 1), f.fail)
			}
		}
		_ = f.c.send(out)
		if in.procedure == procOpenGraphicsFD && f.fail == "" {
			f.handOver()
		}
	}
}

func (f *fakeLibvirt) handOver() {
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		panic(err)
	}
	_, _ = syscall.Write(pair[1], []byte("RFB 003.008\n"))
	_, _, _ = f.c.conn.(*net.UnixConn).WriteMsgUnix([]byte{0}, syscall.UnixRights(pair[0]), nil)
	_ = syscall.Close(pair[1])
	// macOS may lose what waits in a socket that only a message still holds.
	f.held = append(f.held, pair[0])
}

func newFakeLibvirt(t *testing.T, f *fakeLibvirt) (path string, done chan struct{}) {
	t.Helper()
	dir, err := os.MkdirTemp("", "virtualfleet") // t.TempDir is too long for a socket
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "libvirt.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close(); _ = os.RemoveAll(dir) })
	done = make(chan struct{})
	go func() {
		defer close(done)
		if conn, err := listener.Accept(); err == nil {
			f.c = &channel{conn: conn}
			f.serve()
		}
	}()
	return path, done
}

func TestSerialOverAChannel(t *testing.T) {
	f := &fakeLibvirt{polk: true}
	path, done := newFakeLibvirt(t, f)
	c, err := openChannel(t.Context(), NewConn(filepath.Join(filepath.Dir(path), "none"), path).dials)
	if err != nil {
		t.Fatal(err)
	}
	s, err := openSerial(c, golibvirt.Domain{Name: "vm", ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("0123456789", maxStream/4) // more than one packet
	go func() { _, _ = s.Write([]byte(long)) }()
	got := make([]byte, len(long))
	if _, err := io.ReadFull(s, got); err != nil || string(got) != long {
		t.Errorf("read %d bytes, %v", len(got), err)
	}
	_, _ = s.Write([]byte("exit"))
	if n, err := s.Read(got); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("after the end: %d, %v", n, err)
	}
	if err := errors.Join(s.Close(), s.Close()); err != nil {
		t.Error(err)
	}
	<-done
	if want := []uint32{procAuthList, procAuthPolkit, procConnectOpen, procOpenConsole}; !slices.Equal(f.calls, want) {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestPortOverAChannel(t *testing.T) {
	f := &fakeLibvirt{}
	path, done := newFakeLibvirt(t, f)
	c, err := openChannel(t.Context(), NewConn(path).dials)
	if err != nil {
		t.Fatal(err)
	}
	p, err := openPort(c, golibvirt.Domain{Name: "vm", ID: 1}, "fr.virtualfleet.run")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = p.Write([]byte("hello"))
	got := make([]byte, 5)
	if _, err := io.ReadFull(p, got); err != nil || string(got) != "hello" {
		t.Errorf("read %q, %v", got, err)
	}
	_ = p.Close()
	<-done
	if !slices.Contains(f.calls, procOpenChannel) {
		t.Errorf("calls = %v", f.calls)
	}
}

func TestScreenOverAChannel(t *testing.T) {
	path, _ := newFakeLibvirt(t, &fakeLibvirt{})
	c, err := openChannel(t.Context(), NewConn(path).dials)
	if err != nil {
		t.Fatal(err)
	}
	s, err := openScreen(c, golibvirt.Domain{Name: "vm", ID: 1}, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(s) // the other end is closed
	if string(got) != "RFB 003.008\n" || err != nil {
		t.Errorf("read %q, %v", got, err)
	}
	if err := s.Close(); err != nil {
		t.Error(err)
	}
}

func TestChannelReportsWhatLibvirtSays(t *testing.T) {
	path, _ := newFakeLibvirt(t, &fakeLibvirt{fail: "domain is not running"})
	c, err := openChannel(t.Context(), NewConn(path).dials)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.conn.Close() }()
	var known golibvirt.Error
	if _, err := openSerial(c, golibvirt.Domain{}); !errors.As(err, &known) ||
		known.Code != uint32(golibvirt.ErrOperationInvalid) || known.Message != "domain is not running" {
		t.Errorf("error = %#v", err)
	}
	for _, short := range [][]byte{nil, make([]byte, 15), binary.BigEndian.AppendUint32(make([]byte, 12), 1<<31)} {
		if xdrError(short) == nil {
			t.Error("no error")
		}
	}
}

// Nothing listens: the screen of a VM is for VirtualFleet only.
func TestNewVMsHaveAScreenWithoutAPort(t *testing.T) {
	text := newXML(t, instance.Spec{Image: "debian-13", VCPU: 1, Memory: 1 << 30})
	var domain libvirtxml.Domain
	if err := domain.Unmarshal(text); err != nil {
		t.Fatal(err)
	}
	if got := (&Driver{}).consoles(&domain); !slices.Equal(got, []instance.ConsoleMode{instance.Screen, instance.Serial}) {
		t.Errorf("consoles = %v", got)
	}
	vnc := domain.Devices.Graphics[0].VNC
	if !strings.Contains(text, `<listen type="none"`) || vnc.Port != 0 || vnc.AutoPort == "yes" || vnc.Listen != "" {
		t.Errorf("the screen listens: %s", text)
	}
	if got := (&Driver{}).consoles(&libvirtxml.Domain{Devices: &libvirtxml.DomainDeviceList{Consoles: domain.Devices.Consoles}}); !slices.Equal(got, []instance.ConsoleMode{instance.Serial}) {
		t.Errorf("without a screen: %v", got)
	}
}
