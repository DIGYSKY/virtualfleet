package firewall

import (
	"context"
	"errors"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Docker and ufw refuse what the node forwards, and with the module br_netfilter the
// kernel also shows them what stays inside a bridge: the VMs would lose the local
// network. One rule in their chain lets it through, for the bridges of VirtualFleet.
var filtered = []struct{ setting, family string }{
	{"/proc/sys/net/bridge/bridge-nf-call-iptables", "ip"},
	{"/proc/sys/net/bridge/bridge-nf-call-ip6tables", "ip6"},
}

// passage is one of our rules, as nft shows it.
var passage = regexp.MustCompile(`iifname "(vfbr[0-9]{1,2})" oifname "(vfbr[0-9]{1,2})" (?:counter (?:packets \d+ bytes \d+ )?)?accept # handle (\d+)`)

// Pass lets through what stays inside these bridges. It puts back what something else
// removed, and forgets the bridges that are gone.
func (f *Firewall) Pass(ctx context.Context, bridges []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(bridges) == 0 && f.cleaned {
		return nil // most nodes have none
	}
	first := !f.cleaned // a bridge may have gone while VirtualFleet did not run
	f.cleaned = len(bridges) == 0
	var failures []error
	for _, c := range filtered {
		if !f.Filters(c.setting) {
			continue
		}
		chain := c.family + " filter FORWARD"
		text, err := f.Run(ctx, "", append([]string{"--handle", "list", "chain"}, strings.Fields(chain)...)...)
		if errors.Is(err, ErrMissing) {
			if first && len(bridges) == 0 {
				return nil
			}
			return err
		}
		if err != nil {
			continue // nobody has this chain: nothing is refused
		}
		var script strings.Builder
		var there []string
		for _, m := range passage.FindAllStringSubmatch(text, -1) {
			if m[1] != m[2] {
				continue // someone else's
			}
			if slices.Contains(bridges, m[1]) && !slices.Contains(there, m[1]) {
				there = append(there, m[1])
				continue
			}
			script.WriteString("delete rule " + chain + " handle " + m[3] + "\n")
		}
		for _, b := range bridges {
			if !slices.Contains(there, b) {
				script.WriteString("insert rule " + chain + ` iifname "` + b + `" oifname "` + b + `" counter accept` + "\n")
			}
		}
		if script.Len() > 0 {
			_, err := f.Run(ctx, script.String(), "--file", "-")
			failures = append(failures, err)
		}
	}
	if err := errors.Join(failures...); err != nil {
		return instance.Errorf(instance.CodeInvalid, "the bridge may not let its VMs through: %s", err)
	}
	return nil
}

// maxNaming is how many rules are shown. The first ones are enough to find the others.
const maxNaming = 5

// quoted is the name of an interface, as nft shows it. "en*" stands for all those that
// begin so.
var quoted = regexp.MustCompile(`"([^"\s]+)"`)

// Naming gives rules of the node, of any program, that name an interface. more is how
// many it leaves out.
func (f *Firewall) Naming(ctx context.Context, link string) (rules []string, more int, err error) {
	if f.Legacy != nil && f.Legacy() {
		return nil, 0, instance.Errorf(instance.CodeInvalid, "the node has rules of iptables-legacy, which nft does not show")
	}
	text, err := f.Run(ctx, "", "--stateless", "list", "ruleset")
	if err != nil {
		return nil, 0, err
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		// Ours only let a bridge talk to itself: nothing is protected by them.
		if m := passage.FindStringSubmatch(line + " # handle 0"); m != nil && m[1] == m[2] {
			continue
		}
		if !slices.ContainsFunc(quoted.FindAllStringSubmatch(line, -1), func(m []string) bool {
			start, all := strings.CutSuffix(m[1], "*")
			return m[1] == link || all && strings.HasPrefix(link, start)
		}) {
			continue
		}
		if len(rules) < maxNaming {
			rules = append(rules, line)
		} else {
			more++
		}
	}
	return rules, more, nil
}

func legacy() bool {
	for _, name := range []string{"/proc/net/ip_tables_names", "/proc/net/ip6_tables_names"} {
		data, err := os.ReadFile(name) //nolint:gosec // one of ours
		if err == nil && strings.TrimSpace(string(data)) != "" {
			return true
		}
	}
	return false
}

func filters(setting string) bool {
	data, err := os.ReadFile(setting) //nolint:gosec // one of ours
	return err == nil && strings.TrimSpace(string(data)) == "1"
}
