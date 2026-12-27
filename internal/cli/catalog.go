package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// installApp puts an app of the catalog online.
func installApp(cmd *cobra.Command, c *change, name string, a app, rest []string) error {
	if len(rest) > 0 {
		return usageError{fmt.Errorf("%q does not go with template=: its settings are var.NAME=, see \"vfctl catalog %s\"", rest[0], a.template)}
	}
	given := a.AppChange
	given.Args = nil // they are the settings of the app
	if a.project == "" {
		return usageError{errors.New("an app needs project=")}
	}
	if !reflect.DeepEqual(given, apiv1.AppChange{}) {
		return usageError{errors.New("only project=, version=, domain=, tls= and var.NAME= go with template=")}
	}
	if c.dryRun {
		return usageError{fmt.Errorf("--dry-run does not apply: \"vfctl catalog %s\" says what this app is made of", a.template)}
	}
	body := apiv1.Installation{Name: name, Template: a.template, Line: a.line, Domain: a.domain, Https: new(!a.plain), Answers: map[string]string{}}
	for key, value := range a.Args {
		if value != nil {
			body.Answers[key] = *value
		}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.InstallAppWithResponse(cmd.Context(), a.project, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON201 == nil || resp.JSON201.Latest == nil {
		return errAnswer
	}
	return c.deployed(cmd, api, name, *resp.JSON201.Latest)
}

func newCatalogCommand() *cobra.Command {
	var (
		conn connection
		out  output
		more bool
	)
	cmd := &cobra.Command{
		Use:   "catalog [NAME]",
		Short: "List the apps that can be installed without a repository",
		Long: "List the apps that can be installed without a repository, or say what one of them asks.\n" +
			"They come with VirtualFleet, and so do their new versions. Those of the community come from a\n" +
			"public collection: nobody has tried them with VirtualFleet, and they get no right.",
		Example: "  vfctl catalog postgresql\n  vfctl catalog --community\n  vfctl add app data template=postgresql project=shop var.DB_NAME=shop",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.ListCatalogWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			list := resp.JSON200.Items
			if len(args) == 0 {
				list = slices.DeleteFunc(slices.Clone(list), func(a apiv1.CatalogApp) bool { return a.Community != more })
				resp.JSON200.Items = list
				return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
					rows := [][]string{{"NAME", "VERSIONS", "WHAT IT IS"}}
					for _, a := range list {
						rows = append(rows, []string{a.Name, versions(a), a.Summary.En})
					}
					table(w, rows)
				})
			}
			i := slices.IndexFunc(list, func(a apiv1.CatalogApp) bool { return a.Name == args[0] })
			if i < 0 {
				return fmt.Errorf("the catalog has no app named %q", args[0])
			}
			return out.print(cmd.OutOrStdout(), list[i], func(w io.Writer) { describeTemplate(w, list[i]) })
		},
		ValidArgsFunction: completeCatalog(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().BoolVar(&more, "community", false, "list the apps of the community instead of those that VirtualFleet has tried")
	return cmd
}

func versions(a apiv1.CatalogApp) string {
	names := make([]string, len(a.Lines))
	for i, l := range a.Lines {
		names[i] = l.Version
	}
	return strings.Join(names, ", ")
}

func describeTemplate(w io.Writer, a apiv1.CatalogApp) {
	rows := [][]string{{"name", a.Name}, {"what it is", a.Summary.En}, {"site", a.Website}}
	if a.License != "" {
		rows = append(rows, []string{"license", a.License})
	}
	if a.Community {
		rows = append(rows, []string{"tried", "no: it comes from the community"}, []string{"made from", a.Source}, []string{"images", strings.Join(a.Images, ", ")})
		if len(a.Volumes) > 0 {
			rows = append(rows, []string{"volumes", strings.Join(a.Volumes, ", ")})
		}
	}
	for i, l := range a.Lines {
		usual := ""
		if i == 0 {
			usual = ", the usual one"
		}
		rows = append(rows, []string{"version=" + l.Line, l.Version + usual})
	}
	switch {
	case a.Domain == apiv1.DomainRequired && a.Https:
		rows = append(rows, []string{"domain=", "required, over HTTPS"})
	case a.Domain != apiv1.DomainNone:
		rows = append(rows, []string{"domain=", string(a.Domain)})
	}
	for _, q := range a.Questions {
		says := q.Label.En
		switch {
		case q.Option:
			says += ": true or false (default)"
		case q.Default != "":
			says += ": " + q.Default + " by default"
		case q.Optional:
			says += ", optional"
		default:
			says += ", required"
		}
		if q.Fixed {
			says += ", for good"
		}
		rows = append(rows, []string{varPrefix + q.Name + "=", says})
	}
	if len(a.Gives) > 0 {
		rows = append(rows, []string{"gives", strings.Join(a.Gives, ", ") + " to the apps that have link="})
	}
	if a.Note != nil {
		rows = append(rows, []string{"to know", a.Note.En})
	}
	table(w, rows)
}

func completeCatalog(conn *connection) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		api, err := conn.open()
		if err != nil || len(args) > 0 {
			return nil, directive
		}
		resp, err := api.ListCatalogWithResponse(cmd.Context())
		if err != nil || resp.JSON200 == nil {
			return nil, directive
		}
		var out []cobra.Completion
		for _, a := range resp.JSON200.Items {
			out = append(out, cobra.CompletionWithDesc(a.Name, a.Summary.En))
		}
		return out, directive
	}
}

var updateSettings = []keyed[apiv1.AppUpdateStart]{
	{"version", "another major version, for the apps that can change it", func(u *apiv1.AppUpdateStart, v string) error { u.Line = v; return nil }},
	{"to", "where to put the backup, when there are several destinations", func(u *apiv1.AppUpdateStart, v string) error { u.Destination = v; return nil }},
	{"backup", "no, to go on without saving the data first", func(u *apiv1.AppUpdateStart, v string) error {
		on, err := toggle(v)
		if err != nil {
			return errors.New("use yes or no")
		}
		u.WithoutBackup = on == false
		return nil
	}},
}

func newUpdateCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "update APP [KEY=VALUE]...",
		Short: "Go to a new version of an app of the catalog",
		Long: "Go to a new version of an app of the catalog. What holds its data is saved first, and the backup\n" +
			"stays for 30 days. When it fails, nothing changes. \"vfctl rollback\" goes back.\n\nParameters:\n" + settingHelp(updateSettings),
		Example: "  vfctl update data\n  vfctl update cloud version=35 to=nas",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			var body apiv1.AppUpdateStart
			if err := apply(updateSettings, &body, args[1:]); err != nil {
				return usageError{err}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.UpdateAppWithResponse(cmd.Context(), args[0], body)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON202 == nil {
				return errAnswer
			}
			return c.deployed(cmd, api, args[0], *resp.JSON202)
		},
		ValidArgsFunction: completeFirst(completeOneApp(&c.conn), updateSettings),
	}
	c.addWaitFlags(cmd)
	return cmd
}

func newAccessCommand() *cobra.Command {
	var (
		conn connection
		out  output
	)
	cmd := &cobra.Command{
		Use:   "access APP",
		Short: "Show the address and the passwords of an app of the catalog",
		Long:  "Show the address and the passwords of an app of the catalog. The audit log keeps a trace of it.",
		Args:  usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.GetAppAccessWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			way := *resp.JSON200
			return out.print(cmd.OutOrStdout(), way, func(w io.Writer) {
				var rows [][]string
				if way.Url != "" {
					rows = append(rows, []string{"address", way.Url})
				}
				for _, v := range way.Values {
					label := v.Name
					if v.Label != nil {
						label = cmp.Or(strings.ToLower(v.Label.En), v.Name)
					}
					rows = append(rows, []string{label, v.Value})
				}
				for _, v := range way.Gives {
					rows = append(rows, []string{v.Name, v.Value})
				}
				if len(rows) == 0 {
					_, _ = fmt.Fprintln(w, "this app has no password that VirtualFleet made")
					return
				}
				table(w, rows)
			})
		},
		ValidArgsFunction: completeOneApp(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}
