// Package catalog holds the apps that VirtualFleet installs without a repository (ADR-0040).
// Each one is a file of Compose, and a card that says what to ask, which passwords to
// make and what it gives to the apps that use it. They come with the program: a new
// version of VirtualFleet brings the new versions of the apps.
//
// Those of apps/ are tried by hand. Those of community/ are written by convert, from the
// templates of Dokploy: nobody has tried them (ADR-0046).
package catalog

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/base64"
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
	"uuid"

	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/compose"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

//go:embed apps community
var files embed.FS

const (
	composeFile = "compose.yaml"
	cardFile    = "app.yaml"

	// CommunityPrefix starts the name of the apps that nobody has tried: one that joins
	// the others later stays another app.
	CommunityPrefix = "community/"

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
	FR string `yaml:"fr,omitempty"`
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
	Category string `yaml:"category"` // one of Categories
	Website  string `yaml:"website"`
	License  string `yaml:"license,omitempty"` // empty when it is not known
	Logo     string `yaml:"logo,omitempty"`    // a file of web/public/logos
	// Source is where the template comes from, for the community.
	Source string `yaml:"source,omitempty"`
	// Retired is an app that is no longer offered. Those that are installed still need it.
	Retired bool `yaml:"retired,omitempty"`
	// Images and Volumes are what the file makes, to show before.
	Images  []string `yaml:"images,omitempty"`
	Volumes []string `yaml:"volumes,omitempty"`
	// Lines are the versions that live side by side, the one to choose first. An app
	// stays on its line, unless Steps lets it go to the next one.
	Lines []Line `yaml:"lines"`
	Steps bool   `yaml:"steps,omitempty"`
	// Revision counts the changes of the file that keep the version.
	Revision  int        `yaml:"revision,omitempty"`
	Service   string     `yaml:"service"` // the one that the domain and the other apps reach
	Port      uint16     `yaml:"port"`
	Domain    Need       `yaml:"domain"`
	HTTPS     bool       `yaml:"https,omitempty"` // it does not work without
	Questions []Question `yaml:"questions,omitempty"`
	Secrets   []Secret   `yaml:"secrets,omitempty"`
	Gives     []Value    `yaml:"gives,omitempty"`  // to the apps that use it, as variables
	Access    []Value    `yaml:"access,omitempty"` // what someone needs to use it
	Note      Text       `yaml:"note,omitempty"`   // what to know once it is there
	// Env is what the file expects under its own names, made of the other variables.
	Env     map[string]string `yaml:"env,omitempty"`
	Compose string            `yaml:"-"`
}

// Categories are the kinds of apps.
var Categories = []string{
	"database", "storage", "tools", "security", "ai", "analytics", "automation", "business", "communication", "development", "media", "monitoring", "web",
}

// Community says that nobody has tried the app.
func (t Template) Community() bool { return strings.HasPrefix(t.Name, CommunityPrefix) }

// Line is a major version, and the last one of it.
type Line struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

// Question is a setting of an app.
type Question struct {
	Name    string `yaml:"name"` // of the variable
	Label   Text   `yaml:"label,omitempty"`
	Hint    Text   `yaml:"hint,omitempty"`
	Default string `yaml:"default"`
	Pattern string `yaml:"pattern,omitempty"`
	Refused string `yaml:"refused,omitempty"` // a pattern too
	Fixed   bool   `yaml:"fixed,omitempty"`   // it only counts for the first start
	// Option is a yes or no. Its value is then true or false, and it turns on the
	// services that have its name as a profile.
	Option bool `yaml:"option,omitempty"`
	// Optional lets the answer be empty.
	Optional bool `yaml:"optional,omitempty"`
}

// Secret is a password that VirtualFleet makes.
type Secret struct {
	Name   string `yaml:"name"`
	Hex    int    `yaml:"hex,omitempty"`    // the number of bytes, for a key instead of a password
	Base64 int    `yaml:"base64,omitempty"` // the same, in base64
	UUID   bool   `yaml:"uuid,omitempty"`
	Length int    `yaml:"length,omitempty"` // of the password, when the app wants another one
	Prefix string `yaml:"prefix,omitempty"`
}

// Value is made of the answers and of the secrets.
type Value struct {
	Name   string `yaml:"name"`
	Label  Text   `yaml:"label,omitempty"`
	Value  string `yaml:"value"`
	Secret bool   `yaml:"secret,omitempty"`
	When   string `yaml:"when,omitempty"`   // the option that it needs
	Unless string `yaml:"unless,omitempty"` // the option that takes it away
}

var load = sync.OnceValues(func() ([]Template, error) { return read(files) })

func read(from fs.FS) ([]Template, error) {
	out, err := readAll(from, "apps", "")
	if err != nil {
		return nil, err
	}
	community, err := readAll(from, "community", CommunityPrefix)
	if err != nil {
		return nil, err
	}
	out = append(out, community...)
	slices.SortFunc(out, func(a, b Template) int { return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return out, nil
}

func readAll(from fs.FS, dir, prefix string) ([]Template, error) {
	list, err := fs.ReadDir(from, dir)
	if err != nil {
		return nil, err
	}
	out := make([]Template, 0, len(list))
	for _, entry := range list {
		if !entry.IsDir() {
			continue // where the community comes from
		}
		card, err := fs.ReadFile(from, path.Join(dir, entry.Name(), cardFile))
		if err != nil {
			return nil, err
		}
		text, err := fs.ReadFile(from, path.Join(dir, entry.Name(), composeFile))
		if err != nil {
			return nil, err
		}
		t := Template{Name: prefix + entry.Name(), Compose: string(text)}
		decoder := yaml.NewDecoder(bytes.NewReader(card))
		decoder.KnownFields(true)
		if err := decoder.Decode(&t); err != nil {
			return nil, fmt.Errorf("the app %s of the catalog: %w", t.Name, err)
		}
		out = append(out, t)
	}
	return out, nil
}

// List gives the apps that can be installed, by title.
func List() ([]Template, error) {
	list, err := load()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(list), func(t Template) bool { return t.Retired }), nil
}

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
		case value == "" && q.Optional:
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
		out[s.Name] = s.Prefix + s.make()
	}
	return out
}

func (s Secret) make() string {
	key := make([]byte, max(s.Hex, s.Base64))
	_, _ = rand.Read(key) // it never fails
	switch {
	case s.Hex > 0:
		return hex.EncodeToString(key)
	case s.Base64 > 0:
		return base64.StdEncoding.EncodeToString(key)
	case s.UUID:
		return uuid.NewV4().String()
	case s.Length > 0:
		return password(s.Length)
	default:
		return password(passwordLength)
	}
}

func password(length int) string {
	out := make([]byte, 0, length)
	random := make([]byte, 2*length)
	for len(out) < length {
		_, _ = rand.Read(random) // it never fails
		for _, b := range random {
			// Without the last values, which would come more often than the others.
			if int(b) < 256-256%len(letters) && len(out) < length {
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
	made := make(map[string]string, len(t.Env))
	for name, text := range t.Env {
		made[name] = variable.ReplaceAllStringFunc(text, func(ref string) string { return out[ref[2:len(ref)-1]] })
	}
	maps.Copy(out, made)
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
