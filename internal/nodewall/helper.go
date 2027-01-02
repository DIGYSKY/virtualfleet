package nodewall

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// The files that say that VirtualFleet changed the firewall, or that it tries to.
const (
	ConfigFile = "config.json" // the last one that someone kept
	TrialFile  = "trial.json"
)

const (
	undoFile = "undo.json" // as long as it is there, a change does not count

	idle          = 20 * time.Second
	orderPatience = 3 * time.Minute
	maxMessage    = 4 << 20
)

// Op is one of the only things that the helper does.
type Op string

// The orders.
const (
	OpRead  Op = "read"
	OpApply Op = "apply"
	OpKeep  Op = "keep"
	OpUndo  Op = "undo"
	OpLog   Op = "log"
	// OpMend loads again what another program removed.
	OpMend Op = "mend"
)

// Order is what the server asks from the helper.
type Order struct {
	Op Op `json:"op"`
	// Config is what to apply, and Revision what it comes from.
	Config   *Config `json:"config,omitempty"`
	Revision string  `json:"revision,omitempty"`
	Trial    string  `json:"trial,omitempty"`
}

// Answer is what the helper says.
type Answer struct {
	State *State    `json:"state,omitempty"`
	Log   []Refusal `json:"log,omitempty"`
	Error string    `json:"error,omitempty"`
	// Stale says that the rules changed since Revision.
	Stale bool `json:"stale,omitempty"`
}

// undoing is what it takes to go back.
type undoing struct {
	Driver string `json:"driver"`
	Files  []File `json:"files"`
	// Ours are the files of StateDir.
	Ours []File `json:"ours"`
}

// Helper carries out the orders. It is the only part that runs as root.
type Helper struct {
	Node     Node
	Run      string // RunDir
	Patience time.Duration
	Log      *slog.Logger

	mu     sync.Mutex // one order at a time
	trial  *Trial
	tried  *Config // by this trial
	decide chan bool
	done   chan struct{}
	stop   <-chan struct{}
	busy   sync.WaitGroup
}

// NewHelper returns the helper of this node.
func NewHelper(log *slog.Logger) *Helper {
	return &Helper{Node: Node{Root: "/", State: StateDir, Run: run}, Run: RunDir, Patience: Patience, Log: log}
}

func (h *Helper) ours() Node { return Node{Root: h.Node.State} }

var ourFiles = []string{ConfigFile, nftFile, nftConfig}

func (h *Helper) kept() (*Config, error) {
	var c *Config
	return c, roothelper.Load(filepath.Join(h.Node.State, ConfigFile), &c)
}

// current is the firewall of the node: that of the driver which is on, or the last one that
// VirtualFleet applied.
func (h *Helper) current() (c Config, managed bool, err error) {
	kept, err := h.kept()
	if err != nil {
		return c, false, err
	}
	c, err = h.read(kept)
	return c, kept != nil, err
}

// read adds to what the node says what only VirtualFleet knows, from one of its configurations.
func (h *Helper) read(known *Config) (c Config, err error) {
	system := ufw{}
	inUFW, err := system.read(h.Node)
	if err != nil {
		return c, err
	}
	switch {
	case system.installed(h.Node) && inUFW.Enabled, known != nil && known.Driver == system.name(), known == nil && system.installed(h.Node):
		c = inUFW
	default:
		if c, err = (nftables{}).read(h.Node); err != nil {
			return c, err
		}
	}
	if known != nil && known.Driver == c.Driver && c.Driver == system.name() {
		c.Defaults.Published = known.Defaults.Published
		c.Rules = withDisabled(c.Rules, known.Rules)
	}
	return c, nil
}

// withDisabled puts the rules that are off back where they were: after the same rule.
func withDisabled(now, before []Rule) []Rule {
	out := slices.Clone(now)
	for i, r := range before {
		if !r.Disabled {
			continue
		}
		place := 0
		for j := i - 1; j >= 0 && place == 0; j-- {
			place = slices.Index(out, before[j]) + 1
		}
		out = slices.Insert(out, place, r)
	}
	return out
}

func revision(c Config) string {
	data, _ := json.Marshal(c) //nolint:errchkjson // plain fields
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

func (h *Helper) state(ctx context.Context) (State, error) {
	h.mu.Lock()
	t, tried := h.trial, h.tried
	if t != nil {
		t = new(*t)
	}
	h.mu.Unlock()
	if t == nil {
		if err := roothelper.Load(filepath.Join(h.Run, TrialFile), &t); err != nil {
			return State{}, err
		}
	}
	c, managed, err := h.current()
	if err == nil && tried != nil && t != nil && t.Phase == Waiting {
		c, err = h.read(tried)
	}
	if err != nil {
		return State{}, err
	}
	out := State{Config: c, Revision: revision(c), Managed: managed, Trial: t}
	for _, d := range drivers() {
		out.Drivers = append(out.Drivers, Driver{
			Name: d.name(), Installed: d.installed(h.Node), Active: c.Enabled && c.Driver == d.name(), Package: d.pack(), Capabilities: d.can(),
		})
	}
	out.Others = others(ctx, h.Node)
	out.Blocker = h.blocker()
	return out, nil
}

// blocker names a firewall that changes the rules by itself, and that no driver knows.
func (h *Helper) blocker() string {
	if _, err := os.Stat(h.Node.path("run/firewalld")); err == nil && h.Node.has("firewalld") {
		return "firewalld"
	}
	return ""
}

func (h *Helper) tell(t Trial) {
	h.mu.Lock()
	h.trial = &t
	h.mu.Unlock()
	if err := roothelper.SaveJSON(filepath.Join(h.Run, TrialFile), t, 0o600); err != nil {
		h.Log.Error("cannot tell the state of the trial", "error", err)
	}
}

func (h *Helper) undo() (*undoing, error) {
	var u *undoing
	return u, roothelper.Load(filepath.Join(h.Node.State, undoFile), &u)
}

func (h *Helper) putBack(u undoing) error {
	known := (ufw{}).files()
	for _, f := range u.Files {
		if !slices.Contains(known, f.Path) {
			return fmt.Errorf("unexpected file %q", f.Path)
		}
	}
	for _, f := range u.Ours {
		if !slices.Contains(ourFiles, f.Path) {
			return fmt.Errorf("unexpected file %q", f.Path)
		}
	}
	return errors.Join(h.Node.putBack(u.Files), h.ours().putBack(u.Ours))
}

func (h *Helper) forgetUndo() error {
	return roothelper.Erase(filepath.Join(h.Node.State, undoFile))
}

// Boot puts back the files that a trial changed, before anything reads them.
func (h *Helper) Boot(context.Context) error {
	u, err := h.undo()
	if u == nil || err != nil {
		return err
	}
	h.Log.Warn("the node stopped while a change of its firewall waited: going back")
	if err := errors.Join(h.putBack(*u), h.forgetUndo()); err != nil {
		return err
	}
	h.tell(Trial{ID: rand.Text(), Phase: Undone, Cause: Failed, Reason: "the node stopped before someone confirmed", Started: time.Now().UTC()})
	return nil
}

// Load makes the node do what the files of VirtualFleet say, when it starts or when nftables
// was loaded again.
func (h *Helper) Load(ctx context.Context) error {
	if text, err := h.ours().text(nftFile); text == "" || err != nil {
		return err
	}
	return (nftables{}).load(ctx, h.Node)
}

// load does what the files say, without a moment when nothing protects the node.
func (h *Helper) load(ctx context.Context) error {
	text, err := h.ours().text(nftFile)
	if err != nil {
		return err
	}
	steps := []driver{nftables{}, ufw{}}
	if text == "" {
		slices.Reverse(steps)
	}
	for _, d := range steps {
		if err := d.load(ctx, h.Node); err != nil {
			return err
		}
	}
	return nil
}

// Recover undoes what a helper left behind when it died.
func (h *Helper) Recover(ctx context.Context) error {
	u, err := h.undo()
	if err != nil {
		return err
	}
	if u != nil {
		h.Log.Warn("the last trial was not finished: undoing it")
		t := Trial{ID: rand.Text(), Started: time.Now().UTC()}
		h.back(ctx, t, Failed, "the change was interrupted")
	}
	return nil
}

// Handle carries out one order.
func (h *Helper) Handle(ctx context.Context, o Order) Answer {
	var err error
	var out Answer
	switch o.Op {
	case OpRead:
	case OpLog:
		out.Log, err = refusals(ctx, h.Node)
		if err != nil {
			out.Error = err.Error()
		}
		return out
	case OpMend:
		err = h.mend(ctx)
	case OpApply:
		out.Stale, err = h.begin(ctx, o)
	case OpKeep, OpUndo:
		err = h.end(ctx, o)
	default:
		err = errors.New("unknown order")
	}
	if err != nil {
		h.Log.Warn("refused", "order", o.Op, "error", err)
		out.Error = err.Error()
		return out
	}
	state, err := h.state(ctx)
	if err != nil {
		h.Log.Error("cannot read the firewall", "error", err)
		out.Error = err.Error()
	}
	out.State = &state
	return out
}

func (h *Helper) mend(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.trial.Active() {
		return nil
	}
	text, err := h.ours().text(nftFile)
	if text == "" || err != nil || !(nftables{}).installed(h.Node) {
		return err
	}
	was, err := Node{Root: h.Run}.text("loaded.nft")
	if now := (nftables{}).listed(ctx, h.Node); err != nil || now != "" && (was == "" || now == was) {
		return err
	}
	h.Log.Warn("another program removed the rules of VirtualFleet: loading them again")
	if err := (nftables{}).load(ctx, h.Node); err != nil {
		return err
	}
	return h.remember(ctx)
}

// remember keeps what nft made of our table, to see later whether someone changed it.
func (h *Helper) remember(ctx context.Context) error {
	return roothelper.Save(filepath.Join(h.Run, "loaded.nft"), []byte((nftables{}).listed(ctx, h.Node)), 0o600, 0)
}

func (h *Helper) begin(ctx context.Context, o Order) (stale bool, err error) {
	if o.Config == nil {
		return false, errors.New("nothing to apply")
	}
	next, err := o.Config.Tidy()
	if err != nil {
		return false, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.trial.Active() {
		return false, errors.New("another change of the firewall is in progress")
	}
	if name := h.blocker(); name != "" {
		return false, fmt.Errorf("%s holds the firewall of this node, and VirtualFleet does not know how to change it", name)
	}
	now, _, err := h.current()
	if err != nil {
		return false, err
	}
	if revision(now) != o.Revision {
		return true, errors.New("the rules changed in the meantime: read them again")
	}
	if script := render(next); script != "" {
		if _, err := h.Node.Run(ctx, script, "nft", "--check", "--file", "-"); err != nil {
			return false, err
		}
	}
	for _, r := range next.Redirects {
		if to, _, err := r.target(); err == nil && to.IsValid() && !r.Disabled && !h.forwards(to.Is6()) {
			return false, errors.New("the node does not forward what it receives to other machines: turn on net.ipv4.ip_forward, or net.ipv6.conf.all.forwarding for IPv6")
		}
	}
	u := undoing{Driver: now.Driver}
	if u.Files, err = h.Node.keep((ufw{}).files()); err != nil {
		return false, err
	}
	if !(ufw{}).installed(h.Node) {
		u.Files = nil
	}
	if u.Ours, err = h.ours().keep(ourFiles); err != nil {
		return false, err
	}
	// First of all: whoever finds it finds how to go back.
	if err := roothelper.SaveJSON(filepath.Join(h.Node.State, undoFile), u, 0o600); err != nil {
		return false, err
	}
	t := Trial{ID: rand.Text(), Phase: Applying, Started: time.Now().UTC()}
	h.trial, h.tried, h.decide, h.done = &t, &next, make(chan bool), make(chan struct{})
	h.busy.Go(func() { h.follow(context.WithoutCancel(ctx), t, next) })
	return false, nil
}

func (h *Helper) forwards(v6 bool) bool {
	path := "proc/sys/net/ipv4/ip_forward"
	if v6 {
		path = "proc/sys/net/ipv6/conf/all/forwarding"
	}
	text, err := h.Node.text(path)
	return err == nil && len(text) > 0 && text[0] != '0'
}

func (h *Helper) apply(ctx context.Context, c Config) error {
	for _, d := range drivers() {
		if err := d.write(ctx, h.Node, c); err != nil {
			return err
		}
	}
	if err := h.load(ctx); err != nil {
		return err
	}
	return h.remember(ctx)
}

// follow leads a trial to its end.
func (h *Helper) follow(ctx context.Context, t Trial, c Config) {
	defer close(h.done)
	h.Log.Info("changing the firewall", "driver", c.Driver, "enabled", c.Enabled, "rules", len(c.Rules))
	h.tell(t)
	limited, cancel := context.WithTimeout(ctx, orderPatience)
	err := h.apply(limited, c)
	cancel()
	if err != nil {
		h.back(ctx, t, Failed, err.Error())
		return
	}
	t.Phase, t.Applied = Waiting, time.Now().UTC()
	t.Deadline = t.Applied.Add(h.Patience)
	h.tell(t)
	h.Log.Info("the firewall is in place: waiting for someone to confirm", "until", t.Deadline)
	select {
	case keep := <-h.decide:
		if !keep {
			h.back(ctx, t, Canceled, "someone canceled it")
			return
		}
	case <-time.After(h.Patience):
		h.back(ctx, t, Expired, "nobody confirmed in time")
		return
	case <-h.stop:
		h.back(ctx, t, Failed, "the service of the firewall was stopped")
		return
	}
	err = roothelper.SaveJSON(filepath.Join(h.Node.State, ConfigFile), c, 0o600)
	if err == nil {
		err = h.forgetUndo()
	}
	if err != nil {
		h.back(ctx, t, Failed, "it cannot be kept: "+err.Error())
		return
	}
	h.mu.Lock()
	h.trial = nil
	h.mu.Unlock()
	_ = os.Remove(filepath.Join(h.Run, TrialFile))
	h.Log.Info("the change is kept")
}

// back puts the firewall back as it was.
func (h *Helper) back(ctx context.Context, t Trial, cause Cause, reason string) {
	h.Log.Warn("undoing the change of the firewall", "reason", reason)
	t.Phase, t.Cause, t.Reason, t.Deadline = Undoing, cause, reason, time.Time{}
	h.tell(t)
	var err error
	for range 2 {
		limited, cancel := context.WithTimeout(ctx, orderPatience)
		err = func() error {
			u, err := h.undo()
			if err != nil {
				return err
			}
			if u == nil {
				return errors.New("what the firewall was is not known")
			}
			if err := h.putBack(*u); err != nil {
				return err
			}
			if err := h.load(limited); err != nil {
				return err
			}
			return errors.Join(h.remember(limited), h.forgetUndo())
		}()
		cancel()
		if err == nil {
			t.Phase = Undone
			h.tell(t)
			h.Log.Info("the firewall is as it was")
			return
		}
		h.Log.Error("the firewall is not as it was yet", "error", err)
	}
	t.Phase = Broken
	t.Reason += "; then: " + err.Error()
	h.tell(t)
}

func (h *Helper) end(ctx context.Context, o Order) error {
	h.mu.Lock()
	t, decide, done := h.trial, h.decide, h.done
	h.mu.Unlock()
	if !t.Active() || t.ID != o.Trial {
		return errors.New("no change of the firewall waits for an answer: it was undone, or kept already")
	}
	if t.Phase != Waiting {
		return errors.New("the change of the firewall is not ready yet")
	}
	select {
	case decide <- o.Op == OpKeep:
	case <-done:
		return errors.New("too late: the change was undone")
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if o.Op == OpKeep && h.trial != nil {
		return errors.New(h.trial.Reason)
	}
	return nil
}

// Serve answers on the socket until nobody asks anything. A trial always goes to its
// end first.
func (h *Helper) Serve(ctx context.Context, l *net.UnixListener, allowed roothelper.Allowed) error {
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

func (h *Helper) answer(ctx context.Context, conn *net.UnixConn, allowed roothelper.Allowed) {
	defer func() { _ = conn.Close() }()
	if !allowed(conn) {
		h.Log.Warn("an account that may not give orders tried")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, orderPatience)
	defer cancel()
	roothelper.AnswerLong(conn, maxMessage, func(o Order) Answer { return h.Handle(ctx, o) })
}

// Ask gives an order to the helper of this node.
func Ask(ctx context.Context, socket string, o Order) (Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, orderPatience)
	defer cancel()
	return roothelper.AskLong[Answer](ctx, socket, o, maxMessage)
}
