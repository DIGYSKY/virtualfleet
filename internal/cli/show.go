package cli

import (
	"cmp"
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
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

func newListCommand() *cobra.Command {
	var conn connection
	var out output
	var kind, group, ownership string
	var check bool
	cmd := &cobra.Command{
		Use:     "list [entrypoint|network|bridge|volume|pool|image|build-cache|registry|group|secret|script|project|forge|app|dns|domain|subdomain|alert|account|token|snapshot|backup|destination|schedule|routine|channel]",
		Aliases: []string{"ls"},
		Short:   "List the instances of this node, managed or not, or something else",
		Example: "  vfctl list --type vm --group lab\n  vfctl list -o json\n  vfctl list network\n  vfctl list alert\n  vfctl list entrypoint",
		Args:    usageArgs(cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs)),
		ValidArgs: []string{
			entrypointWord, networkWord, bridgeWord, volumeWord, poolWord, imageWord, buildCacheWord, registryWord, groupWord, secretWord, scriptWord, projectWord, forgeWord, appWord, dnsWord, domainWord, subdomainWord, "alert", accountWord, tokenWord, snapshotWord, backupWord, destinationWord, scheduleWord, routineWord, channelWord,
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			if check && (len(args) == 0 || args[0] != imageWord) {
				return usageError{errors.New("--check only applies to the images")}
			}
			if len(args) == 1 {
				for _, name := range []string{"type", "group", "ownership"} {
					if cmd.Flags().Changed(name) {
						return usageError{fmt.Errorf("--%s only applies to instances", name)}
					}
				}
				switch args[0] {
				case entrypointWord:
					return listEntrypoints(cmd, c, &out)
				case networkWord:
					return listNetworks(cmd, c, &out)
				case bridgeWord:
					return listBridges(cmd, c, &out)
				case poolWord:
					return listPools(cmd, c, &out)
				case imageWord:
					return listImages(cmd, c, &out, check)
				case buildCacheWord:
					return listBuildCache(cmd, c, &out)
				case registryWord:
					return listRegistries(cmd, c, &out)
				case scriptWord:
					return listScripts(cmd, c, &out)
				case groupWord:
					return listGroups(cmd, c, &out)
				case secretWord:
					return listSecrets(cmd, c, &out)
				case projectWord:
					return listProjects(cmd, c, &out)
				case forgeWord:
					return listForges(cmd, c, &out)
				case appWord:
					return listApps(cmd, c, &out)
				case dnsWord:
					return listDNS(cmd, c, &out)
				case domainWord:
					return listDomains(cmd, c, &out)
				case subdomainWord:
					return listSubdomains(cmd, c, &out)
				case "alert":
					return listAlerts(cmd, c, &out)
				case accountWord:
					return listAccounts(cmd, c, &out)
				case snapshotWord:
					return listSnapshots(cmd, c, &out)
				case backupWord:
					return listBackups(cmd, c, &out)
				case destinationWord:
					return listDestinations(cmd, c, &out)
				case scheduleWord:
					return listSchedules(cmd, c, &out)
				case routineWord:
					return listRoutines(cmd, c, &out)
				case channelWord:
					return listChannels(cmd, c, &out)
				case tokenWord:
					return listTokens(cmd, c, &out)
				default:
					return listVolumes(cmd, c, &out)
				}
			}
			resp, err := c.ListInstancesWithResponse(cmd.Context(), &apiv1.ListInstancesParams{
				Type: apiv1.TypeQuery(kind), Group: group, Ownership: apiv1.Ownership(ownership),
			})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			warn(cmd, resp.JSON200.Warnings)
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { instanceTable(w, resp.JSON200.Items) })
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().StringVar(&kind, "type", "", "only this type: vm or ctr")
	cmd.Flags().StringVar(&group, "group", "", "only this group")
	cmd.Flags().StringVar(&ownership, "ownership", "", "only managed, external or orphan instances")
	cmd.Flags().BoolVar(&check, "check", false, "for the images, ask which have a newer version")
	_ = cmd.RegisterFlagCompletionFunc("group", func(cmd *cobra.Command, _ []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return completeGroups(cmd, &conn)
	})
	for flag, values := range map[string][]string{"type": {"vm", "ctr"}, "ownership": {"managed", "external", "orphan"}} {
		_ = cmd.RegisterFlagCompletionFunc(flag, cobra.FixedCompletions(values, cobra.ShellCompDirectiveNoFileComp))
	}
	return cmd
}

// warn goes to stderr: a script reading stdout also finds it in the object.
func warn(cmd *cobra.Command, warnings []string) {
	for _, w := range warnings {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Warning: the list is incomplete, %s\n", clean(w))
	}
}

func instanceTable(w io.Writer, items []apiv1.Instance) {
	rows := [][]string{{"NAME", "TYPE", "STATE", "GROUP", "OWNER", "VCPU", "MEMORY", "ADDRESS", "PORTS", "IMAGE"}}
	drifts := false
	for _, i := range items {
		state := string(i.State)
		if i.Drift != "" {
			state, drifts = state+" (!)", true
		}
		rows = append(rows, []string{
			i.Name, string(i.Type), state, i.Group, string(i.Ownership),
			vcpu(i.Vcpu), size(i.Memory), strings.Join(i.Addresses, ","), ports(i.Ports), i.Image,
		})
	}
	table(w, rows)
	if drifts {
		_, _ = fmt.Fprintln(w, "\n(!) differs from what was asked, see \"vfctl status NAME\"")
	}
}

func vcpu(v float64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func size(n int64) string {
	if n == 0 {
		return ""
	}
	return units.FormatSize(n)
}

func ports(list []apiv1.Port) string {
	var out []string
	for _, p := range list {
		s := strconv.Itoa(p.Container)
		if p.Host != 0 {
			s = strconv.Itoa(p.Host) + ":" + s
			if p.HostIp != "" {
				ip := p.HostIp
				if strings.Contains(ip, ":") {
					ip = "[" + ip + "]"
				}
				s = ip + ":" + s
			}
		}
		if p.Protocol == "udp" {
			s += "/udp"
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func newStatusCommand() *cobra.Command {
	var conn connection
	var out output
	cmd := &cobra.Command{
		Use:     "status [[vm|ctr|entrypoint|app|script|routine|secret] NAME]",
		Short:   "Show an instance, an entrypoint, an app, a script, a routine or a secret in detail, or the node without a name",
		Example: "  vfctl status web\n  vfctl status entrypoint site-in\n  vfctl status app front\n  vfctl status",
		Args:    usageArgs(cobra.MaximumNArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return nodeStatus(cmd, c, &out)
			}
			if len(args) == 2 && args[0] == entrypointWord {
				return showEntrypoint(cmd, c, &out, args[1])
			}
			if len(args) == 2 && args[0] == appWord {
				return showApp(cmd, c, &out, args[1])
			}
			if len(args) == 2 && args[0] == scriptWord {
				return showScript(cmd, c, &out, args[1])
			}
			if len(args) == 2 && args[0] == routineWord {
				return showRoutine(cmd, c, &out, args[1])
			}
			if len(args) == 2 && args[0] == secretWord {
				return showSecret(cmd, c, &out, args[1])
			}
			target, err := parseTarget(args)
			if err != nil {
				return err
			}
			resp, err := c.GetInstanceWithResponse(cmd.Context(), target.name, &apiv1.GetInstanceParams{Type: target.kind})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { instanceStatus(w, *resp.JSON200) })
		},
		ValidArgsFunction: completeAny(&conn, "", entrypointWord, appWord, scriptWord, routineWord, secretWord),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func nodeStatus(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.GetNodeWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"node", resp.JSON200.Name}, {"virtualfleet", resp.JSON200.Version}}
		for _, e := range resp.JSON200.Engines {
			state := "available, version " + e.Version
			if !e.Available {
				state = "unavailable: " + e.Error
			}
			if !e.Available && !e.Installed {
				state = "not installed"
			}
			rows = append(rows, []string{string(e.Engine), state})
		}
		table(w, rows)
	})
}

func instanceStatus(w io.Writer, i apiv1.InstanceDetail) {
	state := string(i.State)
	if i.Drift != "" {
		state += " (!) " + i.Drift
	}
	rows := [][]string{{"name", i.Name}, {"type", string(i.Type)}, {"state", state}}
	add := func(label, value string) {
		if value != "" {
			rows = append(rows, []string{label, value})
		}
	}
	add("health", string(i.Health))
	add("owner", string(i.Ownership))
	add("group", i.Group)
	add("replica of", i.Origin)
	add("runs in", i.Parent)
	for _, e := range i.Engines {
		add("runs "+string(e.Type), engineInside(e))
	}
	add("project", i.Project)
	add("image", i.Image)
	add("vcpu", vcpu(i.Vcpu))
	add("memory", size(i.Memory))
	if u := i.Usage; u != nil {
		add("memory used", size(u.Memory))
		add("disk used", size(u.Disk))
		if u.CpuSeconds > 0 {
			add("cpu time", time.Duration(u.CpuSeconds*float64(time.Second)).Round(time.Second/10).String())
		}
	}
	add("restart", i.Restart)
	for _, n := range i.Networks {
		add("network", strings.TrimSpace(strings.Join([]string{n.Name, n.Address, n.Mac}, "  "))+keptAddress(i, n))
	}
	if len(i.Networks) == 0 {
		add("address", strings.Join(i.Addresses, ", "))
	}
	add("ports", ports(i.Ports))
	if s := i.Settings; s != nil && s.Firewall != nil && *s.Firewall {
		add("firewall", "on, open to others: "+cmp.Or(strings.Join(s.Open, ", "), "nothing"))
	}
	for _, v := range i.Volumes {
		text := v.Target
		if v.Source != "" {
			text = v.Source + " → " + text
		}
		if v.ReadOnly {
			text += " (read-only)"
		}
		add("volume", text)
	}
	add("created", moment(i.CreatedAt))
	add("started", moment(i.StartedAt))
	if len(i.Consoles) > 0 && i.State == apiv1.Running {
		add("console", "vfctl console "+i.Name)
	}
	add("id", i.Id)
	add("engine id", i.EngineId)
	table(w, rows)

	if len(i.Scripts) > 0 {
		_, _ = fmt.Fprintln(w, "\nScripts")
		table(w, scriptRows(i.Scripts))
	}
	if len(i.Operations) > 0 {
		_, _ = fmt.Fprintln(w, "\nOperations")
		rows = nil
		for _, op := range i.Operations {
			rows = append(rows, []string{"  " + moment(&op.CreatedAt), string(op.Action), string(op.Status), op.Error})
		}
		table(w, rows)
	}
	if len(i.Events) > 0 {
		_, _ = fmt.Fprintln(w, "\nEvents")
		rows = nil
		for _, e := range i.Events {
			rows = append(rows, []string{"  " + moment(&e.Time), e.Action})
		}
		table(w, rows)
	}
}

// keptAddress says where the address of a VM comes from.
func keptAddress(i apiv1.InstanceDetail, n apiv1.Attachment) string {
	switch {
	case i.Type != apiv1.TypeVM:
		return ""
	case n.Fixed != "":
		return "  (fixed)"
	case n.Reserved == "" && n.Address != "":
		return "  (given by the network)"
	case n.Reserved == "":
		return ""
	case slices.Contains(strings.Split(n.Address, ", "), n.Reserved):
		return "  (reserved)"
	case i.State != apiv1.Running:
		return fmt.Sprintf("  (%s is reserved)", n.Reserved)
	default:
		return fmt.Sprintf("  (%s is reserved, and comes at its next start)", n.Reserved)
	}
}

func engineInside(e apiv1.InnerEngine) string {
	switch e.State {
	case apiv1.InnerOff:
		return string(e.Engine) + ", stopped with it"
	case apiv1.InnerFailed:
		return string(e.Engine) + " does not answer: " + e.Error
	default:
		return string(e.Engine) + ", ready"
	}
}

func moment(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.Local().Format(time.DateTime)
}
