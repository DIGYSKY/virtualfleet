// Package job runs scripts in a VM, as root. They go through a virtual serial
// port, which only the node reaches, without any network. A small program in the
// VM, guest.py, keeps what they print and how they end: VirtualFleet may leave and come
// back while one runs (ADR-0030).
package job

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	// Port is the name of the virtual serial port.
	Port = "fr.virtualfleet.run"
	// Program is where the VM keeps what answers there.
	Program = "/usr/local/lib/virtualfleet/run"
	// Unit is what starts it.
	Unit = "virtualfleet-run.service"
	// UnitPath is where the VM keeps it.
	UnitPath = "/etc/systemd/system/" + Unit

	// UnitText survives a restart of the program, and so does the script.
	UnitText = `[Unit]
Description=Scripts of VirtualFleet
StartLimitIntervalSec=0
[Service]
ExecStart=/usr/bin/python3 -I ` + Program + `
Restart=always
RestartSec=2
KillMode=process
[Install]
WantedBy=multi-user.target
`

	timedOut  = 124 // what the command timeout says
	partSize  = 48 << 10
	window    = 1 << 20 // sent and not received yet: libvirt would keep it all in memory
	maxLine   = 16 << 10
	maxGuest  = 1 << 20 // a line from the VM
	maxErrors = 3
)

//go:embed guest.py
var guest string

// Guest returns the program that runs in the VM.
func Guest() string { return strings.Replace(guest, "@PORT@", Port, 1) }

// Job is one script to run once.
type Job struct {
	ID string // the VM runs it once, however many times it is asked
	// Script is its text. Or else File is where it is in Directory, which the VM
	// makes from Files.
	Script    string
	File      string
	Directory string
	// Files writes an archive, tar and gzip. It is only called when the VM does not
	// know the job yet.
	Files func(ctx context.Context, w io.Writer) error
	// Disk is the serial number of the disk to mount in Mount first.
	Disk, Mount string
	Env         map[string]string // never written to the disk of the VM
	Timeout     time.Duration
}

// Runner says how to reach a VM. Its zero value has the usual delays.
type Runner struct {
	Open     func(context.Context) (io.ReadWriteCloser, error)
	Patience time.Duration // without any answer
	Beat     time.Duration // between two questions
	Pause    time.Duration // before trying again
}

type order struct {
	Script    string            `json:"script,omitempty"`
	File      string            `json:"file,omitempty"`
	Directory string            `json:"directory,omitempty"`
	Disk      string            `json:"disk,omitempty"`
	Mount     string            `json:"mount,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Timeout   int               `json:"timeout"`
}

type question struct {
	Session string `json:"session"`
	Hello   string `json:"hello,omitempty"`
	N       int    `json:"n,omitempty"`
	From    int64  `json:"from,omitempty"`
	Run     *order `json:"run,omitempty"`
	Data    []byte `json:"data,omitempty"`
	Start   bool   `json:"start,omitempty"`
}

type answer struct {
	Session string `json:"session"`
	State   string `json:"state"`
	N       int    `json:"n"`
	Got     int64  `json:"got"`
	Out     string `json:"out"`
	Error   string `json:"error"`
	End     *struct {
		Code  int    `json:"code"`
		Error string `json:"error"`
	} `json:"end"`
}

// Failed is a script that ended with an error.
type Failed struct {
	Code   int
	Reason string // when it did not end by itself
}

func (f *Failed) Error() string {
	if f.Reason != "" {
		return f.Reason
	}
	return fmt.Sprintf("the script ended with the code %d", f.Code)
}

// Run runs a job, or follows it when it already runs. It gives every line that the
// script prints, from the first one. It returns nil once the script succeeded, and
// a Failed when it did not.
func (r Runner) Run(ctx context.Context, j Job, log func(line string)) error {
	r.Patience, r.Beat, r.Pause = orElse(r.Patience, 20*time.Minute), orElse(r.Beat, 15*time.Second), orElse(r.Pause, 2*time.Second)
	f := &follower{Runner: r, job: j, log: log, heard: time.Now()}
	failures := 0
	for {
		over, err := f.visit(ctx)
		if over {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var known *instance.Error
		if errors.As(err, &known) && known.Code == instance.CodeNotFound {
			return err
		}
		if errors.Is(err, errGuest) {
			if failures++; failures == maxErrors {
				return err
			}
		}
		if time.Since(f.heard) > r.Patience {
			return fmt.Errorf("the VM has not answered for %s: look at its console (%w)", r.Patience, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.Pause):
		}
	}
}

func orElse(d, usual time.Duration) time.Duration {
	if d == 0 {
		return usual
	}
	return d
}

var (
	errGuest  = errors.New("the VM cannot run the script")
	errSilent = errors.New("no answer")
	errLost   = errors.New("the VM forgot the script")
)

type follower struct {
	Runner
	job   Job
	log   func(string)
	heard time.Time
	from  int64  // how much of the output is known
	line  []byte // its last line, so far
}

// visit is one connection to the VM. It says whether the job is over.
func (f *follower) visit(ctx context.Context) (over bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	conn, err := f.Open(ctx)
	if err != nil {
		cancel()
		return false, err
	}
	var working sync.WaitGroup
	defer working.Wait()
	defer func() { _ = conn.Close() }()
	defer cancel()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	s := &visit{conn: conn, session: rand.Text(), acks: make(chan int64, 1)}
	answers := make(chan answer)
	broken := make(chan error, 2)
	working.Go(func() { broken <- s.listen(ctx, answers) })

	asked, sentAt := 0, 0 // sentAt is the last question before the job was sent
	ask := func() error {
		asked++
		// Nobody knows what the VM received before.
		return s.send("\n", question{Hello: f.job.ID, N: asked, From: f.from})
	}
	if err := ask(); err != nil {
		return false, err
	}
	beat := time.NewTicker(f.Beat)
	defer beat.Stop()
	for {
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case err := <-broken:
			var files *filesError
			if errors.As(err, &files) {
				return true, files.error
			}
			if err != nil {
				return false, err
			}
		case <-beat.C:
			if time.Since(f.heard) > f.Patience {
				return false, errSilent
			}
			if err := ask(); err != nil {
				return false, err
			}
		case a := <-answers:
			f.heard = time.Now()
			switch {
			case a.Error != "":
				return false, fmt.Errorf("%w: %s", errGuest, a.Error)
			case a.End != nil:
				f.flush()
				return true, ended(a.End.Code, a.End.Error, f.job.Timeout)
			case a.Out != "":
				data, err := base64.StdEncoding.DecodeString(a.Out)
				if err != nil {
					return false, err
				}
				f.print(data)
			case a.Got > 0:
				select { // only the latest one counts
				case <-s.acks:
				default:
				}
				s.acks <- a.Got
			case a.State == "unknown" && sentAt == 0:
				sentAt, f.from, f.line = asked, 0, nil
				working.Go(func() { broken <- s.give(ctx, f.job) })
			case a.State == "unknown" && a.N > sentAt:
				return false, errLost
			}
		}
	}
}

func ended(code int, reason string, timeout time.Duration) error {
	if code == 0 && reason == "" {
		return nil
	}
	if code == timedOut {
		reason = fmt.Sprintf("the script takes more than %s", timeout)
	}
	return &Failed{Code: code, Reason: reason}
}

// print cuts the output in lines.
func (f *follower) print(data []byte) {
	f.from += int64(len(data))
	f.line = append(f.line, data...)
	for {
		i := bytes.IndexByte(f.line, '\n')
		if i < 0 && len(f.line) < maxLine {
			return
		}
		if i < 0 {
			i = len(f.line) - 1
			f.say(f.line)
		} else {
			f.say(f.line[:i])
		}
		f.line = f.line[i+1:]
	}
}

func (f *follower) flush() {
	if len(f.line) > 0 {
		f.say(f.line)
		f.line = nil
	}
}

// say drops what a progress bar had written over.
func (f *follower) say(line []byte) {
	line = bytes.TrimRight(line, "\r")
	line = line[bytes.LastIndexByte(line, '\r')+1:]
	f.log(strings.ToValidUTF8(string(line), "\uFFFD"))
}

type visit struct {
	conn    io.ReadWriteCloser
	writing sync.Mutex
	session string
	acks    chan int64
}

func (s *visit) send(before string, q question) error {
	q.Session = s.session
	data, err := json.Marshal(q)
	if err != nil {
		return err
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	_, err = s.conn.Write(append(append([]byte(before), data...), '\n'))
	return err
}

// listen drops what an earlier visit left behind.
func (s *visit) listen(ctx context.Context, to chan<- answer) error {
	var line []byte
	part := make([]byte, 64<<10)
	for {
		n, err := s.conn.Read(part)
		line = append(line, part[:n]...)
		for {
			i := bytes.IndexByte(line, '\n')
			if i < 0 {
				break
			}
			var a answer
			if json.Unmarshal(line[:i], &a) == nil && a.Session == s.session {
				select {
				case to <- a:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			line = line[i+1:]
		}
		if len(line) > maxGuest {
			return errors.New("the VM sent a line that never ends")
		}
		if err != nil {
			return fmt.Errorf("the VM hung up: %w", err)
		}
	}
}

// give sends a job to a VM that does not know it.
func (s *visit) give(ctx context.Context, j Job) error {
	o := order{Script: j.Script, File: j.File, Directory: j.Directory, Disk: j.Disk, Mount: j.Mount, Env: j.Env, Timeout: int(j.Timeout.Seconds())}
	if err := s.send("", question{Run: &o}); err != nil {
		return err
	}
	if j.Files != nil {
		w := &sender{ctx: ctx, visit: s}
		if err := j.Files(ctx, w); err != nil && w.failed == nil {
			return &filesError{err}
		} else if err != nil {
			return w.failed
		}
	}
	return s.send("", question{Start: true})
}

// filesError is about the archive, and not about the VM.
type filesError struct{ error }

// sender cuts an archive in lines, and waits for the VM.
type sender struct {
	*visit
	ctx       context.Context //nolint:containedctx // an io.Writer has none
	sent, got int64
	failed    error
}

func (s *sender) Write(p []byte) (int, error) {
	done := 0
	for done < len(p) {
		for s.sent-s.got >= window {
			select {
			case s.got = <-s.acks:
			case <-s.ctx.Done():
				s.failed = s.ctx.Err()
				return done, s.failed
			}
		}
		part := p[done:min(len(p), done+partSize)]
		if err := s.send("", question{Data: part}); err != nil {
			s.failed = err
			return done, err
		}
		done += len(part)
		s.sent += int64(len(part))
	}
	return done, nil
}
