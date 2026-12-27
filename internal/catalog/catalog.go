// Package catalog holds the apps that VirtualFleet installs without a repository (ADR-0040).
// Each one is a file of Compose, and a card that says what to ask, which passwords to
// make and what it gives to the apps that use it. They come with the program: a new
// version of VirtualFleet brings the new versions of the apps.
package catalog

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

//go:embed apps
var files embed.FS

const (
	composeFile = "compose.yaml"
	cardFile    = "app.yaml"

	maxAnswer      = 200
	passwordLength = 32
	letters        = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789" // without those that look alike
)

// The variables that VirtualFleet gives to every file.
const (
	App      = "APP" // its name, which is also its address for the apps that use it
	Version  = "VERSION"
	Domain   = "DOMAIN"
	URL      = "URL"
	Protocol = "PROTOCOL"
	profiles = "COMPOSE_PROFILES"
)

// Text is something to read, in the languages of VirtualFleet.
type Text struct {
	EN string `yaml:"en"`
	FR string `yaml:"fr"`
}

// Need says whether an app works without something.
type Need string

// The needs. An app that has no web interface wants no domain.
const (
	Useless  Need = ""
	Optional Need = "optional"
	Required Need = "required"
)

// Template is an app of the catalog.
type Template struct {
	Name     string `yaml:"-"`
	Title    string `yaml:"title"`
	Summary  Text   `yaml:"summary"`
	Category string `yaml:"category"` // database, storage, tools or security
	Website  string `yaml:"website"`
	License  string `yaml:"license"`
	// Lines are the versions that live side by side, the one to choose first. An app
	// stays on its line, unless Steps lets it go to the next one.
	Lines []Line `yaml:"lines"`
	Steps bool   `yaml:"steps"`
	// Revision counts the changes of the file that keep the version.
	Revision  int        `yaml:"revision"`
	Service   string     `yaml:"service"` // the one that the domain and the other apps reach
	Port      uint16     `yaml:"port"`
	Domain    Need       `yaml:"domain"`
	HTTPS     bool       `yaml:"https"` // it does not work without
	Questions []Question `yaml:"questions"`
	Secrets   []Secret   `yaml:"secrets"`
	Gives     []Value    `yaml:"gives"`  // to the apps that use it, as variables
	Access    []Value    `yaml:"access"` // what someone needs to use it
	Note      Text       `yaml:"note"`   // what to know once it is there
	Compose   string     `yaml:"-"`
}

// Line is a major version, and the last one of it.
type Line struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

// Question is a setting of an app.
type Question struct {
	Name    string `yaml:"name"` // of the variable
	Label   Text   `yaml:"label"`
	Hint    Text   `yaml:"hint"`
	Default string `yaml:"default"`
	Pattern string `yaml:"pattern"`
	Refused string `yaml:"refused"` // a pattern too
	Fixed   bool   `yaml:"fixed"`   // it only counts for the first start
	// Option is a yes or no. Its value is then true or false, and it turns on the
	// services that have its name as a profile.
	Option bool `yaml:"option"`
}

// Secret is a password that VirtualFleet makes.
type Secret struct {
	Name   string `yaml:"name"`
	Hex    int    `yaml:"hex"` // the number of bytes, for a key instead of a password
	Prefix string `yaml:"prefix"`
}

// Value is made of the answers and of the secrets.
type Value struct {
	Name   string `yaml:"name"`
	Label  Text   `yaml:"label"`
	Value  string `yaml:"value"`
	Secret bool   `yaml:"secret"`
	When   string `yaml:"when"`   // the option that it needs
	Unless string `yaml:"unless"` // the option that takes it away
}

var load = sync.OnceValues(func() ([]Template, error) { return read(files) })

func read(from fs.FS) ([]Template, error) {
	list, err := fs.ReadDir(from, "apps")
	if err != nil {
		return nil, err
	}
	out := make([]Template, 0, len(list))
	for _, entry := range list {
		card, err := fs.ReadFile(from, path.Join("apps", entry.Name(), cardFile))
		if err != nil {
			return nil, err
		}
		text, err := fs.ReadFile(from, path.Join("apps", entry.Name(), composeFile))
		if err != nil {
			return nil, err
		}
		t := Template{Name: entry.Name(), Compose: string(text)}
		decoder := yaml.NewDecoder(bytes.NewReader(card))
		decoder.KnownFields(true)
		if err := decoder.Decode(&t); err != nil {
			return nil, fmt.Errorf("the app %s of the catalog: %w", t.Name, err)
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b Template) int { return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return out, nil
}

// List gives the apps, by title.
func List() ([]Template, error) { return load() }

// Find gives the app of this name.
func Find(name string) (Template, error) {
	list, err := load()
	if err != nil {
		return Template{}, err
	}
	i := slices.IndexFunc(list, func(t Template) bool { return t.Name == name })
	if i < 0 {
		return Template{}, instance.Errorf(instance.CodeNotFound, "the catalog has no app named %q", name)
	}
	return list[i], nil
}

// Line finds a line by name. The first one is the usual one.
func (t Template) Line(name string) (Line, error) {
	if name == "" {
		return t.Lines[0], nil
	}
	i := slices.IndexFunc(t.Lines, func(l Line) bool { return l.Name == name })
	if i < 0 {
		names := make([]string, len(t.Lines))
		for i, l := range t.Lines {
			names[i] = l.Name
		}
		return Line{}, invalid("%s has no version %q: use %s", t.Title, name, strings.Join(names, " or "))
	}
	return t.Lines[i], nil
}

// Label names what VirtualFleet installs for a line. Two different ones have different names.
func (t Template) Label(l Line) string {
	if t.Revision > 1 {
		return l.Version + "-" + strconv.Itoa(t.Revision)
	}
	return l.Version
}

// Next gives the lines that an app can go to, besides its own.
func (t Template) Next(from string) []Line {
	var out []Line
	now, err := strconv.Atoi(from)
	if !t.Steps || err != nil {
		return nil
	}
	for _, l := range t.Lines {
		if n, err := strconv.Atoi(l.Name); err == nil && n == now+1 {
			out = append(out, l)
		}
	}
	return out
}

func invalid(format string, args ...any) error {
	return instance.Errorf(instance.CodeInvalid, format, args...)
}

// Answer checks what someone answered, and fills in the rest. before has the answers
// of an app that exists, whose fixed ones stay.
func (t Template) Answer(given map[string]string, before map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for name := range given {
		if !slices.ContainsFunc(t.Questions, func(q Question) bool { return q.Name == name }) {
			return nil, invalid("%s has no setting %q", t.Title, name)
		}
	}
	for _, q := range t.Questions {
		value, there := given[q.Name]
		was, known := before[q.Name]
		if !there {
			value = q.Default
			if known {
				value = was
			}
		}
		if q.Option {
			on, err := strconv.ParseBool(value)
			if value != "" && err != nil {
				return nil, invalid("%s is true or false", q.Name)
			}
			value = strconv.FormatBool(on)
		}
		switch {
		case known && q.Fixed && value != was:
			return nil, invalid("%s only counts for the first start of %s: it cannot change", q.Name, t.Title)
		case known && value == was: // the rules may have changed since
		case value == "":
			return nil, invalid("%s is missing", q.Name)
		case len(value) > maxAnswer, q.Pattern != "" && !matches(q.Pattern, value), q.Refused != "" && matches(q.Refused, value):
			return nil, invalid("%s cannot be %q", q.Name, value)
		}
		out[q.Name] = value
	}
	return out, nil
}

func matches(pattern, value string) bool {
	return regexp.MustCompile("^(?:" + pattern + ")$").MatchString(value)
}

// Passwords makes the secrets that an app does not have yet.
func (t Template) Passwords(before map[string]string) map[string]string {
	out := map[string]string{}
	for _, s := range t.Secrets {
		if value, there := before[s.Name]; there {
			out[s.Name] = value
			continue
		}
		if s.Hex > 0 {
			key := make([]byte, s.Hex)
			_, _ = rand.Read(key) // it never fails
			out[s.Name] = s.Prefix + hex.EncodeToString(key)
			continue
		}
		out[s.Name] = s.Prefix + password()
	}
	return out
}

func password() string {
	out := make([]byte, 0, passwordLength)
	random := make([]byte, 2*passwordLength)
	for len(out) < passwordLength {
		_, _ = rand.Read(random) // it never fails
		for _, b := range random {
			// Without the last values, which would come more often than the others.
			if int(b) < 256-256%len(letters) && len(out) < passwordLength {
				out = append(out, letters[int(b)%len(letters)])
			}
		}
	}
	return string(out)
}

// Place is where an app is.
type Place struct {
	App    string
	Domain string
	HTTPS  bool
}

// Variables gives the values of the file. The version is not there: it stays with what
// was installed.
func (t Template) Variables(at Place, answers, secrets map[string]string) map[string]string {
	out := map[string]string{App: at.App, Domain: at.Domain, Protocol: "http", URL: ""}
	if at.HTTPS {
		out[Protocol] = "https"
	}
	if at.Domain != "" {
		out[URL] = out[Protocol] + "://" + at.Domain
	}
	maps.Copy(out, answers)
	maps.Copy(out, secrets)
	var on []string
	for _, q := range t.Questions {
		if q.Option && answers[q.Name] == "true" {
			on = append(on, strings.ToLower(q.Name))
		}
	}
	out[profiles] = strings.Join(on, ",")
	return out
}

// Bundle is what it takes to install a line, now and later.
func (t Template) Bundle(l Line) compose.Bundle {
	return compose.Bundle{File: composeFile, Text: t.Compose, Env: map[string]string{".env": Version + "=" + l.Version + "\n"}}
}

var variable = regexp.MustCompile(`\$\{([A-Z_0-9]+)\}`)

// Fill gives the values that count for some variables. One that needs a domain is left
// out when there is none.
func Fill(list []Value, variables map[string]string) []Value {
	var out []Value
	for _, v := range list {
		if v.When != "" && variables[v.When] != "true" || v.Unless != "" && variables[v.Unless] == "true" {
			continue
		}
		empty := false
		v.Value = variable.ReplaceAllStringFunc(v.Value, func(name string) string {
			value := variables[name[2:len(name)-1]]
			empty = empty || value == ""
			return value
		})
		if !empty {
			out = append(out, v)
		}
	}
	return out
}
