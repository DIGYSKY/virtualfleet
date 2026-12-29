package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

func newStatsCommand() *cobra.Command {
	var conn connection
	var out output
	cmd := &cobra.Command{
		Use:   "stats [show|on|off]",
		Short: "See or share anonymous statistics with the project",
		Long: `Help the project to know what is used. Nothing leaves without your agreement.

Once a week, the server sends the few lines that "vfctl stats" shows: no identifier, no name, no address.
The totals are public: https://virtualfleet.fr/en/statistics`,
		Example:   "  vfctl stats        # exactly what would leave\n  vfctl stats on\n  vfctl stats off",
		Args:      usageArgs(cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs)),
		ValidArgs: []string{"show", "on", "off"},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			if len(args) == 1 && args[0] != "show" {
				return changeSharing(cmd, c, out, apiv1.SharingChange{Statistics: new(args[0] == "on")}, describeStats)
			}
			resp, err := c.GetSharingWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { describeStats(w, *resp.JSON200) })
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func changeSharing(cmd *cobra.Command, c *client.Client, out output, change apiv1.SharingChange, describe func(io.Writer, apiv1.Sharing)) error {
	resp, err := c.ChangeSharingWithResponse(cmd.Context(), change)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { describe(w, *resp.JSON200) })
}

func describeStats(w io.Writer, s apiv1.Sharing) {
	say := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format+"\n", args...) }
	switch {
	case s.Statistics == apiv1.SharingOn && !s.Published:
		say("You agreed to share the statistics, but this version was built by hand: it sends nothing.")
	case s.Statistics == apiv1.SharingOn:
		say("The statistics are shared with %s, once a week. Thank you!", s.Site)
	default:
		say("The statistics are not shared.")
	}
	if s.Statistics == apiv1.SharingOn {
		if s.SentAt != nil {
			say("Last report: %s", moment(s.SentAt))
		}
		if s.Error != "" {
			say("The last one did not leave: %s", s.Error)
		}
		if s.Installations > 0 {
			say("%d installations took part last week.", s.Installations)
		}
		say("\nThis is all that a report holds:")
	} else {
		say("\nThis is all that a report would hold, once a week:")
	}
	printReport(w, s.Report)
	if s.Statistics != apiv1.SharingOn {
		say("\nTo share them: vfctl stats on")
	}
}

func printReport(w io.Writer, report any) {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(report)
}

func newReportCommand() *cobra.Command {
	var conn connection
	var out output
	var send, email, automatic string
	var yes bool
	cmd := &cobra.Command{
		Use:   "report [FILE]",
		Short: "Report a problem to the project",
		Long: `Write a report about a problem in FILE, for you to complete, then send it.

It holds the version, the system, the last crash and the last lines of the log of VirtualFleet. The names,
the addresses and the secrets that it recognizes are hidden, but nothing can find them all: read it first.

With --automatic=on, the errors of VirtualFleet itself also leave without asking. They hold no message and no
line of the log, only a kind of error and a place in the code of VirtualFleet.

For a vulnerability: https://github.com/DIGYSKY/virtualfleet/security/advisories/new`,
		Example: "  vfctl report problem.txt\n  vfctl report --send=problem.txt --email=me@example.org\n  vfctl report --automatic=on",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if automatic != "" && automatic != "on" && automatic != "off" {
				return usageError{errors.New("--automatic takes on or off")}
			}
			if chosen := len(args) + b2i(send != "") + b2i(automatic != ""); chosen != 1 {
				return usageError{errors.New("give either a file to write, --send or --automatic")}
			}
			if email != "" && send == "" {
				return usageError{errors.New("--email goes with --send")}
			}
			var report apiv1.Report
			if send != "" { // what is wrong with the file is known without the server
				data, err := readOwn(send)
				if err != nil {
					return err
				}
				if report, err = readReport(string(data)); err != nil {
					return err
				}
				report.Email = email
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			switch {
			case automatic != "":
				return changeSharing(cmd, c, out, apiv1.SharingChange{Errors: new(automatic == "on")}, describeErrors)
			case send != "":
				return sendReport(cmd, c, report, yes)
			}
			return writeReport(cmd, c, args[0])
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().StringVar(&send, "send", "", "send this file, once you have completed it")
	cmd.Flags().StringVar(&email, "email", "", "your address, to get an answer")
	cmd.Flags().StringVar(&automatic, "automatic", "", "on to send the errors of VirtualFleet without asking, or off")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "send without asking to confirm")
	return cmd
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

const (
	reportAsk     = "Replace this line: what did you do, what did you expect, and what happened?"
	reportDetails = "--- Details: change or delete what you do not want to send ---"
)

func writeReport(cmd *cobra.Command, c *client.Client, file string) error {
	resp, err := c.DraftReportWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // the user names their own file
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s\n\n%s\n%s\n", reportAsk, reportDetails, resp.JSON200.Details)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	d := resp.JSON200
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "The report is in %s. Nothing has left.\nIt will also say: VirtualFleet %s, %s, %s.\n\nComplete it, remove what is private, then send it:\n  vfctl report --send=%s\n",
		file, d.Version, d.System, d.Architecture, file)
	return err
}

// readReport reads the file that writeReport made, once someone changed it.
func readReport(text string) (apiv1.Report, error) {
	message, details, _ := strings.Cut(strings.ReplaceAll(text, "\r\n", "\n"), reportDetails)
	if strings.Contains(message, reportAsk) {
		return apiv1.Report{}, errors.New("say what happened first: the first line of the file waits for it")
	}
	return apiv1.Report{Message: strings.TrimSpace(message), Details: strings.TrimSpace(details), Language: apiv1.ReportEn}, nil
}

func sendReport(cmd *cobra.Command, c *client.Client, r apiv1.Report, yes bool) error {
	if !yes {
		w := cmd.ErrOrStderr()
		_, _ = fmt.Fprintf(w, "This will be sent to virtualfleet.fr, with the version, the system and the architecture:\n\n%s\n\n%s\n\n", r.Message, r.Details)
		if r.Email != "" {
			_, _ = fmt.Fprintf(w, "Your address: %s\n", r.Email)
		}
		_, _ = fmt.Fprint(w, "Send it? [y/N] ")
		answer, err := ask(cmd.Context(), cmd)
		if err != nil {
			if cmd.Context().Err() != nil {
				return cmd.Context().Err()
			}
			return usageError{errors.New("nobody is there to confirm: use --yes")}
		}
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			return errors.New("nothing was sent")
		}
	}
	resp, err := c.SendReportWithResponse(cmd.Context(), r)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), "The report was received. Thank you!")
	return err
}

func describeErrors(w io.Writer, s apiv1.Sharing) {
	if !s.Errors {
		_, _ = fmt.Fprintln(w, "The errors are not sent.")
		return
	}
	_, _ = fmt.Fprintf(w, "The errors of VirtualFleet itself are now sent to %s. Each one leaves once for each version, and looks like this:\n", s.Site)
	printReport(w, s.Problem)
	if !s.Published {
		_, _ = fmt.Fprintln(w, "\nThis version was built by hand: it sends nothing.")
	}
}
