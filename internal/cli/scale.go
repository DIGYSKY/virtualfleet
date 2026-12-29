package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// scaling is a capacity as typed.
type scaling struct {
	apiv1.ScalingChange
	rule  apiv1.ScalingRule
	auto  bool
	fixed bool
}

// when is what is watched if nothing else is asked.
const when = "conn>50 or cpu>70%"

var scaleSettings = []keyed[scaling]{
	{"replicas", "3, without the origin", func(s *scaling, v string) error { s.fixed = true; return setNumber(&s.Replicas, v) }},
	{"min", "1, the origin included", ruleNumber(func(r *apiv1.ScalingRule) *int { return &r.Min })},
	{"max", "5, the origin included", ruleNumber(func(r *apiv1.ScalingRule) *int { return &r.Max })},
	{"when", "\"" + when + "\", among conn, cpu, mem, out, in and lat, joined by or, or by and", func(s *scaling, v string) (err error) {
		s.auto = true
		s.rule.When, s.rule.All, err = parseWhen(v)
		return err
	}},
	{"for", "60s over a threshold before adding a replica", ruleSeconds(func(r *apiv1.ScalingRule) *int { return &r.For })},
	{"down", "70%, the part of the thresholds under which a replica goes away", func(s *scaling, v string) error {
		return ruleNumber(func(r *apiv1.ScalingRule) *int { return &r.Down })(s, strings.TrimSuffix(v, "%"))
	}},
	{"downfor", "5m under it before removing a replica", ruleSeconds(func(r *apiv1.ScalingRule) *int { return &r.DownFor })},
}

func ruleNumber(field func(*apiv1.ScalingRule) *int) func(*scaling, string) error {
	return func(s *scaling, v string) error {
		s.auto = true
		var n *int
		if err := setNumber(&n, v); err != nil {
			return err
		}
		*field(&s.rule) = *n
		return nil
	}
}

func ruleSeconds(field func(*apiv1.ScalingRule) *int) func(*scaling, string) error {
	return func(s *scaling, v string) error {
		s.auto = true
		return setSeconds(field(&s.rule), v)
	}
}

var thresholdPattern = regexp.MustCompile(`^([a-z]+)>([0-9.]+)(%|M|ms)?$`)

// parseWhen reads "conn>50 or cpu>70%".
func parseWhen(v string) (list []apiv1.Threshold, all bool, err error) {
	units := map[apiv1.Measure]string{
		apiv1.MeasureCpu: "%", apiv1.MeasureMem: "%", apiv1.MeasureOut: "M", apiv1.MeasureIn: "M", apiv1.MeasureLat: "ms",
	}
	words := strings.Fields(v)
	link := ""
	for i, word := range words {
		if i%2 == 1 {
			if word != "or" && word != "and" || link != "" && word != link {
				return nil, false, errors.New("join the conditions either by or, or by and")
			}
			link = word
			continue
		}
		m := thresholdPattern.FindStringSubmatch(word)
		if m == nil {
			return nil, false, fmt.Errorf("%q is not a condition such as conn>50 or cpu>70%%", word)
		}
		measure := apiv1.Measure(m[1])
		if m[3] != "" && m[3] != units[measure] {
			return nil, false, fmt.Errorf("%s is not measured in %s", measure, m[3])
		}
		value, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return nil, false, fmt.Errorf("%q is not a number", m[2])
		}
		list = append(list, apiv1.Threshold{Measure: measure, Value: value})
	}
	if len(words)%2 == 0 {
		return nil, false, errors.New("a condition is missing")
	}
	return list, link == "and", nil
}

func (s *scaling) finish() error {
	switch {
	case s.auto && s.fixed:
		return errors.New("replicas= is a fixed number: it cannot be used with min=, max= and the others")
	case s.fixed:
		return nil
	case s.rule.Max == 0:
		return errors.New("max= is missing: the most instances that may run, the origin included")
	}
	if s.rule.Min == 0 {
		s.rule.Min = 1
	}
	if len(s.rule.When) == 0 {
		s.rule.When, s.rule.All, _ = parseWhen(when)
	}
	s.Auto = &s.rule
	return nil
}

func newScaleCommand() *cobra.Command {
	var c change
	var force bool
	cmd := &cobra.Command{
		Use:   "scale NAME [KEY=VALUE...]",
		Short: "Choose how many replicas a container has, or let the load decide",
		Long: "Choose how many replicas a container has, or let the load decide. Without a parameter, show its replicas.\n\n" +
			"A replica is a copy of the container, its origin. It shares its volumes, but publishes no port: an entrypoint\n" +
			"shares the traffic between them.\n\nParameters:\n" + settingHelp(scaleSettings),
		Example: "  vfctl scale api\n  vfctl scale api replicas=3\n  vfctl scale api min=1 max=5 when=\"conn>50 or cpu>70%\" for=60s",
		Args:    usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			var s scaling
			err := apply(scaleSettings, &s, args[1:])
			if err == nil && len(args) > 1 {
				err = s.finish()
			}
			if err != nil {
				return usageError{err}
			}
			s.Force = force
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if len(args) == 1 {
				return showScaling(cmd, &c, api, args[0])
			}
			return changeScaling(cmd, &c, api, args[0], s.ScalingChange)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return completeNames(&c.conn, apiv1.OwnershipManaged)(cmd, []string{string(apiv1.TypeContainer)}, typed)
			}
			return completeSettings(scaleSettings), cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
		},
	}
	c.addFlags(cmd)
	cmd.Flags().BoolVar(&force, "force", false, "accept that the replicas write to the same volumes as their origin")
	return cmd
}

func showScaling(cmd *cobra.Command, c *change, api *client.Client, name string) error {
	resp, err := api.GetScalingWithResponse(cmd.Context(), name)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) { scalingStatus(w, *resp.JSON200) })
}

func changeScaling(cmd *cobra.Command, c *change, api *client.Client, name string, change apiv1.ScalingChange) error {
	resp, err := api.ScaleWithResponse(cmd.Context(), name, &apiv1.ScaleParams{DryRun: c.dryRun}, change)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 != nil {
		return c.showPlan(cmd, resp.JSON200)
	}
	if resp.JSON202 == nil {
		return errors.New("the server gave an unexpected answer")
	}
	started := *resp.JSON202
	var failures []error
	if !c.noWait {
		for i, op := range started.Operations {
			if op, err = follow(cmd.Context(), api, op); err != nil {
				if cmd.Context().Err() != nil {
					return fmt.Errorf("no longer waiting, but the change goes on in the server")
				}
				return err
			}
			started.Operations[i] = op
			if op.Status == apiv1.OperationFailed {
				failures = append(failures, fmt.Errorf("%s of %s failed: %s", op.Action, op.Instance, op.Error))
			}
		}
	}
	if err := c.out.print(cmd.OutOrStdout(), started, func(w io.Writer) {
		for _, op := range started.Operations {
			switch {
			case c.noWait:
				_, _ = fmt.Fprintf(w, "%s of %s requested, operation %s\n", op.Action, op.Instance, op.Id)
			case op.Status == apiv1.OperationSucceeded:
				_, _ = fmt.Fprintf(w, "%s %s\n", op.Instance, past(op.Action))
			}
		}
		if a := started.Scaling.Auto; a != nil {
			_, _ = fmt.Fprintf(w, "%s keeps between %d and %d instances, according to its load\n", name, a.Min, a.Max)
		} else if len(started.Operations) == 0 {
			_, _ = fmt.Fprintf(w, "%s already has %d replicas\n", name, len(started.Scaling.Instances)-1)
		}
	}); err != nil {
		return err
	}
	return errors.Join(failures...)
}

func scalingStatus(w io.Writer, s apiv1.Scaling) {
	rows := [][]string{{"name", s.Instance}, {"instances", strings.Join(s.Instances, ", ")}}
	if a := s.Auto; a == nil {
		rows = append(rows, []string{"capacity", "fixed"})
	} else {
		link := " or "
		if a.All {
			link = " and "
		}
		var conditions []string
		for _, t := range a.When {
			conditions = append(conditions, string(t.Measure)+">"+quantity(t))
		}
		rows = append(rows, []string{"capacity", fmt.Sprintf("automatic, between %d and %d instances", a.Min, a.Max)},
			[]string{"adds one", fmt.Sprintf("when %s for %s", strings.Join(conditions, link), span(a.For))},
			[]string{"removes one", fmt.Sprintf("under %d%% of every threshold for %s", a.Down, span(a.DownFor))})
	}
	for _, t := range s.Measures {
		threshold := ""
		if s.Auto != nil {
			if i := slices.IndexFunc(s.Auto.When, func(o apiv1.Threshold) bool { return o.Measure == t.Measure }); i >= 0 {
				threshold = " of " + quantity(s.Auto.When[i])
			}
		}
		rows = append(rows, []string{string(t.Measure), quantity(t) + threshold})
	}
	if e := s.LastChange; e != nil {
		verb := "one removed"
		if e.Added {
			verb = "one added"
		}
		rows = append(rows, []string{"last change", fmt.Sprintf("%s, %s (%s)", moment(&e.Time), verb, e.Cause)})
	}
	for _, d := range s.Databases {
		text := fmt.Sprintf("%d connections to %s, which has %d of the %d that it accepts", d.Own, d.App, d.Used, d.Limit)
		rows = append(rows, []string{"database", text})
	}
	if s.Problem != "" {
		rows = append(rows, []string{"problem", s.Problem})
	}
	if len(s.LocalState) > 0 {
		rows = append(rows, []string{"shared volumes", strings.Join(s.LocalState, ", ")})
	}
	table(w, rows)
}

func span(seconds int) string { return (time.Duration(seconds) * time.Second).String() }

func quantity(t apiv1.Threshold) string {
	text := strconv.FormatFloat(t.Value, 'f', 1, 64)
	text = strings.TrimSuffix(text, ".0")
	switch t.Measure {
	case apiv1.MeasureCpu, apiv1.MeasureMem:
		return text + "%"
	case apiv1.MeasureOut, apiv1.MeasureIn:
		return text + "M"
	case apiv1.MeasureLat:
		return text + "ms"
	default:
		return text
	}
}
