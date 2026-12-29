package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const bridgeWord = "bridge"

const (
	bridgePause = time.Second
	// bridgePatience is longer than what the node takes to undo a change by itself.
	bridgePatience = 5 * time.Minute
	askTimeout     = 5 * time.Second
)

func bridges(resp *apiv1.BridgeList, err error) (*apiv1.BridgeList, error) {
	if err == nil && resp == nil {
		err = errAnswer
	}
	return resp, err
}

func readBridges(ctx context.Context, api *client.Client) (*apiv1.BridgeList, error) {
	resp, err := api.ListBridgesWithResponse(ctx)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return bridges(resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
}

func listBridges(cmd *cobra.Command, c *client.Client, out *output) error {
	list, err := readBridges(cmd.Context(), c)
	if err != nil {
		return err
	}
	if t := list.Trial; t != nil {
		_, _ = fmt.Fprintln(cmd.ErrOrStderr(), describeTrial(t))
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"NAME", "CARD", "SET BY", "NETWORKS"}}
		for _, b := range list.Items {
			rows = append(rows, []string{b.Name, b.Card, b.Manager, few(b.Networks)})
		}
		table(w, rows)
	})
}

func describeTrial(t *apiv1.BridgeTrial) string {
	what := fmt.Sprintf("Putting %s in the bridge %s", t.Card, t.Bridge)
	if t.Action == apiv1.BridgeRemoval {
		what = "Deleting the bridge " + t.Bridge
	}
	switch t.Phase {
	case apiv1.BridgeWaiting:
		return fmt.Sprintf("%s: done, but undone in %d seconds without \"vfctl keep-bridge\"", what, t.Remaining)
	case apiv1.BridgeUndone:
		return clean(fmt.Sprintf("%s: undone, %s", what, t.Reason))
	case apiv1.BridgeBroken:
		return clean(fmt.Sprintf("%s: %s. The node has its address back, but restart it to have its own settings again", what, t.Reason))
	default:
		return what + ": in progress"
	}
}

func addBridge(cmd *cobra.Command, c *change, args []string) error {
	ignored := len(args) == 2 && args[1] == "firewall=ignore"
	if len(args) != 1 && !ignored {
		return usageError{errors.New("only give the network card of the node, such as \"vfctl add bridge enp3s0\", and firewall=ignore to accept that rules of the firewall no longer see what comes in")}
	}
	return c.changeBridge(cmd, func(ctx context.Context, api *client.Client, dryRun, warned bool) (*apiv1.Plan, *apiv1.BridgeList, error) {
		resp, err := api.CreateBridgeWithResponse(ctx, &apiv1.CreateBridgeParams{DryRun: dryRun}, apiv1.BridgeCreate{Card: args[0], AcceptFirewall: ignored || warned})
		if err != nil {
			return nil, nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	})
}

func (c *change) deleteBridge(cmd *cobra.Command, name string) error {
	return c.changeBridge(cmd, func(ctx context.Context, api *client.Client, dryRun, _ bool) (*apiv1.Plan, *apiv1.BridgeList, error) {
		resp, err := api.DeleteBridgeWithResponse(ctx, name, &apiv1.DeleteBridgeParams{DryRun: dryRun})
		if err != nil {
			return nil, nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	})
}

// changeBridge starts a change of the network, waits for the node to answer again, then
// asks whether to keep it. warned says that someone read the warnings of the plan and
// agreed. --yes never keeps it: that would be the end of the protection.
func (c *change) changeBridge(cmd *cobra.Command, call func(ctx context.Context, api *client.Client, dryRun, warned bool) (*apiv1.Plan, *apiv1.BridgeList, error)) error {
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	ctx, w := cmd.Context(), cmd.ErrOrStderr()
	warned := false
	if c.dryRun || !c.yes {
		plan, _, err := call(ctx, api, true, false)
		if err != nil {
			return err
		}
		if c.dryRun {
			return c.showPlan(cmd, plan)
		}
		if err := confirm(cmd, plan); err != nil {
			return err
		}
		warned = len(plan.Warnings) > 0
	}
	_, list, err := call(ctx, api, false, warned)
	if list, err = bridges(list, err); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(w, "The network of the node changes...")
	if list, err = followTrial(ctx, api, list); err != nil {
		return err
	}
	t := list.Trial
	if t == nil { // someone else kept it
		return c.showBridges(cmd, list, "the change is kept")
	}
	if t.Phase != apiv1.BridgeWaiting {
		return errors.New(describeTrial(t))
	}
	_, _ = fmt.Fprintf(w, "The node answers. Without a confirmation, everything is undone in %d seconds.\n", t.Remaining)
	if c.yes {
		_, _ = fmt.Fprintln(w, "To keep the change: vfctl keep-bridge")
		return c.showBridges(cmd, list, "the change waits for a confirmation")
	}
	_, _ = fmt.Fprint(w, "Keep this change? [y/N] ")
	ctx, cancel := context.WithTimeout(ctx, time.Duration(t.Remaining)*time.Second)
	defer cancel()
	answer, err := ask(ctx, cmd)
	switch {
	case cmd.Context().Err() != nil:
		return cmd.Context().Err()
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("nobody confirmed in time: the change is undone")
	case err != nil:
		return usageError{errors.New("nobody is there to confirm: use \"vfctl keep-bridge\", or the change will be undone")}
	}
	return c.settle(cmd, api, t.Bridge, yes(answer))
}

// followTrial waits for the end of what cuts the network. The server may not answer
// meanwhile, and this is not a failure.
func followTrial(ctx context.Context, api *client.Client, list *apiv1.BridgeList) (*apiv1.BridgeList, error) {
	ctx, cancel := context.WithTimeout(ctx, bridgePatience)
	defer cancel()
	for {
		if t := list.Trial; t == nil || t.Phase != apiv1.BridgeApplying && t.Phase != apiv1.BridgeUndoing {
			return list, nil
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("the node does not answer any more: it undoes the change by itself, or when it starts again")
		case <-time.After(bridgePause):
		}
		once, done := context.WithTimeout(ctx, askTimeout)
		if now, err := readBridges(once, api); err == nil {
			list = now
		}
		done()
	}
}

// settle keeps or undoes the change that waits.
func (c *change) settle(cmd *cobra.Command, api *client.Client, name string, keep bool) error {
	ctx := cmd.Context()
	if !keep {
		resp, err := api.UndoBridgeWithResponse(ctx, name)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		list, err := bridges(resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
		if err != nil {
			return err
		}
		if list, err = followTrial(ctx, api, list); err != nil {
			return err
		}
		if t := list.Trial; t != nil && t.Phase == apiv1.BridgeBroken {
			return errors.New(describeTrial(t))
		}
		return c.showBridges(cmd, list, "the network of the node is as it was")
	}
	resp, err := api.KeepBridgeWithResponse(ctx, name)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	list, err := bridges(resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
	if err != nil {
		return err
	}
	for _, b := range list.Items {
		if b.Name == name {
			return c.showBridges(cmd, list, fmt.Sprintf("%s holds %s: \"vfctl add network lan for=vm type=bridge iface=%s\" puts VMs on the local network", b.Name, b.Card, b.Name))
		}
	}
	return c.showBridges(cmd, list, name+" deleted")
}

func (c *change) showBridges(cmd *cobra.Command, list *apiv1.BridgeList, text string) error {
	return c.out.print(cmd.OutOrStdout(), list, func(w io.Writer) { _, _ = fmt.Fprintln(w, clean(text)) })
}

func newKeepBridgeCommand() *cobra.Command {
	return newSettleCommand("keep-bridge", "Keep the change of the network that waits for a confirmation", true)
}

func newUndoBridgeCommand() *cobra.Command {
	return newSettleCommand("undo-bridge", "Undo the change of the network that waits for a confirmation", false)
}

func newSettleCommand(name, short string, keep bool) *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   name,
		Short: short,
		Long: short + ".\n\nAdding or deleting a bridge is undone after 2 minutes, or when the node starts again, unless someone confirms that the node still answers. " +
			"Do it from another machine: from the node itself, it proves nothing.",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			list, err := readBridges(cmd.Context(), api)
			if err != nil {
				return err
			}
			if list.Trial == nil || list.Trial.Phase != apiv1.BridgeWaiting {
				text := "no change of the network waits for a confirmation"
				if list.Trial != nil {
					text += ". " + strings.TrimSuffix(describeTrial(list.Trial), ".")
				}
				return errors.New(text)
			}
			return c.settle(cmd, api, list.Trial.Bridge, keep)
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	c.conn.addFlags(cmd)
	c.out.addFlag(cmd)
	return cmd
}

func completeBridges(cmd *cobra.Command, conn *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	c, err := conn.open()
	if err != nil {
		return nil, directive
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	list, err := readBridges(ctx, c)
	if err != nil {
		return nil, directive
	}
	var out []cobra.Completion
	for _, b := range list.Items {
		out = append(out, cobra.CompletionWithDesc(b.Name, "holds "+b.Card))
	}
	return out, directive
}
