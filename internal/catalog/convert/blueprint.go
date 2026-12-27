package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/catalog"
)

// refusal is why a template does not join the catalog.
type refusal string

func (r refusal) Error() string { return string(r) }

const (
	broken      refusal = "cannot be read"
	noDomain    refusal = "has no web page"
	manyDomains refusal = "needs several domains"
	helpers     refusal = "uses a helper of Dokploy that VirtualFleet does not have"
	outside     refusal = "mounts something outside of the app"
	noFile      refusal = "mounts a file that it does not give"
	taken       refusal = "gives another sense to a variable of VirtualFleet"
	password    refusal = "has a password that cannot be replaced"
	unread      refusal = "is refused by VirtualFleet"
	rights      refusal = "asks for rights"
	builds      refusal = "builds an image"
	loose       refusal = "does not say which version of an image it uses"
)

// blueprint is a template of Dokploy, as it is written there.
type blueprint struct {
	id   string
	meta struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Logo        string            `json:"logo"`
		Links       map[string]string `json:"links"`
		Tags        []string          `json:"tags"`
	}
	compose string
	names   map[string]string // the variables of the template
	env     map[string]string
	files   map[string]string // by path
	domains []domain
}

type domain struct {
	Service string `toml:"serviceName"`
	Port    any    `toml:"port"`
	Path    string `toml:"path"`
}

func readBlueprint(from fs.FS, id string) (blueprint, error) {
	b := blueprint{id: id, names: map[string]string{}, env: map[string]string{}, files: map[string]string{}}
	data, err := fs.ReadFile(from, path.Join(id, "meta.json"))
	if err != nil {
		return b, err
	}
	if err := json.Unmarshal(data, &b.meta); err != nil {
		return b, errors.Join(broken, err)
	}
	if data, err = fs.ReadFile(from, path.Join(id, "docker-compose.yml")); err != nil {
		return b, errors.Join(broken, err)
	}
	b.compose = string(data)
	if data, err = fs.ReadFile(from, path.Join(id, "template.toml")); err != nil {
		return b, err
	}
	var card struct {
		Variables map[string]any
		Config    struct {
			Domains []domain
			Env     any
			Mounts  any
		}
	}
	if err := toml.Unmarshal(data, &card); err != nil {
		return b, errors.Join(broken, err)
	}
	for name, value := range card.Variables {
		b.names[name] = fmt.Sprint(value)
	}
	switch env := card.Config.Env.(type) {
	case map[string]any:
		for name, value := range env {
			b.env[name] = fmt.Sprint(value)
		}
	case []any:
		for _, one := range env {
			switch one := one.(type) {
			case string:
				if name, value, ok := strings.Cut(one, "="); ok && !strings.HasPrefix(name, "#") {
					b.env[strings.TrimSpace(name)] = unquote(value)
				}
			case map[string]any:
				for name, value := range one {
					b.env[name] = fmt.Sprint(value)
				}
			}
		}
	}
	mounts, _ := card.Config.Mounts.([]map[string]any)
	for _, m := range mounts {
		name, _ := m["filePath"].(string)
		content, _ := m["content"].(string)
		if name != "" {
			b.files[inFiles(name)] = content
		}
	}
	b.domains = card.Config.Domains
	return b, nil
}

func unquote(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

// inFiles gives a path from the directory of the files of Dokploy, which is next to the
// one of the file of Compose.
func inFiles(name string) string {
	name = path.Clean("/" + strings.TrimPrefix(strings.TrimPrefix(name, "../files"), "./files"))
	return strings.TrimPrefix(name, "/")
}

var (
	reference = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_-]*)(?::([^}]*))?\}`)
	ours      = regexp.MustCompile(`\$\{[A-Z_0-9]+\}`)
	secretive = regexp.MustCompile(`(?i)(passw|passwd|pwd|secret|token|api_?key|private_?key|encryption_?key|_pass$|^pass$|_key$|salt)`)
	notSecret = regexp.MustCompile(`(?i)(_file$|_path$|_url$|_uri$|_expir|_ttl|_length|_enabled?$|_name$|_header$|_type$|_algorithm$|_size$|_id$|_allow|_require|_policy|_days|_minutes|_seconds|_hours|public_?key|_lifetime|_access_token_|access_key_id)`)
	plainWord = regexp.MustCompile(`(?i)^(true|false|yes|no|on|off|none|null|\d{1,5}[smhd]?)?$`)
	pretend   = regexp.MustCompile(`(?i)(your|change|xxx|example|replace|<|placeholder|insert|dummy|todo)`)
)

func isSecret(name string) bool { return secretive.MatchString(name) && !notSecret.MatchString(name) }

// maker turns what Dokploy generates into the secrets and the questions of a card.
type maker struct {
	blueprint
	t     *catalog.Template
	known map[string]string // the variables of the template, in our words
	busy  map[string]bool   // to stop at a loop
	taken map[string]bool
	user  map[string]bool // the secrets that are a name, and not a password
}

func upper(name string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c >= 'a' && c <= 'z':
			return c - 'a' + 'A'
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			return c
		default:
			return '_'
		}
	}, name)
}

// name finds a free name for a secret or a question. The one of a setting of the file is
// free when it holds nothing else: a reference to the variable, or the helper itself.
func (m *maker) name(wanted, helper string) string {
	name := upper(wanted)
	for {
		held, there := m.env[name]
		if !m.taken[name] && (!there || held == "${"+wanted+"}" || held == helper) && !slices.Contains(reserved, name) {
			m.taken[name] = true
			return name
		}
		name += "_"
	}
}

var reserved = []string{catalog.App, catalog.Version, catalog.Domain, catalog.URL, catalog.Protocol}

// variable gives one variable of the template.
func (m *maker) variable(name string) (string, error) {
	if value, there := m.known[name]; there {
		return value, nil
	}
	if m.busy[name] {
		return "", broken
	}
	m.busy[name] = true
	raw := m.names[name]
	value, err := m.words(raw, name)
	if err == nil {
		m.known[name] = value
	}
	return value, err
}

// words puts a text of the template in our words. wanted names what it generates.
func (m *maker) words(text, wanted string) (string, error) {
	var failed error
	out := reference.ReplaceAllStringFunc(text, func(all string) string {
		parts := reference.FindStringSubmatch(all)
		name, argument := parts[1], parts[2]
		if _, there := m.names[name]; there && argument == "" && name != wanted {
			value, err := m.variable(name)
			failed = errors.Join(failed, err)
			return value
		}
		value, known, err := m.helper(name, argument, wanted)
		failed = errors.Join(failed, err)
		if !known {
			return all
		}
		return value
	})
	return out, failed
}

func (m *maker) helper(name, argument, wanted string) (string, bool, error) {
	length, whole := 0, "${"+name+"}"
	if argument != "" {
		whole = "${" + name + ":" + argument + "}"
		if _, err := fmt.Sscanf(argument+"\n", "%d\n", &length); err != nil {
			length = -1
		}
	}
	s := catalog.Secret{}
	switch name {
	case "domain":
		return "${" + catalog.Domain + "}", true, nil
	case "password":
		s.Length = length
	case "hash":
		s.Hex = (max(length, 8) + 1) / 2
	case "base64":
		s.Base64 = max(length, 32)
		if length > 0 {
			s.Base64 = length
		}
	case "uuid":
		s.UUID = true
	case "username":
		s.Prefix, s.Hex = "u", 4
	case "email":
		q := catalog.Question{
			Name: m.name(wanted, whole), Label: catalog.Text{EN: "E-mail of the administrator", FR: "Adresse e-mail de l'administrateur"},
			Pattern: `[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+`, Fixed: true,
		}
		m.t.Questions = append(m.t.Questions, q)
		return "${" + q.Name + "}", true, nil
	case "jwt":
		if argument != "" && length < 0 {
			return "", true, helpers
		}
		s.Hex = max(length, 32)
	case "randomPort", "timestamp", "timestamps", "timestampms":
		return "", true, helpers
	default:
		return "", false, nil
	}
	if length < 0 {
		return "", true, helpers
	}
	s.Name = m.name(wanted, whole)
	m.user[s.Name] = name == "username"
	m.t.Secrets = append(m.t.Secrets, s)
	return "${" + s.Name + "}", true, nil
}

// webDomain takes the port too: the entrypoint answers on the usual one.
var webDomain = regexp.MustCompile(`https?://\$\{DOMAIN\}(:\d+)?`)

// settings makes the variables of the file.
func (m *maker) settings() error {
	m.t.Env = map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(m.env)) {
		raw := m.env[name]
		value, err := m.words(raw, name)
		if err != nil {
			return err
		}
		value = webDomain.ReplaceAllString(value, "$${"+catalog.URL+"}")
		switch {
		case value == "${"+name+"}": // it is its own name
			continue
		case slices.Contains(reserved, name):
			return taken
		case ours.MatchString(value):
			m.t.Env[name] = value
		case isSecret(name) && !plainWord.MatchString(value) && !pretend.MatchString(value):
			// The same password for everyone: ours takes its place, wherever it is.
			if err := m.replace(value, name); err != nil {
				return err
			}
		default:
			if isSecret(name) && pretend.MatchString(value) {
				value = ""
			}
			m.ask(name, value)
		}
	}
	return nil
}

// lasting are the settings that a database only reads the first time.
var lasting = regexp.MustCompile(`(?i)(db|database|mysql|postgres|pg_|mariadb|mongo|user|login)`)

func (m *maker) ask(name, value string) {
	if len(value) > 200 || strings.ContainsAny(value, "\n\r") {
		m.t.Env[name] = value
		return
	}
	m.taken[name] = true
	m.t.Questions = append(m.t.Questions, catalog.Question{
		Name: name, Label: catalog.Text{EN: name, FR: name}, Default: value, Pattern: `[^\x00-\x1f]*`, Optional: true,
		Fixed: lasting.MatchString(name),
	})
}

// replace makes a password for a setting that came with one. Something else may have it
// under another name, so it must be nowhere else.
func (m *maker) replace(value, name string) error {
	for other, text := range m.env {
		if other != name && strings.Contains(text, value) {
			return password
		}
	}
	if strings.Contains(m.compose, value) {
		return password
	}
	m.taken[name] = true
	m.t.Secrets = append(m.t.Secrets, like(name, value))
	return nil
}

var hexadecimal = regexp.MustCompile(`^[0-9a-f]{16,}$`)

// like makes a secret of the same kind as an example.
func like(name, value string) catalog.Secret {
	if hexadecimal.MatchString(value) {
		return catalog.Secret{Name: name, Hex: len(value) / 2}
	}
	return catalog.Secret{Name: name, Length: max(len(value), 32)}
}

func parse(text string) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.Join(broken, err)
	}
	return &doc, nil
}
