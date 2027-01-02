package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const firewallKeep = "sudo vfctl firewall keep"

// wall is a command about the firewall of the node.
type wall struct {
	conn   connection
	out    output
	dryRun bool
	yes    bool
}

func newFirewallCommand() *cobra.Command {
	show := &wall{}
	cmd := &cobra.Command{
		Use:   "firewall",
		Short: "Show or change the firewall of the node",
		Long: `Show or change the firewall of the node, held by UFW or by nftables.

The first rule that matches decides. A rule on what comes in also applies to the ports that
containers publish. The rules of other programs, such as Docker, libvirt or fail2ban, still
apply, and never change.

A change applies at once, for 2 minutes. To keep it, open another session on the node, such as a
new connection of SSH, and run "` + firewallKeep + `" there: this shows that you can still come in.
Otherwise the node undoes it, even if it restarts.

These commands only work on the node itself: no API token can change its firewall.`,
		Example: "  vfctl firewall\n  vfctl firewall allow 22/tcp from=192.168.1.0/24 comment=admin\n  vfctl firewall default in=deny\n  vfctl firewall on",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := show.conn.open()
			if err != nil {
				return err
			}
			state, err := readFirewall(cmd.Context(), api)
			if err != nil {
				return err
			}
			return show.out.print(cmd.OutOrStdout(), state, func(w io.Writer) { describeWall(w, *state) })
		},
	}
	show.conn.addFlags(cmd)
	show.out.addFlag(cmd)

	for _, a := range []struct {
		action apiv1.FirewallAction
		short  string
	}{
		{apiv1.FirewallAllow, "Add a rule that lets through"},
		{apiv1.FirewallDeny, "Add a rule that stops without an answer"},
		{apiv1.FirewallReject, "Add a rule that stops and says so"},
		{apiv1.FirewallLimit, "Add a rule that lets through, unless an address comes back too often"},
	} {
		cmd.AddCommand(wallChange(string(a.action)+" [PORTS[/PROTOCOL]] [KEY=VALUE...]", a.short, "  vfctl firewall "+string(a.action)+" 443/tcp\n  vfctl firewall "+string(a.action)+" direction=in from=10.0.0.0/8 at=1", cobra.ArbitraryArgs,
			func(c *apiv1.FirewallConfig, args []string) error { return addWallRule(c, a.action, args) }, wallRuleHelp))
	}
	cmd.AddCommand(
		wallChange("set NUMBER KEY=VALUE...", "Change a rule", "  vfctl firewall set 3 from=192.168.1.0/24\n  vfctl firewall set 3 action=deny comment=", cobra.MinimumNArgs(2), setWallRule, wallRuleHelp+"\n  action       allow, deny, reject or limit"),
		wallChange("move NUMBER PLACE", "Move a rule", "  vfctl firewall move 5 1", cobra.ExactArgs(2), moveWallRule, ""),
		wallChange("delete NUMBER...", "Delete rules", "  vfctl firewall delete 3", cobra.MinimumNArgs(1), deleteWallRules, ""),
		wallChange("enable NUMBER...", "Apply rules again", "  vfctl firewall enable 3", cobra.MinimumNArgs(1), turnWallRules(false), ""),
		wallChange("disable NUMBER...", "Keep rules without applying them", "  vfctl firewall disable 3", cobra.MinimumNArgs(1), turnWallRules(true), ""),
		wallChange("default KEY=VALUE...", "Choose what happens to what no rule matches", "  vfctl firewall default in=deny out=allow\n  vfctl firewall default published=deny log=low", cobra.MinimumNArgs(1), setWallDefaults,
			"Parameters:\n  in         what comes to the node: allow, deny or reject\n  out        what leaves it\n  forward    what goes through it to another machine\n  published  the ports of containers that no rule names: allow or deny\n  log        what goes to the journal, from off"),
		wallChange("redirect PORT/PROTOCOL to=TARGET [KEY=VALUE...]", "Send a port of the node elsewhere, with nftables only", "  vfctl firewall redirect 8080/tcp to=80\n  vfctl firewall redirect 2222/tcp to=192.168.1.20:22 from=192.168.1.0/24", cobra.MinimumNArgs(2), addWallRedirect,
			"Parameters:\n  to       a port of the node, or an address and a port\n  from     only for this address or network\n  on       only for what comes through this interface\n  comment"),
		wallChange("unredirect NUMBER", "Delete a redirection", "  vfctl firewall unredirect 1", cobra.ExactArgs(1), deleteWallRedirect, ""),
		wallChange("on", "Turn the firewall on", "  vfctl firewall on", cobra.NoArgs, func(c *apiv1.FirewallConfig, _ []string) error { c.Enabled = true; return nil }, ""),
		wallChange("off", "Turn the firewall off, and keep its rules", "  vfctl firewall off", cobra.NoArgs, func(c *apiv1.FirewallConfig, _ []string) error { c.Enabled = false; return nil }, ""),
		newWallUseCommand(), newWallLogCommand(), newWallSettleCommand(true), newWallSettleCommand(false),
	)
	return cmd
}

func firewallOf(body *apiv1.Firewall, err error) (*apiv1.Firewall, error) {
	if err == nil && body == nil {
		err = errAnswer
	}
	return body, err
}

func readFirewall(ctx context.Context, api *client.Client) (*apiv1.Firewall, error) {
	resp, err := api.GetFirewallWithResponse(ctx)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return firewallOf(resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
}

const wallRuleHelp = `Parameters:
  port         22, 8000:8010, or several with commas, then /tcp or /udp
  protocol     tcp, udp, or another one that the firewall knows
  direction    in (default), out, or forward for what goes through the node
  from, to     an address or a network
  source-port  where it comes from
  on           the interface that it comes through
  by           the interface that it leaves by
  family       ipv4 or ipv6, both by default
  log          new for the connections that begin, all for every packet
  comment
  at           the place of the rule, the last one by default`

func wallChange(use, short, example string, args cobra.PositionalArgs, change func(*apiv1.FirewallConfig, []string) error, help string) *cobra.Command {
	w := &wall{}
	long := short + "."
	if help != "" {
		long += "\n\n" + help
	}
	cmd := &cobra.Command{
		Use: use, Short: short, Long: long, Example: example, Args: usageArgs(args),
		RunE: func(cmd *cobra.Command, args []string) error {
			return w.change(cmd, func(_ context.Context, _ *client.Client, s apiv1.Firewall) (apiv1.FirewallConfig, error) {
				c := s.Config
				if err := change(&c, args); err != nil {
					return c, usageError{err}
				}
				return c, nil
			})
		},
	}
	w.changeFlags(cmd)
	return cmd
}

func (w *wall) changeFlags(cmd *cobra.Command) {
	w.conn.addFlags(cmd)
	w.out.addFlag(cmd)
	cmd.Flags().BoolVar(&w.dryRun, "dry-run", false, "show what it would close, change nothing")
	cmd.Flags().BoolVarP(&w.yes, "yes", "y", false, "try the change without asking: it must still be kept")
}

func (w *wall) change(cmd *cobra.Command, next func(context.Context, *client.Client, apiv1.Firewall) (apiv1.FirewallConfig, error)) error {
	ctx, say := cmd.Context(), cmd.ErrOrStderr()
	api, err := w.conn.open()
	if err != nil {
		return err
	}
	state, err := readFirewall(ctx, api)
	if err != nil {
		return err
	}
	config, err := next(ctx, api, *state)
	if err != nil {
		return err
	}
	body := apiv1.FirewallChange{Config: config, Revision: state.Revision}
	check, err := api.CheckFirewallWithResponse(ctx, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, check.HTTPResponse, check.JSONDefault); err != nil {
		return err
	}
	if check.JSON200 == nil {
		return errAnswer
	}
	if w.dryRun {
		return w.out.print(cmd.OutOrStdout(), check.JSON200, func(out io.Writer) { describeWallPlan(out, *check.JSON200) })
	}
	if !w.yes {
		describeWallPlan(say, *check.JSON200)
		_, _ = fmt.Fprint(say, "Try this change? [y/N] ")
		answer, err := ask(ctx, cmd)
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			return usageError{errors.New("nobody is there to confirm: use --yes")}
		case !yes(answer):
			return errors.New("canceled: nothing changed")
		}
	}
	resp, err := api.ChangeFirewallWithResponse(ctx, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	state, err = firewallOf(resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
	if err != nil {
		return err
	}
	if state, err = followWall(ctx, api, state); err != nil {
		return err
	}
	if t := state.Trial; t != nil && t.Phase != apiv1.FirewallWaiting {
		return errors.New(describeWallTrial(t))
	}
	return w.out.print(cmd.OutOrStdout(), state, func(out io.Writer) {
		if t := state.Trial; t != nil {
			_, _ = fmt.Fprintln(out, describeWallTrial(t))
		}
	})
}

// followWall waits for the node to apply a change, or to undo it.
func followWall(ctx context.Context, api *client.Client, s *apiv1.Firewall) (*apiv1.Firewall, error) {
	ctx, cancel := context.WithTimeout(ctx, bridgePatience)
	defer cancel()
	for {
		if t := s.Trial; t == nil || t.Phase != apiv1.FirewallApplying && t.Phase != apiv1.FirewallUndoing {
			return s, nil
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("the node does not answer any more: it undoes the change by itself, or when it starts again")
		case <-time.After(bridgePause):
		}
		once, done := context.WithTimeout(ctx, askTimeout)
		if now, err := readFirewall(once, api); err == nil {
			s = now
		}
		done()
	}
}

func describeWallTrial(t *apiv1.FirewallTrial) string {
	switch t.Phase {
	case apiv1.FirewallWaiting:
		return fmt.Sprintf("A change applies, and is undone in %d seconds. To keep it, open another session on the node, and run there: %s", t.Remaining, firewallKeep)
	case apiv1.FirewallUndone:
		return clean("The last change was undone: " + t.Reason)
	case apiv1.FirewallBroken:
		return clean("The last change could not be undone: " + t.Reason + ". Check the firewall of the node by hand")
	default:
		return "A change is in progress"
	}
}

func newWallUseCommand() *cobra.Command {
	w := &wall{}
	cmd := &cobra.Command{
		Use:       "use PROGRAM",
		Short:     "Hold the firewall with another program: ufw or nftables",
		Long:      "Hold the firewall with another program: ufw or nftables.\n\nIt takes the rules with it, and first says which ones it cannot have. The other program is turned off.",
		Example:   "  vfctl firewall use nftables",
		ValidArgs: []string{"ufw", "nftables"},
		Args:      usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			return w.change(cmd, func(ctx context.Context, api *client.Client, _ apiv1.Firewall) (apiv1.FirewallConfig, error) {
				resp, err := api.TranslateFirewallWithResponse(ctx, &apiv1.TranslateFirewallParams{Driver: args[0]})
				if err != nil {
					return apiv1.FirewallConfig{}, client.Check(err, nil, nil)
				}
				if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
					return apiv1.FirewallConfig{}, err
				}
				if resp.JSON200 == nil {
					return apiv1.FirewallConfig{}, errAnswer
				}
				for _, text := range resp.JSON200.Lost {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), clean("It cannot have this rule: "+text))
				}
				return resp.JSON200.Config, nil
			})
		},
	}
	w.changeFlags(cmd)
	return cmd
}

func newWallSettleCommand(keep bool) *cobra.Command {
	w := &wall{}
	use, short, done := "undo", "Undo the change that is tried", "The firewall is as it was."
	if keep {
		use, short, done = "keep", "Keep the change that is tried, from a new session", "The change is kept."
	}
	cmd := &cobra.Command{
		Use: use, Short: short, Example: "  vfctl firewall " + use, Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			api, err := w.conn.open()
			if err != nil {
				return err
			}
			state, err := readFirewall(ctx, api)
			if err != nil {
				return err
			}
			if state, err = followWall(ctx, api, state); err != nil {
				return err
			}
			if t := state.Trial; t == nil || t.Phase != apiv1.FirewallWaiting {
				if t != nil {
					return errors.New(describeWallTrial(t))
				}
				return errors.New("no change of the firewall waits for an answer")
			}
			body := apiv1.FirewallAnswer{Trial: state.Trial.Id}
			if keep {
				resp, err2 := api.KeepFirewallWithResponse(ctx, body)
				if err2 != nil {
					return client.Check(err2, nil, nil)
				}
				if e := resp.JSONDefault; e != nil && e.Code == apiv1.OldConnection {
					return fmt.Errorf("this session was open before the change: it does not show that someone can still come in. Open another one on the node, and run there: %s", firewallKeep)
				}
				state, err = firewallOf(resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
			} else {
				resp, err2 := api.UndoFirewallWithResponse(ctx, body)
				if err2 != nil {
					return client.Check(err2, nil, nil)
				}
				state, err = firewallOf(resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault))
			}
			if err != nil {
				return err
			}
			if t := state.Trial; t != nil && t.Phase == apiv1.FirewallBroken {
				return errors.New(describeWallTrial(t))
			}
			return w.out.print(cmd.OutOrStdout(), state, func(out io.Writer) { _, _ = fmt.Fprintln(out, done) })
		},
	}
	w.conn.addFlags(cmd)
	w.out.addFlag(cmd)
	return cmd
}

func newWallLogCommand() *cobra.Command {
	w := &wall{}
	cmd := &cobra.Command{
		Use: "log", Short: "Show what the firewall wrote in the journal of the node", Example: "  vfctl firewall log", Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := w.conn.open()
			if err != nil {
				return err
			}
			resp, err := api.GetFirewallLogWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			return w.out.print(cmd.OutOrStdout(), resp.JSON200, func(out io.Writer) {
				rows := [][]string{{"TIME", "RESULT", "FROM", "TO", "PORT", "INTERFACE"}}
				for _, e := range resp.JSON200.Items {
					result, port := "stopped", "-"
					if e.Passed {
						result = "let through"
					}
					if e.Protocol != "" {
						port = e.Protocol
						if e.Port != 0 {
							port = strconv.Itoa(e.Port) + "/" + e.Protocol
						}
					}
					rows = append(rows, []string{e.At.Local().Format(time.DateTime), result, e.From, e.To, port, strings.Trim(e.Enter+" > "+e.Leave, " >")})
				}
				table(out, rows)
			})
		},
	}
	w.conn.addFlags(cmd)
	w.out.addFlag(cmd)
	return cmd
}

func orAny(text string) string {
	if text == "" {
		return "any"
	}
	return text
}

func describeWall(w io.Writer, s apiv1.Firewall) {
	say := func(format string, args ...any) { _, _ = fmt.Fprintln(w, clean(fmt.Sprintf(format, args...))) }
	state := "off"
	if s.Config.Enabled {
		state = "on"
	}
	say("Firewall: %s, %s", s.Config.Driver, state)
	if s.Blocker != "" {
		say("%s holds the firewall of this node, and VirtualFleet does not know how to change it.", s.Blocker)
	}
	if t := s.Trial; t != nil {
		say("%s", describeWallTrial(t))
	}
	d := s.Config.Defaults
	say("Without a rule: in %s, out %s, forward %s, published ports %s. Log: %s", d.In, d.Out, d.Forward, d.Published, s.Config.Logging)
	if len(s.Config.Rules) > 0 {
		rows := [][]string{{"#", "ACTION", "WAY", "PORTS", "FROM", "TO", "INTERFACE", "COMMENT"}}
		for i, r := range s.Config.Rules {
			action := string(r.Action)
			if r.Disabled {
				action += " (off)"
			}
			if r.Foreign != "" {
				rows = append(rows, []string{strconv.Itoa(i + 1), "rule of " + s.Config.Driver, "", r.Foreign, "", "", "", ""})
				continue
			}
			ports := orAny(r.Ports)
			if r.Protocol != "" {
				ports = strings.TrimPrefix(ports+"/"+r.Protocol, "any/")
			}
			from, to := orAny(r.From), orAny(r.To)
			if r.SourcePorts != "" {
				from += " port " + r.SourcePorts
			}
			way := string(r.Direction)
			if r.Family != "" && r.From == "" && r.To == "" {
				way += " " + string(r.Family)
			}
			rows = append(rows, []string{strconv.Itoa(i + 1), action, way, ports, from, to, strings.Trim(r.Enter+" > "+r.Leave, " >"), r.Comment})
		}
		_, _ = fmt.Fprintln(w)
		table(w, rows)
	}
	if len(s.Config.Redirects) > 0 {
		rows := [][]string{{"#", "REDIRECTED", "TO", "FROM", "INTERFACE", "COMMENT"}}
		for i, r := range s.Config.Redirects {
			rows = append(rows, []string{strconv.Itoa(i + 1), fmt.Sprintf("%d/%s", r.Port, r.Protocol), r.To, orAny(r.From), r.Enter, r.Comment})
		}
		_, _ = fmt.Fprintln(w)
		table(w, rows)
	}
	if len(s.Others) > 0 {
		_, _ = fmt.Fprintln(w)
		for _, o := range s.Others {
			owner := o.Owner
			if owner == "" {
				owner = "someone else"
			}
			say("%d more by %s, in the table %s: they still apply, and VirtualFleet does not change them.", len(o.Lines), owner, o.Table)
		}
	}
}

func describeWallPlan(w io.Writer, p apiv1.FirewallPlan) {
	say := func(format string, args ...any) { _, _ = fmt.Fprintln(w, clean(fmt.Sprintf(format, args...))) }
	if p.Session {
		say("Warning: you could not come back from where you are.")
	}
	if p.Outgoing {
		say("Warning: the node would no longer reach the Internet by itself: no name, no update.")
	}
	for _, c := range p.Closes {
		what := c.Name
		switch c.Role {
		case apiv1.FirewallSSH:
			what = "the SSH of the node"
		case apiv1.FirewallInterface:
			what = "the interface of VirtualFleet"
		case apiv1.FirewallEntrypoint:
			what = "the entrypoint " + c.Name
		}
		who := "everybody"
		if c.Partly {
			who = "some"
		}
		if len(c.Families) == 1 {
			who += map[apiv1.FirewallFamily]string{apiv1.FirewallIPv4: " in IPv4", apiv1.FirewallIPv6: " in IPv6"}[c.Families[0]]
		}
		if what == "" {
			what = "an unknown program"
		}
		say("It closes %d/%s to %s: %s", c.Port, c.Protocol, who, what)
	}
	if len(p.Closes) == 0 && !p.Session && !p.Outgoing {
		say("It closes no port that is in use.")
	}
}

func wallNumber(text string, length int) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > length {
		return 0, fmt.Errorf("no number %q: see \"vfctl firewall\"", text)
	}
	return n - 1, nil
}

func splitPort(text string) (ports, protocol string) {
	ports, protocol, _ = strings.Cut(text, "/")
	return strings.ReplaceAll(ports, "-", ":"), protocol
}

func setWallKey(r *apiv1.FirewallRule, key, value string) error {
	switch key {
	case "action":
		r.Action = apiv1.FirewallAction(value)
	case "port", "ports":
		ports, protocol := splitPort(value)
		r.Ports, r.App = ports, ""
		if protocol != "" {
			r.Protocol = protocol
		}
	case "protocol":
		r.Protocol, r.App = value, ""
	case "direction":
		r.Direction = apiv1.FirewallDirection(value)
	case "from":
		r.From = value
	case "to":
		r.To = value
	case "source-port":
		r.SourcePorts = strings.ReplaceAll(value, "-", ":")
	case "on":
		r.Enter = value
	case "by":
		r.Leave = value
	case "family":
		r.Family = apiv1.FirewallFamily(value)
	case "log":
		r.Log = apiv1.FirewallRuleLog(value)
	case "comment":
		r.Comment = value
	default:
		return fmt.Errorf("unknown parameter %q", key)
	}
	// An address already tells the version of the protocol.
	if (key == "from" || key == "to") && r.Family != "" {
		r.Family = ""
	}
	return nil
}

func addWallRule(c *apiv1.FirewallConfig, action apiv1.FirewallAction, args []string) error {
	r := apiv1.FirewallRule{Action: action, Direction: apiv1.FirewallIn}
	place := len(c.Rules)
	if len(args) == 0 {
		return errors.New("give at least a port or a parameter, such as 22/tcp or from=192.168.1.0/24")
	}
	for i, arg := range args {
		key, value, found := strings.Cut(arg, "=")
		if !found && i == 0 {
			key, value = "port", arg
		} else if !found {
			return fmt.Errorf("use KEY=VALUE, not %q", arg)
		}
		if key == "at" {
			n, err := wallNumber(value, len(c.Rules)+1)
			if err != nil {
				return err
			}
			place = n
			continue
		}
		if key == "action" {
			return errors.New("the command is the action")
		}
		if err := setWallKey(&r, key, value); err != nil {
			return err
		}
	}
	c.Rules = slices.Insert(slices.Clone(c.Rules), place, r)
	return nil
}

func setWallRule(c *apiv1.FirewallConfig, args []string) error {
	n, err := wallNumber(args[0], len(c.Rules))
	if err != nil {
		return err
	}
	r := &c.Rules[n]
	if r.Foreign != "" {
		return errors.New("VirtualFleet cannot change this rule: delete it, then add another one")
	}
	for _, arg := range args[1:] {
		key, value, found := strings.Cut(arg, "=")
		if !found {
			return fmt.Errorf("use KEY=VALUE, not %q", arg)
		}
		if err := setWallKey(r, key, value); err != nil {
			return err
		}
	}
	return nil
}

func moveWallRule(c *apiv1.FirewallConfig, args []string) error {
	from, err := wallNumber(args[0], len(c.Rules))
	if err != nil {
		return err
	}
	to, err := wallNumber(args[1], len(c.Rules))
	if err != nil {
		return err
	}
	r := c.Rules[from]
	c.Rules = slices.Insert(slices.Delete(slices.Clone(c.Rules), from, from+1), to, r)
	return nil
}

func deleteWallRules(c *apiv1.FirewallConfig, args []string) error {
	gone := map[int]bool{}
	for _, arg := range args {
		n, err := wallNumber(arg, len(c.Rules))
		if err != nil {
			return err
		}
		gone[n] = true
	}
	var left []apiv1.FirewallRule
	for i, r := range c.Rules {
		if !gone[i] {
			left = append(left, r)
		}
	}
	c.Rules = left
	return nil
}

func turnWallRules(off bool) func(*apiv1.FirewallConfig, []string) error {
	return func(c *apiv1.FirewallConfig, args []string) error {
		for _, arg := range args {
			n, err := wallNumber(arg, len(c.Rules))
			if err != nil {
				return err
			}
			if c.Rules[n].Foreign != "" {
				return errors.New("VirtualFleet cannot change this rule: it can only delete or move it")
			}
			c.Rules[n].Disabled = off
		}
		return nil
	}
}

func setWallDefaults(c *apiv1.FirewallConfig, args []string) error {
	for _, arg := range args {
		key, value, _ := strings.Cut(arg, "=")
		switch key {
		case "in":
			c.Defaults.In = apiv1.FirewallAction(value)
		case "out":
			c.Defaults.Out = apiv1.FirewallAction(value)
		case "forward":
			c.Defaults.Forward = apiv1.FirewallAction(value)
		case "published":
			c.Defaults.Published = apiv1.FirewallAction(value)
		case "log":
			c.Logging = value
		default:
			return fmt.Errorf("unknown parameter %q: use in, out, forward, published or log", key)
		}
	}
	return nil
}

func addWallRedirect(c *apiv1.FirewallConfig, args []string) error {
	port, protocol := splitPort(args[0])
	number, err := strconv.Atoi(port)
	if err != nil {
		return fmt.Errorf("invalid port %q: use such as 8080/tcp", args[0])
	}
	if protocol == "" {
		protocol = "tcp"
	}
	r := apiv1.FirewallRedirect{Port: number, Protocol: apiv1.FirewallRedirectProtocol(protocol)}
	for _, arg := range args[1:] {
		key, value, _ := strings.Cut(arg, "=")
		switch key {
		case "to":
			r.To = value
		case "from":
			r.From = value
		case "on":
			r.Enter = value
		case "comment":
			r.Comment = value
		default:
			return fmt.Errorf("unknown parameter %q: use to, from, on or comment", key)
		}
	}
	c.Redirects = append(slices.Clone(c.Redirects), r)
	return nil
}

func deleteWallRedirect(c *apiv1.FirewallConfig, args []string) error {
	n, err := wallNumber(args[0], len(c.Redirects))
	if err != nil {
		return err
	}
	c.Redirects = slices.Delete(slices.Clone(c.Redirects), n, n+1)
	return nil
}
