package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const (
	scriptWord = "script"
	scriptHelp = "Comments at its top say which values it asks for, and gets in its environment:\n" +
		"  # vf-input DOMAIN: the domain of the site\n" +
		"  # vf-input PORT=8080: the port that it listens on, with a default\n" +
		"  # vf-secret TOKEN: opens the account, and never shows"
)

var scriptSettings = []keyed[apiv1.ScriptChange]{
	{"file", "the file that holds it, or /dev/stdin", func(s *apiv1.ScriptChange, v string) error {
		data, err := readOwn(v)
		s.Text = string(data)
		return err
	}},
	{"about", "what it does", func(s *apiv1.ScriptChange, v string) error {
		s.Description = v
		return nil
	}},
}

func addScript(cmd *cobra.Command, c *change, args []string) error {
	var body apiv1.ScriptChange
	if err := apply(scriptSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if body.Text == "" {
		return usageError{errors.New("a script needs file=, and this file must not be empty")}
	}
	if c.dryRun {
		return usageError{errors.New("a script has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetScriptWithResponse(cmd.Context(), args[0], body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "new VMs can now run %s, with script=%s\n", resp.JSON200.Name, resp.JSON200.Name)
	})
}

func deleteScript(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteScriptWithResponse(ctx, name, &apiv1.DeleteScriptParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func getScripts(ctx context.Context, c *client.Client) (*apiv1.ScriptList, error) {
	resp, err := c.ListScriptsWithResponse(ctx)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, errAnswer
	}
	return resp.JSON200, nil
}

func listScripts(cmd *cobra.Command, c *client.Client, out *output) error {
	list, err := getScripts(cmd.Context(), c)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"SCRIPT", "ASKS FOR", "CHANGED", "ABOUT"}}
		for _, s := range list.Items {
			var asked []string
			for _, i := range s.Inputs {
				asked = append(asked, i.Name)
			}
			rows = append(rows, []string{s.Name, few(asked), moment(&s.ChangedAt), clean(s.Description)})
		}
		table(w, rows)
	})
}

func showScript(cmd *cobra.Command, c *client.Client, out *output, name string) error {
	list, err := getScripts(cmd.Context(), c)
	if err != nil {
		return err
	}
	n := slices.IndexFunc(list.Items, func(s apiv1.Script) bool { return s.Name == name })
	if n < 0 {
		return fmt.Errorf("there is no script named %q", name)
	}
	s := list.Items[n]
	return out.print(cmd.OutOrStdout(), s, func(w io.Writer) {
		rows := [][]string{{"name", s.Name}, {"changed", moment(&s.ChangedAt)}}
		if s.Description != "" {
			rows = append(rows, []string{"about", clean(s.Description)})
		}
		for _, i := range s.Inputs {
			kind := "optional"
			if i.Required {
				kind = "required"
			}
			if i.Secret {
				kind += ", secret"
			}
			if i.Default != "" {
				kind += ", " + i.Default + " by default"
			}
			rows = append(rows, []string{"asks for", strings.TrimSuffix(clean(i.Name+" ("+kind+"): "+i.Description), ": ")})
		}
		table(w, rows)
		_, _ = fmt.Fprintln(w)
		for line := range strings.Lines(s.Text) {
			_, _ = fmt.Fprintln(w, clean(strings.TrimRight(line, "\n")))
		}
	})
}

func scriptRows(list []apiv1.ScriptRun) [][]string {
	var rows [][]string
	for _, r := range list {
		rows = append(rows, []string{"  " + strconv.Itoa(r.Number), r.Script, string(r.Status), clean(r.Error)})
	}
	return rows
}

func runsOf(ctx context.Context, api *client.Client, vm string) ([]apiv1.ScriptRun, error) {
	resp, err := api.GetInstanceWithResponse(ctx, vm, &apiv1.GetInstanceParams{Type: apiv1.TypeVM})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, errAnswer
	}
	if len(resp.JSON200.Scripts) == 0 {
		return nil, fmt.Errorf("%s was created without a script", vm)
	}
	return resp.JSON200.Scripts, nil
}

// followScripts shows the logs one after the other, and fails if a script did.
func followScripts(ctx context.Context, api *client.Client, vm string, wanted func(apiv1.ScriptRun) bool, to io.Writer) error {
	runs, err := runsOf(ctx, api, vm)
	if err != nil {
		return err
	}
	for _, r := range runs {
		if !wanted(r) {
			continue
		}
		_, _ = fmt.Fprintf(to, "--- %s\n", r.Script)
		if r, err = followScript(ctx, api, vm, r.Number, to); err != nil {
			return err
		}
		switch r.Status { //nolint:exhaustive // the others go on
		case apiv1.ScriptFailed:
			return fmt.Errorf("the script %s failed: %s", r.Script, clean(r.Error))
		case apiv1.ScriptSkipped:
			_, _ = fmt.Fprintln(to, "it did not run: one before it failed")
		}
	}
	return nil
}

func followScript(ctx context.Context, api *client.Client, vm string, number int, to io.Writer) (apiv1.ScriptRun, error) {
	last := ""
	for {
		broken := api.ScriptLog(ctx, vm, number, last, func(id string, l apiv1.LogLine) {
			last = id
			_, _ = fmt.Fprintln(to, clean(l.Text))
		})
		runs, err := runsOf(ctx, api, vm)
		if err != nil {
			return apiv1.ScriptRun{}, err
		}
		n := slices.IndexFunc(runs, func(r apiv1.ScriptRun) bool { return r.Number == number })
		if n < 0 {
			return apiv1.ScriptRun{}, fmt.Errorf("%s has no script number %d", vm, number)
		}
		over := runs[n].Status != apiv1.ScriptWaiting && runs[n].Status != apiv1.ScriptRunning
		var failure *client.Error
		if over && broken == nil || errors.As(broken, &failure) {
			return runs[n], broken
		}
		select {
		case <-ctx.Done():
			return runs[n], ctx.Err()
		case <-time.After(logRetry):
		}
	}
}

func newScriptLogCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "script-log VM [SCRIPT]",
		Short:   "Show what the scripts of a new VM printed",
		Long:    "Show what the scripts of a new VM printed, all of them by default. It goes on until they end.",
		Example: "  vfctl script-log web\n  vfctl script-log web docker",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			if len(args) == 1 {
				return followScripts(cmd.Context(), api, args[0], func(apiv1.ScriptRun) bool { return true }, cmd.OutOrStdout())
			}
			runs, err := runsOf(cmd.Context(), api, args[0])
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(runs, func(r apiv1.ScriptRun) bool { return r.Script == args[1] }) {
				return fmt.Errorf("%s was created without the script %s", args[0], args[1])
			}
			return followScripts(cmd.Context(), api, args[0], func(r apiv1.ScriptRun) bool { return r.Script == args[1] }, cmd.OutOrStdout())
		},
		ValidArgsFunction: completeOneVM(&conn),
	}
	conn.addFlags(cmd)
	return cmd
}

func newRetryScriptsCommand() *cobra.Command {
	var conn connection
	var noWait bool
	cmd := &cobra.Command{
		Use:     "retry-scripts VM",
		Short:   "Run the script that failed in a VM again, then those that follow it",
		Example: "  vfctl retry-scripts web",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.RetryScriptsWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON202 == nil {
				return errAnswer
			}
			if noWait {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "the scripts of %s run again\n", args[0])
				return nil
			}
			again := map[int]bool{}
			for _, r := range resp.JSON202.Items {
				again[r.Number] = r.Status == apiv1.ScriptWaiting
			}
			return followScripts(cmd.Context(), api, args[0], func(r apiv1.ScriptRun) bool { return again[r.Number] }, cmd.OutOrStdout())
		},
		ValidArgsFunction: completeOneVM(&conn),
	}
	conn.addFlags(cmd)
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "do not wait for their end")
	return cmd
}

func completeOneVM(conn *connection) cobra.CompletionFunc {
	names := completeNames(conn, apiv1.OwnershipManaged)
	return func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return names(cmd, []string{string(apiv1.TypeVM)}, typed)
	}
}

var completeScripts = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getScripts(ctx, c)
	if err != nil {
		return nil
	}
	for _, s := range list.Items {
		out = append(out, cobra.CompletionWithDesc(s.Name, clean(s.Description)))
	}
	return out
})
