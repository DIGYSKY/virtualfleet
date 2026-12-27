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

const snapshotWord = "snapshot"

var snapshotSettings = []keyed[apiv1.SnapshotCreate]{
	{"name", "lowercase letters, digits and dashes; the time by default", func(s *apiv1.SnapshotCreate, v string) error {
		s.Name = v
		return nil
	}},
}

var revertSettings = []keyed[apiv1.SnapshotRevert]{
	{"safety", "yes (default) to keep first what the VM holds in another snapshot, or no", func(r *apiv1.SnapshotRevert, v string) error {
		return yesOrNo(&r.Safety, v)
	}},
}

// ofSnapshot splits web/before-update. A name has no slash: a VM inside another one has
// no snapshot of its own.
func ofSnapshot(name string) (vm, snapshot string, err error) {
	vm, snapshot, found := strings.Cut(name, "/")
	if !found || vm == "" || snapshot == "" {
		return "", "", usageError{fmt.Errorf("name the snapshot %q with its VM, such as web/before-update: see \"vfctl list snapshot\"", name)}
	}
	return vm, snapshot, nil
}

func newSnapshotCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "snapshot VM [name=NAME]",
		Short: "Keep the disks of a VM as they are now, to go back to them",
		Long: "Keep the disks of a VM as they are now, to go back to them. The VM goes on, and its memory is not kept.\n" +
			"A snapshot is on the same disk as the VM: only a backup protects from its loss.\n\nParameters:\n" + settingHelp(snapshotSettings),
		Example: "  vfctl snapshot web\n  vfctl snapshot web name=before-update\n  vfctl revert web/before-update",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := apiv1.SnapshotCreate{Name: time.Now().Format("s20060102-150405")}
			if err := apply(snapshotSettings, &body, args[1:]); err != nil {
				return usageError{err}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.AddSnapshotWithResponse(cmd.Context(), args[0], body)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := c.finish(cmd, api, answer{resp.HTTPResponse, nil, resp.JSON202, resp.JSONDefault}, nil); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "To go back to it: \"vfctl revert %s/%s\"\n", args[0], body.Name)
			return nil
		},
		ValidArgsFunction: completeFirst(completeNames(&c.conn, apiv1.OwnershipManaged), snapshotSettings),
	}
	c.addWaitFlags(cmd)
	return cmd
}

func newRevertCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "revert VM/SNAPSHOT [safety=no]",
		Short: "Give a VM the disks and the settings that it had in a snapshot",
		Long: "Give a VM the disks and the settings that it had in a snapshot. It stops for a while. What it holds now is first kept in another snapshot, for a week.\n\n" +
			"Parameters:\n" + settingHelp(revertSettings),
		Example: "  vfctl list snapshot\n  vfctl revert web/before-update",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			vm, name, err := ofSnapshot(args[0])
			if err != nil {
				return err
			}
			var body apiv1.SnapshotRevert
			if err := apply(revertSettings, &body, args[1:]); err != nil {
				return usageError{err}
			}
			return c.agreed(cmd, func(api *client.Client, dryRun bool) (answer, error) {
				body.Restart = !dryRun // that is what was agreed to
				resp, err := api.RevertSnapshotWithResponse(cmd.Context(), vm, name, &apiv1.RevertSnapshotParams{DryRun: dryRun}, body)
				if err != nil {
					return answer{}, err
				}
				return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
			})
		},
		ValidArgsFunction: completeFirst(func(cmd *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			return completeSnapshots(cmd, &c.conn)
		}, revertSettings),
	}
	c.addFlags(cmd)
	c.addYes(cmd)
	return cmd
}

// agreed shows what a call would do, and makes it once someone accepts.
func (c *change) agreed(cmd *cobra.Command, call func(api *client.Client, dryRun bool) (answer, error)) error {
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	if !c.yes && !c.dryRun {
		a, err := call(api, true)
		if err := client.Check(err, a.http, a.failure); err != nil {
			return err
		}
		if err := confirm(cmd, a.plan); err != nil {
			return err
		}
		c.told = true
	}
	a, err := call(api, c.dryRun)
	return c.finish(cmd, api, a, err)
}

func (c *change) deleteSnapshot(cmd *cobra.Command, name string) error {
	vm, name, err := ofSnapshot(name)
	if err != nil {
		return err
	}
	return c.agreed(cmd, func(api *client.Client, dryRun bool) (answer, error) {
		resp, err := api.DeleteSnapshotWithResponse(cmd.Context(), vm, name, &apiv1.DeleteSnapshotParams{DryRun: dryRun})
		if err != nil {
			return answer{}, err
		}
		return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
	})
}

func listSnapshots(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListSnapshotsWithResponse(cmd.Context(), &apiv1.ListSnapshotsParams{})
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errors.New("the server gave an unexpected answer")
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "MADE", "STATUS", "DISKS", "AFTER", "UNTIL"}}
		for _, s := range resp.JSON200.Items {
			disks := "as after a power cut"
			switch {
			case s.Status != apiv1.SnapshotReady:
				disks = ""
			case s.Off:
				disks = "of a stopped VM"
			case s.Frozen:
				disks = "written in full"
			}
			name := s.Instance + "/" + s.Name
			if s.Current {
				name += " *"
			}
			until := ""
			if s.ExpiresAt != nil {
				until = moment(s.ExpiresAt)
			}
			rows = append(rows, []string{name, moment(&s.CreatedAt), string(s.Status), disks, s.Parent, until})
		}
		table(w, rows)
	})
}

func completeSnapshots(cmd *cobra.Command, conn *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	c, err := conn.open()
	if err != nil {
		return nil, directive
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	resp, err := c.ListSnapshotsWithResponse(ctx, &apiv1.ListSnapshotsParams{})
	if err != nil || resp.JSON200 == nil {
		return nil, directive
	}
	var out []cobra.Completion
	for _, s := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(s.Instance+"/"+s.Name, moment(&s.CreatedAt)))
	}
	return out, directive
}
