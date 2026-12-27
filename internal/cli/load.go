package cli

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// shownPoints is how many lines of history fit on a screen.
const shownPoints = 24

func newTopCommand() *cobra.Command {
	var conn connection
	var out output
	var sort string
	cmd := &cobra.Command{
		Use:     "top",
		Short:   "Show what the node and its instances use now",
		Example: "  vfctl top\n  vfctl top --sort cpu",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if sort != "cpu" && sort != "memory" {
				return usageError{fmt.Errorf("unknown order %q: use cpu or memory", sort)}
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.GetLoadWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			warn(cmd, resp.JSON200.Warnings)
			slices.SortStableFunc(resp.JSON200.Instances, func(a, b apiv1.InstanceLoad) int {
				if sort == "cpu" {
					return cmp.Compare(value(b.Cpu), value(a.Cpu))
				}
				return cmp.Compare(b.Memory, a.Memory)
			})
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { loadTables(w, *resp.JSON200) })
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().StringVar(&sort, "sort", "memory", "order of the instances: cpu or memory")
	_ = cmd.RegisterFlagCompletionFunc("sort", cobra.FixedCompletions([]string{"cpu", "memory"}, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func loadTables(w io.Writer, l apiv1.Load) {
	if n := l.Node; n != nil {
		rows := [][]string{
			{"cpu", share(value(n.Cpu), float64(n.Cores), n.Cpu != nil), fmt.Sprintf("%s of %d cores", cores(n.Cpu), n.Cores)},
			{"memory", share(float64(n.Memory), float64(n.MemoryTotal), true), size(n.Memory) + " of " + size(n.MemoryTotal)},
		}
		if f := n.Network; f != nil {
			rows = append(rows, []string{"network", "", pace(&f.Received) + " received, " + pace(&f.Sent) + " sent"})
		}
		if f := n.Disk; f != nil {
			rows = append(rows, []string{"disk", "", pace(&f.Read) + " read, " + pace(&f.Written) + " written"})
		}
		table(w, rows)
	}
	if len(l.Storage) > 0 {
		_, _ = fmt.Fprintln(w)
		rows := [][]string{{"STORAGE", "USED", "SIZE", "SHARE", "FULL", "HOLDS"}}
		for _, s := range l.Storage {
			var uses []string
			for _, u := range s.Uses {
				uses = append(uses, string(u.Engine)+":"+u.Name)
			}
			full := ""
			if s.FullAt != nil {
				full = "in " + strconv.Itoa(int(math.Ceil(time.Until(*s.FullAt).Hours()/24))) + " days"
			}
			rows = append(rows, []string{s.Name, size(s.Used), size(s.Capacity), share(float64(s.Used), float64(s.Capacity), true), full, strings.Join(uses, ",")})
		}
		table(w, rows)
	}
	_, _ = fmt.Fprintln(w)
	rows := [][]string{{"NAME", "TYPE", "CPU", "MEMORY", "LIMIT", "NET IN", "NET OUT", "READ", "WRITTEN"}}
	for _, i := range l.Instances {
		var in, out, read, written *float64
		if i.Network != nil {
			in, out = &i.Network.Received, &i.Network.Sent
		}
		if i.Disk != nil {
			read, written = &i.Disk.Read, &i.Disk.Written
		}
		rows = append(rows, []string{
			i.Name, string(i.Type), cores(i.Cpu), size(i.Memory), size(i.MemoryLimit), pace(in), pace(out), pace(read), pace(written),
		})
	}
	table(w, rows)
}

func value(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func share(used, total float64, known bool) string {
	if total <= 0 || !known {
		return ""
	}
	return strconv.Itoa(int(math.Round(used*100/total))) + "%"
}

func cores(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', 2, 64)
}

func pace(v *float64) string {
	if v == nil {
		return ""
	}
	return units.FormatSize(int64(*v)) + "/s"
}

func newHistoryCommand() *cobra.Command {
	var conn connection
	var out output
	var period, storage string
	periods := []string{string(apiv1.LastHour), string(apiv1.LastDay), string(apiv1.LastMonth), string(apiv1.LastYear), string(apiv1.Everything)}
	cmd := &cobra.Command{
		Use:     "history [[vm|ctr|entrypoint] NAME]",
		Short:   "Show what an instance used, the traffic of an entrypoint, or the node without a name",
		Example: "  vfctl history web --period 1h\n  vfctl history\n  vfctl history --storage / --period 30d -o json",
		Args:    usageArgs(cobra.MaximumNArgs(2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := apiv1.HistoryPeriod(period)
			if !p.Valid() {
				return usageError{fmt.Errorf("unknown period %q: use %s", period, strings.Join(periods, ", "))}
			}
			if storage != "" && len(args) > 0 {
				return usageError{fmt.Errorf("--storage cannot be used with a name")}
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			past, err := readHistory(cmd, c, args, storage, p)
			if err != nil {
				return err
			}
			return out.print(cmd.OutOrStdout(), past, func(w io.Writer) { historyTable(w, *past) })
		},
		ValidArgsFunction: completeAny(&conn, ""),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().StringVar(&period, "period", string(apiv1.LastDay), "how far back to go: "+strings.Join(periods, ", "))
	cmd.Flags().StringVar(&storage, "storage", "", "show this storage instead, as \"vfctl top\" names it")
	_ = cmd.RegisterFlagCompletionFunc("period", cobra.FixedCompletions(periods, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func readHistory(cmd *cobra.Command, c *client.Client, args []string, storage string, period apiv1.HistoryPeriod) (*apiv1.History, error) {
	ctx := cmd.Context()
	if storage != "" {
		resp, err := c.GetStorageHistoryWithResponse(ctx, &apiv1.GetStorageHistoryParams{Name: storage, Period: period})
		if err != nil {
			return nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
	if len(args) == 0 {
		resp, err := c.GetNodeHistoryWithResponse(ctx, &apiv1.GetNodeHistoryParams{Period: period})
		if err != nil {
			return nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
	if len(args) == 2 && args[0] == entrypointWord {
		resp, err := c.GetEntrypointHistoryWithResponse(ctx, args[1], &apiv1.GetEntrypointHistoryParams{Period: period})
		if err != nil {
			return nil, client.Check(err, nil, nil)
		}
		return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
	}
	target, err := parseTarget(args)
	if err != nil {
		return nil, err
	}
	resp, err := c.GetInstanceHistoryWithResponse(ctx, target.name, &apiv1.GetInstanceHistoryParams{Type: target.kind, Period: period})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

// historyTable shows the mean and the peak of groups of points: the machine
// output has them all.
func historyTable(w io.Writer, h apiv1.History) {
	if len(h.Series) == 0 {
		_, _ = fmt.Fprintln(w, "Nothing was measured during this period.")
		return
	}
	titles := map[apiv1.SeriesMetric]string{
		apiv1.MetricCpu: "CPU", apiv1.MetricMemory: "MEMORY", apiv1.MetricUsed: "USED",
		apiv1.MetricNetworkIn: "NET IN", apiv1.MetricNetworkOut: "NET OUT", apiv1.MetricDiskRead: "READ", apiv1.MetricDiskWrite: "WRITTEN",
		apiv1.MetricRequests: "REQUESTS", apiv1.MetricErrors: "ERRORS", apiv1.MetricActive: "IN PROGRESS", apiv1.MetricLatency: "P95",
	}
	header := []string{"TIME"}
	for _, s := range h.Series {
		header = append(header, titles[s.Metric]+" (PEAK)")
	}
	rows := [][]string{header}
	count := len(h.Series[0].Mean)
	group := (count + shownPoints - 1) / shownPoints
	for start := 0; start < count; start += group {
		at := h.From.Add(time.Duration(start*h.Step) * time.Second)
		row := []string{moment(&at)}
		measured := false
		for _, s := range h.Series {
			cell := summary(s, start, min(start+group, count))
			measured = measured || cell != ""
			row = append(row, cell)
		}
		if measured {
			rows = append(rows, row)
		}
	}
	table(w, rows)
}

func summary(s apiv1.Series, start, end int) string {
	var sum, peak float64
	n := 0
	for i := start; i < end; i++ {
		if s.Mean[i] == nil {
			continue
		}
		n++
		sum += *s.Mean[i]
		peak = max(peak, value(s.Peak[i]))
	}
	if n == 0 {
		return ""
	}
	mean := sum / float64(n)
	format := pace
	switch s.Metric {
	case apiv1.MetricCpu:
		format = cores
	case apiv1.MetricRequests, apiv1.MetricErrors:
		format = func(v *float64) string { return frequency(*v) }
	case apiv1.MetricActive:
		format = func(v *float64) string { return strconv.FormatFloat(*v, 'f', 1, 64) }
	case apiv1.MetricLatency:
		format = milliseconds
	case apiv1.MetricMemory, apiv1.MetricUsed:
		format = func(v *float64) string { return units.FormatSize(int64(*v)) }
	}
	return format(&mean) + " (" + format(&peak) + ")"
}
