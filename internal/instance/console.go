package instance

import "io"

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
}

// Console is an open console. Read gives what it shows, and io.EOF once the
// shell or the instance has ended. Write types. Close ends both, from any
// goroutine.
type Console interface {
	io.ReadWriteCloser
	// Resize does nothing where the size is not known to the instance.
	Resize(columns, rows int) error
}
