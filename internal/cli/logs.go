package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const maxLogLines = 2000 // for one answer, from api/openapi.yaml

func newLogsCommand() *cobra.Command {
	var conn connection
	var follow, times, all bool
	var lines int
	cmd := &cobra.Command{
		Use:   "logs [vm|ctr] NAME",
		Short: "Show what a container wrote, or the serial console of a VM",
		Long: "Show what a container wrote, or what the serial console of a VM showed.\n\n" +
			"A VM is recorded from the first time VirtualFleet starts it. Its lines have no time.",
		Example: "  vfctl logs web -f\n  vfctl logs web -n 50 --times\n  vfctl logs vm nas --all > nas.log",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := parseTarget(args)
			if err != nil {
				return err
			}
			if lines < 1 || lines > maxLogLines {
				return usageError{fmt.Errorf("--lines goes from 1 to %d: use --all to have everything", maxLogLines)}
			}
			if all && (follow || times || cmd.Flags().Changed("lines")) {
				return usageError{errors.New("--all gives everything there is, with its time: use it alone")}
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			out, failures := cmd.OutOrStdout(), cmd.ErrOrStderr()
			if all {
				return c.Download(cmd.Context(), target.name, target.kind, out)
			}
			show := func(line apiv1.LogLine) {
				to := out
				if line.Source == apiv1.Stderr {
					to = failures
				}
				text := cleanLine(line.Text, isTerminal(to))
				if times && line.Time != nil {
					text = line.Time.Local().Format(time.DateTime) + " " + text
				}
				_, _ = fmt.Fprintln(to, text)
			}
			params := apiv1.GetLogsParams{Type: target.kind, Tail: lines}
			if follow {
				return c.Logs(cmd.Context(), target.name, params, show)
			}
			resp, err := c.GetLogsWithResponse(cmd.Context(), target.name, &params)
			var body *apiv1.Error
			var raw *http.Response
			if resp != nil {
				body, raw = resp.JSONDefault, resp.HTTPResponse
			}
			if err := client.Check(err, raw, body); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errors.New("the server did not send the logs")
			}
			for _, line := range resp.JSON200.Items {
				show(line)
			}
			return nil
		},
		ValidArgsFunction: completeNames(&conn, ""),
	}
	conn.addFlags(cmd)
	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "wait for the next lines, until Ctrl + C")
	cmd.Flags().IntVarP(&lines, "lines", "n", 200, "how many of the latest lines to show")
	cmd.Flags().BoolVar(&times, "times", false, "show the time of each line")
	cmd.Flags().BoolVar(&all, "all", false, "everything the engine has kept, with the time and the source of each line")
	return cmd
}

func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	return ok && term.IsTerminal(int(file.Fd())) //nolint:gosec // a descriptor is small
}

var (
	// CSI, OSC, then the shorter sequences.
	sequence = regexp.MustCompile("\x1b(?:\\[[0-?]*[ -/]*[@-~]|\\][^\x07\x1b]*(?:\x07|\x1b\\\\)?|[ -/]*[0-~])")
	color    = regexp.MustCompile("^\x1b\\[[0-9;]*m$")
)

// cleanLine drops what could act on the terminal of the reader: a program must
// not move their cursor or rename their window. The colors stay in a terminal.
func cleanLine(text string, colors bool) string {
	colored := false
	text = sequence.ReplaceAllStringFunc(text, func(s string) string {
		if !colors || !color.MatchString(s) {
			return ""
		}
		colored = true
		return s
	})
	text = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\t' && r != '\n' && (r != '\x1b' || !colored) || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, text)
	if colored {
		text += "\x1b[0m"
	}
	return text
}
