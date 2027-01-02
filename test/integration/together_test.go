//go:build integration

package integration

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

// needs is what a test asks of the machine. Zero for a small one.
type needs struct {
	minutes int  // about how long it lasts: the longest start first, or they end alone
	memory  int  // of its VMs that run at once, in MiB
	range4  bool // it makes the network of a group: two servers could choose the same range
}

// Memory that the VMs of the tests take at once: the machine of the CI has 6 GiB, no swap,
// and other things to run.
const memoryOfTests = 3584

// gate lets the tests that run together start, as many at once as there are processors.
type gate struct {
	mu      sync.Mutex
	places  int
	memory  int
	range4  bool // taken
	open    bool
	waiting []*visitor
}

type visitor struct {
	needs
	enter chan struct{}
}

func newGate(places int) *gate { return &gate{places: places, memory: memoryOfTests} }

var tests = newGate(runtime.GOMAXPROCS(0))

// together replaces t.Parallel. test/integration/run lets them all come here at once, so
// that the gate chooses; without it they still run, in another order.
func together(t *testing.T, n needs) {
	t.Helper()
	t.Parallel()
	leave := tests.wait(n)
	t.Cleanup(leave) // the first one registered: it runs last
	if n.memory > 0 {
		image.Do(func() { fetchImage(t) })
	}
	timed(t)
}

var image sync.Once

// fetchImage gets the last image of the VMs before the first one. Each test has its own
// server, and two servers must not put the same image in the pool at once.
func fetchImage(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	if err := newLibvirt(t).FetchImage(ctx, "debian-13"); err != nil {
		t.Log(err) // the test will tell it better
	}
}

// alone is for a test that nothing else must disturb.
func alone(t *testing.T) {
	t.Helper()
	timed(t)
}

// timed tells test/integration/run that the test starts, then how long it took. It writes
// at once: when go test reaches its time limit, nothing runs after.
func timed(t *testing.T) {
	t.Helper()
	began := time.Now()
	appendTo(t.Output(), "VF_DURATIONS", fmt.Sprintf("start %s\n", t.Name()))
	t.Cleanup(func() {
		how := "ok"
		if t.Failed() {
			how = "FAILED"
		} else if t.Skipped() {
			how = "skipped"
		}
		appendTo(t.Output(), "VF_DURATIONS", fmt.Sprintf("end %s %.1f %s\n", t.Name(), time.Since(began).Seconds(), how))
	})
}

func (g *gate) wait(n needs) (leave func()) {
	v := &visitor{needs: n, enter: make(chan struct{})}
	g.mu.Lock()
	if g.waiting = append(g.waiting, v); g.open {
		g.admit()
	} else if len(g.waiting) == 1 {
		time.AfterFunc(200*time.Millisecond, func() { // the time for all of them to come
			g.mu.Lock()
			defer g.mu.Unlock()
			g.open = true
			g.admit()
		})
	}
	g.mu.Unlock()
	<-v.enter
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.places++
		g.memory += n.memory
		g.range4 = g.range4 && !n.range4
		g.admit()
	}
}

// admit lets in those that fit, the longest first.
func (g *gate) admit() {
	slices.SortStableFunc(g.waiting, func(a, b *visitor) int { return cmp.Compare(b.minutes, a.minutes) })
	g.waiting = slices.DeleteFunc(g.waiting, func(v *visitor) bool {
		if g.places == 0 || v.memory > g.memory || v.range4 && g.range4 {
			return false
		}
		g.places--
		g.memory -= v.memory
		g.range4 = g.range4 || v.range4
		close(v.enter)
		return true
	})
}

// missing skips a test for want of a right. It must not go unnoticed: the CI shows a warning.
func missing(t *testing.T, right string, err error) {
	t.Helper()
	appendTo(t.Output(), "VF_WARNINGS", fmt.Sprintf("%s did not run: it needs %s (%v)\n", t.Name(), right, err))
	t.Skipf("it needs %s: %v", right, err)
}

// appendTo adds text to the file that a variable names, if any.
func appendTo(log interface{ Write([]byte) (int, error) }, variable, text string) {
	path := os.Getenv(variable)
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // given by test/integration/run
	if err == nil {
		_, err = f.WriteString(text)
		err = cmp.Or(err, f.Close())
	}
	if err != nil {
		_, _ = fmt.Fprintln(log, err)
	}
}

func TestTheLongestStartFirst(t *testing.T) {
	g := newGate(2)
	var mu sync.Mutex
	var order []int
	var all sync.WaitGroup
	running, most := 0, 0
	for _, n := range []needs{{minutes: 1}, {minutes: 5, memory: 3000}, {}, {minutes: 4, memory: 1000}, {minutes: 3, range4: true}, {minutes: 2, range4: true}} {
		all.Go(func() {
			leave := g.wait(n)
			mu.Lock()
			order = append(order, n.minutes)
			running++
			most = max(most, running)
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			running--
			mu.Unlock()
			leave()
		})
	}
	all.Wait()
	// 4 does not fit in memory beside 5, so 3 comes with it.
	if len(order) != 6 || !slices.Contains(order[:2], 5) || !slices.Contains(order[:2], 3) || most != 2 {
		t.Errorf("order = %v, %d at once", order, most)
	}
	if g.places != 2 || g.memory != memoryOfTests || g.range4 || len(g.waiting) != 0 {
		t.Errorf("not all was given back: %+v", g)
	}
}
