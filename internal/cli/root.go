// Package cli implements the VirtualFleet command line. It parses arguments and
// prints results; business rules live behind the API (C-07).
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Execute runs the command line and returns the process exit code.
func Execute(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRootCommand()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	cmd, err := root.ExecuteContextC(ctx)
	code := exitCode(err)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", explain(err))
	}
	var usage usageError
	if errors.As(err, &usage) {
		_, _ = fmt.Fprintf(stderr, "Run '%s --help' for usage.\n", cmd.CommandPath())
	}
	return code
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:   "vfctl",
		Short: "Manage virtual machines and containers on this host",
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageError{fmt.Errorf("unknown command %q", args[0])}
			}
			return nil
		},
		RunE:          func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	root.AddGroup(&cobra.Group{ID: "instances", Title: "Instances:"})
	for _, cmd := range []*cobra.Command{
		newListCommand(), newStatusCommand(), newAddCommand(), newStartCommand(), newStopCommand(), newRestartCommand(), newDeleteCommand(),
		newCloneCommand(), newSetupCommand(), newAdoptCommand(), newDriftCommand(),
		newUpdateImageCommand(), newScriptLogCommand(), newRetryScriptsCommand(), newConsoleCommand(), newLogsCommand(), newRevealCommand(), newRelaunchCommand(), newTopCommand(), newHistoryCommand(), newOperationsCommand(), newAckCommand(), newTestChannelCommand(),
	} {
		cmd.GroupID = "instances"
		root.AddCommand(cmd)
	}
	root.AddGroup(&cobra.Group{ID: "deployments", Title: "Apps, from Git or from the catalog:"})
	for _, cmd := range []*cobra.Command{
		newDeployCommand(), newRollbackCommand(), newCancelCommand(), newDeployLogCommand(), newSuggestionsCommand(), newPreviewsCommand(), newRepositoriesCommand(),
		newCatalogCommand(), newUpdateCommand(), newAccessCommand(), newDatabaseCommand(), newClearCacheCommand(),
	} {
		cmd.GroupID = "deployments"
		root.AddCommand(cmd)
	}
	root.AddGroup(&cobra.Group{ID: "traffic", Title: "Traffic:"})
	for _, cmd := range []*cobra.Command{newSetCommand(), newScaleCommand(), newRenewCommand(), newVisitsCommand(), newKeepBridgeCommand(), newUndoBridgeCommand()} {
		cmd.GroupID = "traffic"
		root.AddCommand(cmd)
	}
	root.AddGroup(&cobra.Group{ID: "domains", Title: "Domains:"})
	for _, cmd := range []*cobra.Command{newDomainsCommand(), newDNSKeysCommand(), newRepairCommand()} {
		cmd.GroupID = "domains"
		root.AddCommand(cmd)
	}
	root.AddGroup(&cobra.Group{ID: "backups", Title: "Snapshots and backups:"})
	for _, cmd := range []*cobra.Command{
		newSnapshotCommand(), newRevertCommand(), newBackupCommand(), newRestoreCommand(), newVerifyCommand(), newRunScheduleCommand(), newScanCommand(),
		newBackupKeyCommand(), newBackupStateCommand(), newFetchStateCommand(), newFetchExportCommand(), newFilesCommand(), newFetchFileCommand(), newRestoreStateCommand(),
	} {
		cmd.GroupID = "backups"
		root.AddCommand(cmd)
	}
	root.AddGroup(&cobra.Group{ID: "routines", Title: "Routines:"})
	for _, cmd := range []*cobra.Command{newRunRoutineCommand(), newRoutineLogCommand(), newCancelRoutineCommand()} {
		cmd.GroupID = "routines"
		root.AddCommand(cmd)
	}
	root.AddGroup(&cobra.Group{ID: "access", Title: "Accounts and audit:"})
	for _, cmd := range []*cobra.Command{newInviteCommand(), newPasswordCommand(), newTotpCommand(), newAuditCommand(), newWhoamiCommand(), newRequestsCommand(), newAcceptCommand(), newRefuseCommand(), newMCPCommand()} {
		cmd.GroupID = "access"
		root.AddCommand(cmd)
	}
	root.AddGroup(&cobra.Group{ID: "security", Title: "Security of the node:"})
	for _, cmd := range []*cobra.Command{newSecurityCommand(), newAcceptRiskCommand(), newReopenRiskCommand(), newFirewallCommand()} {
		cmd.GroupID = "security"
		root.AddCommand(cmd)
	}
	root.AddCommand(newInstallCommand(), newDoctorCommand(), newSettingsCommand(), newServeCommand(), newNetworkHelperCommand(), newUpdateHelperCommand(), newSecurityHelperCommand(), newFirewallHelperCommand(), newVersionCommand(), newStatsCommand(), newReportCommand())
	return root
}

// usageArgs turns a positional argument failure into a usage error.
func usageArgs(check cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := check(cmd, args); err != nil {
			return usageError{err}
		}
		return nil
	}
}
