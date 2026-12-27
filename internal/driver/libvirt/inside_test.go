package libvirt

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

type closing struct {
	net.Conn
	in     io.Reader
	closed bool
}

func (c *closing) Read(p []byte) (int, error) { return c.in.Read(p) }
func (c *closing) Close() error               { c.closed = true; return nil }

func TestBoundedPackets(t *testing.T) {
	packet := func(announced, size int) string {
		out := make([]byte, size)
		binary.BigEndian.PutUint32(out, uint32(announced)) //nolint:gosec // small
		return string(out)
	}
	good := packet(40, 40) + packet(rpcHeader, rpcHeader) + packet(3000, 3000)
	for _, c := range []struct {
		name, sent string
		fails      bool
	}{
		{"good packets", good, false},
		{"a huge one", good + packet(maxPacket+1, 40), true},
		{"a tiny one", good + packet(3, 40), true},
	} {
		for how, in := range map[string]io.Reader{
			"at once": strings.NewReader(c.sent), "byte by byte": iotest.OneByteReader(strings.NewReader(c.sent)),
		} {
			conn := &closing{in: in}
			got, err := io.ReadAll(&bounded{Conn: conn})
			if (err != nil) != c.fails || conn.closed != c.fails || !c.fails && string(got) != c.sent {
				t.Errorf("%s, %s: %d bytes of %d, %v", c.name, how, len(got), len(c.sent), err)
			}
		}
	}
}

// A daemon that accepts the connection and never answers holds nobody for ever.
func TestSilentLibvirt(t *testing.T) {
	d := NewInside(t.TempDir(), func(context.Context) (net.Conn, error) {
		near, far := net.Pipe()
		go func() { _, _ = io.Copy(io.Discard, far) }()
		return near, nil
	})
	d.conn.patience = 200 * time.Millisecond
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := d.List(ctx); err == nil {
		t.Error("it answered")
	}
	closed := make(chan error)
	go func() { closed <- d.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for it")
	}
}
