package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const profileHelp = `Profiles, on the whole database and the tables to come:
  read   read the tables
  write  also add, change and delete what they hold
  owner  also make, change and delete the tables themselves
  none   nothing more than its roles`

// databaseUser is what the parameters of a user say.
type databaseUser struct {
	profile *apiv1.DatabaseProfile
	roles   *[]string
}

var (
	profileSetting = keyed[databaseUser]{"profile", "read, write, owner or none, on the whole database", func(u *databaseUser, v string) error {
		p := apiv1.DatabaseProfile(v)
		if !slices.Contains([]apiv1.DatabaseProfile{apiv1.NoProfile, apiv1.ReadProfile, apiv1.WriteProfile, apiv1.OwnerProfile}, p) {
			return errors.New("use read, write, owner or none")
		}
		u.profile = &p
		return nil
	}}
	databaseUserSettings = []keyed[databaseUser]{profileSetting, {"roles", "the roles that it has, separated by commas, or none. One at most in MariaDB", func(u *databaseUser, v string) error {
		u.roles = &[]string{}
		for name := range strings.SplitSeq(v, ",") {
			if name = strings.TrimSpace(name); name != "" && v != string(apiv1.NoProfile) {
				*u.roles = append(*u.roles, name)
			}
		}
		return nil
	}}}
	databaseRoleSettings = []keyed[databaseUser]{profileSetting}
)

// roll is a command about the users of a database.
type roll struct {
	conn   connection
	out    output
	yes    bool
	giveTo string
}

func (r *roll) command(use, short, example string, args cobra.PositionalArgs, run func(cmd *cobra.Command, api *client.Client, args []string) error) *cobra.Command {
	cmd := &cobra.Command{
		Use: use, Short: short, Long: short + ".", Example: example, Args: usageArgs(args),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := r.conn.open()
			if err != nil {
				return err
			}
			return run(cmd, api, args)
		},
		ValidArgsFunction: completeRoll(&r.conn, strings.Contains(use, " ROLE")),
	}
	r.conn.addFlags(cmd)
	r.out.addFlag(cmd)
	return cmd
}

func newDatabaseCommand() *cobra.Command {
	show := &roll{}
	cmd := show.command("database APP", "Show or change the users of a database of the catalog", "  vfctl database data\n  vfctl database add-user data lea profile=read\n  vfctl set app front link=lea@data",
		cobra.ExactArgs(1), func(cmd *cobra.Command, api *client.Client, args []string) error {
			resp, err := api.ListDatabaseUsersWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			return show.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { describeRoll(w, *resp.JSON200) })
		})
	cmd.Long = `Show or change the users of a PostgreSQL or a MariaDB of the catalog, which must be running.

VirtualFleet makes the password of a user, and keeps it in a secret of the project: "vfctl reveal"
shows it, and an app uses it with link=USER@APP.

` + profileHelp
	cmd.AddCommand(
		newDatabaseAddCommand(false), newDatabaseAddCommand(true), newDatabaseSetCommand(false), newDatabaseSetCommand(true),
		newDatabasePasswordCommand(), newDatabaseSwitchCommand(true), newDatabaseSwitchCommand(false),
		newDatabaseDeleteCommand(false), newDatabaseDeleteCommand(true),
	)
	return cmd
}

func describeRoll(w io.Writer, d apiv1.DatabaseUsers) {
	rows := [][]string{{"NAME", "KIND", "PROFILE", "ROLES", "APPS", "BY HAND"}}
	for _, u := range slices.Concat(d.Users, d.Roles) {
		kind := string(u.Kind)
		if u.Disabled {
			kind += ", disabled"
		}
		var rights []string
		for _, r := range u.Rights {
			rights = append(rights, clean(describeRight(r)))
		}
		if n := len(rights) + u.MoreRights; n > 2 {
			rights = []string{rights[0], fmt.Sprintf("and %d more", n-1)}
		}
		rows = append(rows, []string{clean(u.Name), kind, string(u.Profile), clean(few(u.Roles)), few(u.Apps), strings.Join(rights, "; ")})
	}
	table(w, rows)
}

func describeRight(r apiv1.DatabaseRight) string {
	privileges := strings.Join(r.Privileges, ", ")
	switch r.Kind {
	case apiv1.ServerRight:
		return privileges + " on the server"
	case apiv1.MemberRight:
		return "has the role " + r.On
	default:
		return privileges + " on the " + string(r.Kind) + " " + r.On
	}
}

func roleWords(role bool) (suffix, word string) {
	if role {
		return "role", "ROLE"
	}
	return "user", "USER"
}

func (r *roll) told(cmd *cobra.Command, u *apiv1.DatabaseUser, h *http.Response, failure *apiv1.Error, err error, text func(w io.Writer, u apiv1.DatabaseUser)) error {
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, h, failure); err != nil {
		return err
	}
	if u == nil {
		return errAnswer
	}
	return r.out.print(cmd.OutOrStdout(), u, func(w io.Writer) { text(w, *u) })
}

// passwordIs says where a new password is.
func passwordIs(ctx context.Context, api *client.Client, app string, u apiv1.DatabaseUser) string {
	resp, err := api.GetAppWithResponse(ctx, app)
	if err != nil || resp.JSON200 == nil || u.Secret == "" {
		return ""
	}
	return fmt.Sprintf("its password is in the secret %[1]s/%[2]s: \"vfctl reveal %[1]s/%[2]s\" shows it\n", resp.JSON200.Project, u.Secret)
}

func newDatabaseAddCommand(role bool) *cobra.Command {
	r := &roll{}
	what, word := roleWords(role)
	settings, example := databaseUserSettings, "  vfctl database add-user data lea profile=read\n  vfctl database add-user data tom roles=team"
	if role {
		settings, example = databaseRoleSettings, "  vfctl database add-role data team profile=write"
	}
	cmd := r.command("add-"+what+" APP "+word+" [KEY=VALUE...]", "Add a "+what+" to a database", example, cobra.MinimumNArgs(2), func(cmd *cobra.Command, api *client.Client, args []string) error {
		var in databaseUser
		if err := apply(settings, &in, args[2:]); err != nil {
			return usageError{err}
		}
		if role && in.profile == nil {
			return usageError{errors.New("profile= is required: a role gives something to its users")}
		}
		if role {
			resp, err := api.CreateDatabaseRoleWithResponse(cmd.Context(), args[0], apiv1.DatabaseRoleCreate{Name: args[1], Profile: *in.profile})
			if err != nil {
				return r.told(cmd, nil, nil, nil, err, nil)
			}
			return r.told(cmd, resp.JSON201, resp.HTTPResponse, resp.JSONDefault, nil, func(w io.Writer, u apiv1.DatabaseUser) {
				_, _ = fmt.Fprintf(w, "role %s added to %s\n", u.Name, args[0])
			})
		}
		body := apiv1.DatabaseUserCreate{Name: args[1]}
		if in.profile != nil {
			body.Profile = *in.profile
		}
		if in.roles != nil {
			body.Roles = *in.roles
		}
		resp, err := api.CreateDatabaseUserWithResponse(cmd.Context(), args[0], body)
		if err != nil {
			return r.told(cmd, nil, nil, nil, err, nil)
		}
		return r.told(cmd, resp.JSON201, resp.HTTPResponse, resp.JSONDefault, nil, func(w io.Writer, u apiv1.DatabaseUser) {
			_, _ = fmt.Fprintf(w, "user %s added to %s\n%s", u.Name, args[0], passwordIs(cmd.Context(), api, args[0], u))
		})
	})
	cmd.Long += "\n\nParameters:\n" + settingHelp(settings) + "\n\n" + profileHelp
	return cmd
}

func newDatabaseSetCommand(role bool) *cobra.Command {
	r := &roll{}
	what, word := roleWords(role)
	settings, example := databaseUserSettings, "  vfctl database set-user data lea profile=write\n  vfctl database set-user data lea profile=none roles=team"
	if role {
		settings, example = databaseRoleSettings, "  vfctl database set-role data team profile=read"
	}
	cmd := r.command("set-"+what+" APP "+word+" KEY=VALUE...", "Change what a "+what+" of a database may do", example, cobra.MinimumNArgs(3), func(cmd *cobra.Command, api *client.Client, args []string) error {
		var in databaseUser
		if err := apply(settings, &in, args[2:]); err != nil {
			return usageError{err}
		}
		changed := func(w io.Writer, u apiv1.DatabaseUser) {
			_, _ = fmt.Fprintf(w, "%s %s of %s changed\n", what, u.Name, args[0])
		}
		if role {
			resp, err := api.ChangeDatabaseRoleWithResponse(cmd.Context(), args[0], args[1], apiv1.DatabaseRoleChange{Profile: *in.profile})
			if err != nil {
				return r.told(cmd, nil, nil, nil, err, nil)
			}
			return r.told(cmd, resp.JSON200, resp.HTTPResponse, resp.JSONDefault, nil, changed)
		}
		resp, err := api.ChangeDatabaseUserWithResponse(cmd.Context(), args[0], args[1], apiv1.DatabaseUserChange{Profile: in.profile, Roles: in.roles})
		if err != nil {
			return r.told(cmd, nil, nil, nil, err, nil)
		}
		return r.told(cmd, resp.JSON200, resp.HTTPResponse, resp.JSONDefault, nil, changed)
	})
	cmd.Long += "\n\nParameters:\n" + settingHelp(settings) + "\n\n" + profileHelp
	return cmd
}

func newDatabaseSwitchCommand(disable bool) *cobra.Command {
	r := &roll{}
	use, short := "enable-user", "Let a user of a database connect again"
	if disable {
		use, short = "disable-user", "Cut the connections of a user of a database, and keep it out without deleting it"
	}
	return r.command(use+" APP USER", short, "  vfctl database "+use+" data lea", cobra.ExactArgs(2), func(cmd *cobra.Command, api *client.Client, args []string) error {
		resp, err := api.ChangeDatabaseUserWithResponse(cmd.Context(), args[0], args[1], apiv1.DatabaseUserChange{Disabled: &disable})
		if err != nil {
			return r.told(cmd, nil, nil, nil, err, nil)
		}
		return r.told(cmd, resp.JSON200, resp.HTTPResponse, resp.JSONDefault, nil, func(w io.Writer, u apiv1.DatabaseUser) {
			_, _ = fmt.Fprintf(w, "user %s of %s %sd\n", u.Name, args[0], strings.TrimSuffix(use, "-user"))
		})
	})
}

func newDatabasePasswordCommand() *cobra.Command {
	r := &roll{}
	cmd := r.command("new-password APP USER", "Give a new password to a user of a database", "  vfctl database new-password data lea", cobra.ExactArgs(2), func(cmd *cobra.Command, api *client.Client, args []string) error {
		resp, err := api.RenewDatabasePasswordWithResponse(cmd.Context(), args[0], args[1])
		if err != nil {
			return r.told(cmd, nil, nil, nil, err, nil)
		}
		return r.told(cmd, resp.JSON200, resp.HTTPResponse, resp.JSONDefault, nil, func(w io.Writer, u apiv1.DatabaseUser) {
			where := passwordIs(cmd.Context(), api, args[0], u)
			_, _ = fmt.Fprintf(w, "user %s of %s has a new password\n%s", u.Name, args[0], where)
			if _, secret, found := strings.Cut(where, "vfctl reveal "); found && len(u.Apps) > 0 {
				secret, _, _ = strings.Cut(secret, "\"")
				_, _ = fmt.Fprintf(w, "still with the former one: %s. To give them the new one: vfctl relaunch %s\n", strings.Join(u.Apps, ", "), secret)
			}
		})
	})
	cmd.Long = "Give a new password to a user of a database. The former one stops working at once, and the connections that are open go on."
	return cmd
}

func newDatabaseDeleteCommand(role bool) *cobra.Command {
	r := &roll{}
	what, word := roleWords(role)
	cmd := r.command("delete-"+what+" APP "+word, "Delete a "+what+" of a database", "  vfctl database delete-"+what+" data "+map[bool]string{true: "team", false: "lea --give-to=tom"}[role], cobra.ExactArgs(2),
		func(cmd *cobra.Command, api *client.Client, args []string) error {
			if !r.yes {
				actions := []string{"delete the " + what + " " + args[1] + " of the database " + args[0]}
				if r.giveTo != "" {
					actions = append(actions, "give what it owns to "+r.giveTo)
				}
				if err := confirm(cmd, &apiv1.Plan{Actions: actions}); err != nil {
					return err
				}
			}
			var (
				h       *http.Response
				failure *apiv1.Error
				err     error
			)
			if role {
				var resp *apiv1.DeleteDatabaseRoleResponse
				if resp, err = api.DeleteDatabaseRoleWithResponse(cmd.Context(), args[0], args[1], &apiv1.DeleteDatabaseRoleParams{GiveTo: r.giveTo}); err == nil {
					h, failure = resp.HTTPResponse, resp.JSONDefault
				}
			} else {
				var resp *apiv1.DeleteDatabaseUserResponse
				if resp, err = api.DeleteDatabaseUserWithResponse(cmd.Context(), args[0], args[1], &apiv1.DeleteDatabaseUserParams{GiveTo: r.giveTo}); err == nil {
					h, failure = resp.HTTPResponse, resp.JSONDefault
				}
			}
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, h, failure); err != nil {
				return err
			}
			return r.out.print(cmd.OutOrStdout(), struct{}{}, func(w io.Writer) { _, _ = fmt.Fprintf(w, "%s %s of %s deleted\n", what, args[1], args[0]) })
		})
	cmd.Flags().BoolVarP(&r.yes, "yes", "y", false, "do not ask")
	cmd.Flags().StringVar(&r.giveTo, "give-to", "", "who gets the tables that it owns, in PostgreSQL")
	return cmd
}

func completeRoll(conn *connection, role bool) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		const directive = cobra.ShellCompDirectiveNoFileComp
		adds := strings.HasPrefix(cmd.Name(), "add-")
		switch {
		case len(args) == 0:
			return completeApps(cmd, conn)
		case len(args) == 1 && !adds && cmd.HasParent() && cmd.Parent().Name() == "database":
			api, err := conn.open()
			if err != nil {
				return nil, directive
			}
			resp, err := api.ListDatabaseUsersWithResponse(cmd.Context(), args[0])
			if err != nil || resp.JSON200 == nil {
				return nil, directive
			}
			list := resp.JSON200.Users
			if role {
				list = resp.JSON200.Roles
			}
			var out []cobra.Completion
			for _, u := range list {
				if u.Kind == apiv1.PlainDatabaseUser || u.Kind == apiv1.DatabaseRole {
					out = append(out, cobra.CompletionWithDesc(u.Name, string(u.Profile)))
				}
			}
			return out, directive
		case len(args) > 1 && (adds || strings.HasPrefix(cmd.Name(), "set-")):
			out := []cobra.Completion{cobra.CompletionWithDesc("profile=", profileSetting.hint)}
			if !role {
				out = append(out, cobra.CompletionWithDesc("roles=", "separated by commas"))
			}
			return out, directive | cobra.ShellCompDirectiveNoSpace
		}
		return nil, directive
	}
}
