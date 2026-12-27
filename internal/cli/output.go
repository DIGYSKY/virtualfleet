package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"
)

// schemaVersion versions the json and yaml outputs (C-02). It changes only if
// a field is removed or changes its meaning.
const schemaVersion = "v1"

type output string

const (
	outputText output = "text"
	outputJSON output = "json"
	outputYAML output = "yaml"
)

// String implements pflag.Value.
func (o *output) String() string { return string(*o) }

// Type implements pflag.Value.
func (o *output) Type() string { return "format" }

// Set implements pflag.Value.
func (o *output) Set(s string) error {
	switch output(s) {
	case outputText, outputJSON, outputYAML:
		*o = output(s)
		return nil
	default:
		return fmt.Errorf("use text, json or yaml")
	}
}

func (o *output) addFlag(cmd *cobra.Command) {
	*o = outputText
	cmd.Flags().VarP(o, "output", "o", "output format: text, json or yaml")
	_ = cmd.RegisterFlagCompletionFunc("output", cobra.FixedCompletions([]string{"text", "json", "yaml"}, cobra.ShellCompDirectiveNoFileComp))
}

// print writes an object of the API as is, or calls text for a human.
func (o *output) print(w io.Writer, object any, text func(io.Writer)) error {
	if *o == outputText {
		var buffer bytes.Buffer
		text(&buffer)
		_, err := w.Write(buffer.Bytes())
		return err
	}
	data, err := json.Marshal(object)
	if err != nil {
		return err
	}
	data = append([]byte(`{"schema":"`+schemaVersion+`",`), data[1:]...)
	var out bytes.Buffer
	if *o == outputJSON {
		if err := json.Indent(&out, data, "", "  "); err != nil {
			return err
		}
		out.WriteByte('\n')
	} else {
		// JSON is YAML: going through the tree keeps the order of the fields.
		var tree yaml.Node
		if err := yaml.Unmarshal(data, &tree); err != nil {
			return err
		}
		blockStyle(&tree)
		encoder := yaml.NewEncoder(&out)
		encoder.SetIndent(2)
		if err := encoder.Encode(&tree); err != nil {
			return err
		}
	}
	_, err = w.Write(out.Bytes())
	return err
}

func blockStyle(n *yaml.Node) {
	n.Style = 0
	for _, child := range n.Content {
		blockStyle(child)
	}
}

// table aligns rows of cells. Empty cells show a dash.
func table(w io.Writer, rows [][]string) {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, row := range rows {
		for i := range row {
			if row[i] = clean(row[i]); row[i] == "" {
				row[i] = "-"
			}
		}
		_, _ = fmt.Fprintln(t, strings.Join(row, "\t"))
	}
	_ = t.Flush()
}

// clean keeps the names of external instances from driving the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < ' ' || r >= 0x7f && r < 0xa0 {
			return '?'
		}
		return r
	}, s)
}
