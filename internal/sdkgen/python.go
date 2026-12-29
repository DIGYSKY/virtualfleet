package main

import (
	"slices"
	"strings"
)

var pythonWords = reserved(`
	False None True and as assert async await break class continue def del elif else except finally for
	from global if import in is lambda nonlocal not or pass raise return try while with yield
`)

func pythonType(t Type) string {
	var out string
	switch t.Kind {
	case String:
		out = "str"
		if len(t.Values) > 0 {
			out = `Literal["` + strings.Join(t.Values, `", "`) + `"]`
		}
	case Integer:
		out = "int"
	case Number:
		out = "float"
	case Boolean:
		out = "bool"
	case Any:
		return "Any"
	case List:
		out = "list[" + pythonType(*t.Elem) + "]"
	case Map:
		out = "dict[str, " + pythonType(*t.Elem) + "]"
	case Named, Renamed:
		out = t.Name
	}
	if t.Nullable {
		out += " | None"
	}
	return out
}

func (w *writer) hash(indent, text string) {
	if text == "" {
		return
	}
	for _, l := range strings.Split(text, "\n") {
		w.line("%s", strings.TrimRight(indent+"# "+l, " "))
	}
}

func (w *writer) docstring(indent, text string) {
	if text == "" {
		return
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, `\`, `\\`), `"""`, `'''`)
	if strings.HasSuffix(text, `"`) {
		text += " "
	}
	if !strings.Contains(text, "\n") {
		w.line("%s", indent+`"""`+text+`"""`)
		return
	}
	for i, l := range strings.Split(text, "\n") {
		if i == 0 {
			l = `"""` + l
		}
		w.line("%s", strings.TrimRight(indent+l, " "))
	}
	w.line("%s", indent+`"""`)
}

func pythonTypes(api API) string {
	var w writer
	w.line("# %s", notice)
	w.line("\"\"\"What the API takes and gives. These are plain dictionaries: the types only help an editor.\"\"\"\n")
	w.line("from __future__ import annotations\n")
	w.line("from typing import Any, Literal, NotRequired, TypeAlias, TypedDict\n")
	for _, a := range api.Aliases {
		w.hash("", a.Doc)
		w.line("%s: TypeAlias = %s", a.Name, pythonType(a.Type))
	}
	for _, o := range api.Objects {
		w.line("\n")
		special := slices.ContainsFunc(o.Fields, func(f Field) bool { return pythonWords[f.Name] })
		kind := func(f Field) string {
			out := pythonType(f.Type)
			if o.Name == "InstanceChange" { // None goes back to the default value
				out += " | None"
			}
			if f.Required {
				return out
			}
			return "NotRequired[" + out + "]"
		}
		if special { // the only form that accepts any name
			w.hash("", o.Doc)
			w.line("%s = TypedDict(", o.Name)
			w.line("    %q,", o.Name)
			w.line("    {")
			for _, f := range o.Fields {
				w.hash("        ", f.Doc)
				w.line("        %q: %q,", f.Name, strings.ReplaceAll(kind(f), `"`, `'`))
			}
			w.line("    },")
			w.line(")")
			continue
		}
		w.line("class %s(TypedDict):", o.Name)
		w.docstring("    ", o.Doc)
		if o.Doc != "" && len(o.Fields) > 0 {
			w.line("")
		}
		for _, f := range o.Fields {
			w.hash("    ", f.Doc)
			w.line("    %s: %s", f.Name, kind(f))
		}
		if len(o.Fields) == 0 && o.Doc == "" {
			w.line("    pass")
		}
	}
	return w.String()
}

func pythonClient(api API) string {
	var w writer
	w.line("# %s", notice)
	w.line("from __future__ import annotations\n")
	w.line("from collections.abc import Iterator")
	w.line("from typing import Literal\n")
	w.line("from . import types as t")
	w.line("from ._core import Core, segment\n\n")
	w.line("class Client(Core):")
	w.line("    \"\"\"One method for each operation of the API of VirtualFleet.\"\"\"")
	for _, m := range api.Methods {
		args := []string{"self"}
		path := m.Path
		for _, p := range m.PathParams {
			args = append(args, p.Name+": "+pythonRef(p.Type))
			path = strings.Replace(path, "{"+p.Name+"}", "{segment("+p.Name+")}", 1)
		}
		prefix := ""
		if len(m.PathParams) > 0 {
			prefix = "f"
		}
		send := []string{`"` + m.Verb + `"`, prefix + `"` + path + `"`}
		if m.Body != nil {
			if m.BodyRequired {
				args = append(args, "body: "+pythonRef(*m.Body))
			} else {
				args = append(args, "body: "+pythonRef(*m.Body)+" | None = None")
			}
			send = append(send, "body=body")
		}
		var query []string
		if m.Fixed != "" {
			name, _, _ := strings.Cut(m.Fixed, "=")
			query = append(query, `"`+name+`": True`)
		}
		if len(m.Query) > 0 {
			args = append(args, "*")
		}
		for _, q := range m.Query {
			if q.Required {
				args = append(args, q.Name+": "+pythonRef(q.Type))
			} else {
				args = append(args, q.Name+": "+pythonRef(q.Type)+" | None = None")
			}
			query = append(query, `"`+q.Name+`": `+q.Name)
		}
		if len(query) > 0 {
			send = append(send, "query={"+strings.Join(query, ", ")+"}")
		}
		result, call := "None", "_json"
		switch m.Answer {
		case JSON:
			result = pythonRef(m.Result)
			if m.MayBeEmpty {
				result += " | None"
			}
		case Text:
			result, call = "str", "_text"
		case Bytes:
			result, call = "bytes", "_bytes"
		case Stream:
			result, call = "Iterator["+pythonRef(m.Result)+"]", "_stream"
		case Nothing:
		}
		w.line("\n    def %s(", snake(m.Name))
		for _, a := range args {
			w.line("        %s,", a)
		}
		w.line("    ) -> %s:", result)
		w.docstring("        ", about(m.Doc, queryDoc(m)))
		back := "return "
		if m.Answer == Nothing {
			back = ""
		}
		w.line("        %sself.%s(%s)", back, call, strings.Join(send, ", "))
	}
	return w.String()
}

// pythonRef is a type seen from the module of the client.
func pythonRef(t Type) string {
	if t.Kind == Named || t.Kind == Renamed {
		return "t." + t.Name
	}
	if t.Kind == List {
		return "list[" + pythonRef(*t.Elem) + "]"
	}
	return pythonType(t)
}

// queryDoc describes the parameters that have a description.
func queryDoc(m Method) string {
	var out string
	for _, q := range m.Query {
		if q.Doc != "" {
			out += "\n`" + q.Name + "`: " + q.Doc
		}
	}
	return out
}
