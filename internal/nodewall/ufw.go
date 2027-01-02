package nodewall

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ufw keeps its rules in two files, one for each version of the protocol. Each has a line
// that describes a rule, then the lines of iptables that UFW derives from it. We only write
// the first: UFW writes the others again itself.
type ufw struct{}

const (
	ufwRules    = "etc/ufw/user.rules"
	ufwRules6   = "etc/ufw/user6.rules"
	ufwConf     = "etc/ufw/ufw.conf"
	ufwDefaults = "etc/default/ufw"
	tupleMark   = "### tuple ### "
	anywhere    = "0.0.0.0/0"
	anywhere6   = "::/0"
)

func (ufw) name() string    { return "ufw" }
func (ufw) pack() string    { return "ufw" }
func (ufw) files() []string { return []string{ufwRules, ufwRules6, ufwConf, ufwDefaults} }

func (ufw) can() Capabilities {
	return Capabilities{
		Protocols: []string{"tcp", "udp", "ah", "esp", "gre", "igmp", "ipv6"},
		Logging:   []string{"off", "low", "medium", "high", "full"}, LogAll: true,
	}
}

func (u ufw) supports(r Rule) error {
	if r.Foreign != "" {
		if _, err := readTuple(r.Foreign, r.Family == IPv6); err != nil {
			return err
		}
		return nil
	}
	if (r.Protocol == "igmp" || r.Protocol == "ipv6") && r.Family != IPv4 {
		return fmt.Errorf("the protocol %s is only for IPv4", r.Protocol)
	}
	return supports(u.can(), u.name(), r)
}

func (ufw) installed(n Node) bool { return n.has("ufw") }

// setting reads KEY=value in a file of the shell.
func setting(text, key string) string {
	value := ""
	for line := range strings.Lines(text) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), key+"="); ok {
			value = strings.Trim(rest, `"'`)
		}
	}
	return value
}

func withSetting(text, key, value string) string {
	line := key + "=" + value + "\n"
	pattern := regexp.MustCompile(`(?m)^\s*` + key + `=.*\n?`)
	if !pattern.MatchString(text) {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return text + line
	}
	return pattern.ReplaceAllLiteralString(text, line)
}

var policies = map[Action]string{Allow: "ACCEPT", Deny: "DROP", Reject: "REJECT"}

func policy(text string, fallback Action) Action {
	for a, name := range policies {
		if strings.EqualFold(text, name) {
			return a
		}
	}
	return fallback
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// readTuple reads one of the lines that describe a rule.
func readTuple(line string, v6 bool) (Rule, error) {
	wrong := fmt.Errorf("UFW has a rule that VirtualFleet does not know: %s", line)
	text, comment, _ := strings.Cut(line, " comment=")
	words := strings.Fields(text)
	if len(words) != 7 && len(words) != 9 {
		return Rule{}, wrong
	}
	r := Rule{Direction: In, Family: IPv4}
	if v6 {
		r.Family = IPv6
	}
	action, forward := strings.CutPrefix(words[0], "route:")
	action, log, logged := strings.Cut(action, "_")
	r.Action = Action(action)
	switch {
	case logged && log == "log":
		r.Log = LogNew
	case logged && log == "log-all":
		r.Log = LogAll
	case logged:
		return r, wrong
	}
	value := func(text string) string {
		if text == "any" || text == anywhere || text == anywhere6 {
			return ""
		}
		return text
	}
	r.Protocol, r.Ports, r.To, r.SourcePorts, r.From = value(words[1]), value(words[2]), value(words[3]), value(words[4]), value(words[5])
	way := words[len(words)-1]
	for part := range strings.SplitSeq(way, "!") {
		side, name, _ := strings.Cut(part, "_")
		switch side {
		case "in":
			r.Enter = name
		case "out":
			r.Leave = name
			r.Direction = Out
		default:
			return r, wrong
		}
	}
	if forward {
		r.Direction = Forward
	}
	if len(words) == 9 {
		if words[7] != "-" { // a profile for where it comes from: nobody does that
			return r, wrong
		}
		if words[6] != "-" {
			r.App = strings.ReplaceAll(words[6], "%20", " ")
		}
	}
	if comment != "" {
		data, err := hex.DecodeString(strings.TrimSpace(comment))
		if err != nil {
			return r, wrong
		}
		r.Comment = string(data)
	}
	out, err := r.tidy()
	if err != nil {
		return r, wrong
	}
	out.Comment = r.Comment
	return out, nil
}

func tuple(r Rule, v6 bool) string {
	everybody := anywhere
	if v6 {
		everybody = anywhere6
	}
	if r.Foreign != "" {
		return r.Foreign
	}
	or := func(text, fallback string) string {
		if text == "" {
			return fallback
		}
		return text
	}
	action := string(r.Action)
	if r.Direction == Forward {
		action = "route:" + action
	}
	switch r.Log {
	case LogNew:
		action += "_log"
	case LogAll:
		action += "_log-all"
	}
	words := []string{action, or(r.Protocol, "any"), or(r.Ports, "any"), or(r.To, everybody), or(r.SourcePorts, "any"), or(r.From, everybody)}
	if r.App != "" {
		words = append(words, strings.ReplaceAll(r.App, " ", "%20"), "-")
	}
	way := "in"
	switch {
	case r.Enter != "" && r.Leave != "":
		way = "in_" + r.Enter + "!out_" + r.Leave
	case r.Enter != "":
		way = "in_" + r.Enter
	case r.Leave != "":
		way = "out_" + r.Leave
	case r.Direction == Out:
		way = "out"
	}
	text := strings.Join(append(words, way), " ")
	if r.Comment != "" {
		text += " comment=" + hex.EncodeToString([]byte(r.Comment))
	}
	return text
}

func readTuples(text string, v6 bool) []Rule {
	var out []Rule
	for line := range strings.Lines(text) {
		line, ok := strings.CutPrefix(strings.TrimSpace(line), strings.TrimSpace(tupleMark))
		if !ok {
			continue
		}
		line = strings.TrimSpace(line)
		r, err := readTuple(line, v6)
		if err != nil {
			r = Rule{Foreign: line, Family: r.Family}
		}
		out = append(out, r)
	}
	return out
}

// merge makes one rule of two that only differ by the version of the protocol, and keeps
// the order of each list.
func merge(v4, v6 []Rule) []Rule {
	var out []Rule
	next := 0
	for _, r := range v4 {
		i := slices.IndexFunc(v6[next:], func(o Rule) bool {
			if o.From != "" || o.To != "" || o.Foreign != "" {
				return false
			}
			o.Family = IPv4
			return o == r
		})
		if i >= 0 {
			out = append(out, v6[next:next+i]...)
			next += i + 1
			r.Family = Both
		}
		out = append(out, r)
	}
	return append(out, v6[next:]...)
}

func (ufw) read(n Node) (Config, error) {
	var texts [4]string
	for i, path := range []string{ufwRules, ufwRules6, ufwConf, ufwDefaults} {
		var err error
		if texts[i], err = n.text(path); err != nil {
			return Config{}, err
		}
	}
	conf, defaults := texts[2], texts[3]
	c := Config{
		Driver: "ufw", Enabled: strings.EqualFold(setting(conf, "ENABLED"), "yes"), Logging: strings.ToLower(setting(conf, "LOGLEVEL")),
		Defaults: Defaults{
			In: policy(setting(defaults, "DEFAULT_INPUT_POLICY"), Deny), Out: policy(setting(defaults, "DEFAULT_OUTPUT_POLICY"), Allow),
			Forward: policy(setting(defaults, "DEFAULT_FORWARD_POLICY"), Deny), Published: Allow,
		},
	}
	if !slices.Contains((ufw{}).can().Logging, c.Logging) {
		c.Logging = "low"
	}
	v4 := readTuples(texts[0], false)
	if !handlesIPv6(defaults) {
		for i, r := range v4 {
			if r.Foreign == "" && r.From == "" && r.To == "" && r.Protocol != "igmp" && r.Protocol != "ipv6" {
				v4[i].Family = Both
			}
		}
		c.Rules = v4
		return c, nil
	}
	c.Rules = merge(v4, readTuples(texts[1], true))
	return c, nil
}

func handlesIPv6(defaults string) bool { return strings.EqualFold(setting(defaults, "IPV6"), "yes") }

func (u ufw) write(ctx context.Context, n Node, c Config) error {
	if !u.installed(n) {
		if c.Driver == u.name() {
			return errors.New("UFW is not installed on this node: install the package ufw")
		}
		return nil
	}
	conf, err := n.text(ufwConf)
	if err != nil {
		return err
	}
	if c.Driver != u.name() { // its rules stay there, for who comes back to it
		if !strings.EqualFold(setting(conf, "ENABLED"), "yes") {
			return nil
		}
		return n.replace(ufwConf, withSetting(conf, "ENABLED", "no"), 0o644)
	}
	defaults, err := n.text(ufwDefaults)
	if err != nil {
		return err
	}
	six := handlesIPv6(defaults)
	var texts [2]strings.Builder
	for i := range texts {
		_, _ = texts[i].WriteString("*filter\n### RULES ###\n")
	}
	for _, r := range c.Rules {
		if r.Disabled {
			continue
		}
		if r.Family == IPv6 && !six {
			return errors.New("UFW leaves IPv6 alone on this node: set IPV6=yes in /etc/default/ufw first")
		}
		if r.Family != IPv6 {
			_, _ = texts[0].WriteString("\n" + tupleMark + tuple(r, false) + "\n")
		}
		if r.Family != IPv4 {
			_, _ = texts[1].WriteString("\n" + tupleMark + tuple(r, true) + "\n")
		}
	}
	for i := range texts {
		_, _ = texts[i].WriteString("\n### END RULES ###\nCOMMIT\n")
	}
	defaults = withSetting(defaults, "DEFAULT_INPUT_POLICY", `"`+policies[c.Defaults.In]+`"`)
	defaults = withSetting(defaults, "DEFAULT_OUTPUT_POLICY", `"`+policies[c.Defaults.Out]+`"`)
	defaults = withSetting(defaults, "DEFAULT_FORWARD_POLICY", `"`+policies[c.Defaults.Forward]+`"`)
	// Off while UFW writes its files again: it would also change what runs, rule by rule.
	conf = withSetting(conf, "ENABLED", "no")
	if err := errors.Join(
		n.replace(ufwRules, texts[0].String(), 0o640), n.replace(ufwRules6, texts[1].String(), 0o640),
		n.replace(ufwDefaults, defaults, 0o644), n.replace(ufwConf, conf, 0o644),
	); err != nil {
		return err
	}
	if _, err := n.Run(ctx, "", "ufw", "logging", c.Logging); err != nil {
		return err
	}
	if conf, err = n.text(ufwConf); err != nil {
		return err
	}
	if err := n.replace(ufwConf, withSetting(conf, "ENABLED", yesNo(c.Enabled)), 0o644); err != nil {
		return err
	}
	return u.check(n, c)
}

// check makes sure that UFW understood every rule: it skips those that it does not.
func (u ufw) check(n Node, c Config) error {
	now, err := u.read(n)
	if err != nil {
		return err
	}
	var want []Rule
	for _, r := range c.Rules {
		if !r.Disabled {
			want = append(want, r)
		}
	}
	split := func(list []Rule, f Family) []string {
		var out []string
		for _, r := range list {
			if r.Family == f || r.Family == Both {
				out = append(out, tuple(r, f == IPv6))
			}
		}
		return out
	}
	defaults, _ := n.text(ufwDefaults)
	for _, f := range []Family{IPv4, IPv6} {
		if f == IPv6 && !handlesIPv6(defaults) {
			continue
		}
		asked, kept := split(want, f), split(now.Rules, f)
		for _, text := range asked {
			if !slices.Contains(kept, text) {
				return fmt.Errorf("UFW does not take this rule: %s", text)
			}
		}
		if !slices.Equal(asked, kept) {
			return errors.New("UFW did not keep the order of the rules")
		}
	}
	return nil
}

func (u ufw) load(ctx context.Context, n Node) error {
	if !u.installed(n) {
		return nil
	}
	conf, err := n.text(ufwConf)
	if err != nil {
		return err
	}
	if strings.EqualFold(setting(conf, "ENABLED"), "yes") {
		_, err = n.Run(ctx, "", "ufw", "reload")
	} else {
		_, err = n.Run(ctx, "", "ufw", "disable")
	}
	return err
}
