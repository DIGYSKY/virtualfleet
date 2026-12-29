package main

import (
	"strings"
)

func phpType(t Type) string {
	var out string
	switch t.Kind {
	case String:
		out = "string"
		if len(t.Values) > 0 {
			out = "'" + strings.Join(t.Values, "'|'") + "'"
		}
	case Integer:
		out = "int"
	case Number:
		out = "float|int"
	case Boolean:
		out = "bool"
	case Any:
		return "mixed"
	case List:
		out = "list<" + phpType(*t.Elem) + ">"
	case Map:
		out = "array<string, " + phpType(*t.Elem) + ">|object"
	case Named, Renamed:
		out = t.Name
	}
	if t.Nullable {
		out += "|null"
	}
	return out
}

func phpNative(t Type) string {
	switch t.Kind {
	case String:
		return "string"
	case Integer:
		return "int"
	case Boolean:
		return "bool"
	case Renamed:
		return phpNative(*t.Elem)
	default:
		return "array"
	}
}

func phpClient(api API) string {
	var w writer
	w.line("<?php\n")
	w.line("// %s", notice)
	w.line("declare(strict_types=1);\n")
	w.line("namespace VirtualFleet;\n")
	w.line("/**")
	w.line(" * One method for each operation of the API of VirtualFleet.")
	w.line(" *")
	w.line(" * What the API takes and gives are arrays. Their types only help an editor and PHPStan.")
	w.line(" *")
	for _, a := range api.Aliases {
		w.line(" * @phpstan-type %s %s", a.Name, phpType(a.Type))
	}
	for _, o := range api.Objects {
		if len(o.Fields) == 0 {
			w.line(" * @phpstan-type %s array<string, mixed>|object", o.Name)
			continue
		}
		w.line(" * @phpstan-type %s array{", o.Name)
		for _, f := range o.Fields {
			mark := "?"
			if f.Required {
				mark = ""
			}
			kind := phpType(f.Type)
			if o.Name == "InstanceChange" && !f.Type.Nullable {
				kind += "|null" // back to the default value
			}
			w.line(" *   '%s'%s: %s,", f.Name, mark, kind)
		}
		w.line(" * }")
	}
	w.line(" */")
	w.line("final class Client extends Core")
	w.line("{")
	for i, m := range api.Methods {
		if i > 0 {
			w.line("")
		}
		var args, optional, doc, query []string
		path := `'` + m.Path + `'`
		for _, p := range m.PathParams {
			args = append(args, phpNative(p.Type)+" $"+camel(p.Name))
			path = strings.Replace(path, "{"+p.Name+"}", `' . self::segment($`+camel(p.Name)+`) . '`, 1)
		}
		path = strings.TrimSuffix(path, " . ''")
		body := ""
		if m.Body != nil {
			body = ", body: $body"
			if m.BodyRequired {
				args, doc = append(args, "array $body"), append(doc, "@param "+phpType(*m.Body)+" $body")
			} else {
				optional, doc = append(optional, "?array $body = null"), append(doc, "@param "+phpType(*m.Body)+"|null $body")
			}
		}
		if m.Fixed != "" {
			name, _, _ := strings.Cut(m.Fixed, "=")
			query = append(query, "'"+name+"' => true")
		}
		for _, q := range m.Query {
			name := camel(q.Name)
			kind := phpType(q.Type)
			if q.Required {
				args = append(args, phpNative(q.Type)+" $"+name)
			} else {
				optional = append(optional, "?"+phpNative(q.Type)+" $"+name+" = null")
				kind += "|null"
			}
			doc = append(doc, strings.TrimRight("@param "+kind+" $"+name+" "+strings.ReplaceAll(q.Doc, "\n", " "), " "))
			query = append(query, "'"+q.Name+"' => $"+name)
		}
		if len(query) > 0 {
			body += ", query: [" + strings.Join(query, ", ") + "]"
		}
		result, native, call := "", "void", "json"
		switch m.Answer {
		case JSON:
			result, native = phpType(m.Result), "array"
			if m.MayBeEmpty {
				result, native = result+"|null", "?array"
			}
		case Text:
			native, call = "string", "text"
		case Bytes:
			native, call = "string", "text"
		case Stream:
			result, native, call = "\\Generator<int, "+phpType(m.Result)+", void, void>", "\\Generator", "stream"
		case Nothing:
		}
		if result != "" {
			doc = append(doc, "@return "+result)
		}
		text := m.Doc
		if len(doc) > 0 {
			text += "\n\n" + strings.Join(doc, "\n")
		}
		w.block("    ", text)
		w.line("    public function %s(%s): %s", m.Name, strings.Join(append(args, optional...), ", "), native)
		w.line("    {")
		back := "return "
		if native == "void" {
			back = ""
		}
		w.line("        %s$this->%s('%s', %s%s);", back, call, m.Verb, path, body)
		w.line("    }")
	}
	w.line("}")
	return w.String()
}
