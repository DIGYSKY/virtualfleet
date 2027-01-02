package cli

import (
	"github.com/spf13/cobra"

	"github.com/DIGYSKY/virtualfleet/internal/nodewall"
)

// newFirewallHelperCommand is for systemd, which starts it as root when the server wants to
// read or to change the firewall of the node (ADR-0070).
func newFirewallHelperCommand() *cobra.Command {
	var recoverOnly, boot, load bool
	cmd := &cobra.Command{
		Use:    "firewall-helper",
		Short:  "Hold the firewall of the node, for the server",
		Hidden: true,
		Args:   usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			logger, err := newLogger(cmd.ErrOrStderr(), "info", "text")
			if err != nil {
				return err
			}
			helper := nodewall.NewHelper(logger)
			switch {
			case boot:
				return helper.Boot(cmd.Context())
			case load:
				return helper.Load(cmd.Context())
			case recoverOnly:
				return helper.Recover(cmd.Context())
			}
			socket, allowed, err := givenSocket(nodewall.Socket)
			if err != nil {
				return err
			}
			return helper.Serve(cmd.Context(), socket, allowed)
		},
	}
	cmd.Flags().BoolVar(&recoverOnly, "recover", false, "only undo a change that was interrupted")
	cmd.Flags().BoolVar(&boot, "boot", false, "only repair the files of the firewall, before it starts")
	cmd.Flags().BoolVar(&load, "load", false, "only load the rules of VirtualFleet again")
	return cmd
}
