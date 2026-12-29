// Command sdkgen writes the SDKs of sdk/ from api/openapi.yaml: "make generate" runs it.
//
// Each SDK is a core written by hand (requests, errors, streams) and the files that come from
// here: one method for each operation, and the types.
package main

//go:generate go run . ../../api/openapi.yaml ../../sdk

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

var written = map[string]func(API) string{
	"javascript/src/client.js":                                 javascriptClient,
	"javascript/src/client.d.ts":                               javascriptTypes,
	"python/src/virtualfleet/client.py":                        pythonClient,
	"python/src/virtualfleet/types.py":                         pythonTypes,
	"rust/src/client.rs":                                       rustClient,
	"rust/src/types.rs":                                        rustTypes,
	"java/src/main/java/fr/virtualfleet/sdk/VirtualFleet.java": javaClient,
	"java/src/main/java/fr/virtualfleet/sdk/Types.java":        javaTypes,
	"php/src/Client.php":                                       phpClient,
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: sdkgen OPENAPI DIRECTORY")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "sdkgen:", err)
		os.Exit(1)
	}
}

func run(spec, dir string) error {
	api, err := Read(spec)
	if err != nil {
		return err
	}
	for name, write := range written {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil { //nolint:gosec // sources
			return err
		}
		if err := os.WriteFile(file, []byte(write(api)), 0o644); err != nil { //nolint:gosec // sources
			return err
		}
	}
	return nil
}

const notice = "Written by \"make generate\" from api/openapi.yaml. Do not edit."

// writer gathers lines of code.
type writer struct{ strings.Builder }

func (w *writer) line(format string, args ...any) {
	if len(args) > 0 {
		format = fmt.Sprintf(format, args...)
	}
	_, _ = w.WriteString(format + "\n")
}

// words cuts a name: listDNSAccesses gives list, dns, accesses.
func words(name string) []string {
	var out []string
	letters := []rune(name)
	start := 0
	cut := func(end int) {
		if end > start {
			out = append(out, strings.ToLower(string(letters[start:end])))
		}
	}
	for i, c := range letters {
		switch {
		case c == '_' || c == '-':
			cut(i)
			start = i + 1
		case i > start && unicode.IsUpper(c) && (!unicode.IsUpper(letters[i-1]) || i+1 < len(letters) && unicode.IsLower(letters[i+1])):
			cut(i)
			start = i
		}
	}
	cut(len(letters))
	return out
}

func snake(name string) string { return strings.Join(words(name), "_") }

func pascal(name string) string {
	var out strings.Builder
	for _, w := range words(name) {
		out.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return out.String()
}

func camel(name string) string {
	out := pascal(name)
	return strings.ToLower(out[:1]) + out[1:]
}

// reserved gives the words that a language keeps for itself.
func reserved(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}

// values tells what a string accepts, for the languages whose types do not.
func values(t Type) string {
	for t.Kind == Renamed || t.Kind == List {
		t = *t.Elem
	}
	if len(t.Values) == 0 {
		return ""
	}
	return "One of: " + strings.Join(t.Values, ", ") + "."
}

// about joins the parts of a comment that are not empty.
func about(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "\n")
}

// block writes a comment such as /** … */ and nothing when there is no text.
func (w *writer) block(indent, text string) {
	if text == "" {
		return
	}
	text = strings.ReplaceAll(text, "*/", "*\\/")
	lines := strings.Split(text, "\n")
	if len(lines) == 1 {
		w.line("%s/** %s */", indent, text)
		return
	}
	w.line("%s", indent+"/**")
	for _, l := range lines {
		w.line("%s", strings.TrimRight(indent+" * "+l, " "))
	}
	w.line("%s", indent+" */")
}
