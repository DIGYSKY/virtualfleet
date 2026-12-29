package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/release"
	"github.com/DIGYSKY/virtualfleet/internal/version"
)

func newVersionCommand() *cobra.Command {
	var conn connection
	var out output
	var check bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the version of VirtualFleet",
		Long: `Print the version of this command.

With --check, the server looks for a newer version of itself, and tells how to install it.
It reads the public list of apt.virtualfleet.fr and sends nothing about itself.`,
		Example: "  vfctl version\n  vfctl version --check",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !check {
				_, err := fmt.Fprintln(cmd.OutOrStdout(), version.String())
				return err
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.CheckUpdatesWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { describeUpdates(w, *resp.JSON200) })
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().BoolVar(&check, "check", false, "look for a newer version of the server")
	return cmd
}

// Both leave the other packages of the node as they are.
const (
	updateCommand  = "sudo apt update && sudo apt install --only-upgrade virtualfleet"
	installCommand = "curl -fsSL " + release.Site + "/install.sh | sudo sh"
)

func describeUpdates(w io.Writer, u apiv1.Updates) {
	rows := [][]string{{"installed", u.Version}}
	if u.Latest != "" {
		last := u.Latest
		if u.CheckedAt != nil {
			last += ", seen " + moment(u.CheckedAt)
		}
		rows = append(rows, []string{"published", last})
	}
	table(w, rows)
	say := func(text string) { _, _ = fmt.Fprintln(w, "\n"+text) }
	if u.Error != "" {
		say("Cannot look for a new version: " + u.Error)
	}
	command := updateCommand
	if !u.Repository {
		command = installCommand
	}
	switch {
	case u.Available:
		say("Version " + u.Latest + " is available. On the server:\n  " + command)
	case !u.Published:
		say("This version was built by hand: it cannot be compared with those that are published.")
	case u.Error == "" && u.Latest != "":
		say("VirtualFleet is up to date.")
	}
}
