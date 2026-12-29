package firewall_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/firewall"
)

const forward = `table ip filter {
	chain FORWARD { # handle 6
		type filter hook forward priority filter; policy drop;
		iifname "vfbr0" oifname "vfbr0" counter packets 3 bytes 252 accept # handle 21
		iifname "vfbr7" oifname "vfbr7" counter packets 0 bytes 0 accept # handle 22
		iifname "vfbr0" oifname "eth0" counter packets 0 bytes 0 accept # handle 23
		counter packets 0 bytes 0 jump DOCKER-USER # handle 16
	}
}
`

func TestBridgesPass(t *testing.T) {
	var scripts []string
	chain := forward
	f := &firewall.Firewall{
		Filters: func(setting string) bool {
			return strings.HasSuffix(setting, "iptables") || strings.HasSuffix(setting, "ip6tables")
		},
		Run: func(_ context.Context, script string, args ...string) (string, error) {
			switch {
			case script != "":
				scripts = append(scripts, script)
				return "", nil
			case slices.Contains(args, "ip6"):
				return "", errors.New("no such chain")
			}
			return chain, nil
		},
	}
	pass := func(want string, bridges ...string) {
		t.Helper()
		scripts = nil
		if err := f.Pass(t.Context(), bridges); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(scripts, ""); got != want {
			t.Errorf("%v: script = %q, want %q", bridges, got, want)
		}
	}
	pass("delete rule ip filter FORWARD handle 21\ndelete rule ip filter FORWARD handle 22\n") // from before a restart
	pass("")                                                                                   // then a node without bridges is left alone
	pass("delete rule ip filter FORWARD handle 22\ninsert rule ip filter FORWARD iifname \"vfbr1\" oifname \"vfbr1\" counter accept\n", "vfbr0", "vfbr1")
	chain = strings.Join(slices.DeleteFunc(strings.Split(forward, "\n"), func(l string) bool {
		return strings.Contains(l, "handle 22")
	}), "\n")
	pass("", "vfbr0")
	pass("delete rule ip filter FORWARD handle 21\n")
	f.Filters = func(string) bool { return false }
	pass("", "vfbr0")
}

func TestRulesThatNameAnInterface(t *testing.T) {
	ruleset := `table inet filter {
	chain input {
		iifname "enp1s0" tcp dport 5432 drop
		iifname { "wlan0", "enp1s0" } drop comment "a b"
		iifname "enp*" drop
		iifname "enp1s0x" drop
		iifname "vfbr0" oifname "vfbr0" counter accept
		iifname "vfbr0" drop
	}
}
`
	old := false
	f := &firewall.Firewall{Legacy: func() bool { return old }, Run: func(context.Context, string, ...string) (string, error) { return ruleset, nil }}
	for link, want := range map[string]int{"enp1s0": 3, "enp1s0x": 2, "vfbr0": 1, "eth0": 0} {
		if rules, more, err := f.Naming(t.Context(), link); err != nil || more != 0 || len(rules) != want {
			t.Errorf("%s: %q, %d more, %v", link, rules, more, err)
		}
	}
	ruleset = strings.Repeat("iif \"eth0\" drop\n", 9)
	if rules, more, err := f.Naming(t.Context(), "eth0"); err != nil || len(rules) != 5 || more != 4 {
		t.Errorf("%q, %d more, %v", rules, more, err)
	}
	old = true
	if _, _, err := f.Naming(t.Context(), "eth0"); err == nil {
		t.Error("rules that nobody can read are not told")
	}
}
