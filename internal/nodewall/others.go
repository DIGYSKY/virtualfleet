package nodewall

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const maxLines = 400 // of the other programs, in all

// owners tells a program by the names that it gives.
var owners = []struct {
	pattern *regexp.Regexp
	name    string
}{
	{regexp.MustCompile(`(?i)\bvirtualfleet`), "virtualfleet"},
	{regexp.MustCompile(`(?i)\bufw6?-`), "ufw"},
	{regexp.MustCompile(`(?i)\bdocker`), "docker"},
	{regexp.MustCompile(`(?i)\blibvirt`), "libvirt"},
	{regexp.MustCompile(`(?i)\bf2b-|\bfail2ban`), "fail2ban"},
	{regexp.MustCompile(`vfbr\d`), "virtualfleet"},
	{regexp.MustCompile(`docker0|"br-[0-9a-f]{12}"`), "docker"},
	{regexp.MustCompile(`virbr\d`), "libvirt"},
}

// Docker lets a container reach its own port through the node, in a rule without its name.
var toItself = regexp.MustCompile(`^ip6? saddr (\S+) ip6? daddr (\S+) .*\bmasquerade$`)

func ownerOf(text string) string {
	if m := toItself.FindStringSubmatch(text); m != nil && m[1] == m[2] {
		return "docker"
	}
	for _, o := range owners {
		if o.pattern.MatchString(text) {
			return o.name
		}
	}
	return ""
}

// others lists the rules that are neither ours nor those of UFW, which the driver tells.
func others(ctx context.Context, n Node) []Others {
	if !(nftables{}).installed(n) {
		return nil
	}
	text, err := n.Run(ctx, "", "nft", "--stateless", "--terse", "list", "ruleset")
	if err != nil {
		return nil
	}
	return readOthers(text)
}

func readOthers(text string) []Others {
	var out []Others
	var table, chain string
	left := maxLines
	policies := policyOwners(text)
	for line := range strings.Lines(text) {
		depth := len(line) - len(strings.TrimLeft(line, "\t"))
		line = strings.TrimSpace(line)
		name, opens := strings.CutSuffix(line, " {")
		switch {
		case depth == 0 && opens:
			table = strings.TrimPrefix(name, "table ")
			continue
		case depth == 1:
			chain = ""
			if rest, ok := strings.CutPrefix(name, "chain "); ok && opens {
				chain = rest
			}
			continue
		case depth != 2 || chain == "" || line == "" || line == "}" || table == nftTable:
			continue
		case strings.HasPrefix(line, "type "):
			// A chain that stops what it does not know is worth a line.
			if !strings.Contains(line, "policy drop") {
				continue
			}
			line = "policy drop"
		}
		owner := ownerOf(table)
		if owner == "" {
			owner = ownerOf(chain)
		}
		if owner == "" && line == "policy drop" {
			owner = policies[table+" "+chain]
		}
		if owner == "" {
			owner = ownerOf(line)
		}
		if owner == "ufw" || left == 0 {
			continue
		}
		left--
		i := slices.IndexFunc(out, func(o Others) bool { return o.Owner == owner && o.Table == table })
		if i < 0 {
			i = len(out)
			out = append(out, Others{Owner: owner, Table: table})
		}
		out[i].Lines = append(out[i].Lines, chain+": "+line)
	}
	return out
}

// policyOwners tells who made the chains of the kernel stop what they do not know, by the
// rules that they hold: UFW does it for all, and Docker for what goes through the node.
func policyOwners(text string) map[string]string {
	out := map[string]string{}
	var table, chain string
	for line := range strings.Lines(text) {
		name, opens := strings.CutSuffix(strings.TrimSpace(line), " {")
		switch {
		case opens && strings.HasPrefix(line, "table "):
			table = strings.TrimPrefix(name, "table ")
		case opens && strings.HasPrefix(line, "\tchain "):
			chain = strings.TrimPrefix(name, "chain ")
		default:
			at := table + " " + chain
			if owner := ownerOf(name); owner == "ufw" || owner == "docker" && chain == "FORWARD" && out[at] == "" {
				out[at] = owner
			}
		}
	}
	return out
}

// Refusal is something that the firewall wrote in the journal of the node.
type Refusal struct {
	At       time.Time `json:"at"`
	Passed   bool      `json:"passed,omitempty"`
	Enter    string    `json:"enter,omitempty"`
	Leave    string    `json:"leave,omitempty"`
	From     string    `json:"from,omitempty"`
	To       string    `json:"to,omitempty"`
	Protocol string    `json:"protocol,omitempty"`
	Port     int       `json:"port,omitempty"`
}

const maxRefusals = "200"

// refusals reads the last ones in the journal, the newest first.
func refusals(ctx context.Context, n Node) ([]Refusal, error) {
	if !n.has("journalctl") {
		return nil, errors.New("the journal of the node cannot be read: it has no journalctl")
	}
	text, err := n.Run(ctx, "", "journalctl", "--dmesg", "--boot=all", "--quiet", "--no-pager", "--reverse", "--output=json",
		"--output-fields=MESSAGE,__REALTIME_TIMESTAMP", "--lines="+maxRefusals, `--grep=\[(UFW|VF) [A-Z ]+\]`)
	if err != nil && text == "" && !strings.HasSuffix(err.Error(), "exit status 1") { // nothing found
		return nil, err
	}
	var out []Refusal
	for line := range strings.Lines(text) {
		var entry struct {
			Message any    `json:"MESSAGE"` // a list of bytes when it is not text
			At      string `json:"__REALTIME_TIMESTAMP"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		message, _ := entry.Message.(string)
		if r, ok := readRefusal(message); ok {
			micro, _ := strconv.ParseInt(entry.At, 10, 64)
			r.At = time.UnixMicro(micro).UTC()
			out = append(out, r)
		}
	}
	return out, nil
}

func readRefusal(text string) (Refusal, bool) {
	_, rest, found := strings.Cut(text, "[UFW ")
	if !found {
		if _, rest, found = strings.Cut(text, "[VF "); !found {
			return Refusal{}, false
		}
	}
	kind, rest, found := strings.Cut(rest, "]")
	if !found {
		return Refusal{}, false
	}
	r := Refusal{Passed: kind == "ALLOW"}
	for word := range strings.FieldsSeq(rest) {
		key, value, _ := strings.Cut(word, "=")
		switch key {
		case "IN":
			r.Enter = value
		case "OUT":
			r.Leave = value
		case "SRC":
			r.From = value
		case "DST":
			r.To = value
		case "PROTO":
			r.Protocol = strings.ToLower(value)
		case "DPT":
			r.Port, _ = strconv.Atoi(value)
		}
		if strings.HasPrefix(word, "[") { // the packet that an error of ICMP speaks of
			break
		}
	}
	return r, r.From != ""
}
