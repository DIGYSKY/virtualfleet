package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	groupWord = "group"
	noneWord  = "none" // takes a rule away
)

var groupSettings = []keyed[apiv1.GroupChange]{
	{"desc", "what it is for", func(g *apiv1.GroupChange, v string) error { g.Description = new(v); return nil }},
	{"ctr-network", "the network of the new containers that name none, or none", ruleName(func(g *apiv1.GroupChange) **string { return &g.ContainerNetwork })},
	{"vm-network", "the same for the VMs", ruleName(func(g *apiv1.GroupChange) **string { return &g.VmNetwork })},
	{"pool", "the storage pool of the disks of the new VMs, or none", ruleName(func(g *apiv1.GroupChange) **string { return &g.Pool })},
	{"max-vcpu", "what its instances may ask for together, stopped ones included, or none", func(g *apiv1.GroupChange, v string) error {
		n, err := strconv.ParseFloat(orZero(v), 64)
		g.MaxVcpu = &n
		return err
	}},
	{"max-mem", "the same for the memory, such as 8G", quotaSize(func(g *apiv1.GroupChange) **int64 { return &g.MaxMemory })},
	{"max-disk", "the same for the disks of its VMs, such as 200G", quotaSize(func(g *apiv1.GroupChange) **int64 { return &g.MaxDisk })},
	{"max-instances", "how many instances it may have, replicas included, or none", func(g *apiv1.GroupChange, v string) error {
		n, err := strconv.Atoi(orZero(v))
		g.MaxInstances = &n
		return err
	}},
	{"isolated", "on for a network that no other group reaches, or off", ruleSwitch(func(g *apiv1.GroupChange) **bool { return &g.Isolated })},
	{"internet", "on (default) or off, for an isolated group", ruleSwitch(func(g *apiv1.GroupChange) **bool { return &g.Internet })},
}

func orZero(v string) string {
	if v == noneWord {
		return "0"
	}
	return v
}

func ruleName(field func(*apiv1.GroupChange) **string) func(*apiv1.GroupChange, string) error {
	return func(g *apiv1.GroupChange, v string) error {
		if v == noneWord {
			v = ""
		}
		*field(g) = &v
		return nil
	}
}

func quotaSize(field func(*apiv1.GroupChange) **int64) func(*apiv1.GroupChange, string) error {
	return func(g *apiv1.GroupChange, v string) error {
		n, err := units.ParseSize(orZero(v))
		*field(g) = &n
		return err
	}
}

func ruleSwitch(field func(*apiv1.GroupChange) **bool) func(*apiv1.GroupChange, string) error {
	return func(g *apiv1.GroupChange, v string) error {
		on, err := toggle(v)
		if err != nil {
			return err
		}
		*field(g) = new(on.(bool))
		return nil
	}
}

func addGroup(cmd *cobra.Command, c *change, args []string) error {
	var rules apiv1.GroupChange
	if err := apply(groupSettings, &rules, args[1:]); err != nil {
		return usageError{err}
	}
	if c.dryRun {
		return usageError{errors.New("a new group has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CreateGroupWithResponse(cmd.Context(), apiv1.GroupCreate{
		Name: args[0], Description: rules.Description, ContainerNetwork: rules.ContainerNetwork, VmNetwork: rules.VmNetwork, Pool: rules.Pool,
		MaxVcpu: rules.MaxVcpu, MaxMemory: rules.MaxMemory, MaxDisk: rules.MaxDisk, MaxInstances: rules.MaxInstances,
		Isolated: rules.Isolated, Internet: rules.Internet,
	})
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON201, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "group %s created: put an instance in it with group=%s\n", args[0], args[0])
	})
}

// changeGroup changes the rules of a group, and asks before any instance stops.
func (s *setter) changeGroup(cmd *cobra.Command, args []string) error {
	args = slices.Clone(args)
	for i, arg := range args {
		if key, value, _ := strings.Cut(arg, "="); i > 0 && value == "" && strings.HasSuffix(arg, "=") && key != "isolated" && key != "internet" {
			args[i] += noneWord // nothing is a choice too
			if key == "desc" {
				args[i] = "desc= "
			}
		}
	}
	var body apiv1.GroupChange
	if err := apply(groupSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	api, err := s.conn.open()
	if err != nil {
		return err
	}
	send := func(dryRun, restart bool) (*apiv1.Plan, *apiv1.GroupChanged, error) {
		resp, err := api.ChangeGroupWithResponse(cmd.Context(), args[0], &apiv1.ChangeGroupParams{Restart: restart, Timeout: s.timeout.seconds, DryRun: dryRun}, body)
		if err != nil {
			return nil, nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
	restart := s.restart
	if s.dryRun || !restart {
		plan, _, err := send(true, true)
		if err != nil {
			return err
		}
		if s.dryRun {
			return s.showPlan(cmd, plan)
		}
		if costs(plan) {
			if !s.yes {
				if err := confirm(cmd, plan); err != nil {
					return err
				}
			}
			restart = true
		}
	}
	_, changed, err := send(false, restart)
	if err != nil {
		return err
	}
	if changed == nil {
		return errAnswer
	}
	if s.out == outputText {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "group %s changed\n", args[0])
	}
	return s.followAll(cmd, api, changed.Operations, nil)
}

func getGroups(ctx context.Context, api *client.Client) (*apiv1.GroupList, error) {
	resp, err := api.ListGroupsWithResponse(ctx)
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

func getGroup(ctx context.Context, api *client.Client, name string) (*apiv1.Group, error) {
	resp, err := api.GetGroupWithResponse(ctx, name)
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

func deleteGroup(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	if dryRun {
		g, err := getGroup(ctx, api, name)
		if err != nil {
			return nil, err
		}
		if g.Usage.Instances > 0 {
			return nil, fmt.Errorf("the group %q still has %d instances: delete them, or move them to another group", name, g.Usage.Instances)
		}
		plan := apiv1.Plan{Actions: []string{"delete the group " + name}}
		for _, n := range g.Networks {
			plan.Actions = append(plan.Actions, "delete its network "+n.Name)
		}
		return &plan, nil
	}
	resp, err := api.DeleteGroupWithResponse(ctx, name)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return nil, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listGroups(cmd *cobra.Command, api *client.Client, out *output) error {
	list, err := getGroups(cmd.Context(), api)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		rows := [][]string{{"GROUP", "INSTANCES", "RUNNING", "VCPU", "MEMORY", "DISK", "NETWORK", "DESCRIPTION"}}
		for _, g := range list.Items {
			rows = append(rows, []string{
				g.Name, quota(strconv.Itoa(g.Usage.Instances), strconv.Itoa(g.MaxInstances)), strconv.Itoa(g.Running),
				quota(units.FormatCPU(g.Usage.Vcpu), units.FormatCPU(g.MaxVcpu)), quota(size(g.Usage.Memory), size(g.MaxMemory)),
				quota(size(g.Usage.Disk), size(g.MaxDisk)), border(g), clean(g.Description),
			})
		}
		table(w, rows)
	})
}

// quota shows what is used, and what may be.
func quota(used, most string) string {
	if used == "" {
		used = "0"
	}
	if most == "" || most == "0" {
		return used
	}
	return used + "/" + most
}

func border(g apiv1.Group) string {
	switch {
	case !g.Isolated:
		return "shared"
	case len(g.Outside) > 0:
		return "isolated, but for " + few(g.Outside)
	case !g.Internet:
		return "isolated, no internet"
	default:
		return "isolated"
	}
}

var completeGroups = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	list, err := getGroups(ctx, c)
	if err != nil {
		return nil
	}
	for _, g := range list.Items {
		out = append(out, cobra.CompletionWithDesc(g.Name, clean(g.Description)))
	}
	return out
})

// actOnGroup starts, stops or restarts the instances of a group, after a yes for what
// stops.
func (c *change) actOnGroup(cmd *cobra.Command, api *client.Client, verb, name string, timeout *int) error {
	ctx := cmd.Context()
	send := func(dryRun bool) (*apiv1.Plan, *apiv1.OperationList, error) {
		switch verb {
		case "start":
			resp, err := api.StartGroupWithResponse(ctx, name, &apiv1.StartGroupParams{DryRun: dryRun})
			if err != nil {
				return nil, nil, client.Check(err, nil, nil)
			}
			return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
		case "stop":
			resp, err := api.StopGroupWithResponse(ctx, name, &apiv1.StopGroupParams{DryRun: dryRun, Timeout: timeout})
			if err != nil {
				return nil, nil, client.Check(err, nil, nil)
			}
			return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
		default:
			resp, err := api.RestartGroupWithResponse(ctx, name, &apiv1.RestartGroupParams{DryRun: dryRun, Timeout: timeout})
			if err != nil {
				return nil, nil, client.Check(err, nil, nil)
			}
			return resp.JSON200, resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
		}
	}
	if c.dryRun || verb != "start" && !c.yes {
		plan, _, err := send(true)
		if err != nil {
			return err
		}
		if plan == nil {
			return errAnswer
		}
		if c.dryRun {
			return c.showPlan(cmd, plan)
		}
		if err := confirm(cmd, plan); err != nil {
			return err
		}
	}
	_, list, err := send(false)
	if err != nil {
		return err
	}
	if list == nil {
		return errAnswer
	}
	if len(list.Items) == 0 && c.out == outputText {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "nothing to %s in the group %s\n", verb, name)
	}
	return c.followAll(cmd, api, list.Items, nil)
}

func copyGroup(cmd *cobra.Command, c *change, args []string) error {
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.CopyGroupWithResponse(cmd.Context(), args[0], &apiv1.CopyGroupParams{DryRun: c.dryRun}, apiv1.GroupCopy{Name: args[1]})
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	switch {
	case resp.JSON200 != nil:
		return c.showPlan(cmd, resp.JSON200)
	case resp.JSON202 == nil:
		return errAnswer
	}
	if c.out == outputText {
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "group %s created\n", args[1])
	}
	for _, op := range resp.JSON202.Operations {
		caution(cmd.ErrOrStderr(), op.Warnings)
	}
	return c.followAll(cmd, api, resp.JSON202.Operations, nil)
}
