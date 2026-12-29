// Package systemd talks to the service manager: it says when the server is ready,
// and leaves it the listening sockets during a restart (ADR-0044). Without systemd,
// everything here does nothing.
package systemd

import (
	"net"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// firstFile is the number of the first file that systemd passes.
const firstFile = 3

// Notify tells systemd about this process, such as "READY=1".
func Notify(state string) error { return send(state, nil) }

func send(state string, rights []byte) error {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return nil
	}
	// The standard library refuses to pass files through such a connection.
	fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(fd) }()
	syscall.CloseOnExec(fd)
	return syscall.Sendmsg(fd, []byte(state), rights, &syscall.SockaddrUnix{Name: path}, 0)
}

// Store holds listeners from one run of the server to the next: whoever connects in
// between waits instead of being refused.
type Store struct {
	inherited map[string]*os.File
}

// Open takes what the last run left. It must be called once, before anything starts
// another program.
func Open() *Store {
	s := &Store{inherited: map[string]*os.File{}}
	pid, count, names := os.Getenv("LISTEN_PID"), os.Getenv("LISTEN_FDS"), os.Getenv("LISTEN_FDNAMES")
	for _, name := range []string{"LISTEN_PID", "LISTEN_FDS", "LISTEN_FDNAMES"} {
		_ = os.Unsetenv(name)
	}
	n, err := strconv.Atoi(count)
	if err != nil || pid != strconv.Itoa(os.Getpid()) {
		return s
	}
	list := strings.Split(names, ":")
	for i := range n {
		fd := firstFile + i
		syscall.CloseOnExec(fd)
		name := ""
		if i < len(list) {
			name = list[i]
		}
		file := os.NewFile(uintptr(fd), name)
		if s.inherited[name] != nil {
			_ = file.Close()
			continue
		}
		s.inherited[name] = file
	}
	return s
}

// Active says whether systemd keeps what Keep gives it.
func (s *Store) Active() bool {
	n, _ := strconv.Atoi(os.Getenv("FDSTORE"))
	return s != nil && n > 0 && os.Getenv("NOTIFY_SOCKET") != ""
}

// nameOf turns an address of a network, tcp or udp, into a name, where systemd
// accepts no colon.
func nameOf(network, address string) string {
	return network + "=" + strings.ReplaceAll(address, ":", ",")
}

// Take returns the listener that the last run had on this address, or nil.
func (s *Store) Take(address string) net.Listener { return take(s, "tcp", address, net.FileListener) }

// TakePackets is Take for UDP. What came in between is still there to read.
func (s *Store) TakePackets(address string) net.PacketConn {
	return take(s, "udp", address, net.FilePacketConn)
}

func take[T any](s *Store, network, address string, open func(*os.File) (T, error)) (none T) {
	if s == nil {
		return none
	}
	name := nameOf(network, address)
	file := s.inherited[name]
	if file == nil {
		return none
	}
	delete(s.inherited, name)
	defer func() { _ = file.Close() }()
	socket, err := open(file)
	if err != nil {
		s.forget(name)
		return none
	}
	return socket
}

// Keep leaves a listening socket to systemd until Forget.
func (s *Store) Keep(network, address string, socket any) error {
	if !s.Active() {
		return nil
	}
	own, ok := socket.(syscall.Conn)
	if !ok {
		return nil
	}
	raw, err := own.SyscallConn()
	if err != nil {
		return err
	}
	name := nameOf(network, address)
	s.forget(name) // or the same socket would be there twice after a restart
	var sent error
	if err := raw.Control(func(fd uintptr) {
		sent = send("FDSTORE=1\nFDNAME="+name, syscall.UnixRights(int(fd)))
	}); err != nil {
		return err
	}
	return sent
}

// Forget lets go of an address.
func (s *Store) Forget(network, address string) {
	if s.Active() {
		s.forget(nameOf(network, address))
	}
}

func (s *Store) forget(name string) { _ = Notify("FDSTOREREMOVE=1\nFDNAME=" + name) }

// Release closes what the last run left and that nobody took.
func (s *Store) Release() {
	if s == nil {
		return
	}
	for name, file := range s.inherited {
		_ = file.Close()
		s.forget(name)
		delete(s.inherited, name)
	}
}
