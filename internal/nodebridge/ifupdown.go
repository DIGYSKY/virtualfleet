package nodebridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// ifupdown is what the installer of Debian leaves on a server. It reads its files each
// time that it is called, and takes another one during the trial.
type ifupdown struct{}

const (
	interfacesFile  = "etc/network/interfaces"
	trialInterfaces = "run/virtualfleet-network/interfaces"
	ifstate         = "run/network/ifstate"
	maxIncluded     = 100
)

func (ifupdown) name() string { return "ifupdown" }

func (ifupdown) manages(_ context.Context, n Node, link string) bool {
	return slices.ContainsFunc(strings.Fields(n.read(ifstate)), func(s string) bool {
		_, name, _ := strings.Cut(s, "=")
		return name == link
	})
}

// usualOptions are those that mean the same on a bridge.
var usualOptions = []string{
	"address", "netmask", "broadcast", "network", "gateway", "metric", "pointopoint", "scope", "hostname", "leasetime", "leasehours", "vendor", "client",
	"dns-nameservers", "dns-nameserver", "dns-search", "dns-domain", "dns-sortlist",
	"accept_ra", "autoconf", "privext", "dad-attempts", "dad-interval", "preferred-lifetime", "request_prefix", "ll-attempts", "ll-interval",
	"up", "post-up", "pre-up", "down", "pre-down", "post-down",
}

// source is a file of ifupdown.
type source struct{ path, text string }

// sources returns the files of ifupdown, in the order in which it reads them.
func (i ifupdown) sources(n Node) ([]source, error) {
	var out []source
	var read func(name string) error
	read = func(name string) error {
		if len(out) > maxIncluded {
			return errors.New("/etc/network/interfaces includes too many files")
		}
		if info, err := os.Lstat(n.path(name)); err != nil {
			return err
		} else if !info.Mode().IsRegular() {
			return fmt.Errorf("/%s is not an ordinary file", name)
		}
		data, err := os.ReadFile(n.path(name))
		if err != nil {
			return err
		}
		out = append(out, source{name, string(data)})
		for _, line := range logical(string(data)) {
			f := strings.Fields(line)
			if len(f) < 2 || f[0] != "source" && f[0] != "source-directory" {
				continue
			}
			for _, pattern := range f[1:] {
				if !path.IsAbs(pattern) {
					pattern = path.Join("/etc/network", pattern)
				}
				if f[0] == "source-directory" {
					pattern = path.Join(pattern, "*")
				}
				found, err := filepath.Glob(n.path(pattern))
				if err != nil {
					return err
				}
				for _, file := range found {
					info, err := os.Stat(file)
					if err != nil || info.IsDir() || f[0] == "source-directory" && !plainName.MatchString(filepath.Base(file)) {
						continue
					}
					name, err := filepath.Rel(n.path(), file)
					if err != nil {
						return err
					}
					if err := read(name); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	err := read(interfacesFile)
	return out, err
}

// plainName is what source-directory reads.
var plainName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// logical joins the lines that end with a backslash, and drops the comments.
func logical(text string) []string {
	var out []string
	next := ""
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\n")
		if next == "" && strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if cut, ok := strings.CutSuffix(line, `\`); ok {
			next += cut + " "
			continue
		}
		out, next = append(out, strings.TrimSpace(next+line)), ""
	}
	return append(out, strings.TrimSpace(next))
}

func opens(word string) bool {
	return word == "iface" || word == "mapping" || word == "auto" || word == "source" || word == "source-directory" || word == "rename" ||
		word == "template" || word == "no-auto-down" || word == "no-scripts" || strings.HasPrefix(word, "allow-")
}

// bridged rewrites a file: what set the card now sets the bridge. first is whether no
// file before it did.
func bridged(text string, p *Plan, ra string, first *bool) (string, error) {
	var out []string
	inside, seen := false, false
	for at, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if strings.HasSuffix(line, `\`) {
			return "", errors.New("it has lines cut with a backslash, which VirtualFleet does not rewrite")
		}
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			out = append(out, line)
			continue
		}
		switch {
		case f[0] == "iface":
			if inside = len(f) > 1 && f[1] == p.Card; !inside {
				break
			}
			if len(f) != 4 || f[2] != "inet" && f[2] != "inet6" || !slices.Contains([]string{"static", "dhcp", "auto", "manual"}, f[3]) {
				return "", fmt.Errorf("line %d: VirtualFleet does not know how to move this %q to a bridge", at+1, f[0])
			}
			seen = true
			out = append(out, strings.Join([]string{"iface", p.Bridge, f[2], f[3]}, " "))
			if *first {
				*first = false
				out = append(out, bridgeLines(p, ra)...)
			}
			continue
		case f[0] == "auto" || f[0] == "allow-auto" || f[0] == "allow-hotplug":
			inside = false
			if slices.Contains(f[1:], p.Card) {
				seen = true
				rest := slices.DeleteFunc(slices.Clone(f), func(s string) bool { return s == p.Card })
				if out = append(out, "auto "+p.Bridge); len(rest) > 1 {
					out = append(out, strings.Join(rest, " "))
				}
				continue
			}
		case opens(f[0]):
			inside = false
			if slices.Contains(f[1:], p.Card) {
				return "", fmt.Errorf("line %d: VirtualFleet does not know how to move this %q to a bridge", at+1, f[0])
			}
		case inside:
			if !slices.Contains(usualOptions, f[0]) {
				return "", fmt.Errorf("line %d: VirtualFleet does not know how to move this option of %s to a bridge: %q", at+1, p.Card, f[0])
			}
			if slices.ContainsFunc(f[1:], func(s string) bool { return strings.Contains(s, p.Card) }) {
				return "", fmt.Errorf("line %d: the option %q names %s, and would no longer be right", at+1, f[0], p.Card)
			}
		}
		out = append(out, line)
	}
	if !seen {
		return text, nil
	}
	return strings.Join(out, "\n") + "\n", nil
}

// bridgeLines make the bridge with what every node has, without the package bridge-utils.
func bridgeLines(p *Plan, ra string) []string {
	out := []string{
		"    # The bridge of VirtualFleet.",
		"    pre-up ip link show dev " + p.Bridge + " >/dev/null 2>&1 || ip link add name " + p.Bridge + " address " + p.MAC + " type bridge stp_state 0 forward_delay 0",
		"    pre-up ip link set dev " + p.Card + " master " + p.Bridge + " up",
	}
	if ra != "" {
		out = append(out, "    pre-up echo "+ra+" > /proc/sys/net/ipv6/conf/"+p.Bridge+"/accept_ra")
	}
	return append(out, "    post-down ip link delete dev "+p.Bridge+" type bridge 2>/dev/null || true")
}

// flat puts every file in one, for the time of the trial.
func flat(files []source) string {
	var out strings.Builder
	for _, f := range files {
		for line := range strings.Lines(f.text) {
			if w := strings.Fields(line); len(w) > 0 && (w[0] == "source" || w[0] == "source-directory") {
				continue
			}
			out.WriteString(strings.TrimRight(line, "\n") + "\n")
		}
	}
	return out.String()
}

func (i ifupdown) create(ctx context.Context, n Node, p *Plan) error {
	if text, err := n.Run(ctx, "ifup", "--version"); err != nil || !strings.HasPrefix(text, "ifup version") {
		return errors.New("only the ifupdown of Debian is known, and this node has another one")
	}
	files, err := i.sources(n)
	if err != nil {
		return err
	}
	ra := n.read("proc/sys/net/ipv6/conf", p.Card, "accept_ra")
	if ra != "2" { // what an administrator sets for a node that is also a router
		ra = ""
	}
	first := true
	var after []source
	for _, f := range files {
		text, err := bridged(f.text, p, ra, &first)
		if err != nil {
			return fmt.Errorf("/%s: %w", f.path, err)
		}
		if after = append(after, source{f.path, text}); text != f.text {
			info, err := os.Stat(n.path(f.path))
			if err != nil {
				return err
			}
			p.Kept = append(p.Kept, File{Path: f.path, Text: text, Before: f.text, Mode: info.Mode().Perm(), Group: roothelper.GroupOf(n.path(f.path))})
		}
	}
	if first {
		return fmt.Errorf("no file of ifupdown sets %s", p.Card)
	}
	p.Trial = []File{{Path: trialInterfaces, Text: flat(after), Mode: privateMode}}
	return nil
}

const privateMode fs.FileMode = 0o600 // a file may hold the password of another card

func (i ifupdown) remove(_ context.Context, n Node, r Record, p *Plan) error {
	for _, f := range r.Kept {
		data, err := os.ReadFile(n.path(f.Path))
		if err != nil || string(data) != f.Text {
			return changed(f.Path)
		}
		p.Kept = append(p.Kept, File{Path: f.Path, Text: f.Before, Before: f.Text, Mode: f.Mode, Group: f.Group})
	}
	files, err := i.sources(n)
	if err != nil {
		return err
	}
	for at, f := range files {
		if k := slices.IndexFunc(p.Kept, func(k File) bool { return k.Path == f.path }); k >= 0 {
			files[at].text = p.Kept[k].Text
		}
	}
	p.Trial = []File{{Path: trialInterfaces, Text: flat(files), Mode: privateMode}}
	return nil
}

// outside runs a program of ifupdown in a unit of its own. Its hooks need more rights
// than the helper has, and the DHCP client must outlive it.
func (ifupdown) outside(ctx context.Context, n Node, verb, link string, command ...string) error {
	_, err := n.Run(ctx, "systemd-run", append([]string{
		"--quiet", "--wait", "--collect", "--unit=virtualfleet-" + verb + "-" + link, "--service-type=oneshot",
		"--property=KillMode=process", "--property=TimeoutStartSec=50", "--",
	}, command...)...)
	if err != nil {
		return fmt.Errorf("%s of %s: %w", verb, link, err)
	}
	return nil
}

// down stops an interface. Its DHCP client is told to leave without giving the address
// back: another machine could take it.
func (i ifupdown) down(ctx context.Context, n Node, link string, args ...string) {
	_ = i.outside(ctx, n, "dhcp", link, "dhcpcd", "--exit", link)
	_ = i.outside(ctx, n, "dhcp", link, "dhclient", "-x", "-pf", "/run/dhclient."+link+".pid", link)
	// A hook that fails on the way down must not stop the change.
	_ = i.outside(ctx, n, "ifdown", link, append(append([]string{"ifdown", "--force"}, args...), link)...)
	if n.exists("sys/class/net", link) {
		_, _ = n.Run(ctx, "ip", "address", "flush", "dev", link, "scope", "global")
		// So that the next start asks the routers for IPv6 again.
		_, _ = n.Run(ctx, "ip", "link", "set", "dev", link, "down")
	}
}

func (i ifupdown) up(ctx context.Context, n Node, link string, args ...string) error {
	return i.outside(ctx, n, "ifup", link, append(append([]string{"ifup", "--force"}, args...), link)...)
}

func (i ifupdown) apply(ctx context.Context, n Node, p Plan) error {
	if err := n.write(p.Trial); err != nil {
		return err
	}
	before, after := p.ends()
	i.down(ctx, n, before)
	if p.Action == Remove {
		if err := n.deleteBridge(ctx, p.Bridge); err != nil {
			return err
		}
	}
	return i.up(ctx, n, after, "--interfaces=/"+trialInterfaces)
}

func (i ifupdown) undo(ctx context.Context, n Node, p Plan) error {
	before, after := p.ends()
	// The file is gone if the helper died once it had kept the change. Without it, ifdown
	// does not know the interface, and does not give its address back to the DHCP server.
	err := n.write(p.Trial)
	i.down(ctx, n, after, "--interfaces=/"+trialInterfaces)
	err = errors.Join(err, n.deleteBridge(ctx, p.Bridge))
	if n.exists("sys/class/net", before) {
		_, _ = n.Run(ctx, "ip", "link", "set", "dev", before, "down")
	}
	return errors.Join(err, i.up(ctx, n, before), n.write(gone(p.Trial)))
}

func (ifupdown) keep(_ context.Context, n Node, p Plan) error {
	for _, f := range p.Kept { // someone may have edited it meanwhile
		data, err := os.ReadFile(n.path(f.Path))
		if err != nil {
			return err
		}
		if string(data) != f.Before {
			return fmt.Errorf("/%s changed during the trial", f.Path)
		}
	}
	for at, f := range p.Kept {
		if err := n.write([]File{f}); err != nil {
			for _, done := range p.Kept[:at] {
				err = errors.Join(err, n.write([]File{{Path: done.Path, Text: done.Before, Mode: done.Mode, Group: done.Group}}))
			}
			return err
		}
	}
	return n.write(gone(p.Trial))
}
