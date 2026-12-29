package nodebridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	planFile    = "plan.json"
	recordsFile = "records.json" // what bridges.json tells, and what only root may read
	keepingFile = "keeping.json" // in StateDir while a change is written for good

	settlePatience = 45 * time.Second
	undoPatience   = 3 * time.Minute
	checkPatience  = 30 * time.Second
	askPatience    = 5 * time.Second
	maxOrder       = 1 << 10
	idle           = 20 * time.Second
	publicMode     = fs.FileMode(0o644)
)

// Helper carries out the orders. It is the only part that runs as root.
type Helper struct {
	Node     Node
	Run      string // RunDir
	State    string // StateDir
	Patience time.Duration
	Log      *slog.Logger
	// Settle is how long the node has to find its network again.
	Settle time.Duration

	mu     sync.Mutex // one order at a time
	trial  *Trial
	plan   Plan
	decide chan bool     // true to keep
	done   chan struct{} // closed at the end of the trial
	stop   <-chan struct{}
	busy   sync.WaitGroup
}

// NewHelper returns the helper of this node.
func NewHelper(log *slog.Logger) *Helper {
	return &Helper{
		Node: Node{Root: "/", Run: Run, Nudge: nudge}, Run: RunDir, State: StateDir,
		Patience: Patience, Settle: settlePatience, Log: log,
	}
}

// nudge sends a packet that nobody reads: the kernel must find who has the address.
func nudge(address string) {
	conn, err := net.DialTimeout("udp", net.JoinHostPort(address, "9"), time.Second) //nolint:noctx // nothing goes out before Write
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	_, _ = conn.Write([]byte{0})
}

func (h *Helper) records() ([]Record, error) {
	var out []Record
	return out, load(filepath.Join(h.State, recordsFile), &out)
}

func (h *Helper) saveRecords(list []Record) error {
	public := make([]Bridge, len(list))
	for i, r := range list {
		public[i] = r.Bridge
	}
	if err := saveJSON(filepath.Join(h.State, recordsFile), list, privateMode); err != nil {
		return err
	}
	return saveJSON(filepath.Join(h.State, bridgesFile), public, publicMode)
}

func (h *Helper) tell(t Trial) {
	h.mu.Lock()
	h.trial = &t
	h.mu.Unlock()
	if err := saveJSON(filepath.Join(h.Run, trialFile), t, publicMode); err != nil {
		h.Log.Error("cannot tell the state of the trial", "error", err)
	}
}

// keeping is what it takes to go back while a change is written for good. As long as its
// file is there, the change does not count.
type keeping struct {
	Plan    Plan     `json:"plan"`
	Records []Record `json:"records"` // before
}

func (h *Helper) keeping() (*keeping, error) {
	var k *keeping
	if err := load(filepath.Join(h.State, keepingFile), &k); err != nil || k == nil {
		return nil, err
	}
	err := k.Plan.sound()
	for _, r := range k.Records {
		err = errors.Join(err, r.sound())
	}
	return k, err
}

// restore puts back the files that keep replaced, all of them or not.
func (h *Helper) restore(ctx context.Context, k keeping) error {
	if err := errors.Join(h.Node.write(h.Node.former(k.Plan.Kept)), h.saveRecords(k.Records)); err != nil {
		return err
	}
	if slices.ContainsFunc(k.Plan.Kept, func(f File) bool { return f.Path == waitOnlineFile }) {
		if _, err := h.Node.Run(ctx, "systemctl", "daemon-reload"); err != nil {
			h.Log.Error("systemd did not read its files again", "error", err)
		}
	}
	return nil
}

func (h *Helper) forgetKeeping() error { return erase(filepath.Join(h.State, keepingFile)) }

// Boot repairs what a power cut left, before the network of the node starts.
func (h *Helper) Boot(ctx context.Context) error {
	k, err := h.keeping()
	if k == nil || err != nil {
		return err
	}
	h.Log.Warn("the node stopped while a change of the network was being kept: going back", "bridge", k.Plan.Bridge, "card", k.Plan.Card)
	if err := h.restore(ctx, *k); err != nil {
		return err
	}
	if k.Plan.Manager == (networkManager{}).name() {
		// It does not run yet, and only it can change its profiles. The helper starts
		// after it, and ends the work.
		_, err := h.Node.Run(ctx, "systemctl", "start", "--no-block", "virtualfleet-network.service")
		return err
	}
	return h.forgetKeeping()
}

// kept says whether a change counts already.
func (h *Helper) kept(p Plan) bool {
	records, err := h.records()
	there := slices.ContainsFunc(records, func(r Record) bool { return r.Name == p.Bridge })
	return err == nil && there == (p.Action == Create)
}

// Recover ends what a helper left behind when it died: it undoes a trial, and a change
// that was not wholly kept.
func (h *Helper) Recover(ctx context.Context) error {
	var t *Trial
	var p Plan
	k, err := h.keeping()
	if err := errors.Join(err, load(filepath.Join(h.Run, trialFile), &t), load(filepath.Join(h.Run, planFile), &p)); err != nil {
		return err
	}
	switch {
	case k != nil && k.Plan.Manager == (networkManager{}).name() && k.Plan.Action == Remove:
		// Its profiles may be gone, and nothing gives them back: go on instead.
		h.Log.Warn("going on with the deletion of a bridge", "bridge", k.Plan.Bridge, "card", k.Plan.Card)
		return h.finish(ctx, *k)
	case k != nil:
		if err := h.restore(ctx, *k); err != nil {
			return err
		}
		if p = k.Plan; !t.Active() && p.Manager == (networkManager{}).name() { // after Boot
			t = &Trial{Action: p.Action, Bridge: p.Bridge, Card: p.Card, Phase: Undoing, Started: time.Now().UTC()}
		}
		if err := h.forgetKeeping(); err != nil {
			return err
		}
	case t.Active() && p.Bridge != "" && h.kept(p):
		h.endTrial()
		return nil
	}
	if !t.Active() || p.Bridge == "" {
		return nil
	}
	if err := p.sound(); err != nil {
		return err
	}
	h.Log.Warn("the last trial was not finished: undoing it", "bridge", p.Bridge, "card", p.Card)
	h.undo(ctx, *t, p, Failed, "the change was interrupted")
	return nil
}

// Handle carries out one order.
func (h *Helper) Handle(ctx context.Context, o Order) Answer {
	if !o.valid() {
		return Answer{Error: "unknown order"}
	}
	var out Answer
	var err error
	switch o.Op {
	case OpKeep, OpUndo:
		err = h.end(ctx, o)
	default:
		out, err = h.begin(ctx, o)
	}
	if err != nil {
		h.Log.Warn("refused", "order", o.Op, "card", o.Card, "bridge", o.Bridge, "error", err)
		out.Error = err.Error()
	}
	return out
}

func (h *Helper) prepare(ctx context.Context, o Order) (Plan, manager, error) {
	var p Plan
	records, err := h.records()
	if err != nil {
		return p, nil, err
	}
	if o.Op == OpRemove {
		i := slices.IndexFunc(records, func(r Record) bool { return r.Name == o.Bridge })
		if i < 0 {
			return p, nil, fmt.Errorf("VirtualFleet did not make a bridge named %q", o.Bridge)
		}
		r := records[i]
		if err := r.sound(); err != nil {
			return p, nil, err
		}
		m, err := managerNamed(r.Manager)
		if err != nil {
			return p, nil, err
		}
		others, _ := filepath.Glob(h.Node.path("sys/class/net", r.Name, "brif", "*"))
		for _, port := range others {
			if filepath.Base(port) != r.Card {
				return p, nil, fmt.Errorf("%s is in use by %s: stop the VMs that are on it", r.Name, filepath.Base(port))
			}
		}
		uppers, _ := filepath.Glob(h.Node.path("sys/class/net", r.Name, "upper_*"))
		if len(uppers) > 0 {
			return p, nil, fmt.Errorf("%s is in use by %s", r.Name, strings.TrimPrefix(filepath.Base(uppers[0]), "upper_"))
		}
		p = Plan{Action: Remove, Manager: r.Manager, Card: r.Card, Bridge: r.Name, MAC: r.MAC, Sources: r.Sources}
		if !m.manages(ctx, h.Node, r.Name) {
			return p, nil, fmt.Errorf("%s no longer sets %s: set the network of the node by hand", r.Manager, r.Name)
		}
		if p.Before, err = h.Node.standing(ctx, r.Name); err != nil {
			return p, nil, err
		}
		return p, m, m.remove(ctx, h.Node, r, &p)
	}
	if err := h.Node.examine(o.Card); err != nil {
		return p, nil, err
	}
	for _, m := range managers() {
		if !m.manages(ctx, h.Node, o.Card) {
			continue
		}
		p = Plan{Action: Create, Manager: m.name(), Card: o.Card, MAC: h.Node.mac(o.Card)}
		var known []Bridge
		for _, r := range records {
			known = append(known, r.Bridge)
		}
		if p.Bridge, err = h.Node.freeName(known); err != nil {
			return p, nil, err
		}
		if p.Before, err = h.Node.standing(ctx, o.Card); err != nil {
			return p, nil, err
		}
		if len(p.Before.Addresses) == 0 {
			return p, nil, fmt.Errorf("%s has no address in IPv4: VirtualFleet could not tell whether the change works", o.Card)
		}
		return p, m, m.create(ctx, h.Node, &p)
	}
	return p, nil, fmt.Errorf("nothing that VirtualFleet knows sets %s: it can change the settings of systemd-networkd, netplan, NetworkManager and ifupdown", o.Card)
}

func (h *Helper) begin(ctx context.Context, o Order) (Answer, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.trial.Active() {
		return Answer{}, errors.New("another change of the network is in progress")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkPatience)
	defer cancel()
	p, m, err := h.prepare(ctx, o)
	if err != nil {
		return Answer{}, err
	}
	if err := p.sound(); err != nil {
		return Answer{}, err
	}
	out := Answer{Bridge: p.Bridge, Manager: p.Manager}
	if o.Op == OpCheck {
		return out, nil
	}
	t := Trial{Action: p.Action, Bridge: p.Bridge, Card: p.Card, Phase: Applying, Started: time.Now().UTC()}
	// The plan first: whoever finds a trial finds how to undo it.
	if err := errors.Join(saveJSON(filepath.Join(h.Run, planFile), p, privateMode), saveJSON(filepath.Join(h.Run, trialFile), t, publicMode)); err != nil {
		return Answer{}, err
	}
	h.trial, h.plan, h.decide, h.done = &t, p, make(chan bool), make(chan struct{})
	h.busy.Go(func() { h.follow(context.WithoutCancel(ctx), t, p, m) })
	return out, nil
}

// follow leads a trial to its end.
func (h *Helper) follow(ctx context.Context, t Trial, p Plan, m manager) {
	defer close(h.done)
	h.Log.Info("changing the network", "action", p.Action, "card", p.Card, "bridge", p.Bridge, "manager", p.Manager)
	_, after := p.ends()
	limited, cancel := context.WithTimeout(ctx, undoPatience)
	err := m.apply(limited, h.Node, p)
	cancel()
	if err != nil {
		h.undo(ctx, t, p, Failed, err.Error())
		return
	}
	if reason := h.Node.settle(ctx, after, p.Before, h.Settle); reason != "" {
		h.undo(ctx, t, p, Failed, reason)
		return
	}
	t.Phase, t.Deadline = Waiting, time.Now().Add(h.Patience).UTC()
	h.tell(t)
	h.Log.Info("the network answers: waiting for someone to confirm", "until", t.Deadline)
	select {
	case keep := <-h.decide:
		if !keep {
			h.undo(ctx, t, p, Canceled, "someone canceled it")
			return
		}
	case <-time.After(h.Patience):
		h.undo(ctx, t, p, Expired, "nobody confirmed in time")
		return
	case <-h.stop:
		h.undo(ctx, t, p, Failed, "the service of the network was stopped")
		return
	}
	if err := h.keep(ctx, p, m); err != nil {
		h.undo(ctx, t, p, Failed, "it cannot be kept: "+err.Error())
		return
	}
	h.mu.Lock()
	h.trial = nil
	h.mu.Unlock()
	h.Log.Info("the change is kept", "action", p.Action, "bridge", p.Bridge)
}

func (h *Helper) keep(ctx context.Context, p Plan, m manager) error {
	before, err := h.records()
	if err != nil {
		return err
	}
	records := slices.DeleteFunc(slices.Clone(before), func(r Record) bool { return r.Name == p.Bridge })
	if p.Action == Create {
		r := Record{Bridge: Bridge{Name: p.Bridge, Card: p.Card, Manager: p.Manager, Since: time.Now().UTC()}, MAC: p.MAC, Kept: p.Kept, Profiles: p.Profiles, Sources: p.Sources}
		for _, f := range p.Kept {
			r.Files = append(r.Files, "/"+f.Path)
		}
		records = append(records, r)
	}
	// From here to the end of keepingFile, whoever comes next goes back, even after a
	// power cut. The server learns about the bridge last.
	k := keeping{Plan: p, Records: before}
	if err := saveJSON(filepath.Join(h.State, keepingFile), k, privateMode); err != nil {
		return errors.Join(err, h.forgetKeeping())
	}
	err = m.keep(ctx, h.Node, p)
	if err == nil {
		err = h.saveRecords(records)
	}
	if err == nil {
		err = h.forgetKeeping()
	}
	if err != nil {
		if failure := h.restore(ctx, k); failure != nil {
			return errors.Join(err, failure) // the file stays, for the next one
		}
		return errors.Join(err, h.forgetKeeping())
	}
	h.endTrial()
	return nil
}

// finish ends the deletion of a bridge of NetworkManager.
func (h *Helper) finish(ctx context.Context, k keeping) error {
	m := networkManager{}
	if err := errors.Join(m.keep(ctx, h.Node, k.Plan), h.Node.all(ctx, up(k.Plan.Profiles[0]))); err != nil {
		return err
	}
	if err := h.saveRecords(slices.DeleteFunc(k.Records, func(r Record) bool { return r.Name == k.Plan.Bridge })); err != nil {
		return err
	}
	h.endTrial()
	return h.forgetKeeping()
}

func (h *Helper) endTrial() {
	_ = os.Remove(filepath.Join(h.Run, trialFile))
	_ = os.Remove(filepath.Join(h.Run, planFile))
}

// former gives what the files held before. A file that we did not write stays as it is.
func (n Node) former(files []File) []File {
	var out []File
	for _, f := range files {
		data, err := os.ReadFile(n.path(f.Path))
		if err != nil && !errors.Is(err, fs.ErrNotExist) || string(data) != f.Text {
			continue
		}
		out = append(out, File{Path: f.Path, Text: f.Before, Mode: f.Mode, Group: f.Group})
	}
	return out
}

// undo puts the network back as it was, by every means.
func (h *Helper) undo(ctx context.Context, t Trial, p Plan, cause Cause, reason string) {
	h.Log.Warn("undoing the change of the network", "reason", reason)
	t.Phase, t.Cause, t.Reason, t.Deadline = Undoing, cause, reason, time.Time{}
	h.tell(t)
	before, _ := p.ends()
	p.Before.Routes6 = false // it may take minutes, and is no reason to try again
	m, err := managerNamed(p.Manager)
	for try := 0; err == nil && try < 2; try++ {
		limited, cancel := context.WithTimeout(ctx, undoPatience)
		failure := m.undo(limited, h.Node, p)
		cancel()
		if failure != nil {
			h.Log.Error("undoing did not go well", "error", failure)
		}
		missing := h.Node.settle(ctx, before, p.Before, h.Settle)
		if missing == "" {
			t.Phase = Undone
			h.tell(t)
			_ = os.Remove(filepath.Join(h.Run, planFile))
			h.Log.Info("the network is as it was")
			return
		}
		h.Log.Error("the network is not as it was yet", "error", missing)
	}
	// The last resort: the address itself, without the program that should set it.
	for _, a := range p.Before.Addresses {
		if _, err := h.Node.Run(ctx, "ip", "address", "replace", a.Prefix.String(), "dev", before); err != nil {
			h.Log.Error("cannot put the address back", "error", err)
		}
	}
	if p.Before.Gateway.IsValid() {
		if _, err := h.Node.Run(ctx, "ip", "route", "replace", "default", "via", p.Before.Gateway.String(), "dev", before); err != nil {
			h.Log.Error("cannot put the route back", "error", err)
		}
	}
	t.Phase = Broken
	h.tell(t)
}

func (h *Helper) end(ctx context.Context, o Order) error {
	h.mu.Lock()
	t, decide, done := h.trial, h.decide, h.done
	h.mu.Unlock()
	if !t.Active() || t.Bridge != o.Bridge {
		return errors.New("no change of the network waits for an answer: it was undone, or kept already")
	}
	if t.Phase != Waiting {
		return errors.New("the change of the network is not ready yet")
	}
	select {
	case decide <- o.Op == OpKeep:
	case <-done:
		return errors.New("too late: the change was undone")
	case <-ctx.Done():
		return ctx.Err()
	}
	if o.Op == OpUndo {
		return nil
	}
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.trial != nil {
		return errors.New(h.trial.Reason)
	}
	return nil
}

// Allowed says whether an account may give orders.
type Allowed func(conn *net.UnixConn) bool

// Serve answers on the socket until nobody asks anything. A trial always goes to its
// end first.
func (h *Helper) Serve(ctx context.Context, l *net.UnixListener, allowed Allowed) error {
	h.stop = ctx.Done()
	if err := h.Recover(ctx); err != nil {
		return err
	}
	defer context.AfterFunc(ctx, func() { _ = l.SetDeadline(time.Now()) })()
	for ctx.Err() == nil {
		_ = l.SetDeadline(time.Now().Add(idle))
		conn, err := l.AcceptUnix()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			h.mu.Lock()
			active := h.trial.Active()
			h.mu.Unlock()
			if active && ctx.Err() == nil {
				continue
			}
			break
		}
		if err != nil {
			return err
		}
		h.busy.Go(func() { h.answer(ctx, conn, allowed) })
	}
	h.busy.Wait()
	return nil
}

func (h *Helper) answer(ctx context.Context, conn *net.UnixConn, allowed Allowed) {
	defer func() { _ = conn.Close() }()
	if !allowed(conn) {
		h.Log.Warn("an account that may not give orders tried")
		return
	}
	_ = conn.SetDeadline(time.Now().Add(askPatience))
	var o Order
	d := json.NewDecoder(io.LimitReader(conn, maxOrder))
	d.DisallowUnknownFields()
	if err := d.Decode(&o); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, undoPatience)
	defer cancel()
	out := h.Handle(ctx, o)
	_ = conn.SetDeadline(time.Now().Add(askPatience))
	_ = json.NewEncoder(conn).Encode(out)
}

// Ask gives an order to the helper of this node.
func Ask(ctx context.Context, socket string, o Order) (Answer, error) {
	var out Answer
	ctx, cancel := context.WithTimeout(ctx, undoPatience)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return out, err
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if err := json.NewEncoder(conn).Encode(o); err != nil {
		return out, err
	}
	if err := json.NewDecoder(io.LimitReader(conn, 1<<16)).Decode(&out); err != nil {
		return out, err
	}
	return out, nil
}
