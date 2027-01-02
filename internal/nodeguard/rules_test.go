package nodeguard

import (
	"net/netip"
	"os"
	"testing"
)

func file(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The files come from a real Debian 13, with ufw 0.36.2 and Docker 26, and from a real
// Docker 29 that writes its own tables in nftables.
func ufwRules(t *testing.T) rules {
	return append(readTables(file(t, "ufw-ip.txt"), false), readTables(file(t, "ufw-ip6.txt"), true)...)
}

func nftRules(t *testing.T) rules {
	out, err := readNFT(file(t, "docker.nft.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const (
	everybody = ""
	neighbor  = "192.168.1.0/24"
	stranger  = "172.30.0.0/16"
)

type visit struct {
	from     string
	protocol string
	port     uint16
	v6       bool
}

func (v visit) judged(r rules) (Verdict, string) {
	p := packet{v6: v.v6, protocol: v.protocol, port: v.port, to: netip.MustParseAddr("203.0.113.20"), in: "eth0", public: v.from == everybody}
	if v.v6 {
		p.to = netip.MustParseAddr("2001:db8:9::20")
	}
	if !p.public {
		p.near = netip.MustParsePrefix(v.from)
	}
	verdict, to := r.judge(p, func(netip.Addr) string { return "docker0" })
	if !to.IsValid() {
		return verdict, ""
	}
	return verdict, to.String()
}

func TestRulesOfUFW(t *testing.T) {
	r := ufwRules(t)
	for v, want := range map[visit]Verdict{
		{everybody, "tcp", 22, false}:    Open, // although fail2ban refuses an address
		{everybody, "tcp", 22, true}:     Open,
		{everybody, "udp", 22, false}:    Closed,
		{everybody, "tcp", 2222, false}:  Open, // only who comes too often is refused
		{everybody, "tcp", 9000, false}:  Closed,
		{neighbor, "tcp", 9000, false}:   Open,
		{stranger, "tcp", 9000, false}:   Partly, // a router may lead its neighbors here
		{everybody, "tcp", 9100, false}:  Partly, // one address may
		{neighbor, "tcp", 9100, false}:   Closed,
		{everybody, "udp", 6005, false}:  Open,
		{everybody, "udp", 6011, false}:  Closed,
		{everybody, "tcp", 9999, false}:  Closed,
		{everybody, "tcp", 61003, false}: Closed,
		{everybody, "tcp", 61003, true}:  Closed,
		{everybody, "tcp", 5432, false}:  Closed, // published for the node only
	} {
		if got, to := v.judged(r); got != want || to != "" {
			t.Errorf("%+v = %s to %q, want %s", v, got, to, want)
		}
	}
	// What Docker publishes never meets the rules of ufw.
	if got, to := (visit{everybody, "tcp", 8080, false}).judged(r); got != Open || to != "172.18.0.2:80" {
		t.Errorf("the published port is %s to %q", got, to)
	}
	if !r.has("ufw-user-input") {
		t.Error("ufw is not recognized")
	}
}

func TestRulesOfNFT(t *testing.T) {
	r := nftRules(t)
	for v, want := range map[visit]Verdict{
		{everybody, "tcp", 22, false}:    Open,
		{everybody, "tcp", 443, true}:    Open,
		{everybody, "udp", 443, false}:   Closed,
		{everybody, "tcp", 2222, false}:  Open,
		{everybody, "tcp", 9005, false}:  Closed,
		{neighbor, "tcp", 9005, false}:   Open,
		{everybody, "udp", 9100, false}:  Partly,
		{everybody, "tcp", 9100, true}:   Closed,
		{everybody, "udp", 53, true}:     Partly,
		{everybody, "udp", 53, false}:    Closed,
		{everybody, "tcp", 8443, true}:   Open,
		{everybody, "tcp", 8443, false}:  Closed,
		{everybody, "tcp", 61003, false}: Closed,
		{everybody, "tcp", 5432, false}:  Closed,
	} {
		if got, to := v.judged(r); got != want || to != "" {
			t.Errorf("%+v = %s to %q, want %s", v, got, to, want)
		}
	}
	for v6, want := range map[bool]string{false: "172.18.0.2:80", true: "[fd00:77::2]:80"} {
		if got, to := (visit{everybody, "tcp", 8080, v6}).judged(r); got != Open || to != want {
			t.Errorf("the published port is %s to %q, want %q", got, to, want)
		}
	}
}

// The firewall of VirtualFleet closes what a container publishes by the port that the
// packet came for, once the node sends it on.
func TestPublishedPortByItsFirstNumber(t *testing.T) {
	const ruleset = `{"nftables":[{"table":{"family":"inet","name":"x"}},
{"chain":{"family":"inet","table":"x","name":"turn","hook":"prerouting","type":"nat","policy":"accept"}},
{"rule":{"family":"inet","table":"x","chain":"turn","expr":[{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":8080}},{"dnat":{"family":"ip","addr":"172.18.0.2","port":80}}]}},
{"rule":{"family":"inet","table":"x","chain":"turn","expr":[{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":8081}},{"dnat":{"family":"ip","addr":"172.18.0.3","port":80}}]}},
{"chain":{"family":"inet","table":"x","name":"on","hook":"forward","type":"filter","policy":"accept"}},
{"rule":{"family":"inet","table":"x","chain":"on","expr":[{"match":{"op":"==","left":{"ct":{"key":"proto-dst","dir":"original"}},"right":8080}},{"drop":null}]}}]}`
	r, err := readNFT(ruleset, nil)
	if err != nil {
		t.Fatal(err)
	}
	for port, want := range map[uint16]Verdict{8080: Closed, 8081: Open} {
		if got, to := (visit{everybody, "tcp", port, false}).judged(r); got != want || to == "" {
			t.Errorf("%d = %s to %q, want %s", port, got, to, want)
		}
	}
}

func TestRulesThatNobodyKnows(t *testing.T) {
	for text, want := range map[string]Verdict{
		":INPUT ACCEPT [0:0]\n-A INPUT -m string --string x --algo bm -j DROP":                                       Partly,
		":INPUT DROP [0:0]\n-A INPUT -m sorcery --spell 3 -j ACCEPT":                                                 Partly,
		":INPUT DROP [0:0]\n-A INPUT -m comment --comment \"-j DROP, or not\" -j ACCEPT":                             Open,
		":INPUT ACCEPT [0:0]\n-A INPUT -m set --match-set crowdsec src -j DROP":                                      Open,
		":INPUT ACCEPT [0:0]\n-A INPUT -m set ! --match-set friends src -j DROP":                                     Partly,
		":INPUT ACCEPT [0:0]\n-A INPUT ! -s 203.0.113.0/24 -j DROP":                                                  Partly,
		":INPUT ACCEPT [0:0]\n-A INPUT ! -s 10.0.0.0/8 -j DROP":                                                      Closed,
		":INPUT ACCEPT [0:0]\n-A INPUT -i eth+ -p tcp -m multiport --dports 1:1000,5432 -j REJECT":                   Closed,
		":INPUT ACCEPT [0:0]\n-A INPUT -i eth1 -j DROP\n-A INPUT -p 17 -j DROP\n-A INPUT -m mark --mark 0x4 -j DROP": Open,
		":INPUT ACCEPT [0:0]\n:A - [0:0]\n-A INPUT -j A\n-A A -j A\n-A A -j DROP":                                    Partly, // the kernel refuses loops
		":INPUT DROP [0:0]\n:A - [0:0]\n-A INPUT -g A\n-A INPUT -j ACCEPT\n-A A -p udp -j ACCEPT":                    Closed,
	} {
		if got, _ := (visit{everybody, "tcp", 5432, false}).judged(readTables("*filter\n"+text+"\nCOMMIT\n", false)); got != want {
			t.Errorf("%s\n= %s, want %s", text, got, want)
		}
	}
	for _, text := range []string{"", "{}", `{"nftables":[{"rule":{"family":"inet","table":"x","chain":"y","expr":[{"match":3}]}}]}`, `{"nftables":[{"table":{"family":"inet","name":"x"}},{"chain":{"family":"inet","table":"x","name":"i","hook":"input","type":"filter","policy":"accept"}},{"rule":{"family":"inet","table":"x","chain":"i","expr":[{"match":{"op":"==","left":"odd","right":{"set":[[1]]}}},{"vmap":{"data":{"set":[1,[2]]}}},{"drop":null}]}}]}`} {
		r, err := readNFT(text, nil)
		if (err != nil) != (text == "") {
			t.Errorf("%q: %v", text, err)
		}
		if got, _ := (visit{everybody, "tcp", 22, false}).judged(r); got == Closed {
			t.Errorf("%q closes", text)
		}
	}
}
