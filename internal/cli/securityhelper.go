package cli

import (
	"github.com/spf13/cobra"

	"github.com/DIGYSKY/virtualfleet/internal/nodeguard"
)

// newSecurityHelperCommand is for systemd, which starts it as root when the server wants to
// know what the node is exposed to (ADR-0068).
func newSecurityHelperCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "security-helper",
		Short:  "Tell the ports and the firewall of the node, for the server",
		Hidden: true,
		Args:   usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			logger, err := newLogger(cmd.ErrOrStderr(), "info", "text")
			if err != nil {
				return err
			}
			socket, allowed, err := givenSocket(nodeguard.Socket)
			if err != nil {
				return err
			}
			return nodeguard.NewHelper(logger).Serve(cmd.Context(), socket, allowed)
		},
	}
}
