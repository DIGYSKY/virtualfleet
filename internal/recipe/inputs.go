package recipe

import (
	"bufio"
	"regexp"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const (
	inputMarker  = "vf-input"
	secretMarker = "vf-secret"
	maxInputs    = 30
)

var inputName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,99}$`)

// Input is a value that a script asks for, and gets as a variable of its environment.
type Input struct {
	Name    string
	About   string
	Default string
	// Optional says that it has a default, which may be empty.
	Optional bool
	Secret   bool
}

// Inputs reads what a script asks for in the comments at its top:
//
//	# vf-input DOMAIN: the domain of the site
//	# vf-input PORT=8080: the port that it listens on
//	# vf-secret TOKEN: opens the account
func Inputs(script string) ([]Input, error) {
	var out []Input
	lines := bufio.NewScanner(strings.NewReader(script[:min(len(script), maxHeader)]))
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" {
			continue
		}
		comment, ok := strings.CutPrefix(line, "#")
		if !ok {
			break
		}
		marker, rest, _ := strings.Cut(strings.TrimSpace(comment), " ")
		if marker != inputMarker && marker != secretMarker {
			continue
		}
		asked, about, _ := strings.Cut(rest+" ", ": ") // a default may hold a colon, as an address does
		one := Input{About: strings.TrimSpace(about), Secret: marker == secretMarker}
		one.Name, one.Default, one.Optional = strings.Cut(strings.TrimSpace(asked), "=")
		switch {
		case !inputName.MatchString(one.Name):
			return nil, instance.Errorf(instance.CodeInvalid, "the script asks for %q, which cannot be the name of a variable: write \"# %s NAME: what it is\"", one.Name, marker)
		case strings.HasPrefix(one.Name, "VF_"):
			return nil, instance.Errorf(instance.CodeInvalid, "the script asks for %s: the names that begin with VF_ are the ones of VirtualFleet", one.Name)
		case one.Secret && one.Default != "":
			return nil, instance.Errorf(instance.CodeInvalid, "the script gives a value to the secret %s: it would not be one", one.Name)
		case slices.ContainsFunc(out, func(o Input) bool { return o.Name == one.Name }):
			return nil, instance.Errorf(instance.CodeInvalid, "the script asks for %s twice", one.Name)
		case len(out) == maxInputs:
			return nil, instance.Errorf(instance.CodeInvalid, "the script asks for more than %d values", maxInputs)
		}
		out = append(out, one)
	}
	return out, nil
}
