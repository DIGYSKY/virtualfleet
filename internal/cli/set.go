package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const partHelp = "A list such as port= is replaced as a whole. port+=8080:80 adds to it, and port-=8080:80 takes away.\n" +
	"disk= grows the main disk, disk+=NAME:50G:POOL adds or grows another one, and disk-=NAME detaches it.\n" +
	"A key without a value goes back to the default, and env.NAME-= takes a variable away. env-file= gives several, and leaves the others.\n" +
	"env-secret.NAME=SECRET takes the value of a secret of its group, and env-secret.NAME-= takes the variable away.\n" +
	"file-secret.PATH=SECRET gives it in a file, in /run/secrets without a directory, and file-secret.PATH-= takes the file away."

// setter is the command that changes instances, among other things.
type setter struct {
	change
	restart bool
	timeout grace
}

func readInstance(cmd *cobra.Command, api *client.Client, t target) (*apiv1.InstanceDetail, error) {
	resp, err := api.GetInstanceWithResponse(cmd.Context(), t.name, &apiv1.GetInstanceParams{Type: t.kind})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func isNotFound(err error) bool {
	var failure *client.Error
	return errors.As(err, &failure) && failure.Code == apiv1.NotFound
}

// readChange turns what was typed into what changes, from the current settings.
func readChange(kind apiv1.InstanceType, current fields, args []string) (fields, error) {
	out, env, secrets, paths := fields{}, map[string]any{}, map[string]any{}, map[string]any{}
	var files []string
	seen := map[string]bool{}
	for _, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		if !ok {
			return nil, fmt.Errorf("unexpected argument %q: parameters look like key=value", arg)
		}
		if name, isEnv := strings.CutPrefix(key, envPrefix); isEnv && kind == apiv1.TypeContainer {
			if removed, remove := strings.CutSuffix(name, "-"); remove {
				env[removed] = nil
			} else {
				env[name] = value
			}
			continue
		}
		if key == envFileKey && kind == apiv1.TypeContainer {
			files = append(files, value)
			continue
		}
		if name, ok := strings.CutPrefix(key, envSecretPrefix); ok && kind == apiv1.TypeContainer {
			if removed, remove := strings.CutSuffix(name, "-"); remove {
				secrets[removed] = nil
			} else if secrets[name] = value; value == "" {
				return nil, fmt.Errorf("%s: give the name of a secret of its group", key)
			}
			continue
		}
		if name, ok := strings.CutPrefix(key, fileSecretPrefix); ok && kind == apiv1.TypeContainer {
			removed, remove := strings.CutSuffix(name, "-")
			switch {
			case remove && value == "":
				paths[secretFile(removed)] = nil
			case name == "" || value == "":
				return nil, fmt.Errorf("%s: give the name of a secret of its group", key)
			default:
				paths[secretFile(name)] = value
			}
			continue
		}
		part := ""
		if strings.HasSuffix(key, "+") || strings.HasSuffix(key, "-") {
			key, part = key[:len(key)-1], key[len(key)-1:]
		}
		p, err := findParam(kind, key)
		if err != nil {
			return nil, err
		}
		if p.initial {
			return nil, fmt.Errorf("%s only counts when a VM is created: it cannot change", key)
		}
		if seen[key+part] && part == "" && !p.list {
			return nil, fmt.Errorf("%s is given twice", key)
		}
		seen[key+part] = true
		switch {
		case part != "":
			err = changePart(p, part, value, current, out)
		case value == "":
			if out[p.field] = nil; p.set != nil {
				err = clearSetting(p, out)
			}
		case key == "network":
			out["network"] = value
		default:
			err = p.put(out, value)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	typed := maps.Clone(env)
	if err := readVariables(env, files); err != nil {
		return nil, err
	}
	for name := range secrets { // it wins over the example of a file
		if _, there := typed[name]; !there {
			delete(env, name)
		}
	}
	if len(env) > 0 {
		out["env"] = env
	}
	if len(secrets) > 0 {
		out["env_secrets"] = secrets
	}
	if len(paths) > 0 {
		out["file_secrets"] = paths
	}
	return out, nil
}

func clearSetting(p param, to fields) error {
	switch p.key {
	case "disk":
		return errors.New("it has no value")
	case "network", "hc":
		return nil
	default:
		delete(to, p.field)
		return p.set(to, "")
	}
}

// changePart adds to a list, or takes away from it.
func changePart(p param, part, value string, current, to fields) error {
	field, read, drop := p.field, p.read, p.drop
	switch {
	case p.key == "disk":
		field, read = "disks", readDisk
		drop = func(item any, name string) bool { return named(item) == name }
	case p.key == "network":
		field, read, drop = "nics", text, same
	case !p.list:
		return fmt.Errorf("it is not a list: use %s=", p.key)
	}
	list, started := to[field].([]any)
	if !started {
		list, _ = current[field].([]any)
	}
	list = slices.Clone(list)
	if part == "-" {
		left := slices.DeleteFunc(slices.Clone(list), func(item any) bool { return drop(item, value) })
		if len(left) == len(list) {
			return fmt.Errorf("there is no %q to take away", value)
		}
		to[field] = left
		return nil
	}
	v, err := read(value)
	if err != nil {
		return err
	}
	for _, item := range items(v) {
		name := named(item)
		at := slices.IndexFunc(list, func(other any) bool { return name != "" && named(other) == name })
		if at < 0 {
			list = append(list, item)
			continue
		}
		grown := maps.Clone(list[at].(map[string]any)) // a known disk only changes size
		maps.Copy(grown, item.(map[string]any))
		list[at] = grown
	}
	to[field] = list
	return nil
}

func named(item any) string {
	disk, _ := item.(map[string]any)
	name, _ := disk["name"].(string)
	return name
}

// changeInstance changes the settings of an instance.
func (s *setter) changeInstance(cmd *cobra.Command, api *client.Client, i *apiv1.InstanceDetail, args []string) error {
	current := fields{}
	if i.Settings != nil {
		data, err := json.Marshal(i.Settings)
		if err == nil {
			err = json.Unmarshal(data, &current)
		}
		if err != nil {
			return err
		}
	}
	change, err := readChange(i.Type, current, args)
	if err != nil {
		return usageError{err}
	}
	body, err := json.Marshal(change)
	if err != nil {
		return err
	}
	send := func(dryRun, restart bool) (answer, error) {
		resp, err := api.ChangeInstanceWithBodyWithResponse(cmd.Context(), i.Name,
			&apiv1.ChangeInstanceParams{Restart: restart, Timeout: s.timeout.seconds, DryRun: dryRun}, "application/json", bytes.NewReader(body))
		if err != nil {
			return answer{}, err
		}
		return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
	}
	restart := s.restart
	if !s.dryRun && !restart {
		a, err := send(true, false)
		if err == nil {
			err = client.Check(nil, a.http, a.failure)
		}
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if costs(a.plan) {
			if !s.yes {
				if len(a.plan.Interrupts) > 0 {
					a.plan.Actions = append(a.plan.Actions, "stop "+strings.Join(a.plan.Interrupts, ", ")+" for a while")
				}
				if err := confirm(cmd, a.plan); err != nil {
					return err
				}
				s.told = true
			}
			restart = true
		}
	}
	a, err := send(s.dryRun, restart)
	if err := s.finish(cmd, api, a, err); err != nil || s.dryRun || s.noWait {
		return err
	}
	if after, err := readInstance(cmd, api, target{name: i.Name}); err == nil && after.Pending {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Some of the new settings wait for the next start: vfctl restart %s\n", i.Name)
	}
	return nil
}

func newCloneCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "clone SOURCE NAME [group=GROUP]\n  vfctl clone group SOURCE NAME",
		Short: "Create an independent copy of a stopped instance, or of a group, and start it",
		Long: "Create an independent copy of a stopped instance, and start it. The disks of a VM and the volumes of a container are copied.\n" +
			"What two instances cannot both have stays with the original: a fixed address, the ports of the node, its devices.\n" +
			"The copy of a group has its rules, and a copy of each of its instances: lab-web becomes essai-web in the group essai, and so does web.",
		Example: "  vfctl stop web && vfctl clone web web-test group=lab\n  vfctl stop group lab && vfctl clone group lab essai",
		Args:    usageArgs(cobra.RangeArgs(2, 3)),
		RunE: func(cmd *cobra.Command, args []string) error {
			if args[0] == groupWord && len(args) == 3 && !strings.Contains(args[2], "=") {
				return copyGroup(cmd, &c, args[1:])
			}
			body := apiv1.InstanceClone{Name: args[1]}
			if len(args) == 3 {
				group, ok := strings.CutPrefix(args[2], "group=")
				if !ok {
					return usageError{fmt.Errorf("unknown parameter %q: use group=", args[2])}
				}
				body.Group = group
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.CloneInstanceWithResponse(cmd.Context(), args[0], &apiv1.CloneInstanceParams{DryRun: c.dryRun}, body)
			if err != nil {
				return c.finish(cmd, api, answer{}, err)
			}
			return c.finish(cmd, api, answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) == 1 && args[0] == groupWord {
				return completers[groupWord](cmd, &c.conn)
			}
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeNames(&c.conn, apiv1.OwnershipManaged)(cmd, args, typed)
		},
	}
	c.addFlags(cmd)
	return cmd
}

func newSetupCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:   "setup-script VM",
		Short: "Print what prepares an existing VM to run instances",
		Long: "Print the script that prepares a VM to run instances that VirtualFleet manages. It must run once in the VM, as root.\n" +
			"A VM created with inside= has already done it. Another one needs inside= first, then a restart.\n" +
			"The script installs what is missing, and lets this node alone reach the engines of the VM, without the network.",
		Example: "  vfctl set home inside=ctr --restart\n  vfctl setup-script home | ssh admin@home sudo sh",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.GetSetupScriptWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(resp.Body)
			return err
		},
		ValidArgsFunction: completeNames(&conn, apiv1.OwnershipManaged),
	}
	conn.addFlags(cmd)
	return cmd
}

func newDriftCommand() *cobra.Command {
	var c change
	var yes bool
	cmd := &cobra.Command{
		Use:   "drift NAME accept|restore",
		Short: "Settle a change made outside VirtualFleet: keep it, or restore what was asked",
		Example: "  vfctl drift web restore\n" +
			"  vfctl drift web accept",
		Args: usageArgs(cobra.ExactArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := apiv1.DriftChoice{Choice: apiv1.DriftChoiceChoice(args[1])}
			if !body.Choice.Valid() {
				return usageError{fmt.Errorf("unknown choice %q: use accept or restore", args[1])}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			send := func(dryRun bool) (answer, error) {
				resp, err := api.ResolveDriftWithResponse(cmd.Context(), args[0], &apiv1.ResolveDriftParams{DryRun: dryRun}, body)
				if err != nil {
					return answer{}, client.Check(err, nil, nil)
				}
				return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
			}
			if !c.dryRun && !yes {
				a, err := send(true)
				if err != nil {
					return err
				}
				if costs(a.plan) || a.plan != nil && len(a.plan.Changes) > 0 { // each one with both values
					if err := confirm(cmd, a.plan); err != nil {
						return err
					}
				}
			}
			a, err := send(c.dryRun)
			if err != nil {
				return err
			}
			if a.http.StatusCode == http.StatusNoContent {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s is now expected as it is\n", args[0])
				return nil
			}
			return c.finish(cmd, api, a, nil)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completeNames(&c.conn, apiv1.OwnershipManaged)(cmd, args, typed)
			case 1:
				return []cobra.Completion{"accept", "restore"}, cobra.ShellCompDirectiveNoFileComp
			default:
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
		},
	}
	c.addFlags(cmd)
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not show the differences first")
	return cmd
}
