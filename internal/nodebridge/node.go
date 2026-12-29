package nodebridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	commandPatience = 60 * time.Second
	arpEthernet     = "1"
)

// Node is the machine whose network changes. The tests replace its fields.
type Node struct {
	Root string // "/"
	Run  func(ctx context.Context, name string, args ...string) (string, error)
	// Nudge makes the node look for an address of its local network.
	Nudge func(address string)
}

func (n Node) path(parts ...string) string {
	return filepath.Join(append([]string{n.Root}, parts...)...)
}

func (n Node) read(parts ...string) string {
	data, _ := os.ReadFile(n.path(parts...))
	return strings.TrimSpace(string(data))
}

func (n Node) exists(parts ...string) bool {
	_, err := os.Stat(n.path(parts...))
	return err == nil
}

// Run calls a program of the node, without a shell.
func Run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandPatience)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // our own programs, and arguments that were checked
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.WaitDelay = time.Second
	var out, failure bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &failure
	if err := cmd.Run(); err != nil {
		if name == "nmcli" { // it repeats the values that it refuses
			return out.String(), fmt.Errorf("%s: %w", described(name, args), err)
		}
		text, _, _ := strings.Cut(strings.TrimSpace(failure.String()+"\n"+out.String()), "\n")
		return out.String(), fmt.Errorf("%s: %w: %s", described(name, args), err, strings.TrimSpace(text))
	}
	return out.String(), nil
}

// described names a command without its values: one could be a secret, and anyone who
// may read the state of the node reads the errors.
func described(name string, args []string) string {
	out := name
	for _, a := range args {
		if !verb.MatchString(a) {
			break
		}
		out += " " + a
	}
	return out
}

var verb = regexp.MustCompile(`^(address|link|route|neigh|connection|device|show|add|delete|set|replace|flush|up|down|modify|reload|reconfigure|daemon-reload|list|cat)$`)

// all runs commands one after the other, until one fails.
func (n Node) all(ctx context.Context, commands ...[]string) error {
	for _, c := range commands {
		if _, err := n.Run(ctx, c[0], c[1:]...); err != nil {
			return err
		}
	}
	return nil
}

// Address is an address of a card.
type Address struct {
	Prefix  netip.Prefix `json:"prefix"`
	Dynamic bool         `json:"dynamic,omitempty"`
}

// Standing is how a card takes part in the local network.
type Standing struct {
	Addresses []Address  `json:"addresses"` // IPv4 only
	Gateway   netip.Addr `json:"gateway,omitzero"`
	Answers   bool       `json:"answers,omitempty"` // the gateway does
	Routes6   bool       `json:"routes6,omitempty"` // it leads to the Internet in IPv6
}

func (n Node) standing(ctx context.Context, card string) (Standing, error) {
	var out Standing
	text, err := n.Run(ctx, "ip", "-json", "-4", "address", "show", "dev", card, "scope", "global")
	if err != nil {
		return out, err
	}
	var cards []struct {
		Info []struct {
			Local   string `json:"local"`
			Bits    int    `json:"prefixlen"`
			Dynamic bool   `json:"dynamic"`
		} `json:"addr_info"`
	}
	if err := parse(text, &cards); err != nil {
		return out, err
	}
	for _, c := range cards {
		for _, a := range c.Info {
			if ip, err := netip.ParseAddr(a.Local); err == nil {
				out.Addresses = append(out.Addresses, Address{netip.PrefixFrom(ip, a.Bits), a.Dynamic})
			}
		}
	}
	type route struct {
		Gateway string `json:"gateway"`
	}
	var routes, six []route
	if text, err = n.Run(ctx, "ip", "-json", "-4", "route", "show", "default", "dev", card); err != nil {
		return out, err
	} else if err := parse(text, &routes); err != nil {
		return out, err
	}
	if len(routes) > 0 {
		out.Gateway, _ = netip.ParseAddr(routes[0].Gateway)
	}
	// A kernel without IPv6 refuses the question.
	if text, err = n.Run(ctx, "ip", "-json", "-6", "route", "show", "default", "dev", card); err == nil {
		_ = parse(text, &six)
	}
	out.Routes6 = len(six) > 0
	if out.Gateway.IsValid() {
		out.Answers = n.answers(ctx, card, out.Gateway)
	}
	return out, nil
}

func parse(text string, into any) error {
	if text = strings.TrimSpace(text); text == "" {
		return nil
	}
	return json.Unmarshal([]byte(text), into)
}

// answers says whether a machine of the local network is there. It looks at who has the
// address, which even a router that refuses pings tells.
func (n Node) answers(ctx context.Context, card string, address netip.Addr) bool {
	n.Nudge(address.String())
	for range 10 {
		text, err := n.Run(ctx, "ip", "-json", "neigh", "show", "to", address.String(), "dev", card)
		var found []struct {
			MAC   string   `json:"lladdr"`
			State []string `json:"state"`
		}
		if err == nil && parse(text, &found) == nil && len(found) > 0 && found[0].MAC != "" && !slices.Contains(found[0].State, "FAILED") {
			return true
		}
		if !pause(ctx, 200*time.Millisecond) {
			return false
		}
	}
	return false
}

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// lacks says what a card does not have, that another one had. Empty, it took its place.
func (s Standing) lacks(before Standing) string {
	for _, a := range before.Addresses {
		if !slices.ContainsFunc(s.Addresses, func(b Address) bool { return b.Prefix == a.Prefix }) {
			if len(s.Addresses) > 0 {
				return fmt.Sprintf("the address of the node became %s instead of %s", s.Addresses[0].Prefix.Addr(), a.Prefix.Addr())
			}
			return fmt.Sprintf("the node did not get its address %s back", a.Prefix.Addr())
		}
	}
	switch {
	case before.Gateway.IsValid() && s.Gateway != before.Gateway:
		return "the node lost its way to the Internet"
	case before.Answers && !s.Answers:
		return fmt.Sprintf("the router %s no longer answers", before.Gateway)
	case before.Routes6 && !s.Routes6:
		return "the node lost its way to the Internet in IPv6"
	}
	return ""
}

// settle waits until a card has what another one had.
func (n Node) settle(ctx context.Context, card string, before Standing, patience time.Duration) string {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	reason := fmt.Sprintf("%s did not start", card)
	for {
		if now, err := n.standing(ctx, card); err == nil {
			if reason = now.lacks(before); reason == "" {
				return ""
			}
		}
		if !pause(ctx, 500*time.Millisecond) {
			return reason
		}
	}
}

// examine refuses a card that a bridge would break.
func (n Node) examine(card string) error {
	at := func(parts ...string) []string { return append([]string{"sys/class/net", card}, parts...) }
	switch {
	case !cardName.MatchString(card) || !n.exists(at()...):
		return fmt.Errorf("the node has no network card named %q", card)
	case n.exists(at("wireless")...) || n.exists(at("phy80211")...):
		return fmt.Errorf("%s is a Wi-Fi card: it only lets the node itself through", card)
	case n.exists(at("bridge")...):
		return fmt.Errorf("%s is already a bridge", card)
	case !n.exists(at("device")...) || n.read(at("type")...) != arpEthernet:
		return fmt.Errorf("%s is not an Ethernet card", card)
	case n.exists(at("master")...):
		return fmt.Errorf("%s already belongs to another interface", card)
	}
	uppers, _ := filepath.Glob(n.path(at("upper_*")...))
	if len(uppers) > 0 {
		var names []string
		for _, u := range uppers {
			names = append(names, strings.TrimPrefix(filepath.Base(u), "upper_"))
		}
		return fmt.Errorf("%s is in use by %s: stop the VMs and the containers that are directly on it, or remove these interfaces", card, strings.Join(names, ", "))
	}
	if n.diskless() {
		return errors.New("a disk of the node is on the network: it would stop during the change")
	}
	return nil
}

// diskless says whether the node reads a disk through its network. Only the root counts
// for the shares; a remote block device may hold anything, so any of them does.
func (n Node) diskless() bool {
	for line := range strings.Lines(n.read("proc/mounts")) {
		f := strings.Fields(line)
		if len(f) > 2 && f[1] == "/" && slices.ContainsFunc([]string{"nfs", "cifs", "smb3", "ceph", "9p", "fuse.glusterfs"}, func(kind string) bool { return strings.HasPrefix(f[2], kind) }) {
			return true
		}
	}
	for _, pattern := range []string{"sys/class/iscsi_session/*", "sys/block/rbd*", "sys/block/nbd*/pid"} { // pid: it is connected
		if found, _ := filepath.Glob(n.path(pattern)); len(found) > 0 {
			return true
		}
	}
	return false
}

func (n Node) mac(card string) string { return n.read("sys/class/net", card, "address") }

// freeName returns the name of the next bridge.
func (n Node) freeName(known []Bridge) (string, error) {
	for i := range 100 {
		name := fmt.Sprintf("vfbr%d", i)
		if !n.exists("sys/class/net", name) && !slices.ContainsFunc(known, func(b Bridge) bool { return b.Name == name }) {
			return name, nil
		}
	}
	return "", fmt.Errorf("the node has too many bridges")
}
