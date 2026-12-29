package sharing

import (
	"cmp"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// shortName is the length under which a name is also an ordinary word, or a part of one.
const shortName = 3

var masks = []struct {
	pattern *regexp.Regexp
	by      string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]+-----.*?(?:-----END [A-Z ]+-----|$)`), "<key>"},
	{regexp.MustCompile(`\b([a-zA-Z][a-zA-Z0-9+.-]*://)[^\s"'<>\\]+`), "$1<address>"},
	{regexp.MustCompile(`[\w.+%-]+@[\w-]+(?:\.[\w-]+)+`), "<email>"},
	{regexp.MustCompile(`(?i)\b(bearer|basic)\s+[\w.~+/=-]{6,}`), "$1 <secret>"},
	// The value of a variable or a field whose name says that it is a secret.
	{regexp.MustCompile(`(?i)([\w-]*(?:passw(?:or)?d|secret|token|api[_-]?key|private[_-]?key|credential)[\w-]*\\?["']?\s*[:=]\s*\\?["']?)[^\s"',;&\\}]+`), "$1<secret>"},
	{regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b`), "<mac>"},
	{regexp.MustCompile(`(/(?:home|Users)/)[^/\s"']+`), "$1<name>"},
}

var (
	addressLike = regexp.MustCompile(`(?i)[0-9a-f]*(?::[0-9a-f]*){2,}(?:\.\d+){0,3}|\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	domainLike  = regexp.MustCompile(`(?i)\b(?:[a-z0-9_](?:[a-z0-9_-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]\b`)
	tokenLike   = regexp.MustCompile(`[A-Za-z0-9_+=-]{20,}`)
	digit       = regexp.MustCompile(`\d`)
)

// ours are the domains that tell nothing about a node.
var ours = []string{"virtualfleet.fr", "github.com", "docker.io", "letsencrypt.org"}

// files are the ends of names that look like domains.
var files = []string{"go", "json", "db", "sock", "service", "socket", "conf", "yaml", "yml", "toml", "txt", "log", "xml", "img", "iso", "qcow2", "sh", "sql", "pem", "crt", "key", "so", "nft", "deb", "gz", "tar", "zst"}

// Mask hides from a text what could tell who wrote it, and the secrets that have a known
// form. names are those that the user gave: instances, groups, accounts. It is a help, not
// a promise: a person must read the result.
func Mask(text string, names []string) string {
	for _, m := range masks {
		text = m.pattern.ReplaceAllString(text, m.by)
	}
	// The longest first: a name may be a part of another.
	names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return len(n) < shortName })
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(len(b)-len(a), cmp.Compare(a, b)) })
	names = slices.Compact(names)
	for i, name := range names {
		// The same name keeps the same number, so that a story can be followed.
		text = replaceWord(text, name, fmt.Sprintf("<name-%d>", i+1))
	}
	text = addressLike.ReplaceAllStringFunc(text, func(found string) string {
		if ip, err := netip.ParseAddr(strings.TrimSuffix(found, ":")); err == nil && !ip.IsLoopback() && !ip.IsUnspecified() {
			return "<ip>"
		}
		return found
	})
	text = domainLike.ReplaceAllStringFunc(text, func(found string) string {
		lower := strings.ToLower(found)
		end := lower[strings.LastIndexByte(lower, '.')+1:]
		if slices.Contains(files, end) || slices.ContainsFunc(ours, func(d string) bool { return lower == d || strings.HasSuffix(lower, "."+d) }) {
			return found
		}
		return "<domain>"
	})
	return tokenLike.ReplaceAllStringFunc(text, func(found string) string {
		if digit.MatchString(found) {
			return "<secret>"
		}
		return found
	})
}

// replaceWord replaces a name where it stands alone: "web" is not in "website".
func replaceWord(text, name, by string) string {
	inside := func(b byte) bool {
		return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= 0x80
	}
	var out strings.Builder
	for {
		at := strings.Index(text, name)
		if at < 0 {
			break
		}
		end := at + len(name)
		out.WriteString(text[:at])
		if at > 0 && inside(text[at-1]) || end < len(text) && inside(text[end]) {
			// One step only: the name may begin again inside.
			out.WriteString(text[at : at+1])
			text = text[at+1:]
			continue
		}
		out.WriteString(by)
		text = text[end:]
	}
	return out.String() + text
}
