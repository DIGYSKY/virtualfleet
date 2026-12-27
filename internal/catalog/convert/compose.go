package main

import (
	"bytes"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/DIGYSKY/virtualfleet/internal/catalog"
)

func field(n *yaml.Node, name string) *yaml.Node {
	n = follow(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == name {
			return n.Content[i+1]
		}
	}
	return nil
}

func follow(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func remove(n *yaml.Node, names ...string) {
	n = follow(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); {
		if slices.Contains(names, n.Content[i].Value) {
			n.Content = slices.Delete(n.Content, i, i+2)
			continue
		}
		i += 2
	}
}

func scalar(text string) *yaml.Node {
	n := &yaml.Node{}
	n.SetString(text)
	return n
}

// ensure gives the mapping or the list of this name, new when there is none.
func ensure(n *yaml.Node, name string, kind yaml.Kind) *yaml.Node {
	if found := follow(field(n, name)); found != nil && found.Kind == kind {
		return found
	}
	remove(n, name)
	made := &yaml.Node{Kind: kind}
	n.Content = append(n.Content, scalar(name), made)
	return made
}

func mapping(pairs ...string) *yaml.Node {
	n := &yaml.Node{Kind: yaml.MappingNode}
	for i := 0; i < len(pairs); i += 2 {
		n.Content = append(n.Content, scalar(pairs[i]), scalar(pairs[i+1]))
	}
	return n
}

// each calls do for the services, by name.
func each(root *yaml.Node, do func(name string, service *yaml.Node) error) error {
	services := follow(field(root, "services"))
	if services == nil || services.Kind != yaml.MappingNode {
		return broken
	}
	for i := 0; i+1 < len(services.Content); i += 2 {
		service := follow(services.Content[i+1])
		if service.Kind != yaml.MappingNode {
			return broken
		}
		if err := do(services.Content[i].Value, service); err != nil {
			return err
		}
	}
	return nil
}

// rewrite gives the file of Compose for VirtualFleet.
func (m *maker) rewrite() (string, error) {
	doc, err := parse(m.compose)
	if err != nil {
		return "", err
	}
	root := doc.Content[0]
	remove(root, "version", "name")
	if err := m.networks(root); err != nil {
		return "", err
	}
	if volumes := follow(field(root, "volumes")); volumes != nil && volumes.Kind == yaml.MappingNode {
		for i := 1; i < len(volumes.Content); i += 2 {
			if external := field(volumes.Content[i], "external"); external != nil && external.Value == "true" {
				return "", outside
			}
			remove(volumes.Content[i], "name", "external")
		}
	}
	if err := each(root, func(_ string, service *yaml.Node) error {
		remove(service, "labels", "build.labels")
		expose(service)
		return m.mounts(root, service)
	}); err != nil {
		return "", err
	}
	if err := m.passwords(root); err != nil {
		return "", err
	}
	m.address(root)
	if err := m.wait(root); err != nil {
		return "", err
	}
	uncomment(doc)
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(doc); err != nil {
		return "", err
	}
	return out.String(), encoder.Close()
}

// uncomment drops what was written for Dokploy.
func uncomment(n *yaml.Node) {
	n.HeadComment, n.LineComment, n.FootComment = "", "", ""
	for _, one := range n.Content {
		uncomment(one)
	}
}

// networks leaves those of Dokploy: an app has its own.
func (m *maker) networks(root *yaml.Node) error {
	if list := follow(field(root, "networks")); list != nil && list.Kind == yaml.MappingNode {
		for i := 1; i < len(list.Content); i += 2 {
			remove(list.Content[i], "external", "name", "driver", "driver_opts", "ipam", "internal", "attachable")
		}
	}
	return each(root, func(_ string, service *yaml.Node) error {
		list := follow(field(service, "networks"))
		if list == nil || list.Kind != yaml.MappingNode {
			remove(service, "networks")
			return nil
		}
		for i := 1; i < len(list.Content); i += 2 {
			remove(list.Content[i], "ipv4_address", "ipv6_address")
		}
		return nil
	})
}

// expose keeps the ports inside.
func expose(service *yaml.Node) {
	ports := follow(field(service, "ports"))
	if ports == nil {
		return
	}
	var inside []string
	for _, p := range ports.Content {
		value := p.Value
		if p.Kind == yaml.MappingNode {
			if target := field(p, "target"); target != nil {
				value = target.Value
			}
		}
		value = value[strings.LastIndex(value, ":")+1:]
		if number.MatchString(value) {
			inside = append(inside, value)
		}
	}
	remove(service, "ports")
	if field(service, "expose") == nil && len(inside) > 0 {
		list := ensure(service, "expose", yaml.SequenceNode)
		for _, port := range inside {
			list.Content = append(list.Content, scalar(port))
		}
	}
}

var (
	number  = regexp.MustCompile(`^\d+(/tcp|/udp)?$`)
	unsafe  = regexp.MustCompile(`[^a-z0-9]+`)
	ofClock = []string{"/etc/localtime", "/etc/timezone"}
)

func slug(name string) string {
	return strings.Trim(unsafe.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

// mounts turns the files of the template into configurations, and its directories into
// volumes.
func (m *maker) mounts(root, service *yaml.Node) error {
	list := follow(field(service, "volumes"))
	if list == nil {
		return nil
	}
	var kept []*yaml.Node
	for _, one := range list.Content {
		one = follow(one)
		source, target, mode := "", "", ""
		if one.Kind == yaml.MappingNode {
			if kind := field(one, "type"); kind == nil || kind.Value != "bind" {
				kept = append(kept, one)
				continue
			}
			if n := field(one, "source"); n != nil {
				source = n.Value
			}
			if n := field(one, "target"); n != nil {
				target = n.Value
			}
			if n := field(one, "read_only"); n != nil && n.Value == "true" {
				mode = "ro"
			}
		} else {
			parts := strings.SplitN(one.Value, ":", 3)
			if len(parts) < 2 {
				kept = append(kept, one)
				continue
			}
			source, target = parts[0], parts[1]
			if len(parts) == 3 {
				mode = parts[2]
			}
		}
		switch {
		case slices.Contains(ofClock, source):
			continue
		case strings.HasPrefix(source, "."):
		case strings.HasPrefix(source, "/"), strings.HasPrefix(source, "~"), strings.Contains(source, "$"):
			return outside
		default:
			kept = append(kept, one)
			continue
		}
		name := inFiles(source)
		if text, there := m.files[name]; there {
			if err := m.config(root, service, name, target, text); err != nil {
				return err
			}
			continue
		}
		inside := 0
		for _, file := range slices.Sorted(maps.Keys(m.files)) {
			if rest, found := strings.CutPrefix(file, name+"/"); found || name == "" {
				if name == "" {
					rest = file
				}
				inside++
				if err := m.config(root, service, file, path.Join(target, rest), m.files[file]); err != nil {
					return err
				}
			}
		}
		if inside == 0 && path.Ext(name) != "" && !strings.HasSuffix(name, ".d") {
			return noFile
		}
		if strings.Contains(mode, "ro") && inside > 0 {
			continue
		}
		volume := slug(name)
		if volume == "" {
			volume = "files"
		}
		volumes := ensure(root, "volumes", yaml.MappingNode)
		if field(volumes, volume) == nil {
			volumes.Content = append(volumes.Content, scalar(volume), &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle})
		}
		kept = append(kept, scalar(volume+":"+target))
	}
	list.Content = kept
	if len(kept) == 0 {
		remove(service, "volumes")
	}
	return nil
}

func (m *maker) config(root, service *yaml.Node, file, target, text string) error {
	name := slug(file)
	configs := ensure(root, "configs", yaml.MappingNode)
	if field(configs, name) == nil {
		// Compose reads the variables of a content: only ours are some.
		text, err := m.content(text, name)
		if err != nil {
			return err
		}
		configs.Content = append(configs.Content, scalar(name), mapping("content", text))
	}
	list := ensure(service, "configs", yaml.SequenceNode)
	list.Content = append(list.Content, mapping("source", name, "target", target))
	return nil
}

func (m *maker) content(text, wanted string) (string, error) {
	// A mark that no template has keeps ours apart from the dollars of the file.
	const mark = "\x01"
	var failed error
	text = reference.ReplaceAllStringFunc(text, func(all string) string {
		value, err := m.words(all, wanted)
		if err != nil {
			failed = err
		}
		if value == all {
			return all
		}
		return strings.ReplaceAll(value, "$", mark)
	})
	text = strings.ReplaceAll(strings.ReplaceAll(text, "$", "$$"), mark, "$")
	return webDomain.ReplaceAllString(text, "$${"+catalog.URL+"}"), failed
}

// credentials finds the password of an address, such as postgres://user:password@db.
var credentials = regexp.MustCompile(`(://[^:/@\s]*:)([^@/\s$]+)(@)`)

var withDefault = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*):?-([^}$]*)\}$`)

// passwords replaces those that are written in the file, which everyone can read.
func (m *maker) passwords(root *yaml.Node) error {
	found := map[string]string{} // the secret of each password
	secret := func(name, value string) {
		if _, there := found[value]; there {
			return
		}
		s := like(m.name(name, ""), value)
		found[value] = s.Name
		m.t.Secrets = append(m.t.Secrets, s)
	}
	settings := func(do func(name string, value *yaml.Node)) error {
		return each(root, func(_ string, service *yaml.Node) error {
			env := follow(field(service, "environment"))
			if env == nil {
				return nil
			}
			if env.Kind == yaml.MappingNode {
				for i := 0; i+1 < len(env.Content); i += 2 {
					if value := follow(env.Content[i+1]); value.Kind == yaml.ScalarNode {
						do(env.Content[i].Value, value)
					}
				}
				return nil
			}
			for _, one := range env.Content {
				if name, value, given := strings.Cut(one.Value, "="); given {
					part := scalar(value)
					do(name, part)
					if part.Value != value {
						one.SetString(name + "=" + part.Value)
					}
				}
			}
			return nil
		})
	}
	defaults := map[string]bool{}
	look := func(name string, value *yaml.Node) {
		if parts := withDefault.FindStringSubmatch(value.Value); parts != nil {
			_, given := m.env[parts[1]]
			if !given && !m.taken[parts[1]] && isSecret(parts[1]) && !plainWord.MatchString(parts[2]) {
				defaults[parts[1]] = true
				m.taken[parts[1]] = true
				m.t.Secrets = append(m.t.Secrets, like(parts[1], parts[2]))
			}
			return
		}
		if !strings.Contains(value.Value, "$") && !strings.Contains(value.Value, "://") && !strings.HasPrefix(value.Value, "/") && isSecret(name) && !plainWord.MatchString(value.Value) {
			secret(name, value.Value)
		}
		for _, parts := range credentials.FindAllStringSubmatch(value.Value, -1) {
			secret(name+"_PASSWORD", parts[2])
		}
	}
	if err := settings(look); err != nil {
		return err
	}
	if len(found) == 0 {
		return nil
	}
	if err := settings(func(name string, value *yaml.Node) {
		if ref, there := found[value.Value]; there && isSecret(name) {
			value.SetString("${" + ref + "}")
			return
		}
		value.Value = credentials.ReplaceAllStringFunc(value.Value, func(all string) string {
			parts := credentials.FindStringSubmatch(all)
			if ref, there := found[parts[2]]; there {
				return parts[1] + "${" + ref + "}" + parts[3]
			}
			return all
		})
	}); err != nil {
		return err
	}
	// It may also be in a command, where it does not stand out.
	return each(root, func(_ string, service *yaml.Node) error {
		for _, name := range []string{"command", "entrypoint", "healthcheck"} {
			text, err := yaml.Marshal(follow(field(service, name)))
			if err != nil {
				return err
			}
			for value := range found {
				if strings.Contains(string(text), value) {
					return password
				}
			}
		}
		return nil
	})
}

// ready are the checks of the databases, by the name of their image. They ask over the
// network, where a database only answers once its first start is over.
var ready = map[string]string{
	"postgres": "pg_isready -h 127.0.0.1", "pgvector": "pg_isready -h 127.0.0.1", "postgis": "pg_isready -h 127.0.0.1",
	"mariadb": "mariadb-admin ping -h 127.0.0.1 || mysqladmin ping -h 127.0.0.1", "mysql": "mysqladmin ping -h 127.0.0.1",
}

// wait starts the programs after their database. Docker would start them again until they
// find it, but VirtualFleet takes one that ends for a failure.
func (m *maker) wait(root *yaml.Node) error {
	databases := map[string]*yaml.Node{}
	if err := each(root, func(name string, service *yaml.Node) error {
		image := field(service, "image")
		if image == nil {
			return nil
		}
		base, _, _ := strings.Cut(image.Value, "@")
		base = path.Base(base)
		base, _, _ = strings.Cut(base, ":")
		check, known := ready[base]
		if !known {
			return nil
		}
		databases[name] = service
		if field(service, "healthcheck") == nil {
			made := mapping("interval", "5s", "timeout", "5s", "retries", "10", "start_period", "2m")
			made.Content = append([]*yaml.Node{scalar("test"), {Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{scalar("CMD-SHELL"), scalar(check)}}}, made.Content...)
			service.Content = append(service.Content, scalar("healthcheck"), made)
		}
		return nil
	}); err != nil || len(databases) == 0 {
		return err
	}
	return each(root, func(name string, service *yaml.Node) error {
		if databases[name] != nil {
			return nil
		}
		settings, err := yaml.Marshal(follow(field(service, "environment")))
		if err != nil {
			return err
		}
		text := reference.ReplaceAllStringFunc(string(settings), func(all string) string {
			return all + " " + m.env[strings.Trim(all, "${}")]
		})
		after := follow(field(service, "depends_on"))
		if after != nil && after.Kind == yaml.SequenceNode {
			made := &yaml.Node{Kind: yaml.MappingNode}
			for _, one := range after.Content {
				made.Content = append(made.Content, scalar(one.Value), mapping("condition", "service_started"))
			}
			after = made
		}
		if after == nil {
			after = &yaml.Node{Kind: yaml.MappingNode}
		}
		for _, database := range slices.Sorted(maps.Keys(databases)) {
			how := follow(field(after, database))
			if how == nil {
				uses := regexp.MustCompile(`(?m)([/@=\s"'])` + regexp.QuoteMeta(database) + `(:\d+|[/"'\s]|$)`)
				if !uses.MatchString(text) || field(databases[database], "depends_on") != nil {
					continue
				}
				how = &yaml.Node{Kind: yaml.MappingNode}
				after.Content = append(after.Content, scalar(database), how)
			}
			if check := field(databases[database], "healthcheck"); field(check, "disable") == nil {
				remove(how, "condition")
				how.Content = append(how.Content, scalar("condition"), scalar("service_healthy"))
			}
		}
		if len(after.Content) > 0 {
			remove(service, "depends_on")
			service.Content = append(service.Content, scalar("depends_on"), after)
		}
		return nil
	})
}

// address uses the address of the app, which knows whether it has a certificate.
func (m *maker) address(root *yaml.Node) {
	var names []string
	for name, value := range m.t.Env {
		if value == "${"+catalog.Domain+"}" {
			names = append(names, regexp.QuoteMeta(name))
		}
	}
	names = append(names, catalog.Domain)
	web := regexp.MustCompile(`https?://\$(\{(` + strings.Join(names, "|") + `)\}|(` + strings.Join(names, "|") + `)\b)(:\d+)?`)
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode && strings.Contains(n.Value, "$") {
			n.Value = web.ReplaceAllString(n.Value, "$${"+catalog.URL+"}")
		}
		for _, one := range n.Content {
			walk(one)
		}
	}
	walk(root)
}
