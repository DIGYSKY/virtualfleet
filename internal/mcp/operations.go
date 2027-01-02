package mcp

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"go.yaml.in/yaml/v3"

	contract "github.com/DIGYSKY/virtualfleet/api"
	"github.com/DIGYSKY/virtualfleet/internal/api"
)

// parameter is what an operation takes in its address.
type parameter struct {
	Name        string `yaml:"name"`
	In          string `yaml:"in"`
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
	Schema      any    `yaml:"schema"`
	Ref         string `yaml:"$ref"`
}

// operation is a request of the API that an agent may make.
type operation struct {
	ID          string `yaml:"operationId"`
	Summary     string `yaml:"summary"`
	Description string `yaml:"description"`
	Parameters  []parameter
	Body        struct {
		Required bool `yaml:"required"`
		Content  map[string]struct {
			Schema any `yaml:"schema"`
		} `yaml:"content"`
	} `yaml:"requestBody"`

	method, path string
	needs        api.Need
	words        struct{ id, name, fields, deeper, text []string } // for the search
}

// contractData is the contract of the API, once read.
type contractData struct {
	operations []operation
	schemas    map[string]any
}

// unfit holds what makes no sense in an answer that is read at once: a stream, or a file.
var unfit = []string{"follow", "download"}

var readContract = sync.OnceValues(func() (*contractData, error) {
	var spec struct {
		Paths      map[string]map[string]yaml.Node `yaml:"paths"`
		Components struct {
			Parameters map[string]parameter `yaml:"parameters"`
			Schemas    map[string]any       `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(contract.OpenAPI, &spec); err != nil {
		return nil, fmt.Errorf("read the contract of the API: %w", err)
	}
	needs := api.NeedsOfAgents()
	out := &contractData{schemas: spec.Components.Schemas}
	for path, methods := range spec.Paths {
		var shared []parameter
		if node, ok := methods["parameters"]; ok {
			if err := node.Decode(&shared); err != nil {
				return nil, err
			}
		}
		for method, node := range methods {
			if method == "parameters" {
				continue
			}
			var op operation
			if err := node.Decode(&op); err != nil {
				return nil, err
			}
			need, open := needs[op.ID]
			if !open || op.ID == "streamEvents" {
				continue
			}
			op.method, op.path, op.needs = strings.ToUpper(method), path, need
			all := slices.Concat(shared, op.Parameters)
			op.Parameters = nil
			for _, p := range all {
				if p.Ref != "" {
					p = spec.Components.Parameters[p.Ref[strings.LastIndex(p.Ref, "/")+1:]]
				}
				if (p.In == "path" || p.In == "query") && !slices.Contains(unfit, p.Name) {
					op.Parameters = append(op.Parameters, p)
				}
			}
			op.words.id, op.words.name = wordsOf(strings.Replace(op.ID, "backUp", "backup", 1)), wordsOf(op.Summary)
			op.words.deeper, op.words.text = wordsOf(op.path), wordsOf(op.Description)
			if content, ok := op.Body.Content["application/json"]; ok {
				body, _ := out.body(content.Schema, "")
				fields, _ := body["properties"].(map[string]any)
				for name, value := range fields {
					op.words.fields = append(op.words.fields, wordsOf(name)...)
					op.words.deeper = append(op.words.deeper, inside(value)...)
				}
			}
			out.operations = append(out.operations, op)
		}
	}
	slices.SortFunc(out.operations, func(a, b operation) int {
		return cmp.Or(strings.Compare(a.path, b.path), strings.Compare(a.method, b.method))
	})
	return out, nil
})

func (c *contractData) find(id string) (operation, error) {
	for _, op := range c.operations {
		if op.ID == id {
			return op, nil
		}
	}
	return operation{}, fmt.Errorf("no operation %q is open to an agent: find_operations lists those that are", id)
}

// same gives the words of the contract for those that an agent may use instead.
var same = map[string]string{
	"update": "change", "modify": "change", "edit": "change", "configure": "change", "resize": "change",
	"remove": "delete", "destroy": "delete", "new": "create",
	"container": "instance", "containers": "instance", "vm": "instance", "vms": "instance", "machine": "instance",
	"application": "app", "applications": "app", "config": "settings", "configuration": "settings",
	"publish": "entrypoint", "site": "entrypoint", "website": "entrypoint", "expose": "entrypoint",
	"variable": "env", "environment": "env", "rollback": "restore", "reboot": "restart", "ram": "memory", "cpu": "vcpu",
}

const maxFound = 10 // operations, when an agent searches

// empty words say nothing of what is looked for.
var empty = []string{"a", "an", "the", "of", "to", "for", "in", "on", "with", "my", "and", "or", "all", "how", "do", "i", "its", "add"}

// wordsOf cuts a text, or a name such as changeInstance or log_size, into words in lower case.
func wordsOf(text string) []string {
	var apart strings.Builder
	before := ' '
	for _, r := range text {
		if unicode.IsUpper(r) && unicode.IsLower(before) {
			apart.WriteByte(' ')
		}
		apart.WriteRune(r)
		before = r
	}
	words := strings.FieldsFunc(strings.ToLower(apart.String()), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return slices.DeleteFunc(words, func(word string) bool { return slices.Contains(empty, word) })
}

// verbs say what is done, which many operations do to something else.
var verbs = []string{"list", "get", "show", "read", "create", "change", "delete", "set", "start", "stop", "restart", "check"}

// How much a word counts, from where it is.
const (
	inID     = 7
	inName   = 6
	inField  = 4 // what the body holds at once, such as the memory of an instance
	isVerb   = 3 // in the ID
	inDeeper = 2 // the path, or what the fields hold in turn
	inText   = 1
)

func (op operation) score(words []string) int {
	total := 0
	for _, word := range words {
		one := strings.TrimSuffix(word, "s")
		other := strings.TrimSuffix(cmp.Or(same[word], same[one], one), "s")
		has := func(list []string) bool {
			return slices.ContainsFunc(list, func(w string) bool {
				w = strings.TrimSuffix(w, "s")
				return w == one || w == other || len(one) > 3 && strings.HasPrefix(w, one)
			})
		}
		switch {
		case slices.Contains(verbs, other):
			if has(op.words.id) {
				total += isVerb
			}
		case has(op.words.id):
			total += inID
		case has(op.words.name):
			total += inName
		case has(op.words.fields):
			total += inField
		case has(op.words.deeper):
			total += inDeeper
		case has(op.words.text):
			total += inText
		}
	}
	return total
}

// rank puts the instances first, when several operations fit as well.
func (op operation) rank() int {
	if strings.HasPrefix(op.path, "/instances") {
		return 0
	}
	return 1
}

// search returns the operations that fit best.
func (c *contractData) search(text string) []operation {
	words := wordsOf(text)
	type found struct {
		operation
		score int
	}
	var fit []found
	best := 0
	for _, op := range c.operations {
		if score := op.score(words); score > 0 {
			fit, best = append(fit, found{op, score}), max(best, score)
		}
	}
	// What fits much less is about something else.
	fit = slices.DeleteFunc(fit, func(one found) bool { return one.score*4 < best*3 })
	slices.SortStableFunc(fit, func(a, b found) int {
		return cmp.Or(b.score-a.score, cmp.Compare(a.rank(), b.rank()))
	})
	out := make([]operation, 0, maxFound)
	for _, one := range fit[:min(len(fit), maxFound)] {
		out = append(out, one.operation)
	}
	return out
}

// names returns the names of all the operations, by what they are about.
func (c *contractData) names() map[string][]string {
	out := map[string][]string{}
	for _, op := range c.operations {
		about, _, _ := strings.Cut(strings.TrimPrefix(op.path, "/"), "/")
		out[about] = append(out[about], op.ID)
	}
	return out
}

const maxDepth = 6 // of the schemas in one another

// resolve puts the schemas in the place of their names.
func (c *contractData) resolve(schema any, depth int) any {
	switch schema := schema.(type) {
	case map[string]any:
		if ref, ok := schema["$ref"].(string); ok {
			name := ref[strings.LastIndex(ref, "/")+1:]
			if depth >= maxDepth {
				return map[string]any{"description": "a " + name}
			}
			return c.resolve(c.schemas[name], depth+1)
		}
		out := map[string]any{}
		for key, value := range schema {
			if !strings.HasPrefix(key, "x-") {
				out[key] = c.resolve(value, depth)
			}
		}
		return out
	case []any:
		out := make([]any, len(schema))
		for i, value := range schema {
			out[i] = c.resolve(value, depth)
		}
		return out
	default:
		return schema
	}
}

// body returns the schema of a body as an agent may use it: in one piece, without what is
// closed to it, which is returned apart, and without what only the other type of instance has.
func (c *contractData) body(schema any, kind string) (out map[string]any, closed []string) {
	other := map[string]string{"vm": "Container only", "ctr": "VM only"}[kind]
	var clean func(any, []string) any
	clean = func(value any, path []string) any {
		if list, ok := value.([]any); ok {
			out := make([]any, len(list))
			for i, one := range list {
				out[i] = clean(one, path)
			}
			return out
		}
		of, ok := value.(map[string]any)
		if !ok {
			return value
		}
		of = joined(of)
		fields, ok := of["properties"].(map[string]any)
		for key, one := range of {
			if key != "properties" {
				of[key] = clean(one, path)
			}
		}
		if !ok {
			return of
		}
		kept := map[string]any{}
		for name, field := range fields {
			at := append(slices.Clone(path), name)
			if api.ClosedToAgents(at...) {
				closed = append(closed, strings.Join(at, "."))
				continue
			}
			one, _ := clean(field, at).(map[string]any)
			about, _ := one["description"].(string)
			if one["readOnly"] == true || other != "" && strings.HasPrefix(about, other) {
				continue
			}
			if kind != "" && about != "" {
				one["description"] = strings.TrimPrefix(strings.TrimPrefix(about, "VM only. "), "Container only. ")
			}
			kept[name] = one
		}
		of["properties"] = kept
		return of
	}
	out, _ = clean(c.resolve(schema, 0), nil).(map[string]any)
	slices.Sort(closed)
	return out, closed
}

// joined puts together the parts of a schema that has to fit all of them.
func joined(schema map[string]any) map[string]any {
	out := maps.Clone(schema)
	parts, _ := schema["allOf"].([]any)
	delete(out, "allOf")
	for _, part := range parts {
		part, _ := part.(map[string]any)
		for key, value := range joined(part) {
			switch before := out[key].(type) {
			case nil:
				out[key] = value
			case map[string]any:
				both := maps.Clone(before)
				if value, ok := value.(map[string]any); ok {
					maps.Copy(both, value)
				}
				out[key] = both
			case []any:
				if value, ok := value.([]any); ok {
					out[key] = slices.Concat(before, value)
				}
			}
		}
	}
	return out
}

// inside returns the words of the names of the fields that a schema holds.
func inside(schema any) []string {
	var out []string
	of, _ := schema.(map[string]any)
	fields, _ := of["properties"].(map[string]any)
	for name, value := range fields {
		out = append(append(out, wordsOf(name)...), inside(value)...)
	}
	if items, ok := of["items"]; ok {
		out = append(out, inside(items)...)
	}
	return out
}

// only keeps some fields of a body, wherever they are in it.
func only(schema map[string]any, wanted []string) map[string]any {
	fields, _ := schema["properties"].(map[string]any)
	kept := map[string]any{}
	for name, value := range fields {
		if slices.Contains(wanted, name) {
			kept[name] = value
		} else if one, ok := value.(map[string]any); ok {
			if one = only(one, wanted); one != nil {
				kept[name] = one
			}
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return map[string]any{"type": "object", "properties": kept}
}

const maxBodyShown = 4000 // bytes, before a body is shortened

// brief tells a schema in a few words: its type, its values, and the start of what it is.
func brief(schema any) any {
	of, _ := schema.(map[string]any)
	if fields, ok := of["properties"].(map[string]any); ok {
		out := map[string]any{}
		for name, value := range fields {
			out[name] = brief(value)
		}
		return out
	}
	kind, _ := of["type"].(string)
	if items, ok := of["items"].(map[string]any); ok {
		if _, ok := items["properties"]; ok {
			return []any{brief(items)}
		}
		kind, _ = items["type"].(string)
		kind = "list of " + kind
	}
	if values, ok := of["enum"].([]any); ok {
		kind = strings.Trim(fmt.Sprint(values), "[]")
		kind = strings.ReplaceAll(kind, " ", "|")
	}
	if value, ok := of["default"]; ok {
		kind += fmt.Sprintf(", %v by default", value)
	}
	about, _ := of["description"].(string)
	about = strings.Join(strings.Fields(about), " ")
	start := ""
	for _, prefix := range []string{"VM only. ", "Container only. "} {
		if rest, ok := strings.CutPrefix(about, prefix); ok {
			start, about = prefix, rest
		}
	}
	if end := strings.Index(about, ". "); end > 0 {
		about = about[:end] + ". (...)"
	}
	return strings.TrimSuffix(kind+": "+start+about, ": ")
}

// describe says what there is to know before calling an operation.
func (c *contractData) describe(op operation, kind string, fields []string) (map[string]any, error) {
	if kind != "" && kind != "vm" && kind != "ctr" {
		return nil, fmt.Errorf("the type is vm or ctr, not %q", kind)
	}
	out := map[string]any{"operation": op.ID, "summary": op.Summary}
	if op.Description != "" {
		out["description"] = op.Description
	}
	parameters := []map[string]any{}
	for _, p := range op.Parameters {
		one := map[string]any{"name": p.Name, "required": p.Required, "schema": c.resolve(p.Schema, 0)}
		if p.Description != "" {
			one["description"] = p.Description
		}
		parameters = append(parameters, one)
	}
	out["parameters"] = parameters
	content, ok := op.Body.Content["application/json"]
	if !ok {
		return out, nil
	}
	body, closed := c.body(content.Schema, kind)
	out["body"], out["body_required"] = body, op.Body.Required
	if len(closed) > 0 {
		out["closed"] = map[string]any{"fields": closed, "why": "you cannot give them, even with an approval: ask a person to do it"}
	}
	if len(fields) > 0 {
		if body = only(body, fields); body == nil {
			return nil, fmt.Errorf("%s has none of these fields that you may give", op.ID)
		}
		out["body"] = body
		return out, nil
	}
	data, err := json.Marshal(body)
	if err == nil && len(data) > maxBodyShown {
		out["body"] = brief(body)
		if required, ok := body["required"]; ok {
			out["required_fields"] = required
		}
		if about, ok := body["description"]; ok {
			out["about_body"] = about
		}
		out["more"] = "this body is shortened: call describe_operation again with fields, to read everything about the ones that you need, or with the type of the instance"
	}
	return out, err
}

// address fills in the address of an operation.
func (op operation) address(given map[string]any, dryRun bool) (string, error) {
	path, query := op.path, url.Values{}
	for name := range given {
		if !slices.ContainsFunc(op.Parameters, func(p parameter) bool { return p.Name == name }) {
			return "", fmt.Errorf("%s has no parameter %q: describe_operation lists them", op.ID, name)
		}
	}
	for _, p := range op.Parameters {
		value, ok := given[p.Name]
		if p.Name == "dry_run" && dryRun {
			value, ok = true, true
		}
		if !ok || value == nil {
			if p.Required {
				return "", fmt.Errorf("%s needs the parameter %q", op.ID, p.Name)
			}
			continue
		}
		values, err := written(value)
		if err != nil {
			return "", fmt.Errorf("the parameter %q: %w", p.Name, err)
		}
		if seconds, err := strconv.Atoi(values[0]); p.Name == "wait" && err == nil && seconds > maxWait {
			values = []string{strconv.Itoa(maxWait)}
		}
		if p.In == "query" {
			query[p.Name] = values
			continue
		}
		if len(values) != 1 || values[0] == "" || strings.Trim(values[0], ".") == "" {
			return "", fmt.Errorf("the parameter %q cannot be %q", p.Name, strings.Join(values, ","))
		}
		path = strings.ReplaceAll(path, "{"+p.Name+"}", url.PathEscape(values[0]))
	}
	if dryRun && !query.Has("dry_run") {
		return "", fmt.Errorf("%s has no dry run: when it needs an approval, the person who accepts sees what it would do", op.ID)
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	return path, nil
}

// written gives a value as an address holds it.
func written(value any) ([]string, error) {
	switch value := value.(type) {
	case string:
		return []string{value}, nil
	case bool:
		return []string{strconv.FormatBool(value)}, nil
	case float64:
		return []string{strconv.FormatFloat(value, 'f', -1, 64)}, nil
	case json.Number:
		return []string{value.String()}, nil
	case []any:
		var out []string
		for _, one := range value {
			text, err := written(one)
			if err != nil {
				return nil, err
			}
			out = append(out, text...)
		}
		return out, nil
	default:
		return nil, errors.New("give a text, a number, a boolean or a list of them")
	}
}
