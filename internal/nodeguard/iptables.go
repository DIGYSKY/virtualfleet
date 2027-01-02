package nodeguard

import (
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// words splits a line of iptables-save, where a text with spaces is quoted.
func words(line string) []string {
	var out []string
	var word strings.Builder
	quoted, some := false, false
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && quoted && i+1 < len(line):
			i++
			word.WriteByte(line[i])
		case c == '"':
			quoted, some = !quoted, true
		case c == ' ' && !quoted:
			if some || word.Len() > 0 {
				out = append(out, word.String())
			}
			word.Reset()
			some = false
		default:
			word.WriteByte(c)
		}
	}
	if some || word.Len() > 0 {
		out = append(out, word.String())
	}
	return out
}

// readTables reads what iptables-save, or ip6tables-save, prints.
func readTables(text string, v6 bool) rules {
	var out rules
	var t *table
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "*"):
			t = &table{name: line[1:], v4: !v6, v6: v6, chains: map[string]*chain{}}
			out = append(out, t)
		case t == nil || line == "" || line[0] == '#' || line == "COMMIT":
		case line[0] == ':':
			fields := strings.Fields(line[1:])
			if len(fields) < 2 {
				continue
			}
			c := t.chain(fields[0])
			if h := hook(strings.ToLower(fields[0])); fields[1] != "-" && (h == prerouting || h == input || h == forward) {
				c.hook, c.turns, c.refuse = h, t.name == "nat", fields[1] == "DROP"
			}
		case strings.HasPrefix(line, "-A "):
			w := words(line)
			t.chain(w[1]).steps = append(t.chain(w[1]).steps, t.readRule(w[2:], v6))
		}
	}
	return out
}

type condition func(p packet) answer

func always(a answer) condition { return func(packet) answer { return a } }

// prefix reads an address or a range.
func prefix(text string) (netip.Prefix, bool) {
	if a, err := netip.ParseAddr(text); err == nil {
		return netip.PrefixFrom(a, a.BitLen()), true
	}
	p, err := netip.ParsePrefix(text)
	return p, err == nil
}

func portIn(list, between string) condition {
	type span struct{ from, to uint16 }
	var spans []span
	for part := range strings.SplitSeq(list, ",") {
		from, to, isRange := strings.Cut(part, between)
		if !isRange {
			to = from
		}
		a, err1 := strconv.ParseUint(from, 10, 16)
		b, err2 := strconv.ParseUint(to, 10, 16)
		if err1 != nil || err2 != nil {
			return always(maybe)
		}
		spans = append(spans, span{uint16(a), uint16(b)})
	}
	return func(p packet) answer {
		return sure(slices.ContainsFunc(spans, func(s span) bool { return s.from <= p.port && p.port <= s.to }))
	}
}

// begins says whether a connection that begins is in one of these states.
func begins(states []string) condition {
	return func(p packet) answer {
		out := no
		for _, s := range states {
			switch strings.ToLower(s) {
			case "new", "untracked":
				return yes
			case "dnat":
				out = out.or(sure(p.turned))
			case "established", "related", "invalid", "snat":
			default:
				out = out.or(maybe)
			}
		}
		return out
	}
}

// protocol says whether a packet has one of iptables or nft, by name or by number.
func protocol(name string) condition {
	switch name {
	case "all", "0":
		return always(yes)
	case "6":
		name = "tcp"
	case "17":
		name = "udp"
	}
	return func(p packet) answer { return sure(p.protocol == name) }
}

// readRule reads what follows the name of the chain.
func (t *table) readRule(w []string, v6 bool) step {
	var all []condition
	var s step
	note := turned{v6: v6}
	inverted := false
	add := func(c condition) {
		if inverted {
			straight := c
			c = func(p packet) answer { return straight(p).not() }
		}
		all = append(all, c)
	}
	for i := 0; i < len(w); {
		if w[i] == "!" {
			inverted = true
			i++
			continue
		}
		option := w[i]
		i++
		var values []string
		if option == "--comment" || option == "--log-prefix" { // any text
			i++
			continue
		}
		for i < len(w) && w[i] != "!" && !strings.HasPrefix(w[i], "-") {
			values = append(values, w[i])
			i++
		}
		value := strings.Join(values, " ")
		switch option {
		case "-p", "--protocol":
			note.protocol = value
			add(protocol(value))
		case "-s", "--source":
			if r, ok := prefix(value); ok {
				add(func(p packet) answer { return p.comesFrom(r) })
			} else {
				add(always(maybe))
			}
		case "-d", "--destination":
			if r, ok := prefix(value); ok {
				if r.IsSingleIP() && !inverted {
					note.on = r.Addr()
				}
				add(func(p packet) answer { return p.goesTo(r) })
			} else {
				add(always(maybe))
			}
		case "-i", "--in-interface":
			add(func(p packet) answer { return matches(value, p.in, "+") })
		case "-o", "--out-interface":
			add(func(p packet) answer { return matches(value, p.out, "+") })
		case "--dport", "--dports", "--destination-port", "--destination-ports":
			if n, err := strconv.ParseUint(value, 10, 16); err == nil && !inverted {
				note.port = uint16(n)
			}
			add(portIn(value, ":"))
		case "--ctstate", "--state":
			add(begins(strings.Split(value, ",")))
		case "--dst-type":
			// What a rule sent elsewhere goes to an instance.
			add(func(p packet) answer {
				return sure(value == "LOCAL" && p.out == "" || value == "UNICAST" && p.out != "")
			})
		case "--src-type":
			add(always(sure(value == "UNICAST")))
		case "--update", "--rcheck", "--connlimit-above", "--hashlimit-above", "--rt-type", "--validmark", "--invert", "--loose":
			// Only for who comes too often, from where they should not, or in odd packets.
			all = append(all, always(no))
		case "--match-set":
			if strings.HasSuffix(value, "src") {
				add(always(some))
			} else {
				add(always(maybe))
			}
		case "--mark":
			mark, _, _ := strings.Cut(value, "/")
			add(always(sure(strings.Trim(mark, "0x") == ""))) // nothing marked it yet
		case "-j", "--jump", "-g", "--goto":
			s.then, s.to = t.verdict(value, option == "-g" || option == "--goto")
			if value == "DNAT" || value == "REDIRECT" {
				s.turn = target(w[i:])
			}
			i = len(w) // the rest is about the target
		case "-m", "--match", "--set", "--name", "--mask", "--rsource", "--rdest", "--seconds", "--hitcount", "--rttl", "--reap",
			"--limit", "--limit-burst", "--connlimit-upto", "--connlimit-mask", "--connlimit-saddr", "--connlimit-daddr",
			"--hashlimit-upto", "--hashlimit-burst", "--hashlimit-mode", "--hashlimit-name", "--hashlimit-srcmask", "--hashlimit-htable-expire",
			"--icmp-type", "--icmpv6-type", "--syn":
			// Nothing that refuses a first visit.
		case "--tcp-flags":
			add(always(sure(strings.HasSuffix(value, " SYN"))))
		default:
			add(always(maybe))
		}
		inverted = false
	}
	s.when = func(p packet) answer {
		out := yes
		for _, c := range all {
			if out = out.and(c(p)); out == no {
				break
			}
		}
		return out
	}
	if s.turn != nil && note.port != 0 {
		t.turned = append(t.turned, note)
	}
	return s
}

// verdict reads the target of a rule.
func (t *table) verdict(name string, leaves bool) (action, string) {
	switch name {
	case "ACCEPT", "QUEUE", "NFQUEUE", "DNAT", "REDIRECT":
		return accept, ""
	case "DROP", "REJECT", "TARPIT":
		return drop, ""
	case "RETURN":
		return back, ""
	}
	if _, ok := t.chains[name]; !ok {
		return pass, "" // LOG, MARK and others: the packet goes on
	}
	if leaves {
		return leap, name
	}
	return jump, name
}

// target reads where DNAT and REDIRECT send.
func target(w []string) *netip.AddrPort {
	out := netip.AddrPort{}
	for i := 0; i+1 < len(w); i++ {
		switch w[i] {
		case "--to-destination":
			first, _, _ := strings.Cut(w[i+1], "-")
			if full, err := netip.ParseAddrPort(first); err == nil {
				out = full
			} else if a, err := netip.ParseAddr(strings.Trim(first, "[]")); err == nil {
				out = netip.AddrPortFrom(a, 0)
			}
		case "--to-ports":
			first, _, _ := strings.Cut(w[i+1], "-")
			if n, err := strconv.ParseUint(first, 10, 16); err == nil {
				out = netip.AddrPortFrom(netip.Addr{}, uint16(n))
			}
		}
	}
	return &out
}
