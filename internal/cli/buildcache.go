package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const buildCacheWord = "build-cache"

func listBuildCache(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListBuildCacheWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	warn(cmd, resp.JSON200.Warnings)
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"WHERE", "SIZE", "BY VIRTUALFLEET"}}
		for _, i := range resp.JSON200.Items {
			where := "the node"
			if i.Project != "" {
				where = "project " + i.Project
			}
			rows = append(rows, []string{where, units.FormatSize(i.Size), units.FormatSize(i.Own)})
		}
		table(w, rows)
		if limit := resp.JSON200.Limit; limit > 0 {
			_, _ = fmt.Fprintf(w, "\nWhat VirtualFleet left is trimmed to %s after a build (\"vfctl settings build-cache-limit=…\").\n", units.FormatSize(limit))
		} else {
			_, _ = fmt.Fprintln(w, "\nNo limit (\"vfctl settings build-cache-limit=10G\" to set one).")
		}
	})
}

func newClearCacheCommand() *cobra.Command {
	var c change
	var all bool
	cmd := &cobra.Command{
		Use:   "clear-cache [PROJECT]",
		Short: "Clear the cache of the builds of the node, or of the VM of a project",
		Long: "Clear the cache of the builds of the node, or of the VM of a project.\n\n" +
			"Docker keeps the result of each step, for the next build to go faster. The images and the versions online stay. See its size with \"vfctl list build-cache\".",
		Example: "  vfctl clear-cache\n  vfctl clear-cache shop --all",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			var project string
			if len(args) == 1 {
				if project = args[0]; project == "" { // it would clear the node
					return usageError{errors.New("the name of the project is empty")}
				}
			}
			var going bool // docker goes on after the answer
			call := func(ctx context.Context, api *client.Client, dryRun bool) (*apiv1.Plan, error) {
				resp, err := api.ClearBuildCacheWithResponse(ctx, &apiv1.ClearBuildCacheParams{Project: project, All: all, DryRun: dryRun})
				if err != nil {
					return nil, client.Check(err, nil, nil)
				}
				going = resp.StatusCode() == http.StatusAccepted
				return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if !c.yes || c.dryRun {
				plan, err := call(cmd.Context(), api, true)
				if err != nil {
					return err
				}
				if c.dryRun {
					return c.showPlan(cmd, plan)
				}
				if err := confirm(cmd, plan); err != nil {
					return err
				}
			}
			if _, err := call(cmd.Context(), api, false); err != nil {
				return err
			}
			done, place := "the build cache is cleared", cmp.Or(project, "node")
			var result struct {
				Cleared  string `json:"cleared,omitempty"`
				Clearing string `json:"clearing,omitempty"`
			}
			if result.Cleared = place; going {
				result.Cleared, result.Clearing = "", place
				done = "docker is still clearing the build cache: see what is left with \"vfctl list build-cache\""
			}
			return c.out.print(cmd.OutOrStdout(), result, func(w io.Writer) { _, _ = fmt.Fprintln(w, done) })
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeProjects(cmd, &c.conn)
		},
	}
	c.conn.addFlags(cmd)
	c.out.addFlag(cmd)
	cmd.Flags().BoolVar(&all, "all", false, "also what was built without VirtualFleet, or before it kept track of the cache")
	cmd.Flags().BoolVar(&c.dryRun, "dry-run", false, "say what would be done, and change nothing")
	c.addYes(cmd)
	return cmd
}
