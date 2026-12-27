package libvirt

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"libvirt.org/go/libvirtxml"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// The directory where libvirt keeps the logs of QEMU. It cuts the files by
	// itself (virtlogd.conf): 2 MiB, and the three before it.
	recordDir    = "/var/log/libvirt/qemu"
	recordPrefix = "virtualfleet-"
	recordPoll   = 500 * time.Millisecond
	maxLogLine   = 16 << 10 // the rest of a longer line is dropped
	lookBack     = 4 << 20  // where the latest lines are looked for
)

// recordOf is where libvirt writes what the serial console of an instance shows.
func recordOf(id string) string { return filepath.Join(recordDir, recordPrefix+id+".serial") }

// Logs implements driver.Driver. The lines have no time: the guest does not tell
// it, and neither does libvirt.
func (d *Driver) Logs(ctx context.Context, engineID string, opts instance.LogOptions) (iter.Seq2[instance.LogLine, error], error) {
	if d.inside {
		return nil, instance.Errorf(instance.CodeInvalid, "VirtualFleet cannot read the serial log of a VM that runs in another one: open its console")
	}
	uuid, err := parseUUID(engineID)
	if err != nil {
		return nil, err
	}
	path, err := call(ctx, d.conn, func(l *golibvirt.Libvirt) (string, error) {
		ref, err := l.DomainLookupByUUID(uuid)
		if golibvirt.IsNotFound(err) {
			return "", instance.Errorf(instance.CodeNotFound, "VM %s no longer exists", engineID)
		}
		if err != nil {
			return "", err
		}
		domain, err := describe(l, ref)
		if err != nil {
			return "", err
		}
		return recordIn(domain.XML)
	})
	if err != nil {
		return nil, translate(err)
	}
	r, err := openRecord(path)
	if errors.Is(err, fs.ErrPermission) {
		return nil, instance.Errorf(instance.CodeInvalid, "VirtualFleet may not read %s, where libvirt keeps the serial log: run \"vfctl serve\" as root", path)
	}
	if err != nil {
		return nil, err
	}
	return r.lines(ctx, opts), nil
}

// recordIn finds the file of the serial console.
func recordIn(domain *libvirtxml.Domain) (string, error) {
	logs, has := serialLogs(domain)
	for _, log := range logs {
		if *log != nil && (*log).File != "" {
			return (*log).File, nil
		}
	}
	if !has {
		return "", instance.Errorf(instance.CodeInvalid, "this VM has no serial console, so no serial log")
	}
	return "", instance.Errorf(instance.CodeInvalid, "the serial console of this VM is not recorded yet: it will be once VirtualFleet starts it. Stop it, then start it")
}

// serialLogs returns the settings of the first serial port. libvirt describes it
// twice, as a port and as a console.
func serialLogs(domain *libvirtxml.Domain) (logs []**libvirtxml.DomainChardevLog, has bool) {
	if domain.Devices == nil {
		return nil, false
	}
	if serials := domain.Devices.Serials; len(serials) > 0 {
		logs = append(logs, &serials[0].Log)
	}
	if consoles := domain.Devices.Consoles; len(consoles) > 0 && (consoles[0].Target == nil || consoles[0].Target.Type == "serial") {
		logs = append(logs, &consoles[0].Log)
	}
	return logs, len(logs) > 0
}

// record makes libvirt write down what the serial console shows, and tells
// whether this changes the domain. A file that someone else chose stays.
func record(domain *libvirtxml.Domain, id string) bool {
	path, changed := recordOf(id), false
	logs, _ := serialLogs(domain)
	for _, log := range logs {
		if now := *log; now != nil && (now.File == path || !strings.HasPrefix(now.File, filepath.Join(recordDir, recordPrefix))) {
			continue
		}
		*log, changed = &libvirtxml.DomainChardevLog{File: path, Append: "on"}, true
	}
	return changed
}

// boot starts a domain, whose serial console is recorded from then on. That must
// not keep a VM from starting: if it does, it starts without.
func (d *Driver) boot(l *golibvirt.Libvirt, ref golibvirt.Domain, id string) error {
	if d.inside {
		return l.DomainCreate(ref)
	}
	before, err := l.DomainGetXMLDesc(ref, golibvirt.DomainXMLInactive|golibvirt.DomainXMLSecure)
	if err != nil {
		return err
	}
	domain, err := persistent(l, ref)
	if err != nil {
		return err
	}
	if !record(domain, id) || define(l, domain) != nil {
		return l.DomainCreate(ref)
	}
	failure := l.DomainCreate(ref)
	if failure == nil {
		return nil
	}
	if _, err := l.DomainDefineXMLFlags(before, 0); err != nil {
		return failure
	}
	return l.DomainCreate(ref)
}

// forget deletes the serial log of an instance that is gone.
func (d *Driver) forget(id string) {
	if d.inside {
		return
	}
	files, _ := filepath.Glob(recordOf(id) + "*")
	for _, file := range files {
		_ = os.Remove(file) // at worst, a few megabytes stay
	}
}

// recording is a file that grows, and that libvirt renames once it is full.
type recording struct {
	path  string
	older []*os.File // the oldest first
	file  *os.File   // nil until the console shows something
	split splitter
}

func openRecord(path string) (*recording, error) {
	r := &recording{path: path}
	for n := 0; ; n++ {
		file, err := os.Open(path + "." + strconv.Itoa(n)) //nolint:gosec // from the settings of the VM
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			r.close()
			return nil, err
		}
		r.older = append(r.older, file)
	}
	slices.Reverse(r.older)
	file, err := os.Open(path) //nolint:gosec // see above
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		r.close()
		return nil, err
	}
	if err == nil {
		r.file = file
	}
	return r, nil
}

func (r *recording) close() {
	for _, file := range append(r.older, r.file) {
		if file != nil {
			_ = file.Close()
		}
	}
	r.older, r.file = nil, nil
}

func (r *recording) lines(ctx context.Context, opts instance.LogOptions) iter.Seq2[instance.LogLine, error] {
	return func(yield func(instance.LogLine, error) bool) {
		defer r.close()
		err := r.send(ctx, opts, func(line instance.LogLine) bool { return yield(line, nil) })
		if err != nil && ctx.Err() == nil {
			yield(instance.LogLine{}, err)
		}
	}
}

// send returns nil once emit wants no more.
func (r *recording) send(ctx context.Context, opts instance.LogOptions, emit func(instance.LogLine) bool) error {
	if opts.Position > 0 {
		if size, err := sizeOf(r.file); err != nil {
			return err
		} else if opts.Position <= size {
			r.split.at = opts.Position
		} // otherwise the file is another one: all of it is new
	} else if more, err := r.past(opts, emit); err != nil || !more {
		return err
	}
	if !opts.Follow {
		if opts.Position > 0 {
			if more, err := r.read(emit); err != nil || !more {
				return err
			}
		}
		if line, ok := r.split.rest(); ok {
			emit(line)
		}
		return nil
	}
	tick := time.NewTicker(recordPoll)
	defer tick.Stop()
	for {
		if more, err := r.read(emit); err != nil || !more {
			return err
		}
		if replaced, err := r.reopen(emit); err != nil {
			return err
		} else if replaced {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// past sends what is already there: the latest lines, or everything.
func (r *recording) past(opts instance.LogOptions, emit func(instance.LogLine) bool) (more bool, err error) {
	files := r.older
	if r.file != nil {
		files = append(slices.Clone(files), r.file)
	}
	sizes, total := make([]int64, len(files)), int64(0)
	for i, file := range files {
		if sizes[i], err = sizeOf(file); err != nil {
			return false, err
		}
		total += sizes[i]
		if file != r.file {
			r.split.at -= sizes[i] // so that the current file starts at 0
		}
	}
	var latest []instance.LogLine
	keep, skip := emit, int64(0)
	if opts.Tail != instance.AllLines {
		skip = max(0, total-lookBack)
		keep = func(line instance.LogLine) bool {
			if latest = append(latest, line); len(latest) >= 2*opts.Tail {
				latest = slices.Delete(latest, 0, len(latest)-opts.Tail)
			}
			return true
		}
	}
	r.split.at += skip
	for i, file := range files {
		from := min(skip, sizes[i])
		skip -= from
		if more, err := r.split.copy(io.NewSectionReader(file, from, sizes[i]-from), keep); err != nil || !more {
			return more, err
		}
	}
	if len(latest) > opts.Tail && opts.Tail > 0 {
		latest = latest[len(latest)-opts.Tail:]
	}
	for _, line := range latest {
		if !emit(line) {
			return false, nil
		}
	}
	return true, nil
}

// read sends what came since the last time.
func (r *recording) read(emit func(instance.LogLine) bool) (more bool, err error) {
	if r.file == nil {
		return true, nil
	}
	size, err := sizeOf(r.file)
	if err != nil {
		return false, err
	}
	if size < r.split.at { // someone emptied it
		r.split = splitter{}
	}
	return r.split.copy(io.NewSectionReader(r.file, r.split.at, size-r.split.at), emit)
}

// reopen goes to the new file, once the old one was renamed.
func (r *recording) reopen(emit func(instance.LogLine) bool) (replaced bool, err error) {
	file, err := os.Open(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if r.file != nil {
		if same, err := sameFile(r.file, file); same || err != nil {
			_ = file.Close()
			return false, err
		}
		// What was written just before the change.
		if more, err := r.read(emit); err != nil || !more {
			_ = file.Close()
			return false, err
		}
		_ = r.file.Close()
	}
	r.file, r.split.at = file, 0
	return true, nil
}

func sameFile(a, b *os.File) (bool, error) {
	x, err := a.Stat()
	if err != nil {
		return false, err
	}
	y, err := b.Stat()
	return err == nil && os.SameFile(x, y), err
}

func sizeOf(file *os.File) (int64, error) {
	if file == nil {
		return 0, nil
	}
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// splitter cuts the output of a serial console in lines.
type splitter struct {
	at   int64 // where the next byte is in the current file
	line []byte
}

func (s *splitter) copy(from io.Reader, emit func(instance.LogLine) bool) (more bool, err error) {
	block := make([]byte, 32<<10)
	for {
		n, err := from.Read(block)
		for data := block[:n]; len(data) > 0; {
			text, rest, ended := bytes.Cut(data, []byte("\n"))
			s.line = append(s.line, text[:min(len(text), maxLogLine-len(s.line))]...)
			s.at += int64(len(data) - len(rest))
			if data = rest; !ended {
				break
			}
			if !emit(s.take()) {
				return false, nil
			}
		}
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
	}
}

func (s *splitter) take() instance.LogLine {
	text := strings.ToValidUTF8(string(bytes.TrimRight(s.line, "\r")), "\uFFFD")
	s.line = s.line[:0]
	return instance.LogLine{Source: instance.Stdout, Text: text, Position: max(0, s.at)}
}

// rest is a last line without an end, such as the prompt of a login.
func (s *splitter) rest() (instance.LogLine, bool) {
	if len(s.line) == 0 {
		return instance.LogLine{}, false
	}
	return s.take(), true
}
