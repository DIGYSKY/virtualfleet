package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const (
	routineWord   = "routine"
	latestStarted = 10 // executions that the status shows

	routineHelp = "It never runs on the node itself. With a role, its own container has vfctl: viewer reads, and operator also starts, stops,\n" +
		"saves and deploys. Neither can create, delete or read a secret. Its text asks for values as the scripts of the VMs do,\n" +
		"given with value.NAME= or value-file.NAME= for a secret. It also finds VF_EVENT, VF_MESSAGE, VF_INSTANCE, VF_APP and\n" +
		"others in its environment when an event starts it."
)

var routineEvents = []apiv1.RoutineEvent{
	apiv1.RoutineAlertOpened, apiv1.RoutineAlertEnded, apiv1.RoutineDeploymentSucceeded, apiv1.RoutineDeploymentFailed,
	apiv1.RoutineBackupSucceeded, apiv1.RoutineBackupFailed,
}

// routine is one as typed.
type routine struct {
	apiv1.RoutineChange
	at    string // empty or none without fixed times
	every int
	days  []apiv1.Weekday

	moved, imaged, trusted bool // in=, image= and role= were typed
}

func eventWord(e apiv1.RoutineEvent) string { return strings.ReplaceAll(string(e), "_", "-") }

var routineSettings = []keyed[routine]{
	{"file", "the file that holds the script, or /dev/stdin", func(r *routine, v string) error {
		data, err := readOwn(v)
		r.Text = string(data)
		return err
	}},
	{"about", "what it does", func(r *routine, v string) error {
		r.Description = v
		return nil
	}},
	{"image", "of its own container: debian:stable-slim (default)", func(r *routine, v string) error {
		r.Image, r.imaged = v, true
		return nil
	}},
	{"in", "the instance that runs it instead, or none", func(r *routine, v string) error {
		r.moved = true
		if r.Instance = v; v == noneWord {
			r.Instance = ""
		}
		return nil
	}},
	{"role", "what it may do with vfctl, from its own container: none (default), viewer or operator", func(r *routine, v string) error {
		r.trusted = true
		if r.Role = apiv1.RoutineRole(v); v == noneWord {
			r.Role = ""
		}
		return nil
	}},
	{"at", "02:00, in the time of the node, or none", func(r *routine, v string) error {
		r.at = v
		return nil
	}},
	{"every", "15m or 6h, to run several times a day from the time of at=, or none", func(r *routine, v string) error {
		var err error
		r.every, err = minutesOf(v)
		return err
	}},
	{"days", "sat,sun; every day by default, or all", func(r *routine, v string) error {
		var err error
		r.days, err = readDays(v)
		return err
	}},
	{"on", "what starts it: " + strings.Join(eventWords(), ", ") + ", separated by commas, or none", func(r *routine, v string) error {
		r.Events = nil
		if v == noneWord {
			return nil
		}
		for _, word := range listed(v) {
			i := slices.IndexFunc(routineEvents, func(e apiv1.RoutineEvent) bool { return eventWord(e) == word })
			if i < 0 {
				return fmt.Errorf("unknown event %q: use %s", word, strings.Join(eventWords(), ", "))
			}
			r.Events = append(r.Events, routineEvents[i])
		}
		return nil
	}},
	{"only", "web,shop: only the events of these instances, apps or entrypoints, or none", func(r *routine, v string) error {
		if r.About = listed(v); v == noneWord {
			r.About = nil
		}
		return nil
	}},
	{"alerts", "stopped,health: only the alerts of these kinds, or none", func(r *routine, v string) error {
		r.Alerts = nil
		if v == noneWord {
			return nil
		}
		for _, kind := range listed(v) {
			r.Alerts = append(r.Alerts, apiv1.AlertKind(kind))
		}
		return nil
	}},
	{"timeout", "1h (default), up to 24h: the script is then stopped", func(r *routine, v string) error {
		var err error
		r.Timeout, err = minutesOf(v)
		return err
	}},
	{"paused", "yes to stop it for now", func(r *routine, v string) error {
		var on *bool
		err := yesOrNo(&on, v)
		r.Paused = on != nil && *on
		return err
	}},
}

func eventWords() []string {
	out := make([]string, 0, len(routineEvents))
	for _, e := range routineEvents {
		out = append(out, eventWord(e))
	}
	return out
}

// readDays reads mon,tue, or all.
func readDays(v string) ([]apiv1.Weekday, error) {
	if v == "all" {
		return nil, nil
	}
	var out []apiv1.Weekday
	for _, day := range listed(v) {
		i := slices.IndexFunc(weekdays, func(d apiv1.Weekday) bool { return len(day) >= 3 && strings.HasPrefix(string(d), strings.ToLower(day)) })
		if i < 0 {
			return nil, fmt.Errorf("unknown day %q: use mon, tue, wed, thu, fri, sat or sun", day)
		}
		out = append(out, weekdays[i])
	}
	return out, nil
}

func minutesOf(v string) (int, error) {
	if v == noneWord {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < time.Minute || d%time.Minute != 0 {
		return 0, errors.New("use minutes or hours, such as 15m or 6h")
	}
	return int(d / time.Minute), nil
}

// readRoutine applies what was typed to what is known.
func readRoutine(known apiv1.RoutineChange, args []string) (apiv1.RoutineChange, error) {
	r := routine{RoutineChange: known}
	if at := known.Schedule; at != nil {
		r.at, r.every, r.days = at.Time, at.Every, at.Days
	}
	var rest []string
	typed := map[string]string{}
	for _, arg := range args {
		key, value, _ := strings.Cut(arg, "=")
		name, ok, err := scriptValue(key, &value)
		if err != nil {
			return known, fmt.Errorf("%s: %w", key, err)
		}
		if !ok {
			rest = append(rest, arg)
			continue
		}
		if _, twice := typed[name]; twice {
			return known, fmt.Errorf("the value %s is given twice", name)
		}
		typed[name] = value
	}
	if err := apply(routineSettings, &r, rest); err != nil {
		return known, err
	}
	if r.Text == "" {
		return known, errors.New("a routine needs file=, and this file must not be empty")
	}
	if r.moved && r.Instance != "" { // what only its own container had
		if !r.imaged {
			r.Image = ""
		}
		if !r.trusted {
			r.Role = ""
		}
	}
	if r.at == noneWord {
		r.at = ""
	}
	r.Schedule = nil
	switch {
	case r.at != "" || r.every > 0:
		r.Schedule = &apiv1.RoutineSchedule{Time: cmp.Or(r.at, "00:00"), Every: r.every, Days: r.days}
	case slices.ContainsFunc(rest, func(arg string) bool { return strings.HasPrefix(arg, "days=") }):
		return known, errors.New("days= goes with at= or every=")
	}
	r.Values = maps.Clone(known.Values)
	// Another text may no longer ask for the same values.
	maps.DeleteFunc(r.Values, func(name, _ string) bool { return r.Text != known.Text && !strings.Contains(r.Text, name) })
	if r.Values == nil {
		r.Values = map[string]string{}
	}
	maps.Copy(r.Values, typed)
	return r.RoutineChange, nil
}

func addRoutine(cmd *cobra.Command, c *change, args []string) error {
	return putRoutine(cmd, c, args[0], func(*client.Client) (apiv1.RoutineChange, error) {
		return readRoutine(apiv1.RoutineChange{}, args[1:])
	})
}

// changeRoutine keeps what was not typed.
func changeRoutine(cmd *cobra.Command, c *change, args []string) error {
	return putRoutine(cmd, c, args[0], func(api *client.Client) (apiv1.RoutineChange, error) {
		r, err := getRoutine(cmd.Context(), api, args[0])
		if err != nil {
			return apiv1.RoutineChange{}, err
		}
		if r.Gone && !slices.ContainsFunc(args[1:], func(arg string) bool { return strings.HasPrefix(arg, "in=") }) {
			return apiv1.RoutineChange{}, errors.New("the instance that ran it no longer exists: choose another one with in=, or in=none")
		}
		return readRoutine(apiv1.RoutineChange{
			Description: r.Description, Text: r.Text, Values: r.Values, Instance: r.Instance, Image: r.Image, Role: r.Role, Schedule: r.Schedule,
			Events: r.Events, About: r.About, Alerts: r.Alerts, Timeout: r.Timeout, Paused: r.Paused,
		}, args[1:])
	})
}

func putRoutine(cmd *cobra.Command, c *change, name string, read func(*client.Client) (apiv1.RoutineChange, error)) error {
	if c.dryRun {
		return usageError{errors.New("a routine has no plan: --dry-run does not apply")}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	body, err := read(api)
	var failure *client.Error
	if errors.As(err, &failure) {
		return err
	}
	if err != nil {
		return usageError{err}
	}
	resp, err := api.SetRoutineWithResponse(cmd.Context(), name, body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	r := *resp.JSON200
	return c.out.print(cmd.OutOrStdout(), r, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s runs %s, %s\n", r.Name, startedBy(r), placeOf(r))
	})
}

func deleteRoutine(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteRoutineWithResponse(ctx, name, &apiv1.DeleteRoutineParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func getRoutine(ctx context.Context, api *client.Client, name string) (*apiv1.Routine, error) {
	resp, err := api.GetRoutineWithResponse(ctx, name)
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

func getExecutions(ctx context.Context, api *client.Client, name string) ([]apiv1.Execution, error) {
	resp, err := api.ListExecutionsWithResponse(ctx, name)
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return nil, err
	}
	if resp.JSON200 == nil {
		return nil, errAnswer
	}
	return resp.JSON200.Items, nil
}

// startedBy tells what starts a routine.
func startedBy(r apiv1.Routine) string {
	var out []string
	if at := r.Schedule; at != nil {
		text := "at " + at.Time
		if at.Every > 0 {
			text = "every " + shortMinutes(at.Every)
			if at.Time != "00:00" {
				text += " from " + at.Time
			}
		}
		if len(at.Days) > 0 {
			text += " " + shortDays(at.Days)
		}
		out = append(out, text)
	}
	if len(r.Events) > 0 {
		words := make([]string, 0, len(r.Events))
		for _, e := range r.Events {
			words = append(words, eventWord(e))
		}
		text := "on " + strings.Join(words, ",")
		if len(r.Alerts) > 0 {
			kinds := make([]string, 0, len(r.Alerts))
			for _, kind := range r.Alerts {
				kinds = append(kinds, string(kind))
			}
			text += " (" + strings.Join(kinds, ",") + ")"
		}
		if len(r.About) > 0 {
			text += " of " + strings.Join(r.About, ",")
		}
		out = append(out, text)
	}
	if len(out) == 0 {
		return "on demand"
	}
	return strings.Join(out, " and ")
}

func shortMinutes(n int) string {
	if n%60 == 0 {
		return strconv.Itoa(n/60) + "h"
	}
	return strconv.Itoa(n) + "m"
}

func placeOf(r apiv1.Routine) string {
	switch {
	case r.Gone:
		return "in an instance that no longer exists"
	case r.Instance != "":
		return "in " + r.Instance
	default:
		return "in a container of its own, made of " + clean(r.Image)
	}
}

func causeOf(e apiv1.Execution) string {
	switch {
	case e.Event != "" && e.About != "":
		return eventWord(e.Event) + " " + e.About
	case e.Event != "":
		return eventWord(e.Event)
	case e.By != "":
		return e.By
	default:
		return string(e.Cause)
	}
}

func listRoutines(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListRoutinesWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "RUNS", "IN", "NEXT", "LAST"}}
		for _, r := range resp.JSON200.Items {
			where, next, last := cmp.Or(r.Instance, clean(r.Image)), moment(r.NextRunAt), "never"
			if r.Gone {
				where = "(gone)"
			}
			if r.Paused {
				next = "paused"
			}
			if e := r.Last; e != nil {
				last = string(e.Status) + " " + moment(&e.CreatedAt)
			}
			rows = append(rows, []string{r.Name, startedBy(r), where, next, last})
		}
		table(w, rows)
	})
}

func showRoutine(cmd *cobra.Command, c *client.Client, out *output, name string) error {
	r, err := getRoutine(cmd.Context(), c, name)
	if err != nil {
		return err
	}
	executions, err := getExecutions(cmd.Context(), c, name)
	if err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), r, func(w io.Writer) {
		rows := [][]string{{"name", r.Name}}
		if r.Description != "" {
			rows = append(rows, []string{"about", clean(r.Description)})
		}
		rows = append(rows, []string{"runs", startedBy(*r)}, []string{"where", placeOf(*r)})
		if r.Instance == "" && !r.Gone {
			rows = append(rows, []string{"role", cmp.Or(string(r.Role), noneWord)})
		}
		rows = append(rows, []string{"timeout", shortMinutes(r.Timeout)})
		switch {
		case r.Paused:
			rows = append(rows, []string{"next", "paused"})
		case r.NextRunAt != nil:
			rows = append(rows, []string{"next", moment(r.NextRunAt)})
		}
		for _, i := range r.Inputs {
			value := clean(r.Values[i.Name])
			if i.Secret {
				value = "(secret)"
			}
			rows = append(rows, []string{"value", i.Name + "=" + value})
		}
		table(w, rows)
		if len(executions) > 0 {
			rows = [][]string{{"NUMBER", "STARTED BY", "WHEN", "STATUS", "ERROR"}}
			for _, e := range executions[:min(latestStarted, len(executions))] {
				rows = append(rows, []string{strconv.Itoa(e.Number), clean(causeOf(e)), moment(&e.CreatedAt), string(e.Status), clean(e.Error)})
			}
			_, _ = fmt.Fprintln(w)
			table(w, rows)
		}
		if r.Text != "" {
			_, _ = fmt.Fprintln(w)
			for line := range strings.Lines(r.Text) {
				_, _ = fmt.Fprintln(w, clean(strings.TrimRight(line, "\n")))
			}
		}
	})
}

// followExecution shows the log of an execution until its end, and fails if it did.
func followExecution(ctx context.Context, api *client.Client, name string, number int, to io.Writer) error {
	last := ""
	for {
		broken := api.ExecutionLog(ctx, name, number, last, func(id string, l apiv1.LogLine) {
			last = id
			_, _ = fmt.Fprintln(to, clean(l.Text))
		})
		list, err := getExecutions(ctx, api, name)
		if err != nil {
			return err
		}
		n := slices.IndexFunc(list, func(e apiv1.Execution) bool { return e.Number == number })
		if n < 0 {
			return fmt.Errorf("%s has no execution number %d", name, number)
		}
		e := list[n]
		over := e.Status != apiv1.ExecutionWaiting && e.Status != apiv1.ExecutionRunning
		var failure *client.Error
		switch {
		case errors.As(broken, &failure):
			return broken
		case over && broken == nil && e.Status == apiv1.ExecutionSucceeded:
			return nil
		case over && broken == nil:
			return errors.New(strings.TrimSuffix(fmt.Sprintf("the execution %d of %s is %s: %s", number, name, e.Status, clean(e.Error)), ": "))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(logRetry):
		}
	}
}

// readExecution gives the number that was typed, or the one of the last execution.
func readExecution(ctx context.Context, api *client.Client, args []string) (int, error) {
	if len(args) == 2 {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return 0, usageError{fmt.Errorf("%q is not the number of an execution", args[1])}
		}
		return n, nil
	}
	r, err := getRoutine(ctx, api, args[0])
	if err != nil {
		return 0, err
	}
	if r.Last == nil {
		return 0, fmt.Errorf("%s has never run", args[0])
	}
	return r.Last.Number, nil
}

func newRunRoutineCommand() *cobra.Command {
	var conn connection
	var noWait bool
	cmd := &cobra.Command{
		Use:     "run-routine NAME",
		Short:   "Run a routine now, even a paused one, and show what it prints",
		Example: "  vfctl run-routine tidy",
		Args:    usageArgs(cobra.ExactArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := api.RunRoutineWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON202 == nil {
				return errAnswer
			}
			if noWait {
				_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s runs: \"vfctl routine-log %s\" shows what it prints\n", args[0], args[0])
				return nil
			}
			return followExecution(cmd.Context(), api, args[0], resp.JSON202.Number, cmd.OutOrStdout())
		},
		ValidArgsFunction: completeOneRoutine(&conn),
	}
	conn.addFlags(cmd)
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "do not wait for its end")
	return cmd
}

func newRoutineLogCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "routine-log NAME [NUMBER]",
		Short:   "Show what a routine printed, the last time by default",
		Long:    "Show what a routine printed, the last time by default. It goes on until the end of the execution.",
		Example: "  vfctl routine-log tidy\n  vfctl routine-log tidy 12",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			number, err := readExecution(cmd.Context(), api, args)
			if err != nil {
				return err
			}
			return followExecution(cmd.Context(), api, args[0], number, cmd.OutOrStdout())
		},
		ValidArgsFunction: completeOneRoutine(&conn),
	}
	conn.addFlags(cmd)
	return cmd
}

func newCancelRoutineCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "cancel-routine NAME [NUMBER]",
		Short:   "Stop an execution of a routine, the last one by default",
		Example: "  vfctl cancel-routine tidy",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := conn.open()
			if err != nil {
				return err
			}
			number, err := readExecution(cmd.Context(), api, args)
			if err != nil {
				return err
			}
			resp, err := api.CancelExecutionWithResponse(cmd.Context(), args[0], number)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "the execution %d of %s is being stopped\n", number, args[0])
			return nil
		},
		ValidArgsFunction: completeOneRoutine(&conn),
	}
	conn.addFlags(cmd)
	return cmd
}

func completeOneRoutine(conn *connection) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completeRoutines(cmd, conn)
	}
}

var completeRoutines = offer(func(ctx context.Context, c *client.Client) (out []cobra.Completion) {
	resp, err := c.ListRoutinesWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil
	}
	for _, r := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(r.Name, startedBy(r)))
	}
	return out
})
