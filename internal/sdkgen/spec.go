package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// What follows is the part of OpenAPI that api/openapi.yaml uses. Anything else is an error:
// it must not be left out of the SDKs in silence.

type document struct {
	Paths      ordered[yaml.Node] `yaml:"paths"`
	Components struct {
		Parameters map[string]parameter `yaml:"parameters"`
		Responses  map[string]response  `yaml:"responses"`
		Schemas    ordered[schema]      `yaml:"schemas"`
	} `yaml:"components"`
}

type operation struct {
	ID          string `yaml:"operationId"`
	Summary     string `yaml:"summary"`
	Description string `yaml:"description"`
	Parameters  []parameter
	RequestBody *struct {
		Required bool             `yaml:"required"`
		Content  map[string]media `yaml:"content"`
	} `yaml:"requestBody"`
	Responses ordered[response] `yaml:"responses"`
}

type parameter struct {
	Ref         string `yaml:"$ref"`
	Name        string `yaml:"name"`
	In          string `yaml:"in"`
	Required    bool   `yaml:"required"`
	Description string `yaml:"description"`
	Schema      schema `yaml:"schema"`
}

type response struct {
	Ref     string           `yaml:"$ref"`
	Content map[string]media `yaml:"content"`
}

type media struct {
	Schema schema `yaml:"schema"`
}

type schema struct {
	Ref         string          `yaml:"$ref"`
	Type        string          `yaml:"type"`
	Format      string          `yaml:"format"`
	Description string          `yaml:"description"`
	Enum        []string        `yaml:"enum"`
	Nullable    bool            `yaml:"nullable"`
	Required    []string        `yaml:"required"`
	Properties  ordered[schema] `yaml:"properties"`
	Items       *schema         `yaml:"items"`
	AllOf       []schema        `yaml:"allOf"`
	OneOf       []schema        `yaml:"oneOf"`
	AnyOf       []schema        `yaml:"anyOf"`
	Additional  yaml.Node       `yaml:"additionalProperties"`
	GoName      string          `yaml:"x-go-type-name"`
}

// ordered is a mapping that keeps the order of the file.
type ordered[T any] []entry[T]

type entry[T any] struct {
	Key   string
	Value T
}

func (o *ordered[T]) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a mapping was expected", node.Line)
	}
	for i := 0; i < len(node.Content); i += 2 {
		item := entry[T]{Key: node.Content[i].Value}
		if err := node.Content[i+1].Decode(&item.Value); err != nil {
			return err
		}
		*o = append(*o, item)
	}
	return nil
}

func (o ordered[T]) get(key string) (T, bool) {
	for _, e := range o {
		if e.Key == key {
			return e.Value, true
		}
	}
	var none T
	return none, false
}

// API is what the SDKs are written from.
type API struct {
	Objects []Object // structures
	Aliases []Alias  // the other named types
	Methods []Method
}

// Object is a structure of the API.
type Object struct {
	Name, Doc string
	Fields    []Field
}

// Field belongs to an object, or is a parameter of a request.
type Field struct {
	Name, Doc string
	Type      Type
	Required  bool
}

// Alias is a named type that is not a structure, such as a list of accepted values.
type Alias struct {
	Name, Doc string
	Type      Type
}

// Kind is a family of types.
type Kind int

// The families of types.
const (
	String Kind = iota
	Integer
	Number
	Boolean
	Any
	List    // of Elem
	Map     // from a string to Elem
	Named   // an object
	Renamed // an alias, whose type is Elem
)

// Type is the type of a value.
type Type struct {
	Kind     Kind
	Name     string // of an object or of an alias
	Elem     *Type
	Values   []string // that a string accepts today
	Nullable bool
}

// Answer is the form of what a method returns.
type Answer int

// The forms of an answer.
const (
	Nothing Answer = iota
	JSON
	Text
	Bytes
	Stream // of server-sent events
)

// Method is a method of the clients.
type Method struct {
	Name         string // in camel case
	Verb, Path   string
	Doc          string
	PathParams   []Field
	Body         *Type
	BodyRequired bool
	Query        []Field
	Fixed        string // a query that is always sent
	Answer       Answer
	Result       Type // of the answer, or of each item of a stream
	MayBeEmpty   bool // the server may answer without a result
}

// left out: a token cannot use them, or they are not requests like the others.
var skipped = []string{
	"openConsole", // a WebSocket
	// The session of a browser.
	"setUp", "getSetupCode", "readInvitation", "acceptInvitation", "openSession", "closeSession",
	"changePassword", "prepareTotp", "enableTotp", "disableTotp", "knock",
}

// What each event of a stream holds: OpenAPI cannot tell it.
var streams = map[string]string{
	"streamEvents": "Event", "getLogs": "LogLine", "getScriptLog": "LogLine", "getReleaseLog": "LogLine", "getExecutionLog": "LogLine",
}

type reader struct {
	doc   document
	api   API
	names map[string]bool
	err   error
}

func (r *reader) fail(format string, args ...any) {
	if r.err == nil {
		r.err = fmt.Errorf(format, args...)
	}
}

// Read gives what the SDKs need to know of an OpenAPI file.
func Read(file string) (API, error) {
	data, err := os.ReadFile(file) //nolint:gosec // the file that the developer gives
	if err != nil {
		return API{}, err
	}
	r := reader{names: map[string]bool{}}
	if err := yaml.Unmarshal(data, &r.doc); err != nil {
		return API{}, err
	}
	for _, s := range r.doc.Components.Schemas {
		r.names[s.Key] = true
	}
	for _, s := range r.doc.Components.Schemas {
		if isObject(s.Value) {
			r.object(s.Key, s.Value)
			continue
		}
		r.api.Aliases = append(r.api.Aliases, Alias{Name: s.Key, Doc: clean(s.Value.Description), Type: r.typeOf(s.Key, s.Value)})
	}
	left := slices.Clone(skipped)
	for _, path := range r.doc.Paths {
		var shared struct {
			Parameters []parameter `yaml:"parameters"`
		}
		if err := path.Value.Decode(&shared); err != nil {
			return API{}, err
		}
		var verbs ordered[yaml.Node]
		if err := path.Value.Decode(&verbs); err != nil {
			return API{}, err
		}
		for _, verb := range verbs {
			if verb.Key == "parameters" {
				continue
			}
			var op operation
			if err := verb.Value.Decode(&op); err != nil {
				return API{}, err
			}
			if i := slices.Index(left, op.ID); i >= 0 {
				left = slices.Delete(left, i, i+1)
				continue
			}
			op.Parameters = append(slices.Clone(shared.Parameters), op.Parameters...)
			r.operation(strings.ToUpper(verb.Key), path.Key, op)
		}
	}
	if len(left) > 0 {
		r.fail("not in the API any more: %s", strings.Join(left, ", "))
	}
	return r.api, r.err
}

func isObject(s schema) bool {
	return len(s.Properties) > 0 || len(s.AllOf) > 1 || s.Type == "object" && !isMap(s)
}

func isMap(s schema) bool {
	return s.Additional.Kind == yaml.MappingNode || s.Additional.Value == "true"
}

func last(ref string) string { return ref[strings.LastIndex(ref, "/")+1:] }

// clean gives a description on lines without spaces around.
func clean(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, "\n")
}

func (r *reader) object(name string, s schema) {
	r.api.Objects = append(r.api.Objects, Object{Name: name, Doc: clean(s.Description)})
	at := len(r.api.Objects) - 1 // the objects inside come after
	fields := r.fields(name, s)
	for _, required := range requiredBy(s) {
		i := slices.IndexFunc(fields, func(f Field) bool { return f.Name == required })
		if i < 0 {
			r.fail("%s requires %s, which it does not have", name, required)
			continue
		}
		fields[i].Required = true
	}
	r.api.Objects[at].Fields = fields
}

// requiredBy also gives what a part of allOf requires from another part.
func requiredBy(s schema) []string {
	out := slices.Clone(s.Required)
	for _, part := range s.AllOf {
		out = append(out, requiredBy(part)...)
	}
	return out
}

// fields also gives those of the schemas that allOf brings together.
func (r *reader) fields(owner string, s schema) []Field {
	var out []Field
	for _, part := range s.AllOf {
		from := owner
		if part.Ref != "" {
			from = last(part.Ref)
			part, _ = r.doc.Components.Schemas.get(from)
		}
		for _, f := range r.fields(from, part) {
			if !slices.ContainsFunc(out, func(o Field) bool { return o.Name == f.Name }) {
				out = append(out, f)
			}
		}
	}
	for _, p := range s.Properties {
		out = append(out, Field{
			Name: p.Key, Doc: clean(p.Value.Description),
			Type: r.typeOf(owner+pascal(p.Key), p.Value), Required: slices.Contains(s.Required, p.Key),
		})
	}
	return out
}

// typeOf gives the type of a schema. An object without a name gets the one that is given.
func (r *reader) typeOf(name string, s schema) Type {
	out := Type{Nullable: s.Nullable}
	switch {
	case s.Ref != "":
		target, found := r.doc.Components.Schemas.get(last(s.Ref))
		if !found {
			r.fail("%s: no schema %s", name, s.Ref)
			return out
		}
		out.Name = last(s.Ref)
		if isObject(target) {
			out.Kind = Named
			return out
		}
		elem := r.typeOf(out.Name, target)
		out.Kind, out.Elem = Renamed, &elem
	case len(s.OneOf) > 0 || len(s.AnyOf) > 0:
		r.fail("%s: oneOf and anyOf are not supported here", name)
	case len(s.AllOf) == 1 && len(s.Properties) == 0: // a reference with its own description
		inner := r.typeOf(name, s.AllOf[0])
		inner.Nullable = inner.Nullable || s.Nullable
		return inner
	case isObject(s):
		if s.GoName != "" {
			name = s.GoName
		}
		out.Kind, out.Name = Named, name
		if slices.ContainsFunc(r.api.Objects, func(o Object) bool { return o.Name == name }) {
			return out // allOf brought it to another object
		}
		if r.names[name] {
			r.fail("two types are called %s", name)
		}
		r.object(name, s)
	case s.Type == "object":
		elem := Type{Kind: Any}
		if s.Additional.Kind == yaml.MappingNode {
			var inner schema
			if err := s.Additional.Decode(&inner); err != nil {
				r.fail("%s: %w", name, err)
			}
			elem = r.typeOf(name+"Value", inner)
		}
		out.Kind, out.Elem = Map, &elem
	case s.Type == "array":
		elem := r.typeOf(name+"Item", *s.Items)
		out.Kind, out.Elem = List, &elem
	case s.Type == "string":
		out.Kind, out.Values = String, s.Enum
	case s.Type == "integer":
		out.Kind = Integer
	case s.Type == "number":
		out.Kind = Number
	case s.Type == "boolean":
		out.Kind = Boolean
	case s.Type == "":
		out.Kind = Any
	default:
		r.fail("%s: unknown type %q", name, s.Type)
	}
	return out
}

// operation gives one method, or two when the same address does two things: a method that
// only plans for each one that accepts dry_run, and one that follows for each log.
func (r *reader) operation(verb, path string, op operation) {
	m := Method{Name: op.ID, Verb: verb, Path: path, Doc: op.Summary + "."}
	if op.Description != "" {
		m.Doc += "\n\n" + clean(op.Description)
	}
	plans, follows := false, false
	for _, p := range op.Parameters {
		if p.Ref != "" {
			p = r.doc.Components.Parameters[last(p.Ref)]
		}
		field := Field{Name: p.Name, Doc: clean(p.Description), Required: p.Required, Type: r.typeOf(pascal(op.ID)+pascal(p.Name), p.Schema)}
		switch {
		case p.In == "path":
			m.PathParams = append(m.PathParams, field)
		case p.In != "query":
			r.fail("%s: a parameter in %s is not supported here", op.ID, p.In)
		case p.Name == "dry_run":
			plans = true
		case p.Name == "follow":
			follows = true
		case p.Name == "download": // the whole log as a file, which `tail` replaces
		default:
			m.Query = append(m.Query, field)
		}
	}
	if op.RequestBody != nil {
		content, found := op.RequestBody.Content["application/json"]
		if !found {
			r.fail("%s: the body is not JSON", op.ID)
		}
		body := r.typeOf(pascal(op.ID)+"Body", content.Schema)
		m.Body, m.BodyRequired = &body, op.RequestBody.Required
	}
	r.answer(&m, op, plans)
	r.api.Methods = append(r.api.Methods, m)
	if plans {
		plan := m
		plan.Name = "plan" + strings.ToUpper(m.Name[:1]) + m.Name[1:]
		plan.Doc = "Tell what " + m.Name + " would do, changing nothing."
		plan.Fixed, plan.Answer, plan.Result, plan.MayBeEmpty = "dry_run=true", JSON, Type{Kind: Named, Name: "Plan"}, false
		r.api.Methods = append(r.api.Methods, plan)
	}
	if follows {
		follow := m
		follow.Name = "follow" + strings.TrimPrefix(m.Name, "get")
		follow.Doc = "Read the same lines as " + m.Name + ", then the next ones as they come."
		follow.Fixed, follow.Answer, follow.Result = "follow=true", Stream, Type{Kind: Named, Name: streams[op.ID]}
		r.api.Methods = append(r.api.Methods, follow)
	}
}

func (r *reader) answer(m *Method, op operation, plans bool) {
	found, empty := false, false
	for _, status := range op.Responses {
		if status.Key == "default" {
			continue
		}
		answer := status.Value
		if answer.Ref != "" {
			answer = r.doc.Components.Responses[last(answer.Ref)]
		}
		if len(answer.Content) == 0 {
			empty = true
			continue
		}
		if _, text := answer.Content["text/event-stream"]; text && streams[op.ID] == "" {
			r.fail("%s: what do its events hold?", op.ID)
		}
		content, isJSON := answer.Content["application/json"]
		if isJSON {
			result := content.Schema
			if len(result.OneOf) > 0 { // the plan, or the result
				result.OneOf = slices.DeleteFunc(slices.Clone(result.OneOf), func(s schema) bool { return last(s.Ref) == "Plan" })
				if len(result.OneOf) == 1 {
					result = result.OneOf[0]
				}
			}
			if plans && last(result.Ref) == "Plan" {
				continue
			}
			if found {
				r.fail("%s: several results", op.ID)
			}
			m.Answer, m.Result, found = JSON, r.typeOf(pascal(op.ID)+"Result", result), true
			continue
		}
		found = true
		switch {
		case streams[op.ID] != "":
			m.Answer, m.Result = Stream, Type{Kind: Named, Name: streams[op.ID]}
		case content.Schema.Format == "binary" || answer.Content["application/octet-stream"].Schema.Type != "":
			m.Answer = Bytes
		default:
			m.Answer = Text
		}
	}
	m.MayBeEmpty = found && empty
}
