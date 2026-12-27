// Package inside holds what a VM needs for VirtualFleet to manage what runs in it. No
// program of VirtualFleet runs there: its engines are reached through a vsock (ADR-0023).
package inside

import (
	_ "embed"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// The ports of the doors, one for each engine.
const (
	dockerPort  = 7443
	libvirtPort = 7444
)

// CrossPort is the port of the door to the programs that the VM reaches.
const CrossPort = 7445

const (
	crossTimeout = 10 * time.Second
	maxReply     = 200
)

// Cross asks this door to lead to a program. From then on, the connection is the one
// of this program.
func Cross(conn net.Conn, address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if err := conn.SetDeadline(time.Now().Add(crossTimeout)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(conn, "%s %s\n", host, port); err != nil {
		return err
	}
	var reply []byte
	for one := make([]byte, 1); len(reply) < maxReply; { // what follows is for someone else
		if _, err := io.ReadFull(conn, one); err != nil {
			return err
		}
		if one[0] == '\n' {
			break
		}
		reply = append(reply, one[0])
	}
	if string(reply) != "+" {
		return fmt.Errorf("%s: %s", address, strings.ToValidUTF8(strings.TrimPrefix(string(reply), "-"), ""))
	}
	return conn.SetDeadline(time.Time{})
}

// Port returns the port that leads to the engine of these instances.
func Port(kind instance.Kind) uint32 {
	if kind == instance.VM {
		return libvirtPort
	}
	return dockerPort
}

//go:embed setup.sh
var setup string

// Script returns what must run once in the VM, as root.
func Script(kinds []instance.Kind) string {
	names := make([]string, 0, len(kinds))
	for _, k := range kinds {
		names = append(names, string(k))
	}
	slices.Sort(names)
	return strings.NewReplacer(
		"@KINDS@", strings.Join(names, " "), "@CTR@", strconv.Itoa(dockerPort), "@VM@", strconv.Itoa(libvirtPort),
		"@NET@", strconv.Itoa(CrossPort),
	).Replace(setup)
}
