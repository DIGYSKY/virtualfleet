package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// The words that stand where commands expect the type of an instance.
const (
	accountWord = "account"
	tokenWord   = "token"
)

const roleHelp = `Roles:
  viewer    reads everything but the accounts, the tokens and the audit log
  operator  also starts, stops and restarts instances, and opens consoles
  admin     does everything`

const daysPerYear = 365

func setRole[T any](field func(*T) *apiv1.Role) func(*T, string) error {
	return func(t *T, v string) error {
		*field(t) = apiv1.Role(v)
		return nil
	}
}

var accountSettings = []keyed[apiv1.AccountCreate]{
	{"role", "viewer (default), operator or admin", setRole(func(a *apiv1.AccountCreate) *apiv1.Role { return &a.Role })},
}

var tokenSettings = []keyed[apiv1.TokenCreate]{
	{"role", "viewer (default), operator or admin", setRole(func(t *apiv1.TokenCreate) *apiv1.Role { return &t.Role })},
	{"expires", "90d (default), 1y, or never", func(t *apiv1.TokenCreate, v string) error {
		days, err := parseDays(v)
		t.Days = &days
		if v == "never" {
			return nil
		}
		if err == nil && days < 1 {
			err = errDays
		}
		return err
	}},
	{"agent", "yes for an AI agent: it reads, starts, stops and deploys by itself, and a person accepts the rest", func(t *apiv1.TokenCreate, v string) error {
		return yesNo(&t.Agent, v)
	}},
	{"ask-to-deploy", "yes for an agent that also waits for a person before it deploys", func(t *apiv1.TokenCreate, v string) error {
		return yesNo(&t.AskToDeploy, v)
	}},
	{"ask-to-operate", "yes for an agent that also waits for a person before it starts, stops or restarts", func(t *apiv1.TokenCreate, v string) error {
		return yesNo(&t.AskToOperate, v)
	}},
}

var errDays = errors.New("use days or years, such as 30d or 1y")

func parseDays(v string) (int, error) {
	number, factor := strings.TrimSuffix(v, "d"), 1
	if text, ok := strings.CutSuffix(v, "y"); ok {
		number, factor = text, daysPerYear
	}
	n, err := strconv.Atoi(number)
	if err != nil || n > 1<<20 {
		return 0, errDays
	}
	return n * factor, nil
}

func addAccount(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.AccountCreate{Name: args[0], Role: apiv1.RoleViewer}
	if err := apply(accountSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateAccountWithResponse(cmd.Context(), &apiv1.CreateAccountParams{DryRun: c.dryRun}, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return c.showInvitation(cmd, api, resp.JSON200, resp.JSON201)
}

func (c *change) showInvitation(cmd *cobra.Command, api *client.Client, plan *apiv1.Plan, i *apiv1.Invitation) error {
	if plan != nil {
		return c.showPlan(cmd, plan)
	}
	if i == nil {
		return errors.New("the server gave an unexpected answer")
	}
	return c.out.print(cmd.OutOrStdout(), i, func(w io.Writer) {
		site := api.Site()
		if site == "" {
			site = "https://ADDRESS-OF-THE-WEB-INTERFACE"
		}
		_, _ = fmt.Fprintf(w, "%s is invited, with the role %s. Send them this link, which serves once before %s:\n%s%s\n",
			i.Account.Name, i.Account.Role, moment(&i.ExpiresAt), site, i.Path)
	})
}

func newInviteCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "invite ACCOUNT",
		Short: "Give an account a new invitation, to choose another password",
		Long: "Give an account a new invitation: the one before expired, or its owner forgot the password or lost the phone of the\n" +
			"double authentication. The account works as before until the invitation is accepted. \"vfctl add account\" invites\n" +
			"someone new.",
		Example: "  vfctl invite dora",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.InviteAgainWithResponse(cmd.Context(), args[0], &apiv1.InviteAgainParams{DryRun: c.dryRun})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return c.showInvitation(cmd, api, resp.JSON200, resp.JSON201)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeAccounts(cmd, &c.conn)
		},
	}
	c.addFlags(cmd)
	_ = cmd.Flags().MarkHidden("no-wait")
	return cmd
}

func changeAccount(cmd *cobra.Command, c *change, args []string) error {
	var body apiv1.AccountCreate
	if err := apply(accountSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	if body.Role == "" {
		return usageError{errors.New("role= is required")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.ChangeAccountWithResponse(cmd.Context(), args[0], &apiv1.ChangeAccountParams{DryRun: c.dryRun}, apiv1.AccountChange{Role: body.Role})
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if c.dryRun {
		plan, err := resp.JSON200.AsPlan()
		if err != nil {
			return err
		}
		return c.showPlan(cmd, &plan)
	}
	account, err := resp.JSON200.AsAccount()
	if err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), account, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s has the role %s\n", account.Name, account.Role)
	})
}

func deleteAccount(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteAccountWithResponse(ctx, name, &apiv1.DeleteAccountParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listAccounts(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListAccountsWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "ROLE", "STATE", "DOUBLE AUTHENTICATION", "LAST LOGIN"}}
		for _, a := range resp.JSON200.Items {
			state := string(a.State)
			if a.State == apiv1.AccountInvited {
				state += " until " + moment(a.InvitedUntil)
			}
			rows = append(rows, []string{a.Name, string(a.Role), state, onOff(a.Totp), moment(a.LastLoginAt)})
		}
		table(w, rows)
	})
}

func addToken(cmd *cobra.Command, c *change, args []string) error {
	body := apiv1.TokenCreate{Name: args[0], Role: apiv1.RoleViewer}
	if err := apply(tokenSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateTokenWithResponse(cmd.Context(), &apiv1.CreateTokenParams{DryRun: c.dryRun}, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 != nil {
		return c.showPlan(cmd, resp.JSON200)
	}
	if resp.JSON201 == nil {
		return errors.New("the server gave an unexpected answer")
	}
	made := resp.JSON201
	// The secret alone goes to stdout: a script can keep it as it is.
	lasts := "It works until " + moment(made.Token.ExpiresAt) + "."
	if made.Token.ExpiresAt == nil {
		lasts = "It never expires: if it leaks, only \"vfctl delete token " + made.Token.Name + "\" stops it."
	}
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Copy the token %s now, it is not shown again. %s\n", made.Token.Name, lasts)
	if made.Token.Agent {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "The agent connects with \"vfctl mcp\", or at %s/mcp.\n", cmp.Or(api.Site(), "https://ADDRESS-OF-THE-WEB-INTERFACE"))
	}
	return c.out.print(cmd.OutOrStdout(), made, func(w io.Writer) { _, _ = fmt.Fprintln(w, made.Secret) })
}

func deleteToken(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteTokenWithResponse(ctx, name, &apiv1.DeleteTokenParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listTokens(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListTokensWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "ROLE", "FOR", "OWNER", "LAST USED", "EXPIRES"}}
		for _, t := range resp.JSON200.Items {
			expires := "never"
			if t.ExpiresAt != nil {
				expires = moment(t.ExpiresAt)
				if t.ExpiresAt.Before(time.Now()) {
					expires = "expired"
				}
			}
			whom := "programs"
			switch {
			case t.AskToDeploy && t.AskToOperate:
				whom = "an agent, which asks to deploy and to operate"
			case t.AskToDeploy:
				whom = "an agent, which asks to deploy"
			case t.AskToOperate:
				whom = "an agent, which asks to operate"
			case t.Agent:
				whom = "an agent"
			}
			rows = append(rows, []string{t.Name, string(t.Role), whom, t.Owner, moment(t.LastUsedAt), expires})
		}
		table(w, rows)
	})
}

func completeAccounts(cmd *cobra.Command, conn *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	c, err := conn.open()
	if err != nil {
		return nil, directive
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	resp, err := c.ListAccountsWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil, directive
	}
	var out []cobra.Completion
	for _, a := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(a.Name, string(a.Role)))
	}
	return out, directive
}

func completeTokens(cmd *cobra.Command, conn *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	c, err := conn.open()
	if err != nil {
		return nil, directive
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	resp, err := c.ListTokensWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil, directive
	}
	var out []cobra.Completion
	for _, t := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(t.Name, string(t.Role)))
	}
	return out, directive
}

func newWhoamiCommand() *cobra.Command {
	var conn connection
	var out output
	cmd := &cobra.Command{
		Use:     "whoami",
		Short:   "Show who the server takes you for, and what you may do",
		Example: "  vfctl whoami",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.GetSessionWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
				rows := [][]string{{"you are", describeActor(resp.JSON200.Actor)}, {"role", string(resp.JSON200.Role)}}
				if agent := resp.JSON200.Agent; agent != nil {
					var asks []string
					if resp.JSON200.Role == apiv1.RoleAdmin {
						asks = append(asks, "create, change or delete")
					}
					if agent.AskToDeploy {
						asks = append(asks, "deploy")
					}
					if agent.AskToOperate {
						asks = append(asks, "start, stop or restart")
					}
					if len(asks) > 0 {
						rows = append(rows, []string{"asks a person to", strings.Join(asks, "; ")})
					}
				}
				table(w, rows)
			})
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func describeActor(a apiv1.Actor) string {
	switch a.Kind {
	case apiv1.ActorToken:
		return "token " + a.Name
	case apiv1.ActorAgent:
		return "agent " + a.Name
	case apiv1.ActorRoutine:
		return "routine " + a.Name
	case apiv1.ActorAdminToken:
		return "administration token"
	case apiv1.ActorLocal:
		if a.Name == "" {
			return "someone on the node"
		}
		return a.Name + " (on the node)"
	case apiv1.ActorVirtualFleet:
		return "VirtualFleet"
	case apiv1.ActorAnonymous:
		return "someone"
	default:
		return a.Name
	}
}

const auditShown = 50

func newAuditCommand() *cobra.Command {
	var conn connection
	var out output
	var params apiv1.ListAuditParams
	var result string
	cmd := &cobra.Command{
		Use:   "audit [TEXT]",
		Short: "Show who did what, and what was refused",
		Long: "Show who did what, most recent first: every change, every console, every login, and everything that a role does not\n" +
			"allow. With a text, only the entries that hold it.",
		Example: "  vfctl audit\n  vfctl audit web --result refused\n  vfctl audit --actor dora --limit 200 -o json",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				params.Q = args[0]
			}
			params.Result = apiv1.AuditResult(result)
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.ListAuditWithResponse(cmd.Context(), &params)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { auditTable(w, *resp.JSON200) })
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().StringVar(&params.Actor, "actor", "", "only what this account or this token did")
	cmd.Flags().StringVar(&result, "result", "", "only this result: done, running, refused or failed")
	cmd.Flags().IntVar(&params.Limit, "limit", auditShown, "how many entries to show, 200 at most")
	cmd.Flags().Int64Var(&params.Before, "before", 0, "only the entries before this one, to read further back")
	_ = cmd.RegisterFlagCompletionFunc("result", cobra.FixedCompletions([]string{"done", "running", "refused", "failed"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func auditTable(w io.Writer, page apiv1.AuditList) {
	rows := [][]string{{"TIME", "WHO", "ACTION", "TARGET", "RESULT", "FROM", "DETAILS"}}
	for _, e := range page.Items {
		from := string(e.Via)
		if e.Address != "" {
			from += " " + e.Address
		}
		details := make([]string, 0, len(e.Details)+1)
		for key, value := range e.Details {
			details = append(details, key+"="+value)
		}
		slices.Sort(details)
		if e.Message != "" {
			details = append(details, e.Message)
		}
		rows = append(rows, []string{moment(&e.Time), describeActor(e.Actor), words(e.Action), e.Target, string(e.Result), from, strings.Join(details, " ")})
	}
	table(w, rows)
	if page.Next != 0 {
		_, _ = fmt.Fprintf(w, "\nThere are older entries: --before %d\n", page.Next)
	}
}

// words turns an operationId into words: "stopInstance" is "stop instance".
func words(operation string) string {
	var b strings.Builder
	for _, r := range operation {
		if unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
