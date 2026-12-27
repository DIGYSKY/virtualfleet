package cli

import (
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const operationsShown = 20

func newOperationsCommand() *cobra.Command {
	var conn connection
	var out output
	var params apiv1.ListOperationsParams
	cmd := &cobra.Command{
		Use:   "operations",
		Short: "Show what VirtualFleet did lately on the instances, and what it is doing",
		Long: "Show what VirtualFleet did lately on the instances, and what it is doing, most recent first. \"vfctl status NAME\" shows those of\n" +
			"one instance, and \"vfctl audit\" everything that was asked.",
		Example: "  vfctl operations\n  vfctl operations --limit 100 -o json",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.ListOperationsWithResponse(cmd.Context(), &params)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { operationsTable(w, resp.JSON200.Items) })
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().IntVar(&params.Limit, "limit", operationsShown, "how many operations to show, 200 at most")
	return cmd
}

func operationsTable(w io.Writer, list []apiv1.Operation) {
	rows := [][]string{{"TIME", "ACTION", "TYPE", "INSTANCE", "STATUS", "DURATION", "WHO", "ERROR"}}
	for _, op := range list {
		who, took := "", ""
		if op.Actor != nil {
			who = describeActor(*op.Actor)
		}
		if op.FinishedAt != nil {
			took = op.FinishedAt.Sub(op.CreatedAt).Round(time.Second).String()
		}
		// An error may have several lines, such as the end of the logs of a program.
		failure, _, _ := strings.Cut(op.Error, "\n")
		rows = append(rows, []string{moment(&op.CreatedAt), string(op.Action), string(op.Type), op.Instance, string(op.Status), took, who, failure})
	}
	table(w, rows)
}
