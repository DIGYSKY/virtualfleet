package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

func newRequestsCommand() *cobra.Command {
	var conn connection
	var out output
	var all bool
	cmd := &cobra.Command{
		Use:   "requests [ID]",
		Short: "Show what the AI agents ask for, and wait for a person to accept",
		Long: "Show what the AI agents ask for, and wait for a person to accept. With an ID, show exactly what would be done.\n\n" +
			"A request expires after 24 hours. Answer it with \"vfctl accept\" or \"vfctl refuse\".",
		Example: "  vfctl requests\n  vfctl requests k3m9x2ab\n  vfctl requests --all -o json",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			if len(args) == 1 {
				if all {
					return usageError{errors.New("--all only applies without an ID")}
				}
				a, err := readApproval(cmd, api, args[0])
				if err != nil {
					return err
				}
				return out.print(cmd.OutOrStdout(), a, func(w io.Writer) { showApproval(w, a) })
			}
			params := apiv1.ListApprovalsParams{Status: apiv1.ApprovalWaiting}
			if all {
				params.Status = ""
			}
			resp, err := api.ListApprovalsWithResponse(cmd.Context(), &params)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
				if len(resp.JSON200.Items) == 0 {
					_, _ = fmt.Fprintln(w, "No agent waits for an answer.")
					return
				}
				rows := [][]string{{"ID", "AGENT", "ASKED", "EXPIRES", "STATUS", "REQUEST"}}
				for _, a := range resp.JSON200.Items {
					rows = append(rows, []string{a.Id, a.Agent, moment(&a.CreatedAt), moment(&a.ExpiresAt), string(a.Status), strings.Join(a.Plan.Actions, "; ")})
				}
				table(w, rows)
			})
		},
		ValidArgsFunction: completeApprovals(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().BoolVar(&all, "all", false, "also show those that were answered, in the last 30 days")
	return cmd
}

func newAcceptCommand() *cobra.Command {
	var conn connection
	var out output
	var sure bool
	cmd := &cobra.Command{
		Use:   "accept ID",
		Short: "Accept what an AI agent asks for, which does it",
		Long: "Accept what an AI agent asks for, which does it, once. Nothing is done if things changed since it asked: the agent has\n" +
			"to ask again. The audit log keeps who accepted.",
		Example: "  vfctl accept k3m9x2ab\n  vfctl accept k3m9x2ab --yes",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			if !sure {
				a, err := readApproval(cmd, api, args[0])
				if err != nil {
					return err
				}
				if a.Status == apiv1.ApprovalWaiting { // the server says what is wrong with the others
					showApproval(cmd.ErrOrStderr(), a)
					if err := confirmRequest(cmd); err != nil {
						return err
					}
				}
			}
			resp, err := api.AcceptApprovalWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			a := *resp.JSON200
			if err := out.print(cmd.OutOrStdout(), a, func(w io.Writer) {
				switch {
				case a.Status == apiv1.ApprovalDone && a.Operation != "":
					_, _ = fmt.Fprintf(w, "accepted, the operation %s started\n", a.Operation)
				case a.Status == apiv1.ApprovalDone:
					_, _ = fmt.Fprintln(w, "accepted and done")
				}
			}); err != nil {
				return err
			}
			switch a.Status {
			case apiv1.ApprovalFailed:
				return fmt.Errorf("accepted, but the server refused it: %s", clean(a.Error))
			case apiv1.ApprovalOutdated:
				return errors.New("things changed since the agent asked, so nothing was done: it has to ask again")
			}
			return nil
		},
		ValidArgsFunction: completeApprovals(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().BoolVarP(&sure, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

func newRefuseCommand() *cobra.Command {
	var conn connection
	var out output
	var reason string
	cmd := &cobra.Command{
		Use:     "refuse ID",
		Short:   "Refuse what an AI agent asks for",
		Example: "  vfctl refuse k3m9x2ab --reason \"wait for tonight\"",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.RefuseApprovalWithResponse(cmd.Context(), args[0], apiv1.ApprovalRefusal{Reason: reason})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { _, _ = fmt.Fprintln(w, "refused") })
		},
		ValidArgsFunction: completeApprovals(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().StringVar(&reason, "reason", "", "why, for the agent")
	return cmd
}

func readApproval(cmd *cobra.Command, api *client.Client, id string) (apiv1.Approval, error) {
	resp, err := api.GetApprovalWithResponse(cmd.Context(), id, &apiv1.GetApprovalParams{})
	if err != nil {
		return apiv1.Approval{}, client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return apiv1.Approval{}, err
	}
	if resp.JSON200 == nil {
		return apiv1.Approval{}, errAnswer
	}
	return *resp.JSON200, nil
}

// showApproval shows all that an agent asks for: what it holds decides, more than its plan.
func showApproval(w io.Writer, a apiv1.Approval) {
	_, _ = fmt.Fprintf(w, "The agent %s asked for this at %s:\n", clean(a.Agent), moment(&a.CreatedAt))
	printActions(w, a.Plan.Actions)
	for _, c := range a.Plan.Changes {
		_, _ = fmt.Fprintf(w, "    %s: %s, then %s\n", clean(c.Setting), shown(c.Before), shown(c.After))
	}
	if len(a.Plan.Interrupts) > 0 {
		_, _ = fmt.Fprintf(w, "%s will stop.\n", clean(strings.Join(a.Plan.Interrupts, ", ")))
	}
	caution(w, a.Plan.Warnings)
	_, _ = fmt.Fprintf(w, "Exact request: %s %s\n", clean(a.Method), clean(a.Path))
	if len(a.Body) > 0 {
		body, err := json.MarshalIndent(a.Body, "  ", "  ")
		if err == nil {
			for line := range strings.Lines("  " + string(body)) {
				_, _ = fmt.Fprintln(w, clean(strings.TrimSuffix(line, "\n")))
			}
		}
	}
	switch a.Status {
	case apiv1.ApprovalWaiting:
		_, _ = fmt.Fprintf(w, "It waits for an answer until %s.\n", moment(&a.ExpiresAt))
	default:
		text := "Status: " + string(a.Status)
		if a.DecidedBy != nil {
			text += ", by " + describeActor(*a.DecidedBy)
		}
		if why := cmp.Or(a.Reason, a.Error); why != "" {
			text += ": " + why
		}
		_, _ = fmt.Fprintln(w, clean(text))
	}
}

func shown(value any) string {
	if value == nil {
		return "nothing"
	}
	text, err := json.Marshal(value)
	if err != nil {
		return "?"
	}
	return clean(string(text))
}

func confirmRequest(cmd *cobra.Command) error {
	_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Accept it? [y/N] ")
	answer, err := ask(cmd.Context(), cmd)
	switch {
	case cmd.Context().Err() != nil:
		return cmd.Context().Err()
	case err != nil:
		return usageError{errors.New("nobody is there to confirm: use --yes")}
	case !yes(answer):
		return errors.New("canceled: the request still waits")
	}
	return nil
}

func completeApprovals(conn *connection) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		if len(args) > 0 {
			return nil, directive
		}
		api, err := conn.open()
		if err != nil {
			return nil, directive
		}
		resp, err := api.ListApprovalsWithResponse(cmd.Context(), &apiv1.ListApprovalsParams{Status: apiv1.ApprovalWaiting})
		if err != nil || resp.JSON200 == nil {
			return nil, directive
		}
		var out []cobra.Completion
		for _, a := range resp.JSON200.Items {
			out = append(out, cobra.CompletionWithDesc(a.Id, a.Agent+": "+strings.Join(a.Plan.Actions, "; ")))
		}
		return out, directive
	}
}
