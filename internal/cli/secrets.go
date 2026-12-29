package cli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const (
	secretWord = "secret"
	// A variable of a container that is a secret of its group, or one of an app.
	envSecretPrefix    = "env-secret."
	sharedSecretPrefix = "shared-secret."
	// A file of a container that is a secret of its group.
	fileSecretPrefix = "file-secret."
	secretsDirectory = "/run/secrets"

	maxGenerated = 512
)

// secretInput is what "vfctl add secret" and "vfctl set secret" read.
type secretInput struct{ value, about *string }

var secretSettings = []keyed[secretInput]{
	{"file", "the file that holds its value, or /dev/stdin: a command stays in the history of the terminal", func(s *secretInput, v string) error {
		value, err := readSecret(v)
		return s.give(value, err)
	}},
	{"generate", "32, to give it a random value of this many letters and digits instead", func(s *secretInput, v string) error {
		n, err := strconv.Atoi(v)
		if err != nil || n < 16 || n > maxGenerated {
			return fmt.Errorf("use a number between 16 and %d", maxGenerated)
		}
		var b strings.Builder
		for b.Len() < n {
			b.WriteString(rand.Text())
		}
		return s.give(b.String()[:n], nil)
	}},
	{"desc", "what it opens", func(s *secretInput, v string) error {
		s.about = new(strings.TrimSpace(v))
		return nil
	}},
}

func (s *secretInput) give(value string, err error) error {
	if s.value != nil {
		return errors.New("choose between file= and generate=")
	}
	s.value = &value
	return err
}

// secretFile gives the path of a secret in a container: a mere name goes where programs
// look for them.
func secretFile(name string) string {
	if !path.IsAbs(name) {
		name = path.Join(secretsDirectory, name)
	}
	return path.Clean(name)
}

// parseSecret reads GROUP/NAME.
func parseSecret(word string) (group, name string, err error) {
	group, name, ok := strings.Cut(word, "/")
	if !ok || group == "" || name == "" {
		return "", "", usageError{fmt.Errorf("%q is not a secret: name its group too, as in lab/db-password", word)}
	}
	return group, name, nil
}

func addSecret(cmd *cobra.Command, c *change, args []string) error {
	group, name, err := parseSecret(args[0])
	if err != nil {
		return err
	}
	var in secretInput
	if err := apply(secretSettings, &in, args[1:]); err != nil {
		return usageError{err}
	}
	if in.value == nil {
		return usageError{errors.New("a secret needs a value: use file=, or generate=32")}
	}
	if c.dryRun {
		return usageError{errors.New("a secret has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	body := apiv1.SharedSecretCreate{Name: name, Value: *in.value}
	if in.about != nil {
		body.Description = *in.about
	}
	resp, err := api.CreateSecretWithResponse(cmd.Context(), group, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "secret %s created: a container of the group %s uses it with env-secret.VARIABLE=%s, or with file-secret.%s=%s to read it in a file\n", args[0], group, name, name, name)
	})
}

func changeSecret(cmd *cobra.Command, c *change, args []string) error {
	group, name, err := parseSecret(args[0])
	if err != nil {
		return err
	}
	args = slices.Clone(args)
	for i, arg := range args {
		if arg == "desc=" { // nothing is a choice too
			args[i] += " "
		}
	}
	var in secretInput
	if err := apply(secretSettings, &in, args[1:]); err != nil {
		return usageError{err}
	}
	if c.dryRun {
		return usageError{errors.New("a secret has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.ChangeSecretWithResponse(cmd.Context(), group, name, apiv1.SharedSecretChange{Value: in.value, Description: in.about})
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
		_, _ = fmt.Fprintf(w, "secret %s changed\n", args[0])
		if late := stale(*resp.JSON200); len(late) > 0 {
			_, _ = fmt.Fprintf(w, "still with an earlier value: %s. To give them the new one: vfctl relaunch %s\n", strings.Join(late, ", "), args[0])
		}
	})
}

// stale names what still has an earlier value of a secret.
func stale(s apiv1.SharedSecret) (out []string) {
	for _, u := range s.Uses {
		if u.Stale {
			out = append(out, user(u))
		}
	}
	return out
}

func user(u apiv1.SharedSecretUse) string {
	if u.App != "" {
		return "app " + u.App
	}
	return u.Instance
}

func getSecrets(ctx context.Context, api *client.Client) (*apiv1.SharedSecretList, error) {
	resp, err := api.ListSecretsWithResponse(ctx, &apiv1.ListSecretsParams{})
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

func getSecret(ctx context.Context, api *client.Client, word string) (*apiv1.SharedSecret, error) {
	group, name, err := parseSecret(word)
	if err != nil {
		return nil, err
	}
	resp, err := api.GetSecretWithResponse(ctx, group, name)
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

func deleteSecret(ctx context.Context, api *client.Client, word string, dryRun bool) (*apiv1.Plan, error) {
	group, name, err := parseSecret(word)
	if err != nil {
		return nil, err
	}
	if dryRun {
		s, err := getSecret(ctx, api, word)
		if err != nil {
			return nil, err
		}
		if len(s.Uses) > 0 {
			var users []string
			for _, u := range s.Uses {
				users = append(users, user(u))
			}
			return nil, fmt.Errorf("the secret %s is still used by %s", word, strings.Join(users, ", "))
		}
		return &apiv1.Plan{Actions: []string{"delete the secret " + word + ", and its value"}}, nil
	}
	resp, err := api.DeleteSecretWithResponse(ctx, group, name)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return nil, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listSecrets(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getSecrets(cmd.Context(), api)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"SECRET", "USED BY", "TO RELAUNCH", "CHANGED", "DESCRIPTION"}}
		for _, s := range list.Items {
			var users []string
			for _, u := range s.Uses {
				users = append(users, user(u))
			}
			rows = append(rows, []string{s.Group + "/" + s.Name, few(users), few(stale(s)), moment(&s.ChangedAt), clean(s.Description)})
		}
		table(w, rows)
	})
}

func showSecret(cmd *cobra.Command, api *client.Client, out *output, word string) error {
	s, err := getSecret(cmd.Context(), api, word)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), s, func(w io.Writer) {
		rows := [][]string{{"name", s.Group + "/" + s.Name}}
		if s.Description != "" {
			rows = append(rows, []string{"description", clean(s.Description)})
		}
		rows = append(rows, []string{"created", moment(&s.CreatedAt)}, []string{"value changed", moment(&s.ChangedAt)})
		for _, u := range s.Uses {
			text := user(u) + ": " + strings.Join(slices.Concat(u.Variables, u.Files), ", ")
			if u.Stale {
				text += ", still with an earlier value"
			}
			rows = append(rows, []string{"used by", text})
		}
		table(w, rows)
	})
}

var completeSecrets = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getSecrets(ctx, c)
	if err != nil {
		return nil
	}
	for _, s := range list.Items {
		out = append(out, cobra.CompletionWithDesc(s.Group+"/"+s.Name, clean(s.Description)))
	}
	return out
})

func newRevealCommand() *cobra.Command {
	var (
		conn connection
		out  output
	)
	cmd := &cobra.Command{
		Use:     "reveal GROUP/SECRET",
		Short:   "Show the value of a secret",
		Long:    "Show the value of a secret. Only administrators can, and the audit log keeps a trace of it.",
		Example: "  vfctl reveal lab/db-password",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			group, name, err := parseSecret(args[0])
			if err != nil {
				return err
			}
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.ReadSecretWithResponse(cmd.Context(), group, name)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { // as it is: it often goes to a program
				_, _ = fmt.Fprintln(w, resp.JSON200.Value)
			})
		},
		ValidArgsFunction: completeOneSecret(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func completeOneSecret(conn *connection) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completeSecrets(cmd, conn)
	}
}

func newRelaunchCommand() *cobra.Command {
	var (
		c       change
		timeout grace
	)
	cmd := &cobra.Command{
		Use:   "relaunch GROUP/SECRET [INSTANCE|app/NAME...]",
		Short: "Give the new value of a secret to what uses it",
		Long: "Give the new value of a secret to what still has an earlier one, or to those that are named.\n" +
			"A container is recreated with its volumes, and an app is deployed again: VirtualFleet asks before anything stops.",
		Example: "  vfctl relaunch lab/db-password\n  vfctl relaunch lab/db-password web app/shop --yes",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			group, name, err := parseSecret(args[0])
			if err != nil {
				return err
			}
			var body apiv1.SecretRelaunch
			if len(args) > 1 {
				instances, apps := []string{}, []string{}
				for _, word := range args[1:] {
					if app, ok := strings.CutPrefix(word, appWord+"/"); ok {
						apps = append(apps, app)
					} else {
						instances = append(instances, word)
					}
				}
				body = apiv1.SecretRelaunch{Instances: &instances, Apps: &apps}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			send := func(dryRun bool) (*apiv1.Plan, *apiv1.SecretRelaunched, error) {
				resp, err := api.RelaunchSecretWithResponse(cmd.Context(), group, name,
					&apiv1.RelaunchSecretParams{Restart: true, Timeout: timeout.seconds, DryRun: dryRun}, body)
				if err != nil {
					return nil, nil, client.Check(err, nil, nil)
				}
				return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
			}
			if c.dryRun || !c.yes {
				plan, _, err := send(true)
				switch {
				case err != nil:
					return err
				case plan == nil:
					return errAnswer
				case c.dryRun:
					return c.showPlan(cmd, plan)
				case len(plan.Actions) > 0:
					if err := confirm(cmd, plan); err != nil {
						return err
					}
				}
			}
			_, done, err := send(false)
			if err != nil {
				return err
			}
			if done == nil {
				return errAnswer
			}
			return c.relaunched(cmd, api, args[0], *done)
		},
		ValidArgsFunction: completeOneSecret(&c.conn),
	}
	c.addFlags(cmd)
	timeout.addFlag(cmd)
	c.addYes(cmd)
	return cmd
}

// relaunched follows the instances, then the apps.
func (c *change) relaunched(cmd *cobra.Command, api *client.Client, word string, done apiv1.SecretRelaunched) error {
	if len(done.Operations)+len(done.Releases) == 0 && c.out == outputText {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "all that uses %s has its value already\n", word)
		return nil
	}
	text := *c
	stdout := cmd.OutOrStdout()
	if c.out != outputText { // one object, at the end
		text.out = outputText
		cmd.SetOut(cmd.ErrOrStderr())
		defer cmd.SetOut(stdout)
	}
	failures := []error{text.followAll(cmd, api, done.Operations, nil)}
	for _, r := range done.Releases {
		failures = append(failures, text.deployed(cmd, api, r.App, r.Release))
	}
	if c.out != outputText {
		failures = append(failures, c.out.print(stdout, done, nil))
	}
	return errors.Join(failures...)
}
