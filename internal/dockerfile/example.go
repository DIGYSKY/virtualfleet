package dockerfile

import (
	"cmp"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/envfile"
)

// examples are the usual names, the first one wins.
var examples = []string{".env.example", ".env.sample", ".env.template", ".env.dist", "env.example"}

var (
	// The same as soundsSecret in web/src/app/projects.ts.
	secretName  = regexp.MustCompile(`(?i)pass|pwd|secret|token|credential|_key$|^key$`)
	namePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,99}$`)
	// Nothing would replace it in the variable of a container.
	reference   = regexp.MustCompile(`\$\{?[A-Za-z_]`)
	placeholder = regexp.MustCompile(`(?i)^(<.*>|\.{3,}|x{3,}|change[-_ ]?me.*|your[-_ ].*|to[-_ ]?do|replace[-_ ]?me.*)$`)
)

// Variable is one that a program expects.
type Variable struct {
	Name    string `json:"name"`
	Default string `json:"default,omitempty"` // the value of the example, never the one of a secret
	Secret  bool   `json:"secret,omitempty"`
}

// readExample reads the example that is in the directory, or in one above. One that
// names no variable only counts when there is no other.
func readExample(root *os.Root, dir string) (string, []Variable) {
	first := ""
	for ; ; dir = path.Dir(dir) {
		for _, base := range examples {
			name := path.Join(dir, base)
			if text, err := readFile(root, name); err == nil {
				if list := variablesIn(text); len(list) > 0 {
					return name, list
				}
				first = cmp.Or(first, name)
			}
		}
		if dir == "." || dir == "/" {
			return first, nil
		}
	}
}

func variablesIn(text string) []Variable {
	entries, _ := envfile.Parse(text) // the other lines still count
	var out []Variable
	at := map[string]int{}
	for _, e := range entries {
		if !namePattern.MatchString(e.Name) {
			continue
		}
		one := Variable{Name: e.Name, Secret: secretName.MatchString(e.Name) || hasPassword(e.Value)}
		if !one.Secret && !placeholder.MatchString(e.Value) && !reference.MatchString(e.Value) {
			one.Default = e.Value
		}
		if i, again := at[e.Name]; again { // the last one wins
			one.Secret = one.Secret || out[i].Secret
			if one.Secret {
				one.Default = ""
			}
			out[i] = one
		} else if len(out) < maxKept {
			at[e.Name] = len(out)
			out = append(out, one)
		}
	}
	return out
}

// hasPassword finds the one of an address such as postgres://me:password@db/shop.
func hasPassword(value string) bool {
	if !strings.Contains(value, "://") {
		return false
	}
	u, err := url.Parse(value)
	if err != nil {
		return strings.Contains(value, "@") // better hide it
	}
	_, there := u.User.Password()
	return there
}
