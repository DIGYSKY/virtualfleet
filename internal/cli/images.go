package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

func newUpdateImageCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "update-image IMAGE",
		Short: "Replace the containers that do not run the latest version of an image",
		Long: "Download the latest version of an image, then replace the containers that do not run it, one after another,\n" +
			"with the same settings and volumes. The files outside their volumes are lost. A container whose new version\n" +
			"does not start gets its old one back. \"vfctl list image --check\" tells which images have a newer version.",
		Example: "  vfctl update-image postgres:18 --dry-run\n  vfctl update-image nginx:1.29 --yes",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			return c.updateImage(cmd, api, args[0])
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	c.addFlags(cmd)
	c.addYes(cmd)
	return cmd
}

func (c *change) updateImage(cmd *cobra.Command, api *client.Client, name string) error {
	ctx := cmd.Context()
	body := apiv1.ImageRenewal{Name: name}
	send := func(dryRun bool) (*apiv1.Plan, *apiv1.OperationList, error) {
		resp, err := api.UpdateImageWithResponse(ctx, &apiv1.UpdateImageParams{DryRun: dryRun}, body)
		if err != nil {
			return nil, nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
	if c.dryRun || !c.yes {
		plan, _, err := send(true)
		if err != nil {
			return err
		}
		if plan == nil {
			return errors.New("the server gave an unexpected answer")
		}
		if c.dryRun {
			return c.showPlan(cmd, plan)
		}
		if err := confirm(cmd, plan); err != nil {
			return err
		}
	}
	_, started, err := send(false)
	if err != nil {
		return err
	}
	if started == nil {
		return errors.New("the server gave an unexpected answer")
	}
	var failures []error
	if !c.noWait {
		for i, op := range started.Items {
			if op, err = follow(ctx, api, op); err != nil {
				if ctx.Err() != nil {
					return errors.New("no longer waiting, but the update goes on in the server")
				}
				return err
			}
			started.Items[i] = op
			if op.Status == apiv1.OperationFailed {
				failures = append(failures, fmt.Errorf("%s of %s failed: %s", op.Action, op.Instance, op.Error))
			}
		}
	}
	if err := c.out.print(cmd.OutOrStdout(), started, func(w io.Writer) {
		for _, op := range started.Items {
			switch {
			case c.noWait:
				_, _ = fmt.Fprintf(w, "%s of %s requested, operation %s\n", op.Action, op.Instance, op.Id)
			case op.Status == apiv1.OperationSucceeded:
				_, _ = fmt.Fprintf(w, "%s %s\n", op.Instance, past(op.Action))
			}
		}
	}); err != nil {
		return err
	}
	return errors.Join(failures...)
}
