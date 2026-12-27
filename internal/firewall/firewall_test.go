package firewall_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/firewall"
	"github.com/DIGYSKY/virtualfleet/internal/firewall/firewalltest"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const mac = "52:54:00:00:00:01"

func set(t *testing.T, f *firewall.Firewall, guards ...firewall.Guard) {
	t.Helper()
	if err := f.Set(t.Context(), guards); err != nil {
		t.Fatal(err)
	}
}

func TestOpenings(t *testing.T) {
	for text, want := range map[string]string{"22": "22", "22/tcp": "22", " 53/UDP ": "53/udp", "8000-8010": "8000-8010", "9-9": "9"} {
		if o, err := firewall.ParseOpening(text); err != nil || o.String() != want {
			t.Errorf("%q = %s %v", text, o, err)
		}
	}
	for _, text := range []string{"", "0", "ssh", "10-9", "70000", "22/icmp", "22; flush ruleset", "1-2-3"} {
		if o, err := firewall.ParseOpening(text); err == nil {
			t.Errorf("%q = %s", text, o)
		}
	}
}

func TestTable(t *testing.T) {
	var nft firewalltest.Fake
	set(t, nft.Firewall(), firewall.Guard{ID: "a", MACs: []string{mac}, Open: []string{"22", "8000-8010", "53/udp"}}, firewall.Guard{ID: "b", MACs: []string{mac, "52:54:00:00:00:02"}})
	table := nft.Table()
	for _, want := range []string{
		"table bridge virtualfleet {", "type filter hook forward", "type filter hook output", mac + " : jump vm0", "00:02 : jump vm1",
		"tcp dport 22 accept", "tcp dport 8000-8010 accept", "udp dport 53 accept", "ct original ip saddr { 192.0.2.1 } accept",
		"ct original ip6 saddr { 2001:db8::1 } accept", "nd-neighbor-solicit",
	} {
		if !strings.Contains(table, want) {
			t.Errorf("no %q in %s", want, table)
		}
	}
	if n := strings.Count(table, mac); n != 2 { // once for each hook: twice in one is an error
		t.Errorf("%d times %s in %s", n, mac, table)
	}
	if n := strings.Count(table, "\t\tdrop\n"); n != 2 {
		t.Errorf("%d VMs are closed: %s", n, table)
	}
}

func TestSomethingElseEmptiesTheTables(t *testing.T) {
	var nft firewalltest.Fake
	f, guard := nft.Firewall(), firewall.Guard{ID: "a", MACs: []string{mac}}
	set(t, f, guard)
	set(t, f, guard)
	if nft.Loads() != 1 {
		t.Errorf("%d loads", nft.Loads())
	}
	nft.Flush()
	set(t, f, guard)
	if !strings.Contains(nft.Table(), mac) {
		t.Error("the VM stays without protection")
	}
	nft.Fail(errors.New("no"))
	if err := f.Set(t.Context(), []firewall.Guard{guard}); err == nil {
		t.Error("nobody knows that it failed")
	}
	nft.Fail(nil)
	set(t, f)
	if nft.Table() != "" {
		t.Errorf("a table stays for nobody: %s", nft.Table())
	}
}

func TestWhatIsNotKnownStaysProtected(t *testing.T) {
	var nft firewalltest.Fake
	guard := firewall.Guard{ID: "a", MACs: []string{mac}}
	f := nft.Firewall()
	if err := f.Hold(t.Context(), guard); instance.CodeOf(err) != instance.CodeUnavailable {
		t.Errorf("held before the others are known: %v", err)
	}
	set(t, f, guard)

	// VirtualFleet starts again before libvirt.
	f = nft.Firewall()
	set(t, f, firewall.Guard{ID: "a", Unsure: true})
	if !strings.Contains(nft.Table(), mac) {
		t.Error("the VM lost its protection")
	}
	set(t, f, guard)
	set(t, f, firewall.Guard{ID: "a", Unsure: true}, firewall.Guard{ID: "b"})
	if !strings.Contains(nft.Table(), mac) {
		t.Error("the VM lost its protection with libvirt")
	}
	// Held as it starts, then listed before the engine tells its cards.
	if err := f.Hold(t.Context(), firewall.Guard{ID: "b", MACs: []string{"52:54:00:00:00:02"}}); err != nil {
		t.Fatal(err)
	}
	set(t, f, guard, firewall.Guard{ID: "b"})
	if table := nft.Table(); !strings.Contains(table, "00:02") || !strings.Contains(table, mac) {
		t.Errorf("table = %s", table)
	}
}

func TestNodeWithoutVMsToProtectNeedsNothing(t *testing.T) {
	var nft firewalltest.Fake
	nft.Fail(firewall.ErrMissing)
	f := nft.Firewall()
	set(t, f)
	if err := f.Set(t.Context(), []firewall.Guard{{ID: "a", MACs: []string{mac}}}); !errors.Is(err, firewall.ErrMissing) {
		t.Errorf("error = %v", err)
	}
	if err := f.Check(t.Context()); !errors.Is(err, firewall.ErrMissing) {
		t.Errorf("check = %v", err)
	}
}

// The rules wait in a file for the next start of the node, and leave with the last VM.
func TestRulesOfTheNextStart(t *testing.T) {
	var nft firewalltest.Fake
	f := nft.Firewall()
	f.File = filepath.Join(t.TempDir(), "firewall.nft")
	set(t, f, firewall.Guard{ID: "a", MACs: []string{mac}, Open: []string{"22"}})
	text, err := os.ReadFile(f.File)
	if err != nil || !strings.Contains(string(text), mac) || !strings.HasPrefix(string(text), "table bridge virtualfleet\ndelete table bridge virtualfleet\n") {
		t.Fatalf("%v: %s", err, text)
	}
	set(t, f)
	if _, err := os.Stat(f.File); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the file stays: %v", err)
	}
}
