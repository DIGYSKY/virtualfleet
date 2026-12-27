package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const adoptionPoll = time.Second

// readAdoption turns what was typed into what is adopted.
func readAdoption(args []string) (apiv1.AdoptionCreate, error) {
	var body apiv1.AdoptionCreate
	for _, arg := range args {
		if group, ok := strings.CutPrefix(arg, "group="); ok {
			body.Group = group
			continue
		}
		var c apiv1.AdoptionChoice
		if prefix, name, ok := strings.Cut(arg, "/"); ok {
			kind, err := parseKind(prefix)
			if err != nil {
				return body, err
			}
			c.Type, arg = kind, name
		}
		var renamed bool
		if c.Name, c.As, renamed = strings.Cut(arg, ":"); c.Name == "" || renamed && c.As == "" {
			return body, fmt.Errorf("unexpected argument %q: use NAME or NAME:NEW-NAME", arg)
		}
		body.Instances = append(body.Instances, c)
	}
	if len(body.Instances) == 0 {
		return body, errors.New("no instance to adopt")
	}
	return body, nil
}

func newAdoptCommand() *cobra.Command {
	var conn connection
	var out output
	var apply, noWait bool
	var retry, undo string
	cmd := &cobra.Command{
		Use:   "adopt [NAME[:NEW-NAME]...] [group=GROUP]",
		Short: "Take over instances that VirtualFleet did not create",
		Long: "Take over instances that VirtualFleet did not create. Without --apply, show the plan and change nothing.\n" +
			"Without a name, show the latest adoptions.\n\n" +
			"Docker cannot mark a container that exists: VirtualFleet makes an identical one, with the same volumes. The old ones stay\n" +
			"on the node, stopped, until every new one works: until then, --undo puts everything back. A VM does not stop, unless\n" +
			"it gets another name.",
		Example: "  vfctl adopt vpn media group=home\n  vfctl adopt vpn media group=home --apply\n" +
			"  vfctl adopt maison_db_1:db --apply\n  vfctl adopt vm/nas --apply",
		RunE: func(cmd *cobra.Command, args []string) error {
			if retry != "" || undo != "" {
				if len(args) > 0 || retry != "" && undo != "" || apply {
					return usageError{errors.New("--retry and --undo go alone, with the number of an adoption")}
				}
			}
			api, err := conn.open()
			if err != nil {
				return err
			}
			if len(args) == 0 && retry == "" && undo == "" {
				if apply {
					return usageError{errors.New("no instance to adopt")}
				}
				return showAdoptions(cmd, api, &out)
			}
			var a *apiv1.Adoption
			switch {
			case retry != "":
				resp, failed := api.RetryAdoptionWithResponse(cmd.Context(), retry)
				if failed != nil {
					return client.Check(failed, nil, nil)
				}
				a, err = resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
			case undo != "":
				resp, failed := api.UndoAdoptionWithResponse(cmd.Context(), undo)
				if failed != nil {
					return client.Check(failed, nil, nil)
				}
				a, err = resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
			default:
				body, wrong := readAdoption(args)
				if wrong != nil {
					return usageError{wrong}
				}
				if !apply {
					return planAdoption(cmd, api, &out, body)
				}
				body.Restart = true
				resp, failed := api.AdoptInstancesWithResponse(cmd.Context(), body)
				if failed != nil {
					return client.Check(failed, nil, nil)
				}
				a, err = resp.JSON202, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
			}
			if err != nil {
				return err
			}
			if a == nil {
				return errAnswer
			}
			if noWait {
				return out.print(cmd.OutOrStdout(), a, func(w io.Writer) { _, _ = fmt.Fprintf(w, "adoption %s requested\n", a.Id) })
			}
			return followAdoption(cmd, api, &out, a)
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, typed string) ([]cobra.Completion, cobra.ShellCompDirective) {
			names, directive := completeNames(&conn, apiv1.OwnershipExternal)(cmd, nil, typed)
			names = slices.DeleteFunc(names, func(c cobra.Completion) bool {
				name, _, _ := strings.Cut(c, "\t")
				return slices.Contains(args, name)
			})
			return append(names, cobra.CompletionWithDesc("group=", "where they go")), directive
		},
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	cmd.Flags().BoolVar(&apply, "apply", false, "adopt them, and accept that they stop for a while")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "do not wait for the end")
	cmd.Flags().StringVar(&retry, "retry", "", "try again the step that failed in this `adoption`")
	cmd.Flags().StringVar(&undo, "undo", "", "put back what this `adoption` changed")
	return cmd
}

func planAdoption(cmd *cobra.Command, api *client.Client, out *output, body apiv1.AdoptionCreate) error {
	resp, err := api.CheckAdoptionWithResponse(cmd.Context(), body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	plan := resp.JSON200
	if err := out.print(cmd.OutOrStdout(), plan, func(w io.Writer) { describeAdoption(w, plan) }); err != nil {
		return err
	}
	if len(plan.Problems) > 0 {
		return errors.New("this adoption cannot start yet")
	}
	return nil
}

func describeAdoption(w io.Writer, plan *apiv1.AdoptionPlan) {
	say := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format+"\n", args...) }
	say("Nothing was changed. This would, one after the other:")
	for _, i := range plan.Items {
		line := "take over " + clean(i.Name) + " as it is"
		if i.Recreated {
			line = "replace " + clean(i.Name) + " with an identical container"
		}
		if i.As != i.Name {
			line += ", called " + clean(i.As)
		}
		if i.Holder != "" {
			line += ", on the network of " + clean(i.Holder)
		}
		if i.Pause > 0 {
			line += fmt.Sprintf(" (about %s without it)", time.Duration(i.Pause)*time.Second)
		}
		say("  - %s", line)
		for _, v := range i.Volumes {
			fate := ""
			if slices.Contains(i.Owned, v.Source) || slices.Contains(i.Owned, path.Base(v.Source)) {
				fate = ", which VirtualFleet made: deleting the instance deletes it"
			}
			say("      keeps %s on %s%s", clean(cmp.Or(v.Source, "a volume")), clean(v.Target), fate)
		}
		if i.LostCount > 0 {
			say("      loses %s written outside of its volumes, such as %s", plural(i.LostCount, "file"), clean(strings.Join(i.Lost, ", ")))
		}
		if i.ImageMoved {
			say("      keeps its version of %s, although a newer one is on the node", clean(i.Image))
		}
		if i.Warning != "" {
			say("      has a setting that VirtualFleet would refuse in a new instance: %s", clean(i.Warning))
		}
	}
	say("  - put them in the group %s", clean(plan.Group))
	for _, p := range plan.Projects {
		if len(p.Files) > 0 {
			say("Afterwards, \"docker compose up\" would create them a second time: take them out of %s.", clean(strings.Join(p.Files, ", ")))
		}
	}
	for _, p := range plan.Problems {
		say("Problem with %s: %s", clean(p.Instance), clean(p.Message))
	}
	if len(plan.Problems) > 0 {
		return
	}
	if slices.ContainsFunc(plan.Items, func(i apiv1.AdoptionItem) bool { return i.Recreated }) {
		say("The old containers stay, stopped, until all of this works.")
	}
	say("Add --apply to start.")
}

func followAdoption(cmd *cobra.Command, api *client.Client, out *output, a *apiv1.Adoption) error {
	told := make([]apiv1.AdoptionStepStatus, len(a.Items))
	for {
		if *out == outputText {
			for n, i := range a.Items {
				if i.Status != told[n] && i.Status != apiv1.StepWaiting {
					_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", clean(i.Name), stepWords(i))
				}
				told[n] = i.Status
			}
		}
		if a.Status != apiv1.AdoptionRunning {
			break
		}
		if err := pause(cmd.Context(), adoptionPoll); err != nil {
			return fmt.Errorf("no longer waiting, but the adoption %s goes on in the server", a.Id)
		}
		resp, err := api.GetAdoptionWithResponse(cmd.Context(), a.Id)
		if err != nil {
			return client.Check(err, nil, nil)
		}
		if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
			return err
		}
		a = resp.JSON200
	}
	if err := out.print(cmd.OutOrStdout(), a, func(w io.Writer) {
		switch a.Status {
		case apiv1.AdoptionDone:
			_, _ = fmt.Fprintf(w, "VirtualFleet now manages %s, in the group %s\n", plural(len(a.Items), "more instance"), a.Group)
		case apiv1.AdoptionUndone:
			var stay []string
			for _, i := range a.Items {
				if i.Status == apiv1.StepSettled {
					stay = append(stay, clean(i.Name))
				}
			}
			if len(stay) > 0 {
				_, _ = fmt.Fprintf(w, "The original no longer exists for %s: VirtualFleet keeps its copy. The rest is back as it was\n", strings.Join(stay, ", "))
				return
			}
			_, _ = fmt.Fprintln(w, "Everything is back as it was")
		}
	}); err != nil {
		return err
	}
	if a.Status != apiv1.AdoptionPaused {
		return nil
	}
	for _, i := range a.Items {
		if i.Failure == "" {
			continue
		}
		next := "try again with: vfctl adopt --retry " + a.Id
		if a.CanUndo {
			next += "\nor put everything back with: vfctl adopt --undo " + a.Id
		}
		return fmt.Errorf("%s: %s\nThe adoption is on hold: %s", clean(i.Name), clean(i.Failure), next)
	}
	return errAnswer
}

func stepWords(i apiv1.AdoptionStep) string {
	switch i.Status {
	case apiv1.StepAdopting:
		return "taking over " + clean(i.Former)
	case apiv1.StepAdopted:
		return "works"
	case apiv1.StepSettling:
		return "removing what it was"
	case apiv1.StepSettled:
		return "adopted"
	case apiv1.StepReleasing:
		return "putting back " + clean(i.Former)
	case apiv1.StepReleased:
		return "back as it was"
	default:
		return string(i.Status)
	}
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

func plural(n int, what string) string {
	if n > 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

func showAdoptions(cmd *cobra.Command, api *client.Client, out *output) error {
	resp, err := api.ListAdoptionsWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	list := resp.JSON200
	return out.print(cmd.OutOrStdout(), list, func(w io.Writer) {
		if len(list.Items) == 0 {
			_, _ = fmt.Fprintln(w, "No adoption yet")
			return
		}
		rows := [][]string{{"ID", "STATUS", "GROUP", "INSTANCES", "STARTED"}}
		for _, a := range list.Items {
			names := make([]string, len(a.Items))
			for n, i := range a.Items {
				names[n] = i.Name
			}
			rows = append(rows, []string{a.Id, string(a.Status), a.Group, strings.Join(names, ", "), a.CreatedAt.Local().Format(time.DateTime)})
		}
		table(w, rows)
	})
}
