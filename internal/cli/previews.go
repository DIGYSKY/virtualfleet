package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

var previewSettings = []keyed[apiv1.PreviewsChange]{
	{"domain", "preview.example.org, under a domain that VirtualFleet manages: each one is right under it", func(p *apiv1.PreviewsChange, v string) error { p.Domain = &v; return nil }},
	{"max", "3, how many at the same time", func(p *apiv1.PreviewsChange, v string) error { return setNumber(&p.Max, v) }},
	{"days", "7, how long one stays without a commit", func(p *apiv1.PreviewsChange, v string) error { return setNumber(&p.Days, v) }},
	{"pulls", "yes or no: a preview for each open pull request (yes)", trigger(func(t *apiv1.PreviewTriggersChange) **bool { return &t.Pulls })},
	{"drafts", "yes or no: even for the drafts (yes)", trigger(func(t *apiv1.PreviewTriggersChange) **bool { return &t.Drafts })},
	{"label", "preview, only for the pull requests that have this label. label=none for all of them", func(p *apiv1.PreviewsChange, v string) error {
		triggersOf(p).Label = new(wordOrNone(v))
		return nil
	}},
	{"branches", "develop,feat/*, a preview for each branch like these. branches=none for no branch", func(p *apiv1.PreviewsChange, v string) error {
		triggersOf(p).Branches = new(splitList(v))
		return nil
	}},
	{"tags", "v*-rc*, a preview for the newest tag like this. tags=none for no tag", func(p *apiv1.PreviewsChange, v string) error {
		triggersOf(p).Tags = new(wordOrNone(v))
		return nil
	}},
	{"follow", "yes or no: deploy each new commit (yes), or wait for \"deploy\"", trigger(func(t *apiv1.PreviewTriggersChange) **bool { return &t.Follow })},
}

func triggersOf(p *apiv1.PreviewsChange) *apiv1.PreviewTriggersChange {
	if p.Triggers == nil {
		p.Triggers = &apiv1.PreviewTriggersChange{}
	}
	return p.Triggers
}

func wordOrNone(v string) string {
	if v == noneWord {
		return ""
	}
	return v
}

func splitList(v string) []string {
	out := []string{} // an empty list takes away what there was
	for one := range strings.SplitSeq(wordOrNone(v), ",") {
		if one = strings.TrimSpace(one); one != "" {
			out = append(out, one)
		}
	}
	return out
}

func trigger(field func(*apiv1.PreviewTriggersChange) **bool) func(*apiv1.PreviewsChange, string) error {
	return func(p *apiv1.PreviewsChange, v string) error {
		on, err := toggle(v)
		if err != nil {
			return errors.New("use yes or no")
		}
		*field(triggersOf(p)) = new(on.(bool))
		return nil
	}
}

// databasePrefix is before the name of a database, and "db-" before the rest of its
// settings.
const databasePrefix = "db."

var databaseSettings = []keyed[apiv1.PreviewDatabaseChange]{
	{databasePrefix, "", func(d *apiv1.PreviewDatabaseChange, v string) error {
		if !apiv1.PreviewDatabaseMode(v).Valid() {
			return errors.New("use empty, production, staging, staging-copy or script")
		}
		d.Mode = new(apiv1.PreviewDatabaseMode(v))
		return nil
	}},
	{"db-from.", "", func(d *apiv1.PreviewDatabaseChange, v string) error { d.From = &v; return nil }},
	{"db-script.", "", func(d *apiv1.PreviewDatabaseChange, v string) error { d.Script = &v; return nil }},
	{"db-renew.", "", func(d *apiv1.PreviewDatabaseChange, v string) error {
		on, err := toggle(v)
		if err != nil {
			return errors.New("use yes or no")
		}
		d.Renew = new(on.(bool))
		return nil
	}},
	{"db-clean-file.", "", func(d *apiv1.PreviewDatabaseChange, v string) error {
		var data []byte
		if v != "" {
			var err error
			if data, err = readOwn(v); err != nil {
				return err
			}
		}
		d.Clean = new(string(data))
		return nil
	}},
	{"db-limit.", "", func(d *apiv1.PreviewDatabaseChange, v string) error {
		size, err := units.ParseSize(v)
		d.Limit = &size
		return err
	}},
}

const databaseHelp = "  db.NAME=           what a database of the app begins with in the previews. NAME is the app of the catalog that it is,\n" +
	"                     or compose/ and the name of a service (repeatable):\n" +
	"                       empty         nothing, again with each version (this is the default)\n" +
	"                       production    a copy of the data of the app: whoever pushes a branch can then read them\n" +
	"                       staging       all the previews share the database of db-from.NAME, which stays\n" +
	"                       staging-copy  a copy of it for each preview\n" +
	"                       script        what the SQL script db-script.NAME of the repository puts there\n" +
	"  db-from.NAME=      staging, an app of the catalog in the same project that no other app uses\n" +
	"  db-script.NAME=    db/seed.sql, where the script is in the repository\n" +
	"  db-renew.NAME=     yes or no: begin again with each version. A copy stays unless you say yes\n" +
	"  db-clean-file.NAME=clean.sql, SQL that a copy goes through before the preview can read it. Empty takes it away\n" +
	"  db-limit.NAME=     5G, the largest database that is copied\n"

var previewVerbs = []string{"on", "off", "set", "deploy", "delete", "password"}

func newPreviewsCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "previews APP [on|off|set|deploy|delete|password] [PREVIEW [fresh]|key=value...]",
		Short: "Show each open pull request, branch or tag of an app at an address of its own",
		Long: "Give each open pull request of an app a copy of it, at an address of its own such as\n" +
			"https://shop-12.preview.example.org, which follows its commits and goes away with it.\n\n" +
			"A preview has neither the variables nor the secrets of the app. A variable that the app has and the previews\n" +
			"do not stops them, until it gets a value here. What the app is linked to, such as a database, is new and\n" +
			"empty in each preview, unless a setting below asks for data. The pull requests that come from another\n" +
			"repository never have a preview.\n\n" +
			"The settings below say what else has a preview: some branches, the newest tag. You can also ask for any\n" +
			"branch, tag or commit: that preview stays until you delete it, or for as many days without a commit as\n" +
			"the others. PREVIEW is the number of a pull request, or what the list gives, such as b-develop.\n\n" +
			"  on [key=value...]     start to show them\n" +
			"  off                   stop, and delete the previews with their volumes\n" +
			"  set key=value...      change the settings below\n" +
			"  deploy PREVIEW [fresh]\n" +
			"                        deploy one again, or make it. fresh also fills its databases again\n" +
			"  deploy branch=NAME    make one by hand, or tag=NAME, or commit=HASH with its 40 characters\n" +
			"  delete PREVIEW        delete one with its volumes, until the next commit if it was not made by hand\n" +
			"  password [new|password-file=FILE]\n" +
			"                        show the password that opens the previews of the project, or change it\n\n" +
			"Settings:\n" + settingHelp(previewSettings) +
			"  var.NAME=          a variable of the previews, for the program and for the build (repeatable). var.NAME-= takes it away\n" +
			"  secret-file.NAME=  the same, from a file: a command stays in the history of the terminal\n" +
			databaseHelp,
		Example: "  vfctl previews shop on domain=preview.example.org var.MODE=test secret-file.API_KEY=test-key.txt\n" +
			"  vfctl previews shop set db.data=staging db-from.data=staging\n" +
			"  vfctl previews shop set branches=develop,feat/* tags=v*-rc*\n" +
			"  vfctl previews shop deploy branch=try\n" +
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
	key, fresh := "", false
	var start *apiv1.PreviewStart
	switch verb {
	case "password":
		return c.previewsPassword(cmd, name, rest)
	case "deploy", "delete":
		if fresh = verb == "deploy" && len(rest) == 2 && rest[1] == "fresh"; fresh {
			rest = rest[:1]
		}
		if len(rest) == 1 {
			key = strings.TrimPrefix(rest[0], "#")
		}
		if verb == "deploy" && !fresh {
			start = readStart(key)
		}
		if start == nil && !previewKey.MatchString(key) {
			return usageError{errors.New("give the number of a pull request, or a preview of the list such as b-develop")}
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
	if doomed := doomedBy(now, verb, key, fresh, body); len(doomed) > 0 && !c.yes { // C-04: say exactly what will be lost
		if err := confirm(cmd, &apiv1.Plan{Actions: doomed}); err != nil {
			return err
		}
	}
	if verb == "delete" {
		resp, err := api.DeletePreviewWithResponse(ctx, name, key)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		return c.out.print(cmd.OutOrStdout(), struct {
			Deleted any `json:"deleted"`
		}{deletedKey(key)}, func(w io.Writer) { _, _ = fmt.Fprintf(w, "the preview %s is gone\n", key) })
	}
	if start != nil {
		resp, err := api.CreatePreviewWithResponse(ctx, name, *start)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if now, err = previewsOf(resp.HTTPResponse, resp.JSON200, resp.JSONDefault); err != nil {
			return err
		}
		return c.showPreviews(cmd, name, now)
	}
	if verb == "deploy" {
		resp, err := api.StartPreviewWithResponse(ctx, name, key, &apiv1.StartPreviewParams{Fresh: fresh})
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

var previewKey = regexp.MustCompile("^([1-9][0-9]*|[btc]-[a-z0-9-]+)$")

// deletedKey gives a number for a pull request, as before there were others.
func deletedKey(key string) any {
	if n, err := strconv.Atoi(key); err == nil {
		return n
	}
	return key
}

func readStart(arg string) *apiv1.PreviewStart {
	kind, value, _ := strings.Cut(arg, "=")
	switch kind {
	case "branch":
		return &apiv1.PreviewStart{Branch: value}
	case "tag":
		return &apiv1.PreviewStart{Tag: value}
	case "commit":
		return &apiv1.PreviewStart{Commit: value}
	}
	return nil
}

func describePreview(p apiv1.PreviewOf) string {
	of := nameOfPreview(apiv1.PullRequest{Key: p.Key, Kind: p.Kind, Title: p.Title}) + " of " + p.App
	if p.Kind == apiv1.PreviewKindPull {
		of += ": " + clean(p.Title)
	}
	return "of " + of
}

func nameOfPreview(p apiv1.PullRequest) string {
	if p.Kind == apiv1.PreviewKindPull {
		return "the pull request " + p.Key
	}
	return "the " + string(p.Kind) + " " + clean(p.Title)
}

// doomedBy says which previews a command deletes. The triggers may take others away, at
// the next look.
func doomedBy(now *apiv1.Previews, verb, key string, fresh bool, body apiv1.PreviewsChange) (out []string) {
	all := verb == "off" || body.Domain != nil && *body.Domain != now.Domain
	for _, p := range now.Items {
		if p.App != nil && (all || verb == "delete" && p.Key == key) {
			out = append(out, fmt.Sprintf("delete the preview of %s, with its volumes", nameOfPreview(p)))
		}
		if p.App != nil && fresh && p.Key == key && len(now.Databases) > 0 {
			out = append(out, fmt.Sprintf("delete what the databases of the preview of %s have, and fill them again", nameOfPreview(p)))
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
		} else if i := slices.IndexFunc(databaseSettings, func(s keyed[apiv1.PreviewDatabaseChange]) bool { return strings.HasPrefix(key, s.key) }); i >= 0 {
			name := strings.TrimPrefix(key, databaseSettings[i].key)
			at := slices.IndexFunc(body.Databases, func(d apiv1.PreviewDatabaseChange) bool { return d.Name == name })
			if at < 0 {
				at = len(body.Databases)
				body.Databases = append(body.Databases, apiv1.PreviewDatabaseChange{Name: name})
			}
			err = databaseSettings[i].set(&body.Databases[at], value)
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
			_, _ = fmt.Fprintf(w, "%s has no previews: see \"vfctl previews %s on domain=preview.example.org\"\n", name, name)
			if len(p.Missing) > 0 {
				_, _ = fmt.Fprintf(w, "its previews will need their own value for: %s\n", clean(strings.Join(p.Missing, ", ")))
			}
			return
		}
		rows := [][]string{
			{"addresses", "https://" + name + "-PREVIEW." + p.Domain},
			{"previews of", clean(describeTriggers(p.Triggers))},
			{"at most", fmt.Sprintf("%d at the same time, each for %d days without a commit", p.Max, p.Days)},
			{"variables", clean(cmp.Or(strings.Join(p.Variables, ", "), "none"))},
		}
		if len(p.Missing) > 0 {
			rows = append(rows, []string{"missing", clean(strings.Join(p.Missing, ", ")) + ": give each a value, even an empty one"})
		}
		for _, d := range p.Databases {
			rows = append(rows, []string{"database " + clean(d.Name), clean(describeDatabase(d))})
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
			_, _ = fmt.Fprintln(w, "nothing to show for now")
			return
		}
		rows = [][]string{{"PREVIEW", "TITLE", "BRANCH", "STATE", "UNTIL", "ADDRESS"}}
		for _, one := range p.Items {
			state := previewReasons[one.Reason]
			if one.App != nil {
				state = previewState(*one.App)
			}
			if one.Waiting {
				state += ", a newer commit waits for \"deploy\""
			}
			if one.Problem != "" {
				state = one.Problem
			}
			rows = append(rows, []string{one.Key, clean(one.Title), clean(one.Branch), clean(state), moment(one.Until), one.Address})
		}
		table(w, rows)
	})
}

func describeTriggers(t apiv1.PreviewTriggers) string {
	var out []string
	if t.Pulls {
		one := "each open pull request"
		if !t.Drafts {
			one += " that is not a draft"
		}
		if t.Label != "" {
			one += " with the label " + t.Label
		}
		out = append(out, one)
	}
	if len(t.Branches) > 0 {
		out = append(out, "the branches "+strings.Join(t.Branches, ", "))
	}
	if t.Tags != "" {
		out = append(out, "the newest tag "+t.Tags)
	}
	text := cmp.Or(strings.Join(out, "; "), "what you ask for")
	if !t.Follow {
		text += ". A new commit waits for \"deploy\""
	}
	return text
}

func describeDatabase(d apiv1.PreviewDatabase) string {
	out, copies := "empty", false
	switch d.Mode {
	case apiv1.PreviewDatabaseProduction:
		out, copies = "a copy of the data of the app", true
	case apiv1.PreviewDatabaseStaging:
		return "all the previews share " + d.From + ", which stays"
	case apiv1.PreviewDatabaseStagingCopy:
		out, copies = "a copy of "+d.From, true
	case apiv1.PreviewDatabaseScript:
		out = "filled by " + d.Script
	}
	if copies {
		out += ", up to " + units.FormatSize(d.Limit)
		if d.Clean != "" {
			out += ", then cleaned"
		}
	}
	if d.Renew {
		return out + ", again with each version"
	}
	return out + ", then it stays with the commits"
}

var previewReasons = map[apiv1.PullRequestReason]string{
	apiv1.PreviewSoon: "soon", apiv1.PreviewOfFork: "none: it comes from another repository", apiv1.PreviewTooMany: "none: there are enough of them",
	apiv1.PreviewIdle: "none: no commit for a while", apiv1.PreviewLeft: "deleted, until the next commit",
	apiv1.PreviewOfDraft: "none: it is a draft", apiv1.PreviewNoLabel: "none: it does not have the label", apiv1.PreviewByHand: "none: only by hand",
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
