package systemd

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// manager plays systemd: it receives what the server says.
func manager(t *testing.T) func() (string, []int) {
	t.Helper()
	dir, err := os.MkdirTemp("", "sd") // t.TempDir is too long for a socket on macOS
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "n")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	t.Setenv("NOTIFY_SOCKET", path)
	return func() (string, []int) {
		t.Helper()
		text, rights := make([]byte, 4096), make([]byte, 1024)
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, m, _, _, err := conn.ReadMsgUnix(text, rights)
		if err != nil {
			t.Fatal(err)
		}
		var files []int
		if m > 0 {
			messages, err := syscall.ParseSocketControlMessage(rights[:m])
			if err != nil {
				t.Fatal(err)
			}
			if files, err = syscall.ParseUnixRights(&messages[0]); err != nil {
				t.Fatal(err)
			}
		}
		return string(text[:n]), files
	}
}

func TestWithoutSystemd(t *testing.T) {
	t.Setenv("NOTIFY_SOCKET", "")
	if err := Notify("READY=1"); err != nil {
		t.Fatal(err)
	}
	var none *Store
	if none.Active() || none.Take("127.0.0.1:80") != nil || none.TakePackets("127.0.0.1:80") != nil || none.Keep("tcp", "127.0.0.1:80", nil) != nil {
		t.Fatal("nothing should happen without a store")
	}
	none.Forget("tcp", "127.0.0.1:80")
	none.Release()
}

// A listener goes from one run to the next: who connects in between waits.
func TestKeep(t *testing.T) {
	read := manager(t)
	t.Setenv("FDSTORE", "8")
	first, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := first.Addr().String()
	if err := (&Store{}).Keep("tcp", address, first); err != nil {
		t.Fatal(err)
	}
	if text, _ := read(); !strings.HasPrefix(text, "FDSTOREREMOVE=1\n") {
		t.Fatalf("got %q", text)
	}
	text, files := read()
	name := nameOf("tcp", address)
	if text != "FDSTORE=1\nFDNAME="+name || len(files) != 1 {
		t.Fatalf("got %q, %d files", text, len(files))
	}
	_ = first.Close()

	visitor, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatalf("refused during the restart: %v", err)
	}
	defer func() { _ = visitor.Close() }()

	next := &Store{inherited: map[string]*os.File{name: os.NewFile(uintptr(files[0]), name)}}
	second := next.Take(address)
	if second == nil {
		t.Fatal("the next run did not get the listener")
	}
	defer func() { _ = second.Close() }()
	conn, err := second.Accept()
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if next.Take(address) != nil {
		t.Fatal("a listener is only there once")
	}
}

// In UDP, what comes during the restart is read by the next run.
func TestKeepPackets(t *testing.T) {
	read := manager(t)
	t.Setenv("FDSTORE", "8")
	first, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := first.LocalAddr().String()
	if err := (&Store{}).Keep("udp", address, first); err != nil {
		t.Fatal(err)
	}
	read()
	text, files := read()
	name := nameOf("udp", address)
	if text != "FDSTORE=1\nFDNAME="+name || len(files) != 1 {
		t.Fatalf("got %q, %d files", text, len(files))
	}
	_ = first.Close()
	visitor, err := net.Dial("udp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = visitor.Close() }()
	if _, err := visitor.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	next := &Store{inherited: map[string]*os.File{name: os.NewFile(uintptr(files[0]), name)}}
	if next.Take(address) != nil {
		t.Fatal("the same address in TCP is another port")
	}
	second := next.TakePackets(address)
	if second == nil {
		t.Fatal("the next run did not get the socket")
	}
	defer func() { _ = second.Close() }()
	_ = second.SetReadDeadline(time.Now().Add(5 * time.Second))
	buffer := make([]byte, 16)
	if n, _, err := second.ReadFrom(buffer); err != nil || string(buffer[:n]) != "hello" {
		t.Fatalf("got %q, %v", buffer[:n], err)
	}
}

func TestRelease(t *testing.T) {
	read := manager(t)
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{inherited: map[string]*os.File{"tcp=[,,],443": f}}
	s.Release()
	if text, _ := read(); text != "FDSTOREREMOVE=1\nFDNAME=tcp=[,,],443" || f.Close() == nil {
		t.Fatalf("got %q, and the file must be closed", text)
	}
}

func TestOpenIgnoresAnotherProcess(t *testing.T) {
	t.Setenv("LISTEN_PID", strconv.Itoa(os.Getpid()+1))
	t.Setenv("LISTEN_FDS", "1")
	t.Setenv("LISTEN_FDNAMES", "x")
	if s := Open(); len(s.inherited) != 0 || os.Getenv("LISTEN_FDS") != "" {
		t.Fatal("these files are not for this process")
	}
}
