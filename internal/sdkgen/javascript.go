package main

import (
	"fmt"
	"strings"
)

func scriptPath(m Method) string {
	path := m.Path
	for _, p := range m.PathParams {
		path = strings.Replace(path, "{"+p.Name+"}", "${segment("+camel(p.Name)+")}", 1)
	}
	return "`" + path + "`"
}

func javascriptClient(api API) string {
	var w writer
	w.line("// %s", notice)
	w.line("import { Core, segment } from \"./core.js\";\n")
	w.line("export class Client extends Core {")
	for i, m := range api.Methods {
		if i > 0 {
			w.line("")
		}
		var args, options []string
		for _, p := range m.PathParams {
			args = append(args, camel(p.Name))
		}
		if m.Body != nil {
			args = append(args, "body")
			options = append(options, "body")
		}
		args = append(args, "options = {}")
		var query []string
		if m.Fixed != "" {
			name, value, _ := strings.Cut(m.Fixed, "=")
			query = append(query, name+": "+value)
		}
		for _, q := range m.Query {
			query = append(query, q.Name+": options."+q.Name)
		}
		if len(query) > 0 {
			options = append(options, "query: { "+strings.Join(query, ", ")+" }")
		}
		options = append(options, "signal: options.signal")
		send := map[Answer]string{Nothing: "json", JSON: "json", Text: "text", Bytes: "bytes", Stream: "stream"}[m.Answer]
		w.line("  %s(%s) {", m.Name, strings.Join(args, ", "))
		w.line("    return this.%s(%q, %s, { %s });", send, m.Verb, scriptPath(m), strings.Join(options, ", "))
		w.line("  }")
	}
	w.line("}")
	return w.String()
}

func scriptType(t Type) string {
	var out string
	switch t.Kind {
	case String:
		out = "string"
		if len(t.Values) > 0 {
			out = `"` + strings.Join(t.Values, `" | "`) + `"`
		}
	case Integer, Number:
		out = "number"
	case Boolean:
		out = "boolean"
	case Any:
		return "unknown"
	case List:
		out = "Array<" + scriptType(*t.Elem) + ">"
	case Map:
		out = "Record<string, " + scriptType(*t.Elem) + ">"
	case Named, Renamed:
		out = t.Name
	}
	if t.Nullable {
		out += " | null"
	}
	return out
}

func javascriptTypes(api API) string {
	var w writer
	w.line("// %s", notice)
	w.line("import { Core, type OrNull, type RequestOptions } from \"./core.js\";\n")
	for _, a := range api.Aliases {
		w.block("", a.Doc)
		w.line("export type %s = %s;\n", a.Name, scriptType(a.Type))
	}
	for _, o := range api.Objects {
		w.block("", o.Doc)
		w.line("export interface %s {", o.Name)
		for _, f := range o.Fields {
			w.block("  ", f.Doc)
			mark := "?"
			if f.Required {
				mark = ""
			}
			w.line("  %s%s: %s;", f.Name, mark, scriptType(f.Type))
		}
		w.line("}\n")
	}
	w.line("export class Client extends Core {")
	for i, m := range api.Methods {
		if i > 0 {
			w.line("")
		}
		w.block("  ", m.Doc)
		var args []string
		for _, p := range m.PathParams {
			args = append(args, camel(p.Name)+": "+scriptType(p.Type))
		}
		needed := false
		var options []string
		for _, q := range m.Query {
			mark := "?"
			if q.Required {
				mark, needed = "", true
			}
			options = append(options, fmt.Sprintf("%s%s: %s", q.Name, mark, scriptType(q.Type)))
		}
		if m.Body != nil {
			mark := "?"
			if m.BodyRequired {
				mark = ""
			}
			args = append(args, "body"+mark+": "+changeType(*m.Body))
		}
		mark, kind := "?", "RequestOptions"
		if needed {
			mark = ""
		}
		if len(options) > 0 {
			kind += " & { " + strings.Join(options, "; ") + " }"
		}
		args = append(args, "options"+mark+": "+kind)
		w.line("  %s(%s): %s;", m.Name, strings.Join(args, ", "), scriptResult(m))
	}
	w.line("}")
	return w.String()
}

// changeType lets null through in a change of settings, where it means the default value.
func changeType(t Type) string {
	if t.Name == "InstanceChange" {
		return "OrNull<InstanceChange>"
	}
	return scriptType(t)
}

func scriptResult(m Method) string {
	switch m.Answer {
	case JSON:
		result := scriptType(m.Result)
		if m.MayBeEmpty {
			result += " | undefined"
		}
		return "Promise<" + result + ">"
	case Text:
		return "Promise<string>"
	case Bytes:
		return "Promise<Uint8Array>"
	case Stream:
		return "AsyncGenerator<" + scriptType(m.Result) + ", void, undefined>"
	default:
		return "Promise<void>"
	}
}
