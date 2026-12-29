package main

import (
	"fmt"
	"strings"
)

var javaWords = reserved(`
	abstract assert boolean break byte case catch char class const continue default do double else enum
	extends final finally float for goto if implements import instanceof int interface long native new
	package private protected public return short static strictfp super switch synchronized this throw
	throws transient try void volatile while true false null
`)

func javaName(name string) string {
	out := camel(name)
	if javaWords[out] {
		return out + "_"
	}
	return out
}

func javaType(t Type) string {
	switch t.Kind {
	case String:
		return "String"
	case Integer:
		return "Long"
	case Number:
		return "Double"
	case Boolean:
		return "Boolean"
	case List:
		return "List<" + javaType(*t.Elem) + ">"
	case Map:
		return "Map<String, " + javaType(*t.Elem) + ">"
	case Named:
		return t.Name
	case Renamed:
		return javaType(*t.Elem)
	default:
		return "Object"
	}
}

var javadoc = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "@", "&#64;", `\`, "&#92;", "\n\n", "\n<p>")

func javaTypes(api API) string {
	var w writer
	w.line("// %s", notice)
	w.line("package fr.virtualfleet.sdk;\n")
	w.line("import com.fasterxml.jackson.annotation.JsonProperty;")
	w.line("import java.util.List;")
	w.line("import java.util.Map;\n")
	w.block("", "What the API takes and gives.\n<p>A text that only accepts some values is a String, so that a newer server can add one.\nA field that is null is not sent.")
	w.line("public final class Types {")
	w.line("    private Types() {}")
	for _, o := range api.Objects {
		w.line("")
		w.block("    ", javadoc.Replace(about(o.Doc)))
		w.line("    public static class %s extends Data {", o.Name)
		for _, f := range o.Fields {
			w.block("        ", javadoc.Replace(about(f.Doc, values(f.Type))))
			w.line("        @JsonProperty(%q)", f.Name)
			w.line("        public %s %s;", javaType(f.Type), javaName(f.Name))
		}
		w.line("    }")
	}
	for _, m := range api.Methods {
		if len(m.Query) == 0 || m.Name != optionsOwner(m) {
			continue
		}
		w.line("")
		w.block("    ", fmt.Sprintf("What {@link VirtualFleet#%s} also accepts.", m.Name))
		w.line("    public static class %sOptions {", pascal(m.Name))
		for _, q := range m.Query {
			need := ""
			if q.Required {
				need = "Required."
			}
			w.block("        ", javadoc.Replace(about(q.Doc, values(q.Type), need)))
			w.line("        public %s %s;", javaType(q.Type), javaName(q.Name))
		}
		w.line("    }")
	}
	w.line("}")
	return w.String()
}

func javaClient(api API) string {
	var w writer
	w.line("// %s", notice)
	w.line("package fr.virtualfleet.sdk;\n")
	w.line("import com.fasterxml.jackson.core.type.TypeReference;")
	w.line("import fr.virtualfleet.sdk.Types.*;")
	w.line("import java.util.List;\n")
	w.block("", "One method for each operation of the API of VirtualFleet.\n<p>A client can be shared by several threads.")
	w.line("public final class VirtualFleet extends Core {")
	w.block("    ", "Talks to a server whose certificate the system knows.")
	w.line("    public VirtualFleet(String url, String token) {")
	w.line("        this(url, token, new Options());")
	w.line("    }\n")
	w.line("    public VirtualFleet(String url, String token, Options options) {")
	w.line("        super(url, token, options);")
	w.line("    }")
	for _, m := range api.Methods {
		var args, short []string
		path := `"` + m.Path + `"`
		for _, p := range m.PathParams {
			kind := "String"
			if p.Type.Kind == Integer {
				kind = "long"
			}
			args, short = append(args, kind+" "+javaName(p.Name)), append(short, javaName(p.Name))
			path = strings.Replace(path, "{"+p.Name+"}", `" + segment(`+javaName(p.Name)+`) + "`, 1)
		}
		path = strings.TrimSuffix(path, ` + ""`)
		body := "null"
		if m.Body != nil {
			args, short, body = append(args, javaType(*m.Body)+" body"), append(short, "body"), "body"
		}
		needed := false
		for _, q := range m.Query {
			needed = needed || q.Required
		}
		options := pascal(optionsOwner(m)) + "Options"
		result, call, extra := "void", "nothing", ""
		switch m.Answer {
		case JSON:
			result, call = javaType(m.Result), "json"
		case Text:
			result, call = "String", "text"
		case Bytes:
			result, call = "byte[]", "bytes"
		case Stream:
			result, call = "Events<"+javaType(m.Result)+">", "stream"
		case Nothing:
		}
		if m.Answer == JSON || m.Answer == Stream {
			extra = ", new TypeReference<" + javaType(m.Result) + ">() {}"
		}
		back := "return "
		if result == "void" {
			back = ""
		}
		doc := m.Doc
		if m.MayBeEmpty {
			doc += "\n\nGives null when there was nothing to do."
		}
		if len(m.Query) > 0 && !needed {
			w.line("")
			w.block("    ", javadoc.Replace(doc))
			w.line("    public %s %s(%s) {", result, m.Name, strings.Join(args, ", "))
			w.line("        %s%s(%s);", back, m.Name, strings.Join(append(short[:len(short):len(short)], "new "+options+"()"), ", "))
			w.line("    }")
		}
		if len(m.Query) > 0 {
			args = append(args, options+" options")
		}
		w.line("")
		w.block("    ", javadoc.Replace(doc))
		w.line("    public %s %s(%s) {", result, m.Name, strings.Join(args, ", "))
		query := "new Query()"
		if m.Fixed != "" {
			name, _, _ := strings.Cut(m.Fixed, "=")
			query += fmt.Sprintf(".add(%q, true)", name)
		}
		for _, q := range m.Query {
			query += fmt.Sprintf(".add(%q, options.%s)", q.Name, javaName(q.Name))
		}
		w.line("        %s%s(%q, %s, %s, %s%s);", back, call, m.Verb, path, query, body, extra)
		w.line("    }")
	}
	w.line("}")
	return w.String()
}
