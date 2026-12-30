package cli

import (
	"github.com/spf13/cobra"

	"github.com/DIGYSKY/virtualfleet/internal/nodeupdate"
)

// newUpdateHelperCommand is for systemd, which starts it as root when an administrator
// installs a new version from the web interface (ADR-0064).
func newUpdateHelperCommand() *cobra.Command {
	var recoverOnly bool
	cmd := &cobra.Command{
		Use:    "update-helper",
		Short:  "Install a new version of VirtualFleet, for the server",
		Hidden: true,
		Args:   usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			logger, err := newLogger(cmd.ErrOrStderr(), "info", "text")
			if err != nil {
				return err
			}
			helper := nodeupdate.NewHelper(logger)
			if recoverOnly {
				return helper.Recover(cmd.Context())
			}
			socket, allowed, err := givenSocket(nodeupdate.Socket)
			if err != nil {
				return err
			}
			return helper.Serve(cmd.Context(), socket, allowed)
		},
	}
	cmd.Flags().BoolVar(&recoverOnly, "recover", false, "only finish an update that was interrupted")
	return cmd
}
