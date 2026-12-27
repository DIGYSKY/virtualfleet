package docker

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
)

func frame(stream byte, text string) string {
	head := make([]byte, 8)
	head[0] = stream
	binary.BigEndian.PutUint32(head[4:], uint32(len(text))) //nolint:gosec // short
	return string(head) + text
}

func TestTunnel(t *testing.T) {
	sent := frame(1, "HTTP/1.1 ") + frame(2, "a warning\n") + frame(1, "") + frame(1, "200 OK")
	for name, in := range map[string]io.Reader{
		"at once": strings.NewReader(sent), "byte by byte": iotest.OneByteReader(strings.NewReader(sent)),
	} {
		var got bytes.Buffer
		_, err := got.ReadFrom(&tunnel{in: in})
		if got.String() != "HTTP/1.1 200 OK" || err == nil || err.Error() != "a warning" {
			t.Errorf("%s: %q %v, want the output, then what the program complained about", name, got.String(), err)
		}
	}
	long := &tunnel{in: strings.NewReader(strings.Repeat(frame(2, strings.Repeat("x", 1000)), 100))}
	if _, err := io.ReadAll(long); err == nil || len(err.Error()) > maxFailure {
		t.Error("an engine that nobody vouches for may not fill the memory")
	}
}

// The requests must go through the connection of the instance, in plain HTTP,
// and an answer must have an end.
func TestInsideClient(t *testing.T) {
	near, far := net.Pipe()
	defer func() { _ = far.Close() }()
	d, err := NewInside(func(context.Context) (net.Conn, error) { return near, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	go func() {
		server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Api-Version", "1.51")
			w.Header().Set("Content-Type", "application/json")
			if strings.HasSuffix(r.URL.Path, "/containers/json") {
				_, _ = io.WriteString(w, "[")
				blank := bytes.Repeat([]byte(" "), 1<<20)
				for range maxAnswer>>20 + 1 {
					if _, err := w.Write(blank); err != nil {
						return
					}
				}
				_, _ = io.WriteString(w, "]")
			}
		})}
		_ = server.Serve(&once{conn: far, done: t.Context().Done()})
	}()
	if _, err := d.List(t.Context()); err == nil {
		t.Error("an endless answer was read")
	}
}

// once is a listener for one connection.
type once struct {
	conn net.Conn
	done <-chan struct{}
}

func (o *once) Accept() (net.Conn, error) {
	if c := o.conn; c != nil {
		o.conn = nil
		return c, nil
	}
	<-o.done
	return nil, net.ErrClosed
}
func (o *once) Close() error   { return nil }
func (o *once) Addr() net.Addr { return &net.UnixAddr{Name: "test"} }
