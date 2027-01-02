package cli

import (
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

func newSecurityCommand() *cobra.Command {
	var conn connection
	var out output
	var all bool
	cmd := &cobra.Command{
		Use:   "security",
		Short: "Tell what the node is exposed to, and what to correct",
		Long: `Tell what the node is exposed to, and what to correct, from the worst.

It shows the ports that programs listen on, VirtualFleet's or not, and from where they can be
reached. This is deduced from the node, which it does not change: a router or the firewall of a
provider may refuse before it, or send it ports.`,
		Example: "  vfctl security\n  vfctl security --all",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.GetSecurityWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			for _, text := range resp.JSON200.Warnings {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Warning: "+clean(text))
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { describeSecurity(w, *resp.JSON200, all) })
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().BoolVar(&all, "all", false, "also show the ports that only the node reaches")
	return cmd
}

func describeSecurity(w io.Writer, s apiv1.Security, all bool) {
	say := func(format string, args ...any) { _, _ = fmt.Fprintln(w, clean(fmt.Sprintf(format, args...))) }
	if !slices.ContainsFunc(s.Points, func(p apiv1.SecurityPoint) bool { return p.Accepted == nil || !p.Accepted.Current }) {
		say("Nothing to correct.")
	}
	accepted := false
	for _, p := range s.Points {
		if a := p.Accepted; a != nil && a.Current {
			if !accepted {
				_, _ = fmt.Fprintln(w, "\nAccepted:")
				accepted = true
			}
			say("  %s  %s", p.Id, describePoint(p))
			say("            by %s: %s", nameOf(a.By), a.Reason)
			continue
		}
		say("%-6s  %s  %s", p.Severity, p.Id, describePoint(p))
		say("                  %s", correction(p))
		if a := p.Accepted; a != nil {
			say("                  Accepted before the situation changed: %s", a.Reason)
		}
	}
	rows := [][]string{{"REACHED FROM", "PORT", "ADDRESS", "ANSWERS"}}
	hidden := 0
	for _, p := range s.Ports {
		if p.Zone == apiv1.ZoneNode && !p.Filtered && !all {
			hidden++
			continue
		}
		rows = append(rows, []string{describeZone(p.Zone, p.Partly, p.Filtered), strconv.Itoa(p.Port) + "/" + string(p.Protocol), strings.Join(p.Addresses, ","), answers(p)})
	}
	_, _ = fmt.Fprintln(w)
	if s.Problem != "" {
		say("The ports of the node cannot be read: %s", s.Problem)
	} else {
		if len(rows) > 1 {
			table(w, rows)
		}
		if hidden > 0 {
			say("%d more only answer to the node: see them with --all.", hidden)
		}
		_, _ = fmt.Fprintln(w)
		say("Firewall of the node: %s", describeFirewall(s.Firewall))
		if s.Nameless {
			say("The programs are unknown: this node does not have the service that reads them as root.")
		}
	}
	if s.VmFirewallProblem != "" {
		say("The firewall of the VMs does not work: %s", s.VmFirewallProblem)
	}
	say("This is deduced from the node: a router or a provider may refuse before it, or send it ports.")
}

func nameOf(a apiv1.Actor) string {
	if a.Name == "" {
		return string(a.Kind)
	}
	return a.Name
}

func describeZone(zone apiv1.SecurityZone, partly, filtered bool) string {
	text := map[apiv1.SecurityZone]string{apiv1.ZoneNode: "the node", apiv1.ZoneLocal: "the local network", apiv1.ZoneInternet: "the Internet"}[zone]
	switch {
	case text == "": // from a newer server
		text = string(zone)
	case partly:
		text += ", in part"
	case filtered:
		text += " (filtered)"
	}
	return text
}

func answers(p apiv1.ExposedPort) string {
	switch {
	case p.Instance != "" && p.Database != "":
		return p.Instance + " (" + p.Database + ")"
	case p.Instance != "":
		return p.Instance
	case len(p.Entrypoints) > 0:
		return "entrypoints " + few(p.Entrypoints)
	case p.Interface:
		return "the interface of VirtualFleet"
	case p.Unit != "" && p.Program != "" && strings.TrimSuffix(p.Unit, ".service") != p.Program:
		return p.Program + " (" + p.Unit + ")"
	case p.Program != "":
		return p.Program
	}
	return "unknown"
}

func describeFirewall(f apiv1.NodeFirewall) string {
	if f.Problem != "" {
		return "its rules cannot be read: " + f.Problem
	}
	words := map[apiv1.FirewallVerdict]string{apiv1.FirewallOpen: "lets everything in", apiv1.FirewallClosed: "refuses what no rule allows", apiv1.FirewallPartly: "refuses some of what comes in"}
	var out []string
	if f.Ipv4 == f.Ipv6 {
		out = append(out, words[f.Ipv4])
	} else {
		for _, one := range []struct {
			name    string
			verdict apiv1.FirewallVerdict
		}{{"IPv4", f.Ipv4}, {"IPv6", f.Ipv6}} {
			if one.verdict != "" {
				out = append(out, words[one.verdict]+" in "+one.name)
			}
		}
	}
	text := strings.Join(out, ", ")
	if f.Manager == "" {
		return "none, it " + text
	}
	return strings.TrimSpace(f.Manager + " " + text)
}

func whom(p apiv1.SecurityPoint) string {
	return describeZone(p.Zone, p.Partly, false)
}

func describePoint(p apiv1.SecurityPoint) string {
	switch p.Kind {
	case apiv1.PointDatabaseExposed:
		whose := p.Program
		switch {
		case p.Instance != "":
			whose = p.Instance
		case p.Entrypoint != "":
			whose = "the entrypoint " + p.Entrypoint
		}
		if whose != "" {
			whose = " of " + whose
		}
		return fmt.Sprintf("the database %s%s can be reached from %s, on %s", p.Database, whose, whom(p), strings.Join(p.Ports, ", "))
	case apiv1.PointDockerExposed:
		return fmt.Sprintf("Docker takes orders from %s, on %s: they give the whole node", whom(p), strings.Join(p.Ports, ", "))
	case apiv1.PointVMUnguarded:
		return fmt.Sprintf("no firewall protects the VM %s on %s", p.Instance, strings.Join(p.Networks, ", "))
	case apiv1.PointContainerControl:
		text := "the container " + p.Instance + " is privileged: it controls the node"
		if p.Power == apiv1.PowerDocker {
			text = "the container " + p.Instance + " has the socket of Docker: it controls the node"
		}
		if p.Zone != "" && p.Zone != apiv1.ZoneNode {
			text += ", and can be reached from " + whom(p)
		}
		return text
	case apiv1.PointEntrypointPlain:
		return "the entrypoint " + p.Entrypoint + " is open to the Internet without HTTPS"
	case apiv1.PointAdminWithoutTotp:
		return "the administrator " + p.Account + " has no double authentication"
	case apiv1.PointTokenEndless:
		return "the token " + p.Token + " has the rights of an administrator, and no end"
	case apiv1.PointUpdateAvailable:
		return "VirtualFleet " + p.Version + " is available"
	case apiv1.PointImagesBehind:
		return "containers run an older version of " + strings.Join(p.Images, ", ")
	case apiv1.PointNodeUnfiltered:
		return "the node has a public address, and no firewall"
	}
	return string(p.Kind) // from a newer server
}

// correction says what to do about a point.
func correction(p apiv1.SecurityPoint) string {
	switch p.Kind {
	case apiv1.PointDatabaseExposed:
		switch {
		case p.Instance != "":
			return fmt.Sprintf("Publish it for the node only, with \"vfctl set %s port=127.0.0.1:PORT:PORT\", or remove its port: the containers of its network do not need it.", p.Instance)
		case p.Entrypoint != "":
			return fmt.Sprintf("Say who may use it, with \"vfctl set entrypoint %s allow=ADDRESS\", or delete it.", p.Entrypoint)
		}
		return "Make it listen on 127.0.0.1 in its own settings, or close its port in the firewall of the node."
	case apiv1.PointDockerExposed:
		return "Remove the tcp:// address from the settings of Docker, then use SSH to reach it from elsewhere."
	case apiv1.PointVMUnguarded:
		return fmt.Sprintf("Turn its firewall on with \"vfctl set %s firewall=on open=22\", with the ports that others need.", p.Instance)
	case apiv1.PointContainerControl:
		if p.Power == apiv1.PowerDocker {
			return "Remove this mount if it does not need it, and only let in people who may control the node."
		}
		return "Give it only the capabilities and the devices that it needs, and only let in people who may control the node."
	case apiv1.PointEntrypointPlain:
		return "Make it an HTTPS entrypoint with an automatic certificate."
	case apiv1.PointAdminWithoutTotp:
		return "This person turns it on from their account, or with \"vfctl totp\"."
	case apiv1.PointTokenEndless:
		return fmt.Sprintf("Make another one with \"expires=90d\", then \"vfctl delete token %s\".", p.Token)
	case apiv1.PointUpdateAvailable:
		return "See \"vfctl version --check\"."
	case apiv1.PointImagesBehind:
		if len(p.Images) > 0 {
			return fmt.Sprintf("Replace them with \"vfctl update-image %s\".", p.Images[0])
		}
	case apiv1.PointNodeUnfiltered:
		return "Turn on a firewall that lets in SSH, the interface and the ports of the entrypoints, such as ufw."
	}
	return "See the security page of the interface."
}

func newAcceptRiskCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "accept-risk ID reason=TEXT",
		Short:   "Live with a point of \"vfctl security\", until its situation changes",
		Example: "  vfctl security\n  vfctl accept-risk 1f0c93ab reason=\"only my own network reaches it\"",
		Args:    usageArgs(cobra.ExactArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			reason, ok := strings.CutPrefix(args[1], "reason=")
			if !ok || strings.TrimSpace(reason) == "" {
				return usageError{errors.New("say why with reason=TEXT")}
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.AcceptRiskWithResponse(cmd.Context(), args[0], apiv1.AcceptRiskJSONRequestBody{Reason: reason})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			return changedPoint(cmd, resp.JSON200, resp.HTTPResponse, resp.JSONDefault, "Accepted")
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	conn.addFlags(cmd)
	return cmd
}

func newReopenRiskCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "reopen-risk ID",
		Short:   "Put back a point that was accepted among those to correct",
		Example: "  vfctl reopen-risk 1f0c93ab",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.ReopenRiskWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			return changedPoint(cmd, resp.JSON200, resp.HTTPResponse, resp.JSONDefault, "To correct again")
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	conn.addFlags(cmd)
	return cmd
}

func changedPoint(cmd *cobra.Command, p *apiv1.SecurityPoint, resp *http.Response, problem *apiv1.Error, word string) error {
	if err := client.Check(nil, resp, problem); err != nil {
		return err
	}
	if p == nil {
		return errAnswer
	}
	_, err := fmt.Fprintln(cmd.OutOrStdout(), clean(word+": "+describePoint(*p)))
	return err
}
