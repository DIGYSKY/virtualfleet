package nodewall

import (
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func config(driver string, rules ...Rule) Config {
	return Config{Driver: driver, Enabled: true, Logging: "low", Defaults: Defaults{In: Deny, Out: Allow, Forward: Deny, Published: Allow}, Rules: rules}
}

func TestTidy(t *testing.T) {
	good, err := config("nftables", Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "443,80,80", From: "192.168.1.7/24", To: "0.0.0.0/0", Comment: " web "}).Tidy()
	if err != nil {
		t.Fatal(err)
	}
	if r := good.Rules[0]; r.Ports != "80,443" || r.From != "192.168.1.0/24" || r.To != "" || r.Family != IPv4 || r.Comment != "web" {
		t.Errorf("%+v", r)
	}
	for name, r := range map[string]Rule{
		"action":            {Action: "drop", Direction: In},
		"direction":         {Action: Allow, Direction: "inside"},
		"port":              {Action: Allow, Direction: In, Protocol: "tcp", Ports: "70000"},
		"range":             {Action: Allow, Direction: In, Protocol: "tcp", Ports: "90:80"},
		"ports of nothing":  {Action: Allow, Direction: In, Ports: "80,443"},
		"ports of icmp":     {Action: Allow, Direction: In, Protocol: "icmp", Ports: "80"},
		"protocol":          {Action: Allow, Direction: In, Protocol: "sctp"},
		"address":           {Action: Allow, Direction: In, From: "example.org"},
		"two families":      {Action: Allow, Direction: In, From: "10.0.0.1", To: "fd00::1"},
		"wrong family":      {Action: Allow, Direction: In, From: "10.0.0.1", Family: IPv6},
		"interface":         {Action: Allow, Direction: In, Enter: `eth0" accept`},
		"leaving":           {Action: Allow, Direction: In, Leave: "eth0"},
		"entering":          {Action: Allow, Direction: Out, Enter: "eth0"},
		"comment":           {Action: Allow, Direction: In, Comment: "a\nb"},
		"quote":             {Action: Allow, Direction: In, Comment: `"`},
		"log":               {Action: Allow, Direction: In, Log: "some"},
		"log of ufw":        {Action: Allow, Direction: In, Log: LogAll},
		"application":       {Action: Allow, Direction: In, Protocol: "tcp", Ports: "22", App: "OpenSSH"},
		"rule of ufw":       {Foreign: "allow vrrp any 0.0.0.0/0 any 0.0.0.0/0 in"},
		"too many ports":    {Action: Allow, Direction: In, Protocol: "tcp", Ports: "1,2,3,4,5,6,7,8,9,10,11,12,13,14:15,16"},
		"zone":              {Action: Allow, Direction: In, From: "fe80::1%eth0"},
		"IPv4 inside IPv6":  {Action: Allow, Direction: In, From: "::ffff:10.0.0.1"},
		"port and protocol": {Action: Allow, Direction: In, Protocol: "tcp", Ports: "22/tcp"},
	} {
		if out, err := config("nftables", r).Tidy(); err == nil {
			t.Errorf("%s: accepted as %+v", name, out.Rules[0])
		}
	}
	twice := Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "22"}
	other := twice
	other.Comment = "again"
	if _, err := config("ufw", twice, other).Tidy(); err == nil {
		t.Error("the same rule twice")
	}
	c := config("ufw")
	c.Redirects = []Redirect{{Protocol: "tcp", Port: 80, To: "8080"}}
	if _, err := c.Tidy(); err == nil {
		t.Error("UFW redirects")
	}
	for _, r := range []Redirect{
		{Protocol: "tcp", Port: 80, To: "80"},
		{Protocol: "icmp", Port: 80, To: "81"},
		{Protocol: "tcp", Port: 0, To: "81"},
		{Protocol: "tcp", Port: 80, To: "127.0.0.1:81"},
		{Protocol: "tcp", Port: 80, To: "10.0.0.1"},
		{Protocol: "tcp", Port: 80, To: "10.0.0.1:0"},
		{Protocol: "tcp", Port: 80, To: "10.0.0.1:81", From: "fd00::/8"},
	} {
		c := config("nftables")
		c.Redirects = []Redirect{r}
		if _, err := c.Tidy(); err == nil {
			t.Errorf("accepted: %+v", r)
		}
	}
	for _, change := range []func(*Config){
		func(c *Config) { c.Driver = "pf" }, func(c *Config) { c.Logging = "full" }, func(c *Config) { c.Defaults.In = Limit }, func(c *Config) { c.Defaults.Published = Reject },
	} {
		c := config("nftables")
		change(&c)
		if _, err := c.Tidy(); err == nil {
			t.Errorf("accepted: %+v", c)
		}
	}
}

func TestTuples(t *testing.T) {
	for _, line := range []string{
		"allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in",
		"allow any 9100 0.0.0.0/0 any 203.0.113.7 in",
		"limit_log tcp 2222 0.0.0.0/0 any 0.0.0.0/0 in_eth0 comment=53534820c3a920253232",
		"reject_log-all tcp 80,443,8000:8010 10.0.0.0/8 any 0.0.0.0/0 out",
		"route:deny tcp 80 10.1.0.0/16 any 1.2.3.4 in_eth0!out_docker0",
		"route:allow any any 0.0.0.0/0 any 0.0.0.0/0 out_docker0",
		"allow esp any 0.0.0.0/0 any 1.1.1.1 in",
		"allow tcp 80,443 0.0.0.0/0 any 0.0.0.0/0 WWW%20Full - in",
	} {
		r, err := readTuple(line, false)
		if err != nil {
			t.Error(err)
			continue
		}
		if again := tuple(r, false); again != line {
			t.Errorf("%s became %s", line, again)
		}
	}
	for _, line := range []string{
		"allow vrrp any 0.0.0.0/0 any 0.0.0.0/0 in extra words that are many", "allow_maybe tcp 22 0.0.0.0/0 any 0.0.0.0/0 in", "allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 - SSH in", "allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 sideways",
	} {
		if r, err := readTuple(line, false); err == nil {
			t.Errorf("%s: %+v", line, r)
		}
	}
}

// write puts a file in a node.
func write(t *testing.T, root, path, text string) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadUFW(t *testing.T) {
	root := t.TempDir()
	write(t, root, ufwConf, "# ufw\nENABLED=yes\nLOGLEVEL=medium\n")
	write(t, root, ufwDefaults, "IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\nDEFAULT_OUTPUT_POLICY=\"REJECT\"\nDEFAULT_FORWARD_POLICY=\"ACCEPT\"\n")
	write(t, root, ufwRules, `*filter
### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in
-A ufw-user-input -p tcp --dport 22 -j ACCEPT
### tuple ### deny any any 0.0.0.0/0 any 9.9.9.9 in
### tuple ### allow vrrp any 0.0.0.0/0 any 0.0.0.0/0 in
### tuple ### allow tcp 443 0.0.0.0/0 any 0.0.0.0/0 in
`)
	write(t, root, ufwRules6, `### tuple ### allow tcp 22 ::/0 any ::/0 in
### tuple ### allow udp 53 ::/0 any fd00::/8 in
### tuple ### allow tcp 443 ::/0 any ::/0 in
`)
	n := Node{Root: root}
	c, err := (ufw{}).read(n)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Enabled || c.Logging != "medium" || c.Defaults != (Defaults{In: Deny, Out: Reject, Forward: Allow, Published: Allow}) {
		t.Errorf("%+v", c)
	}
	want := []string{
		"allow in port 22 proto tcp", "deny in from 9.9.9.9 only ipv4", "allow in proto vrrp only ipv4", "allow in from fd00::/8 port 53 proto udp only ipv6", "allow in port 443 proto tcp",
	}
	var got []string
	for _, r := range c.Rules {
		got = append(got, r.String())
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}

	write(t, root, ufwDefaults, "IPV6=no\n")
	if c, err = (ufw{}).read(n); err != nil || len(c.Rules) != 4 || c.Rules[0].Family != Both {
		t.Errorf("without IPv6: %v %+v", err, c.Rules)
	}
}

func TestTranslate(t *testing.T) {
	c := config("ufw",
		Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "22", App: "OpenSSH", Log: LogAll}, Rule{Action: Allow, Direction: In, Protocol: "ipv6", Family: IPv4},
		Rule{Foreign: "allow vrrp any 0.0.0.0/0 any 0.0.0.0/0 in"}, Rule{Action: Deny, Direction: In, From: "9.9.9.9", Disabled: true})
	c.Logging = "full"
	out, lost, err := c.Translate("nftables")
	if err != nil || len(lost) != 2 || len(out.Rules) != 2 || out.Rules[0].App != "" || out.Rules[0].Log != LogNew || !out.Rules[1].Disabled || out.Logging != "low" {
		t.Errorf("%v %q %+v", err, lost, out)
	}
	if _, err := out.Tidy(); err != nil {
		t.Error(err)
	}
	if _, _, err := c.Translate("pf"); err == nil {
		t.Error("an unknown program")
	}
}

func TestDecide(t *testing.T) {
	c := config("nftables",
		Rule{Action: Deny, Direction: In, From: "9.9.9.9"},
		Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "22"},
		Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "8080", From: "10.0.0.0/8"},
		Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "443", Enter: "eth1"},
		Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "25", Disabled: true},
	)
	c, err := c.Tidy()
	if err != nil {
		t.Fatal(err)
	}
	at := netip.MustParseAddr
	for name, one := range map[string]struct {
		p    Packet
		want Verdict
	}{
		"ssh, nearly everybody":   {Packet{Direction: In, Protocol: "tcp", Port: 22}, Verdict{true, true}},
		"ssh in IPv6":             {Packet{Direction: In, Protocol: "tcp", Port: 22, V6: true}, Verdict{true, false}},
		"ssh, who is refused":     {Packet{Direction: In, Protocol: "tcp", Port: 22, From: at("9.9.9.9")}, Verdict{false, false}},
		"ssh, someone else":       {Packet{Direction: In, Protocol: "tcp", Port: 22, From: at("8.8.8.8")}, Verdict{true, false}},
		"no rule":                 {Packet{Direction: In, Protocol: "tcp", Port: 7443}, Verdict{false, false}},
		"a rule that is off":      {Packet{Direction: In, Protocol: "tcp", Port: 25}, Verdict{false, false}},
		"another protocol":        {Packet{Direction: In, Protocol: "udp", Port: 22}, Verdict{false, false}},
		"by one interface":        {Packet{Direction: In, Protocol: "tcp", Port: 443, V6: true}, Verdict{true, true}},
		"out":                     {Packet{Direction: Out, Protocol: "tcp", Port: 443}, Verdict{true, false}},
		"published, named":        {Packet{Direction: In, Protocol: "tcp", Port: 8080, From: at("8.8.8.8"), Published: true}, Verdict{false, false}},
		"published, in the rule":  {Packet{Direction: In, Protocol: "tcp", Port: 8080, From: at("10.1.2.3"), Published: true}, Verdict{true, false}},
		"published, not named":    {Packet{Direction: In, Protocol: "tcp", Port: 9000, From: at("8.8.8.8"), Published: true}, Verdict{true, false}},
		"published, IPv6 is free": {Packet{Direction: In, Protocol: "tcp", Port: 8080, V6: true, Published: true}, Verdict{true, false}},
	} {
		if got := c.Decide(one.p); got != one.want {
			t.Errorf("%s: %+v, want %+v", name, got, one.want)
		}
	}
	c.Enabled = false
	if !c.Decide(Packet{Direction: In, Protocol: "tcp", Port: 7443}).Passes {
		t.Error("it is off")
	}
}

func TestRender(t *testing.T) {
	c := config("nftables", Rule{Action: Allow, Direction: In, Protocol: "tcp", Ports: "80,8000:8010", From: "10.0.0.0/8", Family: IPv4}, Rule{Action: Limit, Direction: In, Protocol: "tcp", Ports: "22"})
	text := render(c)
	if strings.Contains(text, "flush") {
		t.Error("the rules of the others would go")
	}
	for _, want := range []string{
		"meta nfproto ipv4 ip saddr 10.0.0.0/8 meta l4proto tcp th dport { 80, 8000-8010 } accept", "ct original proto-dst { 80, 8000-8010 } accept", "set limit1_ipv4", "set limit1_ipv6",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	c.Driver = "ufw"
	if text := render(c); strings.Contains(text, "hook input") || !strings.Contains(text, "chain published") {
		t.Errorf("with UFW:\n%s", text)
	}
	c.Enabled = false
	if render(c) != "" {
		t.Error("it is off")
	}
}

func TestReadOthers(t *testing.T) {
	got := readOthers(`table ip filter {
	set x {
		type ipv4_addr
	}

	chain INPUT {
		type filter hook input priority filter; policy drop;
		tcp dport 22 accept
		counter jump ufw-before-input
	}

	chain DOCKER {
		iifname != "docker0" oifname "docker0" drop
	}

	chain f2b-sshd {
		ip saddr 1.2.3.4 reject
	}
}
table inet virtualfleet_node {
	chain input {
		type filter hook input priority filter - 5; policy accept;
		accept
	}
}
table bridge virtualfleet {
	chain forward {
		ct state established accept
	}
}
`)
	want := []Others{
		{Table: "ip filter", Lines: []string{"INPUT: tcp dport 22 accept"}},
		{Owner: "docker", Table: "ip filter", Lines: []string{`DOCKER: iifname != "docker0" oifname "docker0" drop`}},
		{Owner: "fail2ban", Table: "ip filter", Lines: []string{"f2b-sshd: ip saddr 1.2.3.4 reject"}},
		{Owner: "virtualfleet", Table: "bridge virtualfleet", Lines: []string{"forward: ct state established accept"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadOthersWithoutAName(t *testing.T) {
	got := readOthers(`table ip nat {
	chain POSTROUTING {
		type nat hook postrouting priority srcnat; policy accept;
		ip saddr 10.84.0.2 ip daddr 10.84.0.2 tcp dport 80 counter masquerade
		ip saddr 10.9.0.2 ip daddr 10.9.0.3 counter masquerade
	}
}
table ip filter {
	chain INPUT {
		type filter hook input priority filter; policy drop;
	}

	chain FORWARD {
		type filter hook forward priority filter; policy drop;
		counter jump DOCKER-USER
	}
}
table ip6 filter {
	chain FORWARD {
		type filter hook forward priority filter; policy drop;
		counter jump DOCKER-USER
		counter jump ufw6-before-forward
	}
}
`)
	want := []Others{
		{Owner: "docker", Table: "ip nat", Lines: []string{"POSTROUTING: ip saddr 10.84.0.2 ip daddr 10.84.0.2 tcp dport 80 counter masquerade"}},
		{Table: "ip nat", Lines: []string{"POSTROUTING: ip saddr 10.9.0.2 ip daddr 10.9.0.3 counter masquerade"}},
		{Table: "ip filter", Lines: []string{"INPUT: policy drop"}},
		{Owner: "docker", Table: "ip filter", Lines: []string{"FORWARD: policy drop", "FORWARD: counter jump DOCKER-USER"}},
		{Owner: "docker", Table: "ip6 filter", Lines: []string{"FORWARD: counter jump DOCKER-USER"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadRefusal(t *testing.T) {
	r, ok := readRefusal("[UFW BLOCK] IN=eth0 OUT= MAC=52:54 SRC=203.0.113.9 DST=10.0.0.1 LEN=60 TTL=51 PROTO=TCP SPT=40000 DPT=3306 WINDOW=1024 SYN [SRC=1.1.1.1 DPT=1]")
	if want := (Refusal{Enter: "eth0", From: "203.0.113.9", To: "10.0.0.1", Protocol: "tcp", Port: 3306}); !ok || r != want {
		t.Errorf("%+v", r)
	}
	if r, ok := readRefusal("[VF ALLOW] IN=eth0 OUT=lan0 SRC=fd00::1 DST=fd00::2 PROTO=ICMPv6"); !ok || !r.Passed || r.Leave != "lan0" {
		t.Errorf("%+v", r)
	}
	if _, ok := readRefusal("usb 1-1: new device"); ok {
		t.Error("anything passes")
	}
}
