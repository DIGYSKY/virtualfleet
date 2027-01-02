package cli

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

// visitsWord stands for the visits of an entrypoint, which then gives its name.
const visitsWord = "visits"

// shownVisits is how many lines each table shows. The JSON output has all of them.
const shownVisits = 10

func newVisitsCommand() *cobra.Command {
	var conn connection
	var out output
	var period, visitor string
	periods := []string{string(apiv1.VisitWeek), string(apiv1.VisitMonth), string(apiv1.VisitQuarter), string(apiv1.VisitYear), string(apiv1.VisitAll)}
	cmd := &cobra.Command{
		Use:   "visits ENTRYPOINT",
		Short: "Show who visited an entrypoint, and which pages they saw",
		Long: "Show who visited an entrypoint, and which pages they saw.\n\n" +
			"Nothing counts them until \"vfctl set entrypoint NAME visits=on\". The addresses are never kept: a fingerprint stands for each visitor.\n" +
			"\"vfctl delete visits ENTRYPOINT\" erases everything.",
		Example: "  vfctl visits site-in\n  vfctl visits site-in --period 12mo -o json\n  vfctl visits site-in --visitor 5f1d6c2a9b3e4870",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := apiv1.VisitSpan(period)
			if !p.Valid() {
				return usageError{fmt.Errorf("unknown period %q: use %s", period, strings.Join(periods, ", "))}
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			if visitor != "" {
				resp, err := c.GetEntrypointVisitorWithResponse(cmd.Context(), args[0], visitor, &apiv1.GetEntrypointVisitorParams{Period: p})
				if err != nil {
					return client.Check(err, nil, nil)
				}
				if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
					return err
				}
				return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { showTrail(w, *resp.JSON200) })
			}
			resp, err := c.GetEntrypointVisitsWithResponse(cmd.Context(), args[0], &apiv1.GetEntrypointVisitsParams{Period: p})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			v := *resp.JSON200
			for _, problem := range visitProblems(args[0], v) {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Warning: "+clean(problem))
			}
			return out.print(cmd.OutOrStdout(), v, func(w io.Writer) { showVisits(w, v) })
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeEntrypoints(cmd, &conn)
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().StringVar(&period, "period", string(apiv1.VisitMonth), "how far back to go: "+strings.Join(periods, ", "))
	cmd.Flags().StringVar(&visitor, "visitor", "", "show the way of this visitor through the site, by fingerprint")
	_ = cmd.RegisterFlagCompletionFunc("period", cobra.FixedCompletions(periods, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func visitProblems(name string, v apiv1.Visits) []string {
	var out []string
	if !v.Counting {
		out = append(out, fmt.Sprintf("nobody counts the visits now: \"vfctl set entrypoint %s visits=on\" does", name))
	}
	if v.Full {
		out = append(out, "there is no room left to count the visits: see \"vfctl settings visits-limit=\"")
	}
	if p := v.Places; p.Month == "" && p.Failure != "" {
		out = append(out, "the places are not known, the download failed: "+p.Failure)
	}
	return out
}

func showVisits(w io.Writer, v apiv1.Visits) {
	t, apart := v.Total, v.Apart
	pages := t.Views > 0 || t.In+t.Out == 0 // else, it is no site
	rows := [][]string{
		{"visitors", fmt.Sprintf("%d (%d today)", t.Visitors, v.Today.Visitors)},
		{"visits", fmt.Sprintf("%d (%d today)", t.Visits, v.Today.Visits)},
	}
	if pages {
		rows = append(rows, []string{"pages seen", fmt.Sprintf("%d (%d today)", t.Views, v.Today.Views)},
			[]string{"not counted", fmt.Sprintf("%d by robots, %d errors, %d files and others", apart.Robots, apart.Errors, apart.Files)})
	} else {
		rows = append(rows, []string{"received", units.FormatSize(t.In)}, []string{"sent", units.FormatSize(t.Out)})
	}
	table(w, rows)
	heads, cells := []string{"VISITORS", "VISITS"}, func(c apiv1.VisitCount) []string {
		out := []string{strconv.FormatInt(c.Visitors, 10), strconv.FormatInt(c.Visits, 10)}
		if pages {
			return append(out, strconv.FormatInt(c.Views, 10))
		}
		return append(out, units.FormatSize(c.In), units.FormatSize(c.Out))
	}
	if pages {
		heads = append(heads, "PAGES")
	} else {
		heads = append(heads, "IN", "OUT")
	}
	show := func(title string, rows [][]string) {
		if len(rows) == 0 {
			return
		}
		_, _ = fmt.Fprintln(w)
		table(w, append([][]string{append([]string{title}, heads...)}, rows[:min(len(rows), shownVisits)]...))
	}
	group := func(list []apiv1.VisitGroup, name func(apiv1.VisitPlace) string) [][]string {
		var out [][]string
		for _, g := range list {
			out = append(out, append([]string{name(g.Place)}, cells(g.Count)...))
		}
		return out
	}
	var seen [][]string
	for _, p := range v.Pages {
		seen = append(seen, append([]string{p.Path}, cells(p.Count)...))
	}
	show("PAGE", seen)
	show("COUNTRY", group(v.Countries, func(p apiv1.VisitPlace) string { return placeName(p.Country) }))
	show("CITY", group(v.Cities, cityName))
	show("PROVIDER", group(v.Providers, func(p apiv1.VisitPlace) string { return placeName(p.Provider) }))
	if len(v.Visitors) > 0 {
		_, _ = fmt.Fprintln(w)
		rows := [][]string{append([]string{"VISITOR", "FROM", "LAST"}, heads[1:]...)}
		for _, who := range v.Visitors[:min(len(v.Visitors), shownVisits)] {
			rows = append(rows, append([]string{who.Id, cityName(who.Place), moment(&who.LastAt)}, cells(who.Count)[1:]...))
		}
		table(w, rows)
	}
	if v.Places.Month != "" {
		_, _ = fmt.Fprintln(w, "\nIP Geolocation by DB-IP (https://db-ip.com)")
	}
}

func placeName(name string) string { return cmp.Or(name, "unknown") }

func cityName(p apiv1.VisitPlace) string {
	if p.City == "" {
		return placeName(p.Country)
	}
	return p.City + ", " + p.Country
}

func showTrail(w io.Writer, t apiv1.VisitTrail) {
	v := t.Visitor
	table(w, [][]string{
		{"visitor", v.Id},
		{"from", cityName(v.Place)},
		{"provider", placeName(v.Place.Provider)},
		{"first seen", moment(&v.FirstAt)},
		{"visits", strconv.FormatInt(v.Count.Visits, 10)},
		{"pages seen", strconv.FormatInt(v.Count.Views, 10)},
	})
	if t.More {
		_, _ = fmt.Fprintf(w, "\nThe last %d pages:\n", len(t.Steps))
	}
	for i, s := range t.Steps {
		if s.Begins || i == 0 {
			_, _ = fmt.Fprintln(w)
		}
		_, _ = fmt.Fprintf(w, "%s  %s\n", moment(&s.Time), clean(s.Path))
	}
}

func deleteVisits(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.EraseEntrypointVisitsWithResponse(ctx, name, &apiv1.EraseEntrypointVisitsParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}
