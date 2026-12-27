package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

var previewSettings = []keyed[apiv1.PreviewsChange]{
	{"domain", "preview.example.org, under a domain that VirtualFleet manages: each one is right under it", func(p *apiv1.PreviewsChange, v string) error { p.Domain = &v; return nil }},
	{"max", "3, how many at the same time", func(p *apiv1.PreviewsChange, v string) error { return setNumber(&p.Max, v) }},
	{"days", "7, how long one stays without a commit", func(p *apiv1.PreviewsChange, v string) error { return setNumber(&p.Days, v) }},
}

var previewVerbs = []string{"on", "off", "set", "deploy", "delete", "password"}

func newPreviewsCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "previews APP [on|off|set|deploy|delete|password] [NUMBER|key=value...]",
		Short: "Show each open pull request of an app at an address of its own",
		Long: "Give each open pull request of an app a copy of it, at an address of its own such as\n" +
			"https://shop-12.preview.example.org, which follows its commits and goes away with it.\n\n" +
			"A preview has nothing of the app: neither its variables, nor its secrets, nor its data. A variable that the\n" +
			"app has and the previews do not stops them, until it gets a value here. The pull requests that come from\n" +
			"another repository never have one.\n\n" +
			"  on [key=value...]     start to show them\n" +
			"  off                   stop, and delete the previews with their volumes\n" +
			"  set key=value...      change the settings below\n" +
			"  deploy NUMBER         deploy one again, or make it\n" +
			"  delete NUMBER         delete one with its volumes, until the next commit of its pull request\n" +
			"  password [new|password-file=FILE]\n" +
			"                        show the password that opens the previews of the project, or change it\n\n" +
			"Settings:\n" + settingHelp(previewSettings) +
			"  var.NAME=          a variable of the previews, for the program and for the build (repeatable). var.NAME-= takes it away\n" +
			"  secret-file.NAME=  the same, from a file: a command stays in the history of the terminal",
		Example: "  vfctl previews shop on domain=preview.example.org var.MODE=test secret-file.API_KEY=test-key.txt\n" +
			"  vfctl previews shop\n" +
			"  vfctl previews shop password",
		Args: usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error { return c.previews(cmd, args) },
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completeApps(cmd, &c.conn)
			case 1:
				return previewVerbs, cobra.ShellCompDirectiveNoFileComp
			default:
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
		},
	}
	c.conn.addFlags(cmd)
	c.out.addFlag(cmd)
	c.addYes(cmd)
	return cmd
}

func (c *change) previews(cmd *cobra.Command, args []string) error {
	name, verb, rest := args[0], "", args[min(2, len(args)):]
	if len(args) > 1 {
		if verb = args[1]; !slices.Contains(previewVerbs, verb) {
			return usageError{fmt.Errorf("unknown choice %q: use %s", verb, strings.Join(previewVerbs, ", "))}
		}
	}
	var body apiv1.PreviewsChange
	number := 0
	switch verb {
	case "password":
		return c.previewsPassword(cmd, name, rest)
	case "deploy", "delete":
		var err error
		if len(rest) == 1 {
			number, err = strconv.Atoi(strings.TrimPrefix(rest[0], "#"))
		}
		if len(rest) != 1 || err != nil || number < 1 {
			return usageError{errors.New("give the number of a pull request")}
		}
	default:
		var err error
		if body, err = readPreviews(rest); err != nil {
			return usageError{err}
		}
		if verb == "off" && len(rest) > 0 || verb == "set" && len(rest) == 0 {
			return usageError{errors.New("\"set\" needs what to change, and \"off\" nothing")}
		}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	now, err := getPreviews(ctx, api, name)
	if err != nil || verb == "" {
		if err == nil {
			err = c.showPreviews(cmd, name, now)
		}
		return err
	}
	if doomed := doomedBy(now, verb, number, body); len(doomed) > 0 && !c.yes { // C-04: say exactly what will be lost
		if err := confirm(cmd, &apiv1.Plan{Actions: doomed}); err != nil {
			return err
		}
	}
	if verb == "delete" {
		resp, err := api.DeletePreviewWithResponse(ctx, name, number)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		return c.out.print(cmd.OutOrStdout(), struct {
			Deleted int `json:"deleted"`
		}{number}, func(w io.Writer) {
			_, _ = fmt.Fprintf(w, "the preview of the pull request %d is gone, until its next commit\n", number)
		})
	}
	if verb == "deploy" {
		resp, err := api.StartPreviewWithResponse(ctx, name, number)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if now, err = previewsOf(resp.HTTPResponse, resp.JSON200, resp.JSONDefault); err != nil {
			return err
		}
		return c.showPreviews(cmd, name, now)
	}
	if verb != "set" {
		body.Enabled = new(verb == "on")
	}
	resp, err := api.ChangePreviewsWithResponse(ctx, name, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if now, err = previewsOf(resp.HTTPResponse, resp.JSON200, resp.JSONDefault); err != nil {
		return err
	}
	return c.showPreviews(cmd, name, now)
}

// doomedBy says which previews a command deletes.
func doomedBy(now *apiv1.Previews, verb string, number int, body apiv1.PreviewsChange) (out []string) {
	all := verb == "off" || body.Domain != nil && *body.Domain != now.Domain
	for _, p := range now.Items {
		if p.App != nil && (all || verb == "delete" && p.Number == number) {
			out = append(out, fmt.Sprintf("delete the preview of the pull request %d, with its volumes", p.Number))
		}
	}
	return out
}

func readPreviews(args []string) (body apiv1.PreviewsChange, err error) {
	var ours []string
	for _, arg := range args {
		key, value, _ := strings.Cut(arg, "=")
		if name, ok := strings.CutPrefix(key, varPrefix); ok {
			err = putVariable(&body.Variables, name, value, true, func(v string) (string, error) { return v, nil })
		} else if name, ok := strings.CutPrefix(key, secretPrefix); ok {
			err = putVariable(&body.Variables, name, value, true, readSecret)
		} else {
			ours = append(ours, arg)
		}
		if err != nil {
			return body, fmt.Errorf("%s: %w", key, err)
		}
	}
	return body, apply(previewSettings, &body, ours)
}

func previewsOf(resp *http.Response, got *apiv1.Previews, failure *apiv1.Error) (*apiv1.Previews, error) {
	if err := client.Check(nil, resp, failure); err != nil {
		return nil, err
	}
	if got == nil {
		return nil, errAnswer
	}
	return got, nil
}

func getPreviews(ctx context.Context, api *client.Client, name string) (*apiv1.Previews, error) {
	resp, err := api.GetPreviewsWithResponse(ctx, name)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return previewsOf(resp.HTTPResponse, resp.JSON200, resp.JSONDefault)
}

func (c *change) previewsPassword(cmd *cobra.Command, name string, args []string) error {
	var body *apiv1.PreviewsPassword
	switch {
	case len(args) == 0:
	case len(args) > 1:
		return usageError{errors.New("use new, or password-file=FILE")}
	case args[0] == "new":
		body = &apiv1.PreviewsPassword{}
	default:
		file, ok := strings.CutPrefix(args[0], "password-file=")
		if !ok {
			return usageError{errors.New("use new, or password-file=FILE")}
		}
		password, err := readSecret(file)
		if err != nil {
			return err
		}
		body = &apiv1.PreviewsPassword{Password: password}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	var got *apiv1.PreviewsPassword
	if body == nil {
		resp, err := api.GetPreviewsPasswordWithResponse(cmd.Context(), name)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		got = resp.JSON200
	} else {
		resp, err := api.SetPreviewsPasswordWithResponse(cmd.Context(), name, *body)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		got = resp.JSON200
	}
	if got == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), got, func(w io.Writer) { _, _ = fmt.Fprintln(w, got.Password) })
}

func (c *change) showPreviews(cmd *cobra.Command, name string, p *apiv1.Previews) error {
	return c.out.print(cmd.OutOrStdout(), p, func(w io.Writer) {
		if !p.Enabled {
			_, _ = fmt.Fprintf(w, "%s does not show its pull requests: see \"vfctl previews %s on domain=preview.example.org\"\n", name, name)
			if len(p.Missing) > 0 {
				_, _ = fmt.Fprintf(w, "its previews will need their own value for: %s\n", clean(strings.Join(p.Missing, ", ")))
			}
			return
		}
		rows := [][]string{
			{"addresses", "https://" + name + "-NUMBER." + p.Domain},
			{"at most", fmt.Sprintf("%d at the same time, each for %d days without a commit", p.Max, p.Days)},
			{"variables", clean(cmp.Or(strings.Join(p.Variables, ", "), "none"))},
		}
		if len(p.Missing) > 0 {
			rows = append(rows, []string{"missing", clean(strings.Join(p.Missing, ", ")) + ": give each a value, even an empty one"})
		}
		if p.Subdomain != nil && p.Subdomain.State != apiv1.SubdomainOnline {
			rows = append(rows, []string{"subdomain", clean(strings.TrimSpace(p.Subdomain.Host + ": " + string(p.Subdomain.State) + " " + p.Subdomain.Problem))})
		}
		if cert := p.Certificate; cert != nil {
			rows = append(rows, []string{"certificate", clean(strings.TrimSpace(string(cert.State) + " " + cert.Failure))})
		}
		if p.Error != "" {
			rows = append(rows, []string{"problem", clean(p.Error)})
		}
		table(w, rows)
		_, _ = fmt.Fprintln(w)
		if len(p.Items) == 0 {
			_, _ = fmt.Fprintln(w, "no open pull request")
			return
		}
		rows = [][]string{{"PULL REQUEST", "TITLE", "BRANCH", "PREVIEW", "UNTIL", "ADDRESS"}}
		for _, one := range p.Items {
			state := previewReasons[one.Reason]
			if one.App != nil {
				state = previewState(*one.App)
			}
			if one.Problem != "" {
				state = one.Problem
			}
			rows = append(rows, []string{strconv.Itoa(one.Number), clean(one.Title), clean(one.Branch), clean(state), moment(one.Until), one.Address})
		}
		table(w, rows)
	})
}

var previewReasons = map[apiv1.PullRequestReason]string{
	apiv1.PreviewSoon: "soon", apiv1.PreviewOfFork: "none: it comes from another repository", apiv1.PreviewTooMany: "none: there are enough of them",
	apiv1.PreviewIdle: "none: no commit for a while", apiv1.PreviewLeft: "deleted, until the next commit",
}

func previewState(a apiv1.App) string {
	if a.Latest == nil {
		return "soon"
	}
	out := string(a.Latest.Status)
	if a.Latest.Error != "" {
		out += ": " + a.Latest.Error
	}
	return out
}
