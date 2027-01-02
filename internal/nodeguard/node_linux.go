package nodeguard

import (
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/DIGYSKY/virtualfleet/internal/nodenet"
)

const classDir = "/sys/class/net"

// links lists the interfaces that have an address.
func links() ([]Link, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	table, _ := os.ReadFile("/proc/net/route")
	table6, _ := os.ReadFile("/proc/net/ipv6_route") // missing without IPv6
	ways := defaults(string(table), string(table6))
	var out []Link
	for _, i := range interfaces {
		if i.Flags&net.FlagLoopback != 0 || i.Flags&net.FlagUp == 0 {
			continue
		}
		list, err := i.Addrs()
		if err != nil {
			continue // it is gone
		}
		l := Link{Name: i.Name, Kind: Inner, index: i.Index}
		switch {
		case nodenet.Outside(classDir, i.Name):
			l.Kind = Card
		case tunnel(i.Name):
			l.Kind = VPN
		case slices.Contains(ways, i.Name): // a node that is itself a container has no card
			l.Kind = Card
		}
		for _, a := range list {
			p, err := netip.ParsePrefix(a.String())
			if err == nil && p.Addr().IsGlobalUnicast() {
				l.Addresses = append(l.Addresses, p)
			}
		}
		if len(l.Addresses) > 0 {
			out = append(out, l)
		}
	}
	return out, nil
}

// tunnel says whether an interface has no address of its own on a wire, as WireGuard and
// the others that only carry packets.
func tunnel(name string) bool {
	data, err := os.ReadFile(filepath.Join(classDir, name, "type")) //nolint:gosec // an interface that the kernel named
	kind, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return err == nil && (kind == unix.ARPHRD_NONE || kind == unix.ARPHRD_PPP)
}

const (
	sockDiagByFamily = 20
	skipV6Only       = 11 // INET_DIAG_SKV6ONLY
	requestSize      = 56
	messageSize      = 72
)

// bounds asks the kernel for what /proc does not tell of the sockets that listen, by
// inode. Without an answer, they are taken to be on every interface.
func bounds() map[string]bound {
	out := map[string]bound{}
	for _, family := range []uint8{unix.AF_INET, unix.AF_INET6} {
		for protocol, states := range map[uint8]uint32{unix.IPPROTO_TCP: 1 << 10, unix.IPPROTO_UDP: 1 << 7} {
			_ = diagnose(family, protocol, states, out)
		}
	}
	return out
}

func diagnose(family, protocol uint8, states uint32, out map[string]bound) error {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.NETLINK_SOCK_DIAG)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }()
	wait := unix.NsecToTimeval(int64(2 * time.Second))
	if err := unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &wait); err != nil {
		return err
	}
	ask := make([]byte, unix.SizeofNlMsghdr+requestSize)
	binary.NativeEndian.PutUint32(ask, uint32(len(ask))) //nolint:gosec // 72
	binary.NativeEndian.PutUint16(ask[4:], sockDiagByFamily)
	binary.NativeEndian.PutUint16(ask[6:], unix.NLM_F_REQUEST|unix.NLM_F_DUMP)
	ask[16], ask[17] = family, protocol
	binary.NativeEndian.PutUint32(ask[20:], states)
	if err := unix.Sendto(fd, ask, 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return err
	}
	data := make([]byte, 1<<16)
	for {
		n, _, err := unix.Recvfrom(fd, data, 0)
		if err != nil {
			return err
		}
		if done := readDiagnosis(data[:n], out); done || n == 0 {
			return nil
		}
	}
}

// readDiagnosis reads messages of the kernel, and says whether they are the last ones.
func readDiagnosis(data []byte, out map[string]bound) bool {
	align := func(n int) int { return (n + 3) &^ 3 }
	for len(data) >= unix.SizeofNlMsghdr {
		size := int(binary.NativeEndian.Uint32(data))
		kind := binary.NativeEndian.Uint16(data[4:])
		if size < unix.SizeofNlMsghdr || size > len(data) || kind == unix.NLMSG_DONE || kind == unix.NLMSG_ERROR {
			return true
		}
		body := data[unix.SizeofNlMsghdr:size]
		if len(body) >= messageSize {
			b := bound{link: int(binary.NativeEndian.Uint32(body[40:]))}
			inode := binary.NativeEndian.Uint32(body[68:])
			for more := body[messageSize:]; len(more) >= unix.SizeofNlAttr; {
				length := int(binary.NativeEndian.Uint16(more))
				if length < unix.SizeofNlAttr || length > len(more) {
					break
				}
				if binary.NativeEndian.Uint16(more[2:]) == skipV6Only && length > unix.SizeofNlAttr {
					b.only6 = more[unix.SizeofNlAttr] != 0
				}
				more = more[min(align(length), len(more)):]
			}
			out[strconv.FormatUint(uint64(inode), 10)] = b
		}
		data = data[min(align(size), len(data)):]
	}
	return false
}
