// Package firewalltest replaces nftables in the tests.
package firewalltest

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync"

	"github.com/DIGYSKY/virtualfleet/internal/firewall"
)

// Fake holds what was loaded.
type Fake struct {
	mu    sync.Mutex
	table string
	loads int
	fail  error
	// others are the rules of other programs.
	others string
}

// Firewall returns one that uses it.
func (f *Fake) Firewall() *firewall.Firewall {
	return &firewall.Firewall{Run: f.run, Addresses: func() []netip.Addr {
		return []netip.Addr{netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("2001:db8::1")}
	}, Filters: func(string) bool { return false }}
}

func (f *Fake) run(_ context.Context, script string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.fail != nil:
		return "", f.fail
	case args[len(args)-1] == "ruleset":
		return f.others + f.table, nil
	case args[0] == "--check":
		return "", nil
	case args[0] == "--file":
		_, f.table, _ = strings.Cut(script, "delete table bridge virtualfleet\n")
		f.loads++
		return "", nil
	case f.table == "":
		return "", errors.New("no such table")
	}
	return f.table, nil
}

// Table is what protects the VMs, or "".
func (f *Fake) Table() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.table
}

// Others replaces the rules of other programs.
func (f *Fake) Others(rules string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.others = rules
}

// Loads counts the changes.
func (f *Fake) Loads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loads
}

// Flush empties nftables, as another tool would.
func (f *Fake) Flush() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.table = ""
}

// Fail makes nft fail, or work again if err is nil.
func (f *Fake) Fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}
