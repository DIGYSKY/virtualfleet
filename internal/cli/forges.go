package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const forgeWord = "forge"

var forgeSettings = []keyed[apiv1.ForgeChange]{
	{"type", "github, gitea or gitlab", func(f *apiv1.ForgeChange, v string) error {
		f.Type = apiv1.ForgeKind(v)
		if !slices.Contains([]apiv1.ForgeKind{apiv1.ForgeGitHub, apiv1.ForgeGitea, apiv1.ForgeGitLab}, f.Type) {
			return errors.New("use github, gitea or gitlab")
		}
		return nil
	}},
	{"url", "https://git.example.org, github.com or gitlab.com by default", func(f *apiv1.ForgeChange, v string) error {
		f.Url = v
		return nil
	}},
	{"token-file", "a file that holds a token that can only read, or /dev/stdin", func(f *apiv1.ForgeChange, v string) (err error) {
		f.Token, err = readSecret(v)
		return err
	}},
}

const forgeHelp = "  The token needs read:repository on Gitea, read_api and read_repository on GitLab, and to read the contents on GitHub.\n" +
	"  The web interface also creates a GitHub App, whose tokens last one hour."

func addForge(cmd *cobra.Command, c *change, args []string) error {
	var body apiv1.ForgeChange
	if err := apply(forgeSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if body.Type == "" || body.Token == "" {
		return usageError{errors.New("an access to a forge needs type= and token-file=")}
	}
	if c.dryRun {
		return usageError{errors.New("an access has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetForgeWithResponse(cmd.Context(), args[0], body)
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
		_, _ = fmt.Fprintf(w, "%s opens %s: see its repositories with \"vfctl repositories %s\"\n", args[0], resp.JSON200.Url, args[0])
	})
}

func deleteForge(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteForgeWithResponse(ctx, name, &apiv1.DeleteForgeParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func getForges(ctx context.Context, api *client.Client) (*apiv1.ForgeList, error) {
	resp, err := api.ListForgesWithResponse(ctx)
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

func listForges(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getForges(cmd.Context(), api)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"FORGE", "TYPE", "ADDRESS", "ACCOUNT", "EXPIRES", "APPS"}}
		for _, f := range list.Items {
			expires := ""
			if f.ExpiresAt != nil {
				expires = f.ExpiresAt.Local().Format(time.DateOnly)
			}
			rows = append(rows, []string{f.Name, string(f.Type), f.Url, clean(f.Account), expires, strings.Join(f.Apps, ", ")})
		}
		table(w, rows)
	})
}

func newRepositoriesCommand() *cobra.Command {
	var conn connection
	var out output
	cmd := &cobra.Command{
		Use:     "repositories FORGE [TEXT]",
		Short:   "List the repositories that an access to a forge opens",
		Long:    "List the repositories that an access to a forge opens, or those whose name holds a text.\nThe archived ones and the empty ones are left out.",
		Example: "  vfctl repositories home\n  vfctl repositories home shop",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			var p apiv1.ListRepositoriesParams
			if len(args) == 2 {
				p.Search = args[1]
			}
			resp, err := api.ListRepositoriesWithResponse(cmd.Context(), args[0], &p)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			if resp.JSON200.More {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "there are others: give a part of the name")
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
				rows := [][]string{{"REPOSITORY", "BRANCH", "VISIBILITY", "ADDRESS"}}
				for _, r := range resp.JSON200.Items {
					visibility := "public"
					if r.Private {
						visibility = "private"
					}
					rows = append(rows, []string{clean(r.Name), clean(r.Branch), visibility, clean(r.Address)})
				}
				table(w, rows)
			})
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeForges(cmd, &conn)
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

var completeForges = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getForges(ctx, c)
	if err != nil {
		return nil
	}
	for _, f := range list.Items {
		out = append(out, cobra.CompletionWithDesc(f.Name, f.Url))
	}
	return out
})
