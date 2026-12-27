// Command convert writes the community part of the catalog (ADR-0046), from a copy of
// the templates of Dokploy and one of Dashboard Icons:
//
//	go run ./internal/catalog/convert -templates ../templates -icons ../dashboard-icons
//
// It only runs on the machine of whoever prepares a version. What it writes is read again
// before it joins VirtualFleet: git diff shows what has changed there.
package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/catalog"
	"github.com/DIGYSKY/virtualfleet/internal/compose"
)

const upstream = "https://github.com/Dokploy/templates/tree/"

func main() {
	templates := flag.String("templates", "", "a clone of github.com/Dokploy/templates")
	icons := flag.String("icons", "", "a clone of github.com/homarr-labs/dashboard-icons")
	out := flag.String("out", "internal/catalog/community", "where the templates go")
	logos := flag.String("logos", "web/public/logos", "where the logos go")
	flag.Parse()
	if err := run(context.Background(), *templates, *icons, *out, *logos); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, templates, icons, out, logos string) error {
	commit, err := head(templates)
	if err != nil {
		return err
	}
	from := os.DirFS(filepath.Join(templates, "blueprints"))
	list, err := fs.ReadDir(from, ".")
	if err != nil {
		return err
	}
	store := logoStore{icons: icons, blueprints: filepath.Join(templates, "blueprints"), out: logos}
	if err := store.copyHandmade(); err != nil {
		return err
	}
	refused := map[refusal][]string{}
	made := map[string]bool{}
	for _, entry := range list {
		id := entry.Name()
		if !entry.IsDir() || slices.ContainsFunc(tried, func(r *regexp.Regexp) bool { return r.MatchString(id) }) {
			continue
		}
		b, err := readBlueprint(from, id)
		if err == nil {
			var t catalog.Template
			if t, err = convert(ctx, b); err == nil {
				t.Source = upstream + commit + "/blueprints/" + id
				if t.Logo, err = store.find(b); err != nil {
					return err
				}
				err = write(filepath.Join(out, id), t)
				made[id] = err == nil
			}
		}
		var why refusal
		if errors.As(err, &why) {
			refused[why] = append(refused[why], id)
			if os.Getenv("WHY") != "" {
				fmt.Println(id, strings.ReplaceAll(err.Error(), "\n", ": "))
			}
		} else if err != nil {
			return fmt.Errorf("%s: %w", id, err)
		}
	}
	// Those that are gone stay for whoever installed them.
	before, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, entry := range before {
		if entry.IsDir() && !made[entry.Name()] {
			if err := retire(filepath.Join(out, entry.Name())); err != nil {
				return err
			}
		}
	}
	for _, why := range slices.Sorted(maps.Keys(refused)) {
		fmt.Printf("%4d %s\n", len(refused[why]), why)
	}
	fmt.Printf("%4d apps\n", len(made))
	return os.WriteFile(filepath.Join(out, "SOURCE"), []byte("https://github.com/Dokploy/templates "+commit+"\n"), 0o644)
}

// tried are the apps of the other part of the catalog, and what is not an app.
var tried = compileAll(
	`^(postgres(ql)?|mariadb|valkey|garage|nextcloud|gitea|vaultwarden|uptime-kuma)(-.*)?$`,
	`^(wordpress|n8n|immich|paperless-ngx|jellyfin|umami|grafana|metabase|meilisearch|authentik|stirling|stirling-pdf|rabbitmq)(-.*)?$`,
	`dokploy`, `-starter$`,
)

func compileAll(list ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(list))
	for i, text := range list {
		out[i] = regexp.MustCompile(text)
	}
	return out
}

func head(repository string) (string, error) {
	data, err := os.ReadFile(filepath.Join(repository, ".git", "HEAD"))
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(data))
	ref, found := strings.CutPrefix(text, "ref: ")
	if !found {
		return text, nil
	}
	data, err = os.ReadFile(filepath.Join(repository, ".git", filepath.FromSlash(ref)))
	return strings.TrimSpace(string(data)), err
}

var (
	digits  = regexp.MustCompile(`\d`)
	spaces  = regexp.MustCompile(`\s+`)
	version = regexp.MustCompile(`^v?(\d+)`)
	moving  = regexp.MustCompile(`(?i)(latest|nightly|edge|canary|develop|snapshot)`)
)

// convert makes a template of VirtualFleet, that needs no right.
func convert(ctx context.Context, b blueprint) (catalog.Template, error) {
	t := catalog.Template{
		Name: catalog.CommunityPrefix + b.id, Title: cmp.Or(b.meta.Name, b.id), Category: category(b.meta.Tags),
		Website: cmp.Or(b.meta.Links["website"], b.meta.Links["github"], b.meta.Links["docs"]),
	}
	t.Summary.EN = summary(b.meta.Description)
	if err := b.place(&t); err != nil {
		return t, err
	}
	m := &maker{blueprint: b, t: &t, known: map[string]string{}, busy: map[string]bool{}, taken: map[string]bool{}, user: map[string]bool{}}
	if err := m.settings(); err != nil {
		return t, err
	}
	var err error
	if t.Compose, err = m.rewrite(); err != nil {
		return t, err
	}
	if err := m.rest(ctx); err != nil {
		return t, err
	}
	if written.MatchString(t.Compose) {
		return t, password
	}
	prune(&t)
	t.Domain = catalog.Optional
	for _, text := range append(slices.Collect(maps.Values(t.Env)), t.Compose) {
		if strings.Contains(text, "${"+catalog.Domain+"}") || strings.Contains(text, "${"+catalog.URL+"}") {
			t.Domain = catalog.Required
		}
	}
	for _, s := range t.Secrets {
		t.Access = append(t.Access, catalog.Value{Name: s.Name, Value: "${" + s.Name + "}", Secret: !m.user[s.Name]})
	}
	return t, check(ctx, &t)
}

// written finds a password that the other ways to look have missed.
var written = regexp.MustCompile(`(?i)(minioadmin.*minioadmin|(secret_?key|passw(or)?d|passwd)["']?\s*[:=]\s*["']?[a-z0-9!@#_-]*[a-z][a-z0-9!@#_-]{3,}["']?(\s|$|&))`)

// prune leaves out what the file does not read.
func prune(t *catalog.Template) {
	if strings.Contains(t.Compose, "env_file") {
		return // it reads them all
	}
	used := func(text, name string) bool {
		return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
	}
	maps.DeleteFunc(t.Env, func(name, _ string) bool { return !used(t.Compose, name) })
	text := t.Compose + "\n" + strings.Join(slices.Collect(maps.Values(t.Env)), "\n")
	t.Secrets = slices.DeleteFunc(t.Secrets, func(s catalog.Secret) bool { return !used(text, s.Name) })
	t.Questions = slices.DeleteFunc(t.Questions, func(q catalog.Question) bool { return !used(text, q.Name) })
}

// place finds what the domain leads to.
func (b blueprint) place(t *catalog.Template) error {
	if len(b.domains) == 0 {
		return noDomain
	}
	first := b.domains[0]
	for _, d := range b.domains {
		if d.Service != first.Service || d.Path != "" && d.Path != "/" {
			return manyDomains
		}
	}
	port, err := strconv.ParseUint(fmt.Sprint(first.Port), 10, 16)
	if err != nil || port == 0 || first.Service == "" {
		return noDomain
	}
	t.Service, t.Port = first.Service, uint16(port)
	return nil
}

func summary(text string) string {
	text = spaces.ReplaceAllString(strings.TrimSpace(text), " ")
	if i := strings.Index(text, ". "); i > 0 {
		text = text[:i+1]
	}
	if r := []rune(text); len(r) > 200 {
		text = strings.TrimSpace(string(r[:199])) + "…"
	}
	return text
}

// rest gives a value to the variables that the template leaves empty.
func (m *maker) rest(ctx context.Context) error {
	plan, err := read(ctx, *m.t, true)
	if err != nil {
		return errors.Join(unread, err)
	}
	for _, v := range plan.Variables {
		if m.taken[v.Name] || slices.Contains(reserved, v.Name) || m.t.Env[v.Name] != "" {
			continue
		}
		if _, there := m.t.Env[v.Name]; there {
			continue
		}
		if isSecret(v.Name) && !plainWord.MatchString(v.Default) && !pretend.MatchString(v.Default) {
			return password
		}
		m.ask(v.Name, v.Default)
	}
	return nil
}

func values(t catalog.Template) map[string]string {
	answers := map[string]string{}
	for _, q := range t.Questions {
		answers[q.Name] = q.Default
		if q.Default == "" && !q.Optional {
			answers[q.Name] = "camille@example.org"
		}
	}
	return t.Variables(catalog.Place{App: "mine", Domain: "mine.example.org", HTTPS: true}, answers, t.Passwords(nil))
}

func read(ctx context.Context, t catalog.Template, draft bool) (compose.Plan, error) {
	return compose.Read(ctx, t.Bundle(catalog.Line{Version: "1"}), compose.Options{App: "mine", Number: 1, Values: values(t), Draft: draft})
}

// check refuses what asks for more than its containers, and says what the app makes.
func check(ctx context.Context, t *catalog.Template) error {
	plan, err := read(ctx, *t, false)
	if err != nil {
		return errors.Join(unread, err)
	}
	if len(plan.Needs) > 0 {
		return rights
	}
	t.Images, t.Volumes = nil, nil
	for _, s := range plan.Services {
		if s.Build != nil {
			return builds
		}
		name, tag := split(s.Spec.Image)
		if !digits.MatchString(tag) || moving.MatchString(tag) {
			return loose
		}
		if s.Name == t.Service {
			t.Lines = []catalog.Line{{Name: "1", Version: cmp.Or(tag, name)}}
		}
		if !slices.Contains(t.Images, s.Spec.Image) {
			t.Images = append(t.Images, s.Spec.Image)
		}
		for _, m := range s.Spec.Mounts {
			if volume, found := strings.CutPrefix(m.Source, "mine_"); found && !m.ReadOnly && !slices.Contains(t.Volumes, volume) {
				t.Volumes = append(t.Volumes, volume)
			}
		}
	}
	if len(t.Lines) == 0 {
		return broken
	}
	slices.Sort(t.Images)
	slices.Sort(t.Volumes)
	return nil
}

// split cuts an image into its name and its version. An image that is only named by its
// content has the start of it as a version.
func split(image string) (name, tag string) {
	name, digest, pinned := strings.Cut(image, "@")
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		return name[:i], name[i+1:]
	}
	if pinned {
		return name, strings.TrimPrefix(digest, "sha256:")[:12]
	}
	return name, ""
}

// write records a template. One that was there keeps its line as long as no image has
// a new major version: the data of a database would not open.
func write(dir string, t catalog.Template) error {
	before, err := readCard(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		t = after(before, t)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	card, err := marshal(t)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), card, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(t.Compose), 0o644)
}

func readCard(dir string) (catalog.Template, error) {
	var t catalog.Template
	card, err := os.ReadFile(filepath.Join(dir, "app.yaml"))
	if err != nil {
		return t, err
	}
	if err := yaml.Unmarshal(card, &t); err != nil {
		return t, err
	}
	text, err := os.ReadFile(filepath.Join(dir, "compose.yaml"))
	t.Compose = string(text)
	return t, err
}

func marshal(t catalog.Template) ([]byte, error) {
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(t); err != nil {
		return nil, err
	}
	return out.Bytes(), encoder.Close()
}

// after compares a template with the one that was there.
func after(before, now catalog.Template) catalog.Template {
	line := before.Lines[0].Name
	if !slices.Equal(majors(before), majors(now)) {
		n, _ := strconv.Atoi(line)
		now.Lines[0].Name, now.Revision = strconv.Itoa(n+1), 0
	} else {
		now.Lines[0].Name, now.Revision = line, before.Revision
		if before.Compose != now.Compose && before.Lines[0].Version == now.Lines[0].Version {
			now.Revision = max(before.Revision, 1) + 1
		}
	}
	// An app that is installed goes back online with its own file, which may need what
	// the new one no longer has.
	for _, s := range before.Secrets {
		if !slices.ContainsFunc(now.Secrets, func(o catalog.Secret) bool { return o.Name == s.Name }) {
			now.Secrets = append(now.Secrets, s)
		}
	}
	for name, value := range before.Env {
		if _, there := now.Env[name]; !there && !has(now, name) {
			now.Env[name] = value
		}
	}
	for _, q := range before.Questions {
		if !has(now, q.Name) {
			if _, there := now.Env[q.Name]; !there {
				now.Env[q.Name] = q.Default
			}
		}
	}
	return now
}

func has(t catalog.Template, name string) bool {
	return slices.ContainsFunc(t.Secrets, func(s catalog.Secret) bool { return s.Name == name }) ||
		slices.ContainsFunc(t.Questions, func(q catalog.Question) bool { return q.Name == name })
}

func majors(t catalog.Template) []string {
	out := make([]string, len(t.Images))
	for i, image := range t.Images {
		name, tag := split(image)
		out[i] = name + ":" + tag
		if major := version.FindStringSubmatch(tag); major != nil {
			out[i] = name + ":" + major[1]
		}
	}
	slices.Sort(out)
	return out
}

func retire(dir string) error {
	t, err := readCard(dir)
	if err != nil || t.Retired {
		return err
	}
	t.Retired = true
	card, err := marshal(t)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "app.yaml"), card, 0o644)
}

// kinds sorts the tags of Dokploy, the most telling ones first.
var kinds = []struct {
	category string
	tags     []string
}{
	{"database", []string{"database", "postgres", "postgresql", "mysql", "mariadb", "redis", "sql", "nosql", "vector-database"}},
	{"security", []string{"security", "authentication", "identity", "sso", "vpn", "password-manager", "secrets"}},
	{"monitoring", []string{"monitoring", "observability", "metrics", "status-page", "uptime", "alerting", "logs", "logging"}},
	{"analytics", []string{"analytics", "business-intelligence", "bi"}},
	{"ai", []string{"ai", "llm", "agents", "mcp", "chatbot", "machine-learning"}},
	{"media", []string{"media", "media-system", "streaming", "video", "music", "photos", "torrent", "downloader", "library", "gaming", "books", "ebooks"}},
	{"business", []string{"finance", "crm", "erp", "invoicing", "accounting", "business", "budgeting", "sales", "inventory", "marketing", "ecommerce", "e-commerce"}},
	{"communication", []string{"email", "chat", "messaging", "communication", "webmail", "newsletter", "smtp", "whatsapp", "forum", "discussion", "webrtc", "community"}},
	{"automation", []string{"automation", "workflow", "iot", "home-automation", "scheduling"}},
	{"storage", []string{"storage", "s3", "object-storage", "file-sharing", "files", "file-manager", "backup", "sync"}},
	{"development", []string{"developer-tools", "development", "devops", "git", "api", "backend", "low-code", "testing", "ci-cd", "docker"}},
	{"web", []string{"cms", "blog", "web", "website", "wiki", "documentation", "hosting"}},
}

func category(tags []string) string {
	for _, k := range kinds {
		if slices.ContainsFunc(tags, func(tag string) bool { return slices.Contains(k.tags, strings.ToLower(tag)) }) {
			return k.category
		}
	}
	return "tools"
}

// base is the file name without what it ends with.
func base(name string) string { return strings.TrimSuffix(path.Base(name), path.Ext(name)) }
