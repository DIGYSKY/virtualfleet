package main

import (
	"fmt"
	"strings"
)

// Those that r# cannot help are not here: self, super and crate.
var rustWords = reserved(`
	as async await break const continue dyn else enum extern false fn for gen if impl in let loop match
	mod move mut pub ref return static struct trait true type unsafe use where while abstract become
	box do final macro override priv try typeof unsized virtual yield
`)

func rustName(name string) string {
	if rustWords[name] {
		return "r#" + name
	}
	return name
}

func rustType(t Type) string {
	var out string
	switch t.Kind {
	case String:
		out = "String"
	case Integer:
		out = "i64"
	case Number:
		out = "f64"
	case Boolean:
		out = "bool"
	case Any:
		return "serde_json::Value"
	case List:
		out = "Vec<" + rustType(*t.Elem) + ">"
	case Map:
		out = "BTreeMap<String, " + rustType(*t.Elem) + ">"
	case Named, Renamed:
		out = t.Name
	}
	if t.Nullable {
		out = "Option<" + out + ">"
	}
	return out
}

func (w *writer) slashes(indent, text string) {
	if text == "" {
		return
	}
	for _, l := range strings.Split(text, "\n") {
		w.line("%s", strings.TrimRight(indent+"/// "+l, " "))
	}
}

func rustTypes(api API) string {
	var w writer
	w.line("// %s", notice)
	w.line("//! What the API takes and gives.")
	w.line("//!")
	w.line("//! A text that only accepts some values is a `String`, so that a newer server can add one.")
	w.line("//! The fields that this version does not know are in `extra_fields`.")
	w.line("#![allow(clippy::doc_lazy_continuation)]\n")
	w.line("use serde::{Deserialize, Serialize};")
	w.line("use serde_json::{Map, Value};")
	w.line("use std::collections::BTreeMap;\n")
	for _, a := range api.Aliases {
		w.slashes("", about(a.Doc, values(a.Type)))
		w.line("pub type %s = %s;\n", a.Name, rustType(a.Type))
	}
	for _, o := range api.Objects {
		w.slashes("", o.Doc)
		w.line("#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]")
		w.line("#[serde(default)]")
		w.line("pub struct %s {", o.Name)
		for _, f := range o.Fields {
			w.slashes("    ", about(f.Doc, inlineValues(f.Type)))
			kind := rustType(f.Type)
			if !f.Required {
				w.line("    #[serde(skip_serializing_if = \"Option::is_none\")]")
				if !f.Type.Nullable {
					kind = "Option<" + kind + ">"
				}
			}
			w.line("    pub %s: %s,", rustName(f.Name), kind)
		}
		w.line("    /// The other fields. In a request, they are sent as they are.")
		w.line("    #[serde(flatten)]")
		w.line("    pub extra_fields: Map<String, Value>,")
		w.line("}\n")
	}
	for _, m := range api.Methods {
		if len(m.Query) == 0 || m.Name != optionsOwner(m) {
			continue
		}
		w.line("/// What [`crate::Client::%s`] also accepts.", snake(m.Name))
		w.line("#[derive(Clone, Debug, Default)]")
		w.line("pub struct %sOptions {", pascal(m.Name))
		for _, q := range m.Query {
			w.slashes("    ", about(q.Doc, inlineValues(q.Type)))
			kind := rustType(q.Type)
			if !q.Required && q.Type.Kind != List {
				kind = "Option<" + kind + ">"
			}
			w.line("    pub %s: %s,", rustName(q.Name), kind)
		}
		w.line("}\n")
	}
	return strings.TrimSuffix(w.String(), "\n")
}

// inlineValues is empty for an alias, which already tells its values.
func inlineValues(t Type) string {
	if t.Kind == Renamed || t.Kind == List && t.Elem.Kind == Renamed {
		return ""
	}
	return values(t)
}

// optionsOwner is the method whose options m shares: a plan takes those of what it plans.
func optionsOwner(m Method) string {
	name := m.Name
	switch m.Fixed {
	case "dry_run=true":
		name = strings.TrimPrefix(name, "plan")
		name = strings.ToLower(name[:1]) + name[1:]
	case "follow=true":
		name = "get" + strings.TrimPrefix(name, "follow")
	}
	return name
}

func rustClient(api API) string {
	var w writer
	w.line("// %s", notice)
	w.line("#![allow(clippy::doc_lazy_continuation)]\n")
	w.line("use crate::core::{segment, Client, Error, Events, Query};")
	w.line("use crate::types::*;\n")
	w.line("impl Client {")
	for i, m := range api.Methods {
		if i > 0 {
			w.line("")
		}
		w.slashes("    ", m.Doc)
		args := []string{"&self"}
		path := `"` + m.Path + `"`
		if len(m.PathParams) > 0 {
			var parts []string
			text := m.Path
			for _, p := range m.PathParams {
				kind, value := "&str", p.Name
				if p.Type.Kind == Integer {
					kind = "i64"
				}
				if kind == "&str" {
					value = "segment(" + p.Name + ")"
				}
				args = append(args, p.Name+": "+kind)
				text = strings.Replace(text, "{"+p.Name+"}", "{}", 1)
				parts = append(parts, value)
			}
			path = fmt.Sprintf("&format!(%q, %s)", text, strings.Join(parts, ", "))
		}
		body := "None::<&()>"
		if m.Body != nil {
			if m.BodyRequired {
				args, body = append(args, "body: &"+rustType(*m.Body)), "Some(body)"
			} else {
				args, body = append(args, "body: Option<&"+rustType(*m.Body)+">"), "body"
			}
		}
		if len(m.Query) > 0 {
			args = append(args, "options: &"+pascal(optionsOwner(m))+"Options")
		}
		result, call := "()", "nothing"
		switch m.Answer {
		case JSON:
			result, call = rustType(m.Result), "json"
			if m.MayBeEmpty {
				result, call = "Option<"+result+">", "maybe"
			}
		case Text:
			result, call = "String", "text"
		case Bytes:
			result, call = "Vec<u8>", "bytes"
		case Stream:
			result, call = "Events<"+rustType(m.Result)+">", "stream"
		case Nothing:
		}
		w.line("    pub fn %s(%s) -> Result<%s, Error> {", snake(m.Name), strings.Join(args, ", "), result)
		query := "Query::new()"
		if m.Fixed != "" || len(m.Query) > 0 {
			w.line("        let mut query = Query::new();")
			query = "query"
		}
		if m.Fixed != "" {
			name, _, _ := strings.Cut(m.Fixed, "=")
			w.line("        query.add(%q, Some(&true));", name)
		}
		for _, q := range m.Query {
			field := "options." + rustName(q.Name)
			switch {
			case q.Type.Kind == List:
				w.line("        for item in &%s {", field)
				w.line("            query.add(%q, Some(item));", q.Name)
				w.line("        }")
			case q.Required:
				w.line("        query.add(%q, Some(&%s));", q.Name, field)
			default:
				w.line("        query.add(%q, %s.as_ref());", q.Name, field)
			}
		}
		w.line("        self.%s(%q, %s, %s, %s)", call, m.Verb, path, query, body)
		w.line("    }")
	}
	w.line("}")
	return w.String()
}
