package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const waitSeconds = 30 // per request: the CLI asks again until the end

// target is an instance as typed: the type is optional since names are unique.
type target struct {
	kind apiv1.InstanceType
	name string
}

func parseKind(s string) (apiv1.InstanceType, error) {
	switch kind := apiv1.InstanceType(s); kind {
	case apiv1.TypeVM, apiv1.TypeContainer:
		return kind, nil
	default:
		return "", usageError{fmt.Errorf("unknown type %q: use vm or ctr", s)}
	}
}

func parseTarget(args []string) (target, error) {
	if len(args) == 1 {
		return target{name: args[0]}, nil
	}
	kind, err := parseKind(args[0])
	return target{kind: kind, name: args[1]}, err
}

// parseTargets reads several names, after a type that holds for all of them.
func parseTargets(args []string) []target {
	var kind apiv1.InstanceType
	if len(args) > 1 {
		if k, err := parseKind(args[0]); err == nil {
			kind, args = k, args[1:]
		}
	}
	var out []target
	for _, name := range args {
		if t := (target{kind, name}); !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// change holds what every command that modifies something has in common.
type change struct {
	conn   connection
	out    output
	dryRun bool
	noWait bool
	yes    bool
	told   bool // the warnings were shown before
}

func (c *change) addFlags(cmd *cobra.Command) {
	c.conn.addFlags(cmd)
	c.out.addFlag(cmd)
	cmd.Flags().BoolVar(&c.dryRun, "dry-run", false, "show what would be done, change nothing")
	cmd.Flags().BoolVar(&c.noWait, "no-wait", false, "do not wait for the end of the operation")
}

// answer is what every such call returns.
type answer struct {
	http      *http.Response
	plan      *apiv1.Plan
	operation *apiv1.Operation
	failure   *apiv1.Error
}

func (c *change) finish(cmd *cobra.Command, api *client.Client, a answer, err error) error {
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, a.http, a.failure); err != nil {
		return err
	}
	stdout := cmd.OutOrStdout()
	if a.plan != nil {
		return c.showPlan(cmd, a.plan)
	}
	if a.operation == nil {
		return errors.New("the server gave an unexpected answer")
	}
	op := *a.operation
	if !c.told {
		caution(cmd.ErrOrStderr(), op.Warnings)
	}
	if c.noWait {
		return c.out.print(stdout, op, func(w io.Writer) {
			_, _ = fmt.Fprintf(w, "%s of %s requested, operation %s\n", op.Action, op.Instance, op.Id)
		})
	}
	if op, err = follow(cmd.Context(), api, op); err != nil {
		if cmd.Context().Err() != nil {
			return fmt.Errorf("no longer waiting, but the %s of %s goes on in the server", op.Action, op.Instance)
		}
		return err
	}
	if err := c.out.print(stdout, op, func(w io.Writer) {
		if op.Status == apiv1.OperationSucceeded {
			_, _ = fmt.Fprintf(w, "%s %s\n", op.Instance, past(op.Action))
		}
	}); err != nil {
		return err
	}
	if op.Status == apiv1.OperationFailed {
		return fmt.Errorf("%s of %s failed: %s", op.Action, op.Instance, op.Error)
	}
	return nil
}

func (c *change) showPlan(cmd *cobra.Command, plan *apiv1.Plan) error {
	return c.out.print(cmd.OutOrStdout(), plan, func(w io.Writer) {
		_, _ = fmt.Fprintln(w, "Nothing was changed. This would:")
		printActions(w, plan.Actions)
		if len(plan.Interrupts) > 0 {
			_, _ = fmt.Fprintf(w, "%s would stop.\n", clean(strings.Join(plan.Interrupts, ", ")))
		}
		caution(w, plan.Warnings)
	})
}

func follow(ctx context.Context, api *client.Client, op apiv1.Operation) (apiv1.Operation, error) {
	for op.Status != apiv1.OperationSucceeded && op.Status != apiv1.OperationFailed {
		resp, err := api.GetOperationWithResponse(ctx, op.Id, &apiv1.GetOperationParams{Wait: waitSeconds})
		if err != nil {
			return op, client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return op, err
		}
		op = *resp.JSON200
	}
	return op, nil
}

func caution(w io.Writer, warnings []string) {
	for _, text := range warnings {
		_, _ = fmt.Fprintln(w, "Warning: "+clean(text))
	}
}

func printActions(w io.Writer, actions []string) {
	for _, a := range actions {
		_, _ = fmt.Fprintln(w, "  - "+clean(a))
	}
}

func past(action apiv1.OperationAction) string {
	switch action {
	case apiv1.Create:
		return "created and started"
	case apiv1.Stop:
		return "stopped"
	case apiv1.Delete:
		return "deleted"
	case apiv1.Change:
		return "changed"
	case apiv1.Clone:
		return "copied and started"
	case apiv1.Restore, apiv1.Recover:
		return "restored"
	case apiv1.TakeSnapshot:
		return "kept as it is in a snapshot"
	case apiv1.Revert:
		return "is back to its snapshot"
	case apiv1.DropSnapshot:
		return "no longer has this snapshot"
	case apiv1.BackUp:
		return "saved"
	default:
		return string(action) + "ed"
	}
}

func newAddCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use: "add vm|ctr NAME image=IMAGE [KEY=VALUE...] [-- COMMAND...]\n  vfctl add entrypoint NAME target=CONTAINER[:PORT] [KEY=VALUE...]\n" +
			"  vfctl add network NAME for=vm|ctr [KEY=VALUE...]\n  vfctl add bridge CARD [firewall=ignore]\n  vfctl add pool NAME path=DIRECTORY\n  vfctl add volume NAME [pool=POOL]\n  vfctl add image NAME for=vm|ctr\n  vfctl add registry ADDRESS user=NAME password-file=FILE\n" +
			"  vfctl add group NAME [KEY=VALUE...]\n  vfctl add secret GROUP/NAME file=FILE|generate=LENGTH [desc=TEXT]\n  vfctl add project NAME\n  vfctl add forge NAME type=TYPE token-file=FILE\n  vfctl add app NAME project=PROJECT repo=ADDRESS [KEY=VALUE...]\n" +
			"  vfctl add script NAME file=FILE [about=TEXT]\n  vfctl add dns NAME type=PROVIDER keys-file=FILE\n  vfctl add domain DOMAIN dns=NAME [to=ADDRESSES]\n  vfctl add subdomain SUBDOMAIN [to=ADDRESSES]\n" +
			"  vfctl add account NAME [role=ROLE]\n  vfctl add token NAME [role=ROLE] [expires=90d]\n" +
			"  vfctl add destination NAME path=DIRECTORY\n  vfctl add schedule NAME for=all|NAMES [KEY=VALUE...]\n  vfctl add routine NAME file=FILE [KEY=VALUE...]\n  vfctl add channel NAME type=TYPE [KEY=VALUE...]",
		Short: "Create an instance and start it, an entrypoint, a network, a storage pool, an account...",
		Long: "Create an instance and start it, or open an entrypoint that shares the traffic between a container and its replicas.\n" +
			"An account comes with an invitation: whoever opens it chooses their password. The secret of a token is shown only once.\n\n" +
			paramHelp() + "\n\nParameters of an entrypoint:\n" + settingHelp(entrySettings) +
			"\n\nParameters of a network:\n" + settingHelp(networkSettings) +
			"\n\nA bridge takes the network card of the node that it holds. firewall=ignore accepts that the rules of the firewall which name this card no longer see what comes in. The VMs on it and the node then reach each other. " +
			"The network of the node is cut for a few seconds, and everything is undone after 2 minutes unless you confirm. With --yes, confirm with \"vfctl keep-bridge\"." +
			"\n\nParameters of a storage pool, for the disks of VMs and the volumes of containers:\n" + settingHelp(poolSettings) +
			"\n\nParameters of a volume, that several containers can use and that stays after them:\n" + settingHelp(volumeSettings) +
			"\n\nParameters of an image, to have its latest version before it is needed:\n" + settingHelp(imageSettings) +
			"\n\nParameters of a registry of images that asks for an account. Its name is its address, docker.io for Docker Hub:\n" + settingHelp(registrySettings) +
			"\n\nParameters of a group, which gives rules to its instances:\n" + settingHelp(groupSettings) +
			"\n\nParameters of a secret, a value that the instances and the apps of a group use by its name:\n" + settingHelp(secretSettings) +
			"\n\nParameters of a project, which gathers apps:\n" + settingHelp(projectSettings) +
			"\n\nParameters of an access to a forge, for private repositories:\n" + settingHelp(forgeSettings) + "\n" + forgeHelp +
			"\n\nParameters of an app, which is built from the Dockerfile of a repository. Those of a container also apply, but image= and group=:\n" +
			settingHelp(slices.Concat(firstSettings, buildSettings)) + "\n" + buildHelp +
			"\n\nParameters of a script, which a new VM runs once as root:\n" + settingHelp(scriptSettings) + "\n" + scriptHelp +
			"\n\nParameters of an access to a DNS provider, to create subdomains:\n" + settingHelp(dnsSettings) + "\n" + dnsHelp +
			"\n\nParameters of a domain whose subdomains VirtualFleet manages. The entrypoints then create theirs by themselves:\n" + settingHelp(domainSettings) +
			"\n\nParameters of a subdomain:\n" + settingHelp(subdomainSettings) +
			"\n\nParameters of an account:\n" + settingHelp(accountSettings) +
			"\n\nParameters of a token:\n" + settingHelp(tokenSettings) + "\n\n" + roleHelp +
			"\n\nParameters of a destination for the backups:\n" + settingHelp(destinationSettings) +
			"\n\nParameters of a schedule of backups. Adding it again replaces it:\n" + settingHelp(scheduleSettings) +
			"\n\nParameters of a routine, a script that runs by itself. Adding it again replaces it, and keeps the secrets that are absent:\n" + settingHelp(routineSettings) + "\n" + routineHelp +
			"\n\nParameters of a channel, which tells the alerts. Adding it again replaces it, and keeps the secrets that are absent:\n" + settingHelp(channelSettings) + "\n" + channelHelp +
			"\n\nAn automatic certificate means that you accept the terms of Let's Encrypt.",
		Example: "  vfctl add vm web vcpu=2 mem=4G disk=20G image=debian-13 ssh-key=~/.ssh/id_ed25519.pub\n" +
			"  vfctl add ctr api image=nginx:1.27 port=8080:80 env.TZ=Europe/Paris volume=api-data:/data\n" +
			"  vfctl add ctr job image=busybox restart=no -- sleep 60\n" +
			"  vfctl add vm home image=debian-13 mem=4G inside=ctr && vfctl add ctr home/db image=postgres:18\n" +
			"  vfctl add entrypoint site-in proto=https host=shop.example.org target=site:80\n" +
			"  vfctl add network lab for=ctr type=isolated\n  vfctl add network lan for=vm type=bridge iface=enp3s0\n  vfctl add bridge enp3s0\n" +
			"  vfctl add pool data path=/srv/vm\n  vfctl add image debian-13 for=vm\n" +
			"  vfctl add registry git.example.org user=dora password-file=token.txt\n" +
			"  vfctl add group lab max-mem=8G max-instances=10 isolated=on\n" +
			"  vfctl add secret lab/db-password generate=32 && vfctl add ctr db image=postgres:18 group=lab env-secret.POSTGRES_PASSWORD=db-password\n" +
			"  vfctl add project shop && vfctl add app front project=shop repo=https://git.example.org/me/front listen=8080 domain=shop.example.org\n" +
			"  vfctl add script docker file=install-docker.sh && vfctl add vm web image=debian-13 script=docker\n" +
			"  vfctl add dns perso type=ovh keys-file=keys.txt && vfctl add domain example.org dns=perso && vfctl add subdomain blog.example.org\n" +
			"  vfctl add account dora role=operator\n  vfctl add token ci role=operator expires=1y\n" +
			"  vfctl add destination nas path=/mnt/nas/virtualfleet && vfctl add schedule nightly for=all state=yes at=03:00 keep=7,30d\n" +
			"  vfctl add routine tidy file=tidy.sh at=03:00 days=sun role=viewer\n  vfctl add routine wake file=wake.sh on=alert-opened alerts=stopped only=web role=operator\n" +
			"  vfctl add channel team type=discord url-file=webhook.txt alerts=backup,deployment language=fr\n" +
			"  vfctl add channel phone type=ntfy url-file=topic.txt",
		Args: usageArgs(cobra.MinimumNArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			var command []string
			if at := cmd.ArgsLenAtDash(); at >= 0 {
				args, command = args[:at], args[at:]
			}
			if len(args) < 2 {
				return usageError{errors.New("the type and the name are required")}
			}
			if other := adders[args[0]]; other != nil {
				if len(command) > 0 {
					return usageError{fmt.Errorf("%s %q runs no command", args[0], args[1])}
				}
				return other(cmd, &c, args[1:])
			}
			kind, err := parseKind(args[0])
			if err != nil {
				return err
			}
			req := apiv1.InstanceCreate{Type: kind, Name: args[1], Command: command}
			if err := applyParams(&req, args[2:]); err != nil {
				return usageError{err}
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if kind == apiv1.TypeVM && len(req.SshKeys) == 0 && req.Password == "" {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Warning: without ssh-key= or password-file=, nobody will be able to log in to this VM")
			} else if kind == apiv1.TypeVM && req.Password == "" {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Without password-file=, the console of this VM lets nobody in, only SSH does. To set one later: vfctl set %s password-file=FILE\n", req.Name)
			}
			resp, err := api.CreateInstanceWithResponse(cmd.Context(), &apiv1.CreateInstanceParams{DryRun: c.dryRun}, req)
			if err != nil {
				return c.finish(cmd, api, answer{}, err)
			}
			if err := c.finish(cmd, api, answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil); err != nil {
				return err
			}
			if len(req.Scripts) > 0 && !c.dryRun {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "its scripts run now: \"vfctl script-log %s\" shows them\n", req.Name)
			}
			return nil
		},
		ValidArgsFunction: completeAdd,
	}
	c.addFlags(cmd)
	cmd.Flags().BoolVarP(&c.yes, "yes", "y", false, "with \"bridge\": start without asking")
	return cmd
}

func paramHelp() string {
	var b strings.Builder
	b.WriteString("Parameters:\n")
	rows := make([][]string, 0, len(params)+1)
	for _, p := range params {
		only := ""
		if len(p.kinds) == 1 {
			only = string(p.kinds[0]) + " only, "
		}
		repeat := ""
		if p.list {
			repeat = " (repeatable)"
		}
		rows = append(rows, []string{"  " + p.key + "=", only + p.hint + repeat})
	}
	table(&b, append(rows,
		[]string{"  " + envPrefix + "NAME=", "ctr only, an environment variable (repeatable)"},
		[]string{"  " + envFileKey + "=", "ctr only, a file of NAME=value lines such as .env (repeatable)"},
		[]string{"  " + envSecretPrefix + "NAME=", "ctr only, the secret of its group that gives this variable its value (repeatable)"},
		[]string{"  " + fileSecretPrefix + "PATH=", "ctr only, the secret of its group to read in this file, in /run/secrets without a directory (repeatable)"},
		[]string{"  " + valuePrefix + "NAME=", "vm only, a value that its scripts ask for (repeatable)"},
		[]string{"  " + valueFilePrefix + "NAME=", "vm only, a file that holds such a value, for a secret (repeatable)"},
	))
	return strings.TrimRight(b.String(), "\n")
}

func newStartCommand() *cobra.Command {
	var c change
	cmd := c.lifecycle("start", "Start instances", nil, func(ctx context.Context, api *client.Client, t target, dryRun bool) (answer, error) {
		resp, err := api.StartInstanceWithResponse(ctx, t.name, &apiv1.StartInstanceParams{Type: t.kind, DryRun: dryRun})
		if err != nil {
			return answer{}, err
		}
		return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
	})
	return cmd
}

func newStopCommand() *cobra.Command {
	var c change
	var timeout grace
	cmd := c.lifecycle("stop", "Stop instances, by force after a delay", &timeout, func(ctx context.Context, api *client.Client, t target, dryRun bool) (answer, error) {
		resp, err := api.StopInstanceWithResponse(ctx, t.name, &apiv1.StopInstanceParams{Type: t.kind, DryRun: dryRun, Timeout: timeout.seconds})
		if err != nil {
			return answer{}, err
		}
		return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
	})
	timeout.addFlag(cmd)
	c.addYes(cmd)
	return cmd
}

func newRestartCommand() *cobra.Command {
	var c change
	var timeout grace
	cmd := c.lifecycle("restart", "Stop instances, then start them", &timeout, func(ctx context.Context, api *client.Client, t target, dryRun bool) (answer, error) {
		resp, err := api.RestartInstanceWithResponse(ctx, t.name, &apiv1.RestartInstanceParams{Type: t.kind, DryRun: dryRun, Timeout: timeout.seconds})
		if err != nil {
			return answer{}, err
		}
		return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
	})
	timeout.addFlag(cmd)
	c.addYes(cmd)
	return cmd
}

// caller asks for an action on an instance, or for its plan.
type caller func(ctx context.Context, api *client.Client, t target, dryRun bool) (answer, error)

func (c *change) lifecycle(verb, short string, timeout *grace, call caller) *cobra.Command {
	order := map[string]string{
		"start": "each one waits for those that after= names, until they are ready, then for its delay=", "stop": "in the opposite order of a start",
		"restart": "one at a time, in the order of a start",
	}[verb]
	cmd := &cobra.Command{
		Use:     verb + " [vm|ctr] NAME...\n  vfctl " + verb + " group NAME",
		Short:   short,
		Long:    short + ". With a group, all of its instances: " + order + ".",
		Example: "  vfctl " + verb + " web\n  vfctl " + verb + " web api db\n  vfctl " + verb + " group lab",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if args[0] == groupWord && len(args) == 2 {
				var seconds *int
				if timeout != nil {
					seconds = timeout.seconds
				}
				return c.actOnGroup(cmd, api, verb, args[1], seconds)
			}
			targets := parseTargets(args)
			if len(targets) > 1 {
				return c.several(cmd, api, verb, targets, call)
			}
			t := targets[0]
			if verb != "start" && !c.yes && !c.dryRun { // C-04: others may stop with it
				a, err := call(cmd.Context(), api, t, true)
				if err := client.Check(err, a.http, a.failure); err != nil {
					return err
				}
				if a.plan != nil && (len(a.plan.Interrupts) > 0 || a.plan.Unlisted) {
					if err := confirm(cmd, a.plan); err != nil {
						return err
					}
				}
			}
			a, err := call(cmd.Context(), api, t, c.dryRun)
			return c.finish(cmd, api, a, err)
		},
		ValidArgsFunction: completeSeveral(&c.conn),
	}
	c.addFlags(cmd)
	return cmd
}

// several acts on many instances at once. Every name is checked first: a typing
// mistake changes nothing. Then a failure does not keep the others from going on.
func (c *change) several(cmd *cobra.Command, api *client.Client, verb string, targets []target, call caller) error {
	ctx := cmd.Context()
	if verb != "start" { // what runs inside another one stops with it
		all := targets
		targets = slices.DeleteFunc(slices.Clone(all), func(t target) bool {
			parent, _, inside := strings.Cut(t.name, "/")
			return inside && slices.ContainsFunc(all, func(o target) bool { return o.name == parent })
		})
	}
	var plan apiv1.Plan
	for _, t := range targets {
		a, err := call(ctx, api, t, true)
		if err := client.Check(err, a.http, a.failure); err != nil {
			return err
		}
		if a.plan == nil {
			return errors.New("the server gave an unexpected answer")
		}
		plan.Actions = append(plan.Actions, a.plan.Actions...)
		plan.Interrupts = append(plan.Interrupts, a.plan.Interrupts...)
		plan.Unlisted = plan.Unlisted || a.plan.Unlisted
	}
	if c.dryRun {
		return c.showPlan(cmd, &plan)
	}
	if verb != "start" && !c.yes {
		if err := confirm(cmd, &plan); err != nil {
			return err
		}
	}

	var failures []error
	asked := []apiv1.Operation{}
	for _, t := range targets {
		a, err := call(ctx, api, t, false)
		if err = client.Check(err, a.http, a.failure); err == nil && a.operation == nil {
			err = errors.New("the server gave an unexpected answer")
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s of %s: %w", verb, t.name, err))
			continue
		}
		asked = append(asked, *a.operation)
	}
	return c.followAll(cmd, api, asked, failures)
}

// followAll waits for several operations, and says how each one ended.
func (c *change) followAll(cmd *cobra.Command, api *client.Client, asked []apiv1.Operation, failures []error) error {
	ctx := cmd.Context()
	say := func(format string, args ...any) {
		if c.out == outputText {
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), format, args...)
		}
	}
	for i, op := range asked {
		if c.noWait {
			say("%s of %s requested, operation %s\n", op.Action, op.Instance, op.Id)
			continue
		}
		done, err := follow(ctx, api, op)
		if ctx.Err() != nil {
			return errors.New("no longer waiting, but what was asked goes on in the server")
		}
		asked[i] = done
		switch {
		case err != nil:
			failures = append(failures, fmt.Errorf("%s of %s: %w", op.Action, op.Instance, err))
		case done.Status == apiv1.OperationFailed:
			failures = append(failures, fmt.Errorf("%s of %s failed: %s", done.Action, done.Instance, done.Error))
		default:
			say("%s %s\n", done.Instance, past(done.Action))
		}
	}
	if c.out != outputText {
		if err := c.out.print(cmd.OutOrStdout(), struct {
			Items []apiv1.Operation `json:"items"`
		}{asked}, nil); err != nil {
			return err
		}
	}
	return errors.Join(failures...)
}

// grace is the delay before a forced stop. The server has its own default.
type grace struct{ seconds *int }

// String implements pflag.Value.
func (g *grace) String() string {
	if g.seconds == nil {
		return ""
	}
	return (time.Duration(*g.seconds) * time.Second).String()
}

// Type implements pflag.Value.
func (g *grace) Type() string { return "duration" }

// Set implements pflag.Value.
func (g *grace) Set(s string) error {
	d, err := time.ParseDuration(s)
	if err != nil || d < 0 {
		return errors.New("use a duration such as 30s or 2m")
	}
	seconds := int(math.Ceil(d.Seconds()))
	g.seconds = &seconds
	return nil
}

func (g *grace) addFlag(cmd *cobra.Command) {
	cmd.Flags().Var(g, "timeout", "how long to wait for a clean stop before forcing it (default 30s); 0 forces it at once")
}

func newDeleteCommand() *cobra.Command {
	var c change
	var keep, forget, old bool
	call := func(ctx context.Context, api *client.Client, t target, dryRun bool) (answer, error) {
		resp, err := api.DeleteInstanceWithResponse(ctx, t.name, &apiv1.DeleteInstanceParams{Type: t.kind, KeepVolumes: keep, Forget: forget, DryRun: dryRun})
		if err != nil {
			return answer{}, err
		}
		return answer{resp.HTTPResponse, resp.JSON200, resp.JSON202, resp.JSONDefault}, nil
	}
	cmd := c.lifecycle("delete", "Delete an instance and the volumes created for it", nil, nil)
	cmd.Example = "  vfctl delete web\n  vfctl delete web --keep-volumes --yes\n  vfctl delete entrypoint site-in\n  vfctl delete network ctr/lab\n  vfctl delete bridge vfbr0\n" +
		"  vfctl delete volume old-data\n  vfctl delete image debian-13-95353a3ba848.qcow2\n  vfctl delete image --old\n  vfctl delete registry ghcr.io\n  vfctl delete script docker\n  vfctl delete app front --keep-volumes\n  vfctl delete subdomain blog.example.org\n  vfctl delete token ci\n  vfctl delete backup 1f0c93ab\n  vfctl delete snapshot web/before-update\n  vfctl delete visits site-in"
	cmd.Args = usageArgs(cobra.RangeArgs(1, 2))
	cmd.Use = "delete [vm|ctr|entrypoint|network|bridge|volume|pool|image|registry|group|secret|script|project|forge|app|dns|domain|subdomain|account|token|snapshot|backup|destination|schedule|routine|channel|visits] NAME"
	cmd.Short = "Delete an instance and the volumes created for it, or something else"
	cmd.ValidArgsFunction = completeAny(&c.conn, apiv1.OwnershipManaged, entrypointWord, networkWord, bridgeWord, volumeWord, poolWord, imageWord, registryWord, groupWord, secretWord, scriptWord, projectWord, forgeWord, appWord, dnsWord, domainWord, subdomainWord, accountWord, tokenWord, snapshotWord, backupWord, destinationWord, scheduleWord, routineWord, channelWord, visitsWord)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if old {
			if len(args) != 1 || args[0] != imageWord {
				return usageError{errors.New("--old deletes every old version at once: use \"vfctl delete image --old\"")}
			}
			return remove(cmd, &c, c.yes, "old images", deleteOldImages)
		}
		if len(args) == 2 && args[0] == appWord {
			return c.deleteApp(cmd, args[1], keep)
		}
		if len(args) == 2 && args[0] == domainWord {
			return remove(cmd, &c, c.yes, args[1], deleteDomain(forget))
		}
		if len(args) == 2 && args[0] == bridgeWord {
			return c.deleteBridge(cmd, args[1])
		}
		if len(args) == 2 && args[0] == snapshotWord {
			return c.deleteSnapshot(cmd, args[1])
		}
		if len(args) == 2 && deleters[args[0]] != nil {
			return remove(cmd, &c, c.yes, args[1], deleters[args[0]])
		}
		t, err := parseTarget(args)
		if err != nil {
			return err
		}
		api, err := c.conn.open()
		if err != nil {
			return err
		}
		if !c.yes && !c.dryRun { // C-04: say exactly what will be lost
			a, err := call(cmd.Context(), api, t, true)
			if err == nil {
				err = client.Check(nil, a.http, a.failure)
			}
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := confirm(cmd, a.plan); err != nil {
				return err
			}
		}
		a, err := call(cmd.Context(), api, t, c.dryRun)
		return c.finish(cmd, api, a, err)
	}
	cmd.Flags().BoolVar(&keep, "keep-volumes", false, "keep the disks of a VM, or the volumes created for a container")
	cmd.Flags().BoolVar(&forget, "forget", false, "only delete from VirtualFleet: an instance inside another one, whose engine does not answer, or a domain, whose subdomains stay at the provider")
	cmd.Flags().BoolVar(&old, "old", false, "with \"image\": every version that a newer one replaced, and that no instance uses")
	c.addYes(cmd)
	return cmd
}

func (c *change) addYes(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&c.yes, "yes", "y", false, "do not ask for confirmation")
}

// adders create what is not an instance.
var adders = map[string]func(*cobra.Command, *change, []string) error{
	entrypointWord: addEntrypoint, accountWord: addAccount, tokenWord: addToken,
	networkWord: addNetwork, bridgeWord: addBridge, volumeWord: addVolume, poolWord: addPool, imageWord: addImage, registryWord: addRegistry, scriptWord: addScript,
	destinationWord: addDestination, scheduleWord: addSchedule, routineWord: addRoutine, channelWord: addChannel,
	projectWord: addProject, groupWord: addGroup, secretWord: addSecret, forgeWord: addForge, appWord: addApp,
	dnsWord: addDNS, domainWord: addDomain, subdomainWord: addSubdomain,
}

// deleters delete what is not an instance, or give the plan of a dry run.
var deleters = map[string]func(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error){
	entrypointWord: deleteEntrypoint, visitsWord: deleteVisits, accountWord: deleteAccount, tokenWord: deleteToken,
	networkWord: deleteNetwork, volumeWord: deleteVolume, poolWord: deletePool, imageWord: deleteImage, registryWord: deleteRegistry, scriptWord: deleteScript,
	backupWord: deleteBackup, destinationWord: deleteDestination, scheduleWord: deleteSchedule, routineWord: deleteRoutine, channelWord: deleteChannel,
	projectWord: deleteProject, groupWord: deleteGroup, secretWord: deleteSecret, forgeWord: deleteForge, dnsWord: deleteDNS, subdomainWord: deleteSubdomain,
}

// remove deletes something at once, after a confirmation.
func remove(cmd *cobra.Command, c *change, yes bool, name string, call func(context.Context, *client.Client, string, bool) (*apiv1.Plan, error)) error {
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	if !yes || c.dryRun {
		plan, err := call(cmd.Context(), api, name, true)
		if err != nil {
			return err
		}
		if c.dryRun {
			return c.showPlan(cmd, plan)
		}
		if err := confirm(cmd, plan); err != nil {
			return err
		}
	}
	if _, err := call(cmd.Context(), api, name, false); err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), struct {
		Deleted string `json:"deleted"`
	}{name}, func(w io.Writer) { _, _ = fmt.Fprintf(w, "%s deleted\n", name) })
}

// costs says whether a plan stops something, or loses files (C-04).
func costs(plan *apiv1.Plan) bool {
	return plan != nil && (len(plan.Interrupts) > 0 ||
		slices.ContainsFunc(plan.Changes, func(c apiv1.SettingChange) bool { return c.Effect == apiv1.EffectRecreate }))
}

func confirm(cmd *cobra.Command, plan *apiv1.Plan) error {
	if plan == nil {
		return errors.New("the server gave an unexpected answer")
	}
	w := cmd.ErrOrStderr()
	_, _ = fmt.Fprintln(w, "This will:")
	printActions(w, plan.Actions)
	caution(w, plan.Warnings)
	_, _ = fmt.Fprint(w, "Continue? [y/N] ")
	answer, err := ask(cmd.Context(), cmd)
	switch {
	case cmd.Context().Err() != nil:
		return cmd.Context().Err()
	case err != nil:
		return usageError{errors.New("nobody is there to confirm: use --yes")}
	case !yes(answer):
		return errors.New("canceled, nothing was changed")
	}
	return nil
}

func yes(answer string) bool { return answer == "y" || answer == "yes" }

// ask reads the answer to a question. It reads no further than its line: another
// question may follow.
func ask(ctx context.Context, cmd *cobra.Command) (string, error) {
	type reply struct {
		text string
		err  error
	}
	got := make(chan reply, 1)
	go func() {
		var line []byte
		var one [1]byte
		for {
			n, err := cmd.InOrStdin().Read(one[:])
			if n > 0 && one[0] != '\n' {
				line = append(line, one[0])
			}
			if n > 0 && one[0] == '\n' || err != nil {
				if len(line) > 0 || n > 0 {
					err = nil
				}
				got <- reply{strings.ToLower(strings.TrimSpace(string(line))), err}
				return
			}
		}
	}()
	select {
	case <-ctx.Done():
		_, _ = fmt.Fprintln(cmd.ErrOrStderr())
		return "", ctx.Err()
	case r := <-got:
		if r.err != nil {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr())
		}
		return r.text, r.err
	}
}
