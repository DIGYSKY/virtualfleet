// Package firewall refuses what comes in to the VMs that ask for it. It has a
// table of its own in nftables, and changes nothing else there, but for the rule that
// lets the bridges of VirtualFleet work (Pass).
package firewall

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// The table is of the family that sees the network cards of the VMs: what the
// node routes to them passes there, and what comes through a bridge too.
const (
	table = "bridge virtualfleet"
	empty = "table " + table + "\ndelete table " + table + "\n" // whether it exists or not

	patience = 10 * time.Second
)

// Guard is what protects a VM.
type Guard struct {
	ID   string   `json:"id"`
	MACs []string `json:"macs,omitempty"` // none when they are not known now
	Open []string `json:"open,omitempty"`
	// Unsure says that the engine does not answer: the VM may well run.
	Unsure bool `json:"unsure,omitempty"`
}

// Opening is a range of ports that anyone may reach.
type Opening struct {
	Protocol string // tcp or udp
	From, To uint16
}

// ParseOpening reads 22, 53/udp or 8000-8010/tcp.
func ParseOpening(text string) (Opening, error) {
	out := Opening{Protocol: "tcp"}
	wrong := fmt.Errorf("invalid port %q: use one such as 22, 53/udp or 8000-8010", text)
	ports, protocol, found := strings.Cut(strings.ToLower(strings.TrimSpace(text)), "/")
	if found {
		out.Protocol = protocol
	}
	first, last, ranged := strings.Cut(ports, "-")
	if !ranged {
		last = first
	}
	from, err := strconv.ParseUint(first, 10, 16)
	to, err2 := strconv.ParseUint(last, 10, 16)
	if err != nil || err2 != nil || from == 0 || to < from || out.Protocol != "tcp" && out.Protocol != "udp" {
		return out, wrong
	}
	out.From, out.To = uint16(from), uint16(to)
	return out, nil
}

func (o Opening) ports() string {
	if o.From == o.To {
		return strconv.Itoa(int(o.From))
	}
	return fmt.Sprintf("%d-%d", o.From, o.To)
}

func (o Opening) String() string {
	if o.Protocol == "udp" {
		return o.ports() + "/udp"
	}
	return o.ports()
}

// render writes the whole table. node is the addresses of the node, which always
// gets through: the entrypoints come from there.
func render(guards []Guard, node []netip.Addr) (string, error) {
	var entries, chains strings.Builder
	seen := map[string]bool{}
	for n, g := range guards {
		name := fmt.Sprintf("vm%d", n)
		for _, text := range g.MACs {
			mac, err := net.ParseMAC(text)
			if err != nil {
				return "", err
			}
			if !seen[mac.String()] { // twice the same is an error, which would leave everyone without protection
				seen[mac.String()] = true
				fmt.Fprintf(&entries, "\t\t\t%s : jump %s,\n", mac, name)
			}
		}
		fmt.Fprintf(&chains, "\tchain %s {\n\t\tjump usual\n", name)
		for _, protocol := range []string{"tcp", "udp"} {
			var ports []string
			for _, text := range g.Open {
				o, err := ParseOpening(text)
				if err != nil {
					return "", err
				}
				if o.Protocol == protocol {
					ports = append(ports, o.ports())
				}
			}
			for _, p := range ports { // one rule each: a set refuses ranges that overlap
				fmt.Fprintf(&chains, "\t\t%s dport %s accept\n", protocol, p)
			}
		}
		chains.WriteString("\t\tdrop\n\t}\n")
	}

	own := map[string][]string{}
	for _, a := range node {
		family := "ip"
		if a.Is6() {
			family = "ip6"
		}
		if text := a.WithZone("").String(); !slices.Contains(own[family], text) {
			own[family] = append(own[family], text)
		}
	}
	var out strings.Builder
	out.WriteString(empty + "table " + table + " {\n" + `	chain usual {
		ct state established,related accept
		ether type arp accept
		ip6 hoplimit 255 icmpv6 type { nd-router-solicit, nd-router-advert, nd-neighbor-solicit, nd-neighbor-advert } accept
		udp sport 67 udp dport 68 accept
		ip6 saddr fe80::/10 udp sport 547 udp dport 546 accept
`)
	for _, family := range []string{"ip", "ip6"} {
		if list := own[family]; len(list) > 0 {
			slices.Sort(list)
			// Where the connection really comes from: the node lends its address to the
			// containers that go out.
			fmt.Fprintf(&out, "\t\tct original %s saddr { %s } accept\n", family, strings.Join(list, ", "))
		}
	}
	out.WriteString("\t}\n" + chains.String())
	for _, hook := range []string{"forward", "output"} { // through a bridge, and from the node or routed by it
		fmt.Fprintf(&out, "\tchain %s {\n\t\ttype filter hook %s priority filter; policy accept;\n", hook, hook)
		if entries.Len() > 0 {
			fmt.Fprintf(&out, "\t\tether daddr vmap {\n%s\t\t}\n", entries.String())
		}
		out.WriteString("\t}\n")
	}
	out.WriteString("}\n")
	return out.String(), nil
}

// Firewall keeps the table of the node as it must be.
type Firewall struct {
	// Run calls nft with a script. Only the tests replace it.
	Run func(ctx context.Context, script string, args ...string) (string, error)
	// Addresses gives those of the node.
	Addresses func() []netip.Addr
	// Filters says whether a setting of the kernel is on.
	Filters func(setting string) bool
	// Legacy says whether the node has rules that nft does not show.
	Legacy func() bool
	// File keeps the script of the last run, which another service loads before the
	// VMs that start with the node. Empty, nothing is kept.
	File string

	mu      sync.Mutex
	guards  map[string]Guard // nil until Set
	applied string           // the script
	there   string           // what nft made of it
	kept    *string          // what File holds, once known
	cleaned bool             // Pass has nothing left to remove
}

// New returns the firewall of this node.
func New() *Firewall {
	return &Firewall{Run: run, Addresses: addresses, Filters: filters, Legacy: legacy}
}

// ErrMissing means that the node has no nft.
var ErrMissing = instance.Errorf(instance.CodeInvalid, "the firewall needs nft: install the package nftables on the node")

func run(ctx context.Context, script string, args ...string) (string, error) {
	program, err := exec.LookPath("nft")
	if err != nil {
		if program, err = exec.LookPath("/usr/sbin/nft"); err != nil { // not everyone has it in their path
			return "", ErrMissing
		}
	}
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // our own arguments
	cmd.Stdin = strings.NewReader(script)
	var out, failure bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &failure
	if err := cmd.Run(); err != nil {
		first, _, _ := strings.Cut(strings.TrimSpace(failure.String()), "\n")
		return "", instance.Errorf(instance.CodeInvalid, "nft refuses the firewall: %s", cmp.Or(first, err.Error()))
	}
	return out.String(), nil
}

func addresses() []netip.Addr {
	var out []netip.Addr
	list, _ := net.InterfaceAddrs()
	for _, a := range list {
		if p, err := netip.ParsePrefix(a.String()); err == nil && !p.Addr().IsLoopback() {
			out = append(out, p.Addr())
		}
	}
	return out
}

// Check says why this node cannot protect a VM. It changes nothing.
func (f *Firewall) Check(ctx context.Context) error {
	script, err := render([]Guard{{MACs: []string{"52:54:00:00:00:01"}, Open: []string{"22"}}}, f.Addresses())
	if err != nil {
		return err
	}
	_, err = f.Run(ctx, script, "--check", "--file", "-")
	return err
}

// Set protects these VMs and no other. It also puts back what something else
// changed: many tools empty the whole of nftables when they load their own rules.
func (f *Firewall) Set(ctx context.Context, guards []Guard) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	next := map[string]Guard{}
	for _, g := range guards {
		if len(g.MACs) == 0 {
			g.MACs = f.guards[g.ID].MACs
		}
		if len(g.MACs) == 0 && g.Unsure {
			return nil // the table of the last run may still protect it
		}
		next[g.ID] = g
	}
	f.guards = next
	return f.apply(ctx)
}

// Hold protects one more VM, before it starts.
func (f *Firewall) Hold(ctx context.Context, g Guard) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.guards == nil {
		return instance.Errorf(instance.CodeUnavailable, "the firewall is not ready yet")
	}
	f.guards[g.ID] = g
	return f.apply(ctx)
}

const nothing = "nothing"

func (f *Firewall) apply(ctx context.Context) error {
	var guards []Guard
	for _, g := range f.guards {
		if len(g.MACs) > 0 {
			guards = append(guards, g)
		}
	}
	if len(guards) == 0 {
		if f.applied == nothing {
			return nil
		}
		if err := f.keep(""); err != nil {
			return err
		}
		// A node without VMs to protect needs no nft.
		if _, err := f.Run(ctx, empty, "--file", "-"); err != nil && f.applied != "" {
			return err
		}
		f.applied, f.there = nothing, ""
		return nil
	}
	slices.SortFunc(guards, func(a, b Guard) int { return strings.Compare(a.ID, b.ID) })
	script, err := render(guards, f.Addresses())
	if err != nil {
		return err
	}
	if err := f.keep(script); err != nil {
		return err
	}
	list := func() (string, error) {
		return f.Run(ctx, "", "--stateless", "list", "table", "bridge", "virtualfleet")
	}
	if script == f.applied {
		now, err := list()
		if err == nil && now == f.there {
			return nil
		}
		if errors.Is(err, ErrMissing) {
			return err
		}
	}
	f.applied = ""
	if _, err := f.Run(ctx, script, "--file", "-"); err != nil {
		return err
	}
	there, err := list()
	if err != nil {
		return err
	}
	f.applied, f.there = script, there
	return nil
}

// keep writes the script for the next start of the node, all at once or not at all.
func (f *Firewall) keep(script string) error {
	if f.File == "" || f.kept != nil && *f.kept == script {
		return nil
	}
	err := func() error {
		if script == "" {
			if err := os.Remove(f.File); !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			return nil
		}
		next := f.File + ".new"
		if err := os.WriteFile(next, []byte(script), 0o600); err != nil {
			return err
		}
		return os.Rename(next, f.File)
	}()
	if err != nil {
		return fmt.Errorf("keep the rules of the firewall for the next start of the node: %w", err)
	}
	f.kept = &script
	return nil
}
