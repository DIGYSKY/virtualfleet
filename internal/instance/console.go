package instance

import (
	"io"
	"path"
	"slices"
	"strings"
)

// ConsoleMode is a way to use an instance directly.
type ConsoleMode string

// The modes of a console.
const (
	Screen ConsoleMode = "screen" // what a VM displays, in the RFB protocol of VNC
	Serial ConsoleMode = "serial" // the text console of a VM
	Shell  ConsoleMode = "shell"  // a new terminal in a container
)

// ConsoleOptions chooses the console to open.
type ConsoleOptions struct {
	Mode ConsoleMode `json:"mode"`

	// Containers only.
	Shell   string `json:"shell,omitempty"` // bash or sh when empty
	User    string `json:"user,omitempty"`  // the one of the image when empty
	Columns int    `json:"columns,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	// Confined refuses a container that reaches out to the node.
	Confined bool `json:"confined,omitempty"`
}

// UsualCapabilities are those that Docker gives to every container.
var UsualCapabilities = []string{
	"AUDIT_WRITE", "CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "MKNOD", "NET_BIND_SERVICE", "NET_RAW", "SETFCAP", "SETGID", "SETPCAP",
	"SETUID", "SYS_CHROOT",
}

// ReachesNode says whether the settings of a container open the node to whoever has a
// terminal in it: its files, its Docker, its devices, its network or its kernel.
func (s Spec) ReachesNode() bool {
	return s.Privileged || s.Network == "host" || len(s.Devices) > 0 || s.GPU != "" ||
		slices.ContainsFunc(s.Mounts, func(m Mount) bool { return path.IsAbs(m.Source) }) ||
		slices.ContainsFunc(s.Capabilities, func(c string) bool { return !Usual(c) })
}

// Usual says whether Docker gives this capability to every container.
func Usual(capability string) bool {
	return slices.Contains(UsualCapabilities, strings.TrimPrefix(strings.ToUpper(capability), "CAP_"))
}

// ErrReachesNode refuses a terminal in a container that ReachesNode.
func ErrReachesNode(name string) error {
	return Errorf(CodeForbidden, "%q has access to the node: only an administrator may open its console", name)
}

// Console is an open console. Read gives what it shows, and io.EOF once the
// shell or the instance has ended. Write types. Close ends both, from any
// goroutine.
type Console interface {
	io.ReadWriteCloser
	// Resize does nothing where the size is not known to the instance.
	Resize(columns, rows int) error
}
