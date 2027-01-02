package nodeguard

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

type object = map[string]any

// nftSets are the sets and the maps of a table, by name.
type nftSets map[string][]any

// readNFT reads what "nft --json list ruleset" prints. except names the tables of
// iptables that were read in another way, such as "ip filter".
func readNFT(text string, except []string) (rules, error) {
	var in struct {
		Items []struct {
			Table *struct{ Family, Name string }
			Chain *struct{ Family, Table, Name, Hook, Type, Policy string }
			Rule  *struct {
				Family, Table, Chain string
				Expr                 []object
			}
			Set, Map *struct {
				Family, Table, Name string
				Elem                []any
			}
		} `json:"nftables"`
	}
	d := json.NewDecoder(bytes.NewReader([]byte(text)))
	d.UseNumber()
	if err := d.Decode(&in); err != nil {
		return nil, fmt.Errorf("read the rules of nftables: %w", err)
	}
	var out rules
	tables := map[string]*table{}
	sets := map[string]nftSets{}
	for _, item := range in.Items {
		t := item.Table
		if t == nil {
			continue
		}
		key := t.Family + " " + t.Name
		if slices.Contains(except, key) || t.Family != "inet" && t.Family != "ip" && t.Family != "ip6" {
			continue
		}
		tables[key] = &table{name: key, v4: t.Family != "ip6", v6: t.Family != "ip", chains: map[string]*chain{}}
		sets[key] = nftSets{}
		out = append(out, tables[key])
	}
	for _, item := range in.Items {
		if s := item.Set; s != nil && sets[s.Family+" "+s.Table] != nil {
			sets[s.Family+" "+s.Table]["@"+s.Name] = s.Elem
		}
		if s := item.Map; s != nil && sets[s.Family+" "+s.Table] != nil {
			sets[s.Family+" "+s.Table]["@"+s.Name] = s.Elem
		}
		if c := item.Chain; c != nil && tables[c.Family+" "+c.Table] != nil {
			made := tables[c.Family+" "+c.Table].chain(c.Name)
			if h := hook(c.Hook); h == prerouting || h == input || h == forward {
				made.hook, made.turns, made.refuse = h, c.Type == "nat", c.Policy == "drop"
			}
		}
	}
	for _, item := range in.Items {
		if r := item.Rule; r != nil && tables[r.Family+" "+r.Table] != nil {
			t := tables[r.Family+" "+r.Table]
			c := t.chain(r.Chain)
			c.steps = append(c.steps, t.readExpressions(r.Expr, sets[r.Family+" "+r.Table])...)
		}
	}
	return out, nil
}

// readExpressions makes the steps of a rule. A map of verdicts makes several.
func (t *table) readExpressions(list []object, sets nftSets) []step {
	var all []condition
	var out []step
	note := turned{v6: !t.v4}
	holds := func(also ...condition) condition {
		whole := slices.Concat(all, also)
		return func(p packet) answer {
			a := yes
			for _, c := range whole {
				if a = a.and(c(p)); a == no {
					break
				}
			}
			return a
		}
	}
	for _, e := range list {
		for kind, value := range e {
			inside, _ := value.(object)
			switch kind {
			case "match":
				left, right := inside["left"], inside["right"]
				op, _ := inside["op"].(string)
				c := compare(left, right, op, sets)
				if op == "!=" {
					straight := c
					c = func(p packet) answer { return straight(p).not() }
				}
				if op == "==" {
					note.read(left, right)
				}
				all = append(all, carried(left), c)
			case "vmap":
				for _, pair := range elements(inside["data"], sets) {
					two, ok := pair.([]any)
					if !ok || len(two) != 2 {
						continue
					}
					end, _ := two[1].(object)
					for name, about := range end {
						if s, ok := finish(name, about); ok {
							s.when = holds(carried(inside["key"]), compare(inside["key"], two[0], "==", sets))
							out = append(out, s)
						}
					}
				}
			case "limit":
				if over, _ := inside["inv"].(bool); over {
					all = append(all, always(no)) // only for who comes too often
				}
			case "ct count":
				if over, _ := inside["inv"].(bool); over {
					all = append(all, always(no))
				}
			case "set": // it notes who comes, and may look at how often
				if about, err := json.Marshal(inside["stmt"]); err == nil && bytes.Contains(about, []byte(`"inv":true`)) {
					all = append(all, always(no))
				}
			case "xt":
				all = append(all, always(maybe)) // a part of iptables that nft cannot read
			case "dnat", "redirect":
				turn := direction(inside)
				out = append(out, step{when: holds(), then: accept, turn: &turn})
				if note.port != 0 {
					t.turned = append(t.turned, note)
				}
			default:
				if s, ok := finish(kind, value); ok {
					s.when = holds()
					out = append(out, s)
				}
			}
		}
	}
	return out
}

// read notes the port and the address that a rule is about.
func (n *turned) read(left, right any) {
	about, _ := left.(object)
	field, _ := about["payload"].(object)
	if field == nil {
		return
	}
	switch field["field"] {
	case "dport":
		if port, ok := whole(right); ok {
			n.port = uint16(port) //nolint:gosec // a port
			n.protocol, _ = field["protocol"].(string)
		}
	case "daddr":
		if text, ok := right.(string); ok {
			if r, ok := prefix(text); ok && r.IsSingleIP() {
				n.on = r.Addr()
			}
		}
	}
}

// finish reads how a rule ends. It is not ok for what lets the packet go on.
func finish(kind string, about any) (step, bool) {
	inside, _ := about.(object)
	to, _ := inside["target"].(string)
	switch kind {
	case "accept", "queue":
		return step{then: accept}, true
	case "drop", "reject":
		return step{then: drop}, true
	case "return":
		return step{then: back}, true
	case "jump":
		return step{then: jump, to: to}, true
	case "goto":
		return step{then: leap, to: to}, true
	}
	return step{}, false
}

func direction(about object) netip.AddrPort {
	var a netip.Addr
	if text, ok := about["addr"].(string); ok {
		a, _ = netip.ParseAddr(text)
	}
	port, _ := whole(about["port"])
	return netip.AddrPortFrom(a, uint16(port)) //nolint:gosec // a port
}

func whole(value any) (uint64, bool) {
	switch v := value.(type) {
	case json.Number:
		n, err := strconv.ParseUint(v.String(), 10, 16)
		return n, err == nil
	case string:
		n, err := strconv.ParseUint(v, 10, 16)
		return n, err == nil
	}
	return 0, false
}

// elements lists what a set or a map holds, with a name or not.
func elements(value any, sets nftSets) []any {
	switch v := value.(type) {
	case string:
		return sets[v]
	case object:
		list, _ := v["set"].([]any)
		return list
	}
	return nil
}

// carried says whether a packet has what a rule looks at. Without it, the rule is not
// about this packet, even when it says "not".
func carried(left any) condition {
	about, _ := left.(object)
	if field, ok := about["payload"].(object); ok {
		switch name := field["protocol"]; name {
		case "tcp", "udp":
			return func(p packet) answer { return sure(p.protocol == name) }
		case "ip", "ip6":
			return func(p packet) answer { return sure(p.v6 == (name == "ip6")) }
		case "icmp", "icmpv6", "igmp", "esp", "ah", "sctp", "dccp", "gre":
			return always(no)
		}
	}
	all := always(yes)
	for _, kind := range []string{"&", "concat"} {
		parts, _ := about[kind].([]any)
		for _, part := range parts {
			before, c := all, carried(part)
			all = func(p packet) answer { return before(p).and(c(p)) }
		}
	}
	return all
}

// compare makes a condition of what a rule looks at and of what it wants there.
func compare(left, right any, op string, sets nftSets) condition {
	if op != "==" && op != "!=" && op != "in" && op != "" {
		return always(maybe)
	}
	test := look(left)
	if about, ok := left.(object); ok {
		if parts, ok := about["concat"].([]any); ok {
			test = together(parts)
		}
	}
	return func(p packet) answer { return oneOf(p, right, sets, test) }
}

// oneOf says whether a value, or one of a set, passes a test.
func oneOf(p packet, right any, sets nftSets, test func(packet, any) answer) answer {
	if name, ok := right.(string); ok && strings.HasPrefix(name, "@") {
		if _, known := sets[name]; !known {
			return maybe
		}
		return anyOf(p, sets[name], test)
	}
	if inside, ok := right.(object); ok {
		if list, ok := inside["set"].([]any); ok {
			return anyOf(p, list, test)
		}
	}
	return test(p, right)
}

func anyOf(p packet, list []any, test func(packet, any) answer) answer {
	out := no
	for _, e := range list {
		if inside, ok := e.(object); ok {
			if one, ok := inside["elem"].(object); ok { // with a comment, or an end
				e = one["val"]
			}
		}
		if out = out.or(test(p, e)); out == yes {
			break
		}
	}
	return out
}

// together compares several things at once.
func together(parts []any) func(packet, any) answer {
	return func(p packet, right any) answer {
		inside, _ := right.(object)
		values, _ := inside["concat"].([]any)
		if len(values) != len(parts) {
			return maybe
		}
		out := yes
		for i, part := range parts {
			out = out.and(look(part)(p, values[i]))
		}
		return out
	}
}

// look gives the test of one thing of a packet.
func look(left any) func(packet, any) answer {
	unknown := func(packet, any) answer { return maybe }
	about, _ := left.(object)
	for kind, value := range about {
		inside, _ := value.(object)
		switch kind {
		case "&": // only some bits of it
			if parts, ok := value.([]any); ok && len(parts) == 2 {
				return look(parts[0])
			}
		case "payload":
			name, _ := inside["protocol"].(string)
			field, _ := inside["field"].(string)
			return payload(name, field)
		case "meta":
			key, _ := inside["key"].(string)
			return meta(key)
		case "ct":
			switch inside["key"] {
			case "state", "status":
				return func(p packet, right any) answer { return begins(texts(right))(p) }
			case "mark":
				return zero
			case "proto-dst":
				if inside["dir"] == "original" {
					return func(p packet, right any) answer {
						p.port = cmp.Or(p.asked, p.port)
						return payload("th", "dport")(p, right)
					}
				}
			}
		case "fib":
			switch inside["result"] {
			case "type":
				from := slices.Contains(texts(inside["flags"]), "saddr")
				return func(p packet, right any) answer {
					if from || p.out != "" {
						return sure(right == "unicast")
					}
					return sure(right == "local")
				}
			case "oif", "oifname": // whether the node would answer by the same way
				return func(_ packet, right any) answer { return sure(right != false && right != json.Number("0")) }
			}
		}
	}
	return unknown
}

func zero(_ packet, right any) answer { return sure(right == json.Number("0")) }

func payload(name, field string) func(packet, any) answer {
	switch field {
	case "dport":
		return func(p packet, right any) answer {
			from, to, ok := span(right)
			if !ok {
				return maybe
			}
			return sure(from <= uint64(p.port) && uint64(p.port) <= to)
		}
	case "saddr", "daddr":
		return func(p packet, right any) answer {
			return where(p, field == "saddr", right)
		}
	case "protocol", "nexthdr":
		return meta("l4proto")
	case "flags":
		if name == "tcp" { // the first packet of a connection only has this one
			return func(_ packet, right any) answer {
				return sure(slices.Equal(texts(right), []string{"syn"}))
			}
		}
	}
	return func(packet, any) answer { return maybe }
}

// where compares an address with one, a range or a part of a network.
func where(p packet, source bool, right any) answer {
	test := func(r netip.Prefix) answer {
		if source {
			return p.comesFrom(r)
		}
		return p.goesTo(r)
	}
	switch v := right.(type) {
	case string:
		if r, ok := prefix(v); ok {
			return test(r)
		}
	case object:
		if about, ok := v["prefix"].(object); ok {
			address, _ := about["addr"].(string)
			length, _ := whole(about["len"])
			if r, ok := prefix(address + "/" + strconv.FormatUint(length, 10)); ok {
				return test(r)
			}
		}
		if ends, ok := v["range"].([]any); ok && len(ends) == 2 && source && p.public {
			return some
		}
	}
	return maybe
}

func span(right any) (from, to uint64, ok bool) {
	if inside, isRange := right.(object); isRange {
		ends, _ := inside["range"].([]any)
		if len(ends) != 2 {
			return 0, 0, false
		}
		from, ok1 := whole(ends[0])
		to, ok2 := whole(ends[1])
		return from, to, ok1 && ok2
	}
	from, ok = whole(right)
	return from, from, ok
}

func meta(key string) func(packet, any) answer {
	text := func(test func(p packet, value string) answer) func(packet, any) answer {
		return func(p packet, right any) answer {
			switch v := right.(type) {
			case string:
				return test(p, v)
			case json.Number:
				return test(p, v.String())
			}
			return maybe
		}
	}
	switch key {
	case "iifname", "iif":
		return text(func(p packet, name string) answer { return matches(name, p.in, "*") })
	case "oifname", "oif":
		return text(func(p packet, name string) answer { return matches(name, p.out, "*") })
	case "l4proto":
		return text(func(p packet, name string) answer { return protocol(name)(p) })
	case "nfproto":
		return text(func(p packet, name string) answer { return sure(name == "ipv6" && p.v6 || name == "ipv4" && !p.v6) })
	case "protocol":
		return text(func(p packet, name string) answer { return sure(name == "ip6" && p.v6 || name == "ip" && !p.v6) })
	case "pkttype":
		return text(func(_ packet, name string) answer { return sure(name == "host" || name == "unicast") })
	case "mark":
		return zero
	}
	return func(packet, any) answer { return maybe }
}

// texts reads one word or several.
func texts(value any) []string {
	switch v := value.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, one := range v {
			if text, ok := one.(string); ok {
				out = append(out, text)
			}
		}
		return out
	}
	return []string{"unknown"}
}
