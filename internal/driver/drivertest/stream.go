package drivertest

import (
	"context"
	"io"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

var _ driver.Streamer = (*Fake)(nil)

// OnStream does the work of the programs that read and write data in the containers.
func (f *Fake) OnStream(do func(name string, command []string, in io.Reader, out io.Writer) error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.streaming = do
}

// Stream implements driver.Streamer.
func (f *Fake) Stream(_ context.Context, m instance.Managed, command []string, in io.Reader, out io.Writer) error {
	f.mu.Lock()
	o, do, down := f.find(m), f.streaming, f.down
	f.mu.Unlock()
	switch {
	case down != nil:
		return down
	case o == nil || o.State != instance.Running:
		return instance.Errorf(instance.CodeInvalid, "%q is not running", m.Name())
	case do == nil:
		return nil
	}
	return do(m.Name(), command, in, out)
}
