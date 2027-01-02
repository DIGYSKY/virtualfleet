package cli

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v3"

	openapi "github.com/DIGYSKY/virtualfleet/api"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

var update = flag.Bool("update", false, "write docs/cli.md again")

const docs = "../../docs"

// TestReference keeps docs/cli.md up to date: "make generate" writes it.
func TestReference(t *testing.T) {
	var out bytes.Buffer
	out.WriteString("# Commands\n\n<!-- Written by \"make generate\". Do not edit. -->\n\n" +
		"What `vfctl COMMAND --help` prints. Exit codes: 0 success, 1 error, 2 invalid command or parameter, 3 name already taken, " +
		"4 not found, 5 refused (read-only instance, role or token), 6 a person has to accept it first (AI agent).\n")
	root := newRootCommand()
	for _, cmd := range root.Commands() {
		if cmd.IsAvailableCommand() && cmd.Name() != "completion" && cmd.Name() != "help" {
			reference(&out, cmd)
		}
	}
	file := filepath.Join(docs, "cli.md")
	if *update {
		if err := os.WriteFile(file, out.Bytes(), 0o644); err != nil { //nolint:gosec // a public document
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, out.Bytes()) {
		t.Error("docs/cli.md is not up to date: run \"make generate\"")
	}
}

func reference(out *bytes.Buffer, cmd *cobra.Command) {
	text := cmd.Long
	if text == "" {
		text = cmd.Short
	}
	path := cmd.CommandPath()
	fmt.Fprintf(out, "\n## %s\n\n%s.\n\n```text\n%s\n", path, strings.TrimSuffix(cmd.Short, "."), strings.TrimSuffix(path, cmd.Name())+cmd.Use)
	if text != cmd.Short {
		fmt.Fprintf(out, "\n%s\n", strings.TrimSpace(text))
	}
	if cmd.Example != "" {
		fmt.Fprintf(out, "\nExamples:\n%s\n", strings.TrimRight(cmd.Example, "\n"))
	}
	flags := pflag.NewFlagSet("", pflag.ContinueOnError)
	cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
		if f.Name != "help" {
			flags.AddFlag(f)
		}
	})
	if usage := flags.FlagUsages(); usage != "" {
		fmt.Fprintf(out, "\nFlags:\n%s", usage)
	}
	out.WriteString("```\n")
	for _, sub := range cmd.Commands() {
		reference(out, sub)
	}
}

// TestGuides checks that both languages say the same things, that the links lead
// somewhere, and that the commands exist.
func TestGuides(t *testing.T) {
	list := func(language string) (out []string) {
		files, _ := filepath.Glob(filepath.Join(docs, language, "*.md"))
		for _, f := range files {
			out = append(out, filepath.Base(f))
		}
		return out
	}
	french, english := list("fr"), list("en")
	if strings.Join(french, " ") != strings.Join(english, " ") || len(french) == 0 {
		t.Fatalf("not the same pages: %v and %v", french, english)
	}
	for _, name := range french {
		a, b := page(t, filepath.Join(docs, "fr", name)), page(t, filepath.Join(docs, "en", name))
		if a.shape != b.shape {
			t.Errorf("%s does not have the same titles, tables and examples in both languages:\nfr %s\nen %s", name, a.shape, b.shape)
		}
	}
	for _, name := range []string{"README.md", "README.fr.md", "CONTRIBUTING.md", "SECURITY.md"} {
		page(t, filepath.Join(docs, "..", name))
	}
}

// TestAgentGuide keeps the guide for AI agents complete: they take it at its word.
func TestAgentGuide(t *testing.T) {
	file := filepath.Join(docs, "agent-guide.md")
	page(t, file)
	data, err := os.ReadFile(file) //nolint:gosec // our own document
	if err != nil {
		t.Fatal(err)
	}
	guide := string(data)
	for code := ExitOK; code <= ExitWaits; code++ {
		if !strings.Contains(guide, fmt.Sprintf("\n| %d | ", code)) {
			t.Errorf("no exit code %d", code)
		}
	}
	var contract struct {
		Components struct {
			Schemas struct {
				Error struct {
					Properties struct {
						Code struct{ Enum []string }
					}
				} `yaml:"Error"`
			}
		}
	}
	if err := yaml.Unmarshal(openapi.OpenAPI, &contract); err != nil {
		t.Fatal(err)
	}
	codes := contract.Components.Schemas.Error.Properties.Code.Enum
	if len(codes) < 20 {
		t.Fatalf("%d codes in the contract", len(codes))
	}
	for _, code := range codes {
		if !strings.Contains(guide, "`"+code+"`") {
			t.Errorf("no error code %s", code)
		}
	}
	for _, found := range regexp.MustCompile("\n\\| (`.+`) \\| [A-Z]").FindAllStringSubmatch(guide, -1) {
		for _, name := range strings.Split(found[1], ", ") {
			name = strings.Trim(name, "`")
			if !slices.Contains(codes, name) && !apiv1.Role(name).Valid() {
				t.Errorf("%s is not a code of the contract", name)
			}
		}
	}
}

type document struct{ shape string }

var (
	link    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	command = regexp.MustCompile(`(?:^|\| |&& |^sudo |&& sudo )vfctl ([a-z][a-z-]*)(.*)`)
	flagged = regexp.MustCompile(` --([a-z][a-z-]+)`)
)

func page(t *testing.T, file string) document {
	t.Helper()
	data, err := os.ReadFile(file) //nolint:gosec // our own documents
	if err != nil {
		t.Fatal(err)
	}
	var shape strings.Builder
	code := false
	for n, line := range strings.Split(string(data), "\n") {
		at := fmt.Sprintf("%s:%d", file, n+1)
		if strings.HasPrefix(line, "```") {
			if code = !code; code {
				shape.WriteString("`")
			}
			continue
		}
		if code {
			checkCommand(t, at, line)
			shape.WriteString(".")
			continue
		}
		if level := len(line) - len(strings.TrimLeft(line, "#")); level > 0 {
			fmt.Fprintf(&shape, "#%d", level)
		}
		if strings.HasPrefix(line, "| ") {
			shape.WriteString("|")
		}
		if strings.HasPrefix(line, "- ") {
			shape.WriteString("-")
		}
		for _, found := range link.FindAllStringSubmatch(line, -1) {
			checkLink(t, at, file, found[1])
		}
	}
	return document{shape.String()}
}

func checkCommand(t *testing.T, at, line string) {
	t.Helper()
	line, _, _ = strings.Cut(line, " # ")
	for _, found := range command.FindAllStringSubmatch(line, -1) {
		cmd, _, err := newRootCommand().Find([]string{found[1]})
		if err != nil || cmd.Name() != found[1] {
			t.Errorf("%s: no command %q", at, found[1])
			continue
		}
		if words := strings.Fields(found[2]); len(words) > 0 { // its flags are those of "add-user" in "database add-user"
			if i := slices.IndexFunc(cmd.Commands(), func(sub *cobra.Command) bool { return sub.Name() == words[0] }); i >= 0 {
				cmd = cmd.Commands()[i]
			}
		}
		for _, f := range flagged.FindAllStringSubmatch(found[2], -1) {
			if cmd.Flag(f[1]) == nil {
				t.Errorf("%s: %s has no flag --%s", at, found[1], f[1])
			}
		}
	}
}

func checkLink(t *testing.T, at, file, target string) {
	t.Helper()
	if strings.Contains(target, "://") {
		return
	}
	name, anchor, _ := strings.Cut(target, "#")
	other := file
	if name != "" {
		other = filepath.Join(filepath.Dir(file), name)
	}
	data, err := os.ReadFile(other) //nolint:gosec // our own documents
	if err != nil {
		t.Errorf("%s: %s leads nowhere", at, target)
		return
	}
	if anchor == "" {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "#") && slug(strings.TrimLeft(line, "# ")) == anchor {
			return
		}
	}
	t.Errorf("%s: no title for %s", at, target)
}

var dropped = regexp.MustCompile(`[^\p{L}\p{N}\- _]`)

// slug is how GitHub and Gitea name a title in an address.
func slug(title string) string {
	return strings.ReplaceAll(dropped.ReplaceAllString(strings.ToLower(title), ""), " ", "-")
}
