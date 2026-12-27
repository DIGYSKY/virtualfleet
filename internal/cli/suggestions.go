package cli

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const (
	volumePrefix  = "volume."
	envFilePrefix = "env-file."
)

func newSuggestionsCommand() *cobra.Command {
	var c change
	cmd := &cobra.Command{
		Use:   "suggestions APP [accept|ignore [SETTING...]]",
		Short: "Show what the Dockerfile of an app now asks for, and accept or ignore it",
		Long: "Show what the Dockerfile of an app, or its .env.example, now asks for and that the app does not have.\n" +
			"To accept deploys the version that asks for it again. Without any setting, it is about all of them.\n\n" +
			"Settings:\n" +
			"  port[=PORT]               the one that the program listens on. The entrypoints follow it\n" +
			"  arg.NAME=VALUE            an argument of the build\n" +
			"  env.NAME[=VALUE]          a variable of the container, by default with the value of the repository\n" +
			"  env-file.NAME=FILE        the same, from a file: a command stays in the history of the terminal\n" +
			"  env-secret.NAME=SECRET    the same, with the value of a secret of its project\n" +
			"  volume.PATH[=NAME]        a volume that keeps what the program writes there",
		Example: "  vfctl suggestions shop\n" +
			"  vfctl suggestions shop accept\n" +
			"  vfctl suggestions shop accept port env-file.API_KEY=key.txt\n" +
			"  vfctl suggestions shop ignore volume./cache",
		Args: usageArgs(cobra.MinimumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, verb := args[0], ""
			if len(args) > 1 {
				if verb = args[1]; verb != "accept" && verb != "ignore" {
					return usageError{fmt.Errorf("unknown choice %q: use accept or ignore", verb)}
				}
			}
			var chosen []apiv1.SuggestionAnswer
			for _, word := range args[min(2, len(args)):] {
				one, err := readAnswer(word, verb == "accept")
				if err != nil {
					return usageError{err}
				}
				chosen = append(chosen, one)
			}
			api, err := c.conn.open()
			if err != nil {
				return err
			}
			if len(chosen) == 0 {
				resp, err := api.GetAppWithResponse(cmd.Context(), name)
				if err != nil {
					return client.Check(err, nil, nil)
				}
				if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
					return err
				}
				if resp.JSON200 == nil {
					return errAnswer
				}
				list := resp.JSON200.Suggestions
				if verb == "" {
					return listSuggestions(cmd, c.out, name, list)
				}
				if len(list) == 0 {
					return fmt.Errorf("the repository of %s suggests nothing", name)
				}
				for _, s := range list {
					chosen = append(chosen, apiv1.SuggestionAnswer{Kind: s.Kind, Name: s.Name})
				}
			}
			body := apiv1.SuggestionAnswers{Accept: chosen}
			if verb == "ignore" {
				body = apiv1.SuggestionAnswers{Ignore: chosen}
			}
			resp, err := api.AnswerSuggestionsWithResponse(cmd.Context(), name, body)
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			if resp.JSON200 == nil {
				return errAnswer
			}
			if verb == "ignore" {
				return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
					_, _ = fmt.Fprintf(w, "%s stays as it is\n", name)
				})
			}
			releases, err := getReleases(cmd.Context(), api, name) // the one that was just asked for
			if err != nil {
				return err
			}
			if len(releases) == 0 {
				return errAnswer
			}
			return c.deployed(cmd, api, name, releases[0])
		},
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completeApps(cmd, &c.conn)
			case 1:
				return []cobra.Completion{"accept", "ignore"}, cobra.ShellCompDirectiveNoFileComp
			default:
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
		},
	}
	c.addWaitFlags(cmd)
	return cmd
}

func readAnswer(word string, accept bool) (apiv1.SuggestionAnswer, error) {
	key, value, given := strings.Cut(word, "=")
	out := apiv1.SuggestionAnswer{}
	for prefix, kind := range map[string]apiv1.SuggestionKind{
		argPrefix: apiv1.SuggestArgument, envPrefix: apiv1.SuggestVariable, envFilePrefix: apiv1.SuggestVariable, envSecretPrefix: apiv1.SuggestVariable, volumePrefix: apiv1.SuggestVolume,
	} {
		if name, ok := strings.CutPrefix(key, prefix); ok {
			out.Kind, out.Name = kind, name
		}
	}
	if key == "port" {
		out.Kind = apiv1.SuggestPort
	} else if out.Name == "" {
		return out, fmt.Errorf("unknown setting %q: use port, arg.NAME, env.NAME, env-file.NAME, env-secret.NAME or volume.PATH", word)
	}
	if given && !accept {
		return out, fmt.Errorf("%s: what is ignored has no value", key)
	}
	if strings.HasPrefix(key, envFilePrefix) && accept {
		if value == "" {
			return out, errors.New(key + ": give the name of a file")
		}
		data, err := os.ReadFile(value) //nolint:gosec // the user chose it
		if err != nil {
			return out, err
		}
		value = strings.TrimRight(string(data), "\r\n")
	}
	if strings.HasPrefix(key, envSecretPrefix) && accept {
		if out.Secret = value; value == "" {
			return out, errors.New(key + ": give the name of a secret of its project")
		}
		return out, nil
	}
	if given {
		out.Value = &value
	}
	return out, nil
}

// answerWords is how to name a suggestion.
func answerWords(s apiv1.Suggestion) string {
	return map[apiv1.SuggestionKind]string{
		apiv1.SuggestPort: "port", apiv1.SuggestArgument: argPrefix, apiv1.SuggestVariable: envPrefix, apiv1.SuggestVolume: volumePrefix,
	}[s.Kind] + s.Name
}

func listSuggestions(cmd *cobra.Command, out output, name string, list []apiv1.Suggestion) error {
	object := struct {
		Items []apiv1.Suggestion `json:"items"`
	}{append([]apiv1.Suggestion{}, list...)}
	return out.print(cmd.OutOrStdout(), object, func(w io.Writer) {
		if len(list) == 0 {
			_, _ = fmt.Fprintf(w, "%s has all that its Dockerfile asks for\n", name)
			return
		}
		rows := [][]string{{"SETTING", "VALUE", "NOW", "FROM"}}
		for _, s := range list {
			value := s.Value
			if s.Secret {
				value = "(a secret, to give)"
			} else if value == "" && s.Kind == apiv1.SuggestArgument {
				value = "(to give)"
			}
			rows = append(rows, []string{clean(answerWords(s)), clean(cmp.Or(value, "-")), cmp.Or(s.Before, "-"), clean(s.File)})
		}
		table(w, rows)
		_, _ = fmt.Fprintf(w, "\nUse \"vfctl suggestions %s accept\", or \"ignore\", with the settings that it is about.\n", name)
	})
}

// imageRows says what a Dockerfile asks for, beside what was given.
func imageRows(i apiv1.OutlineImage, a app, given map[string]string) (rows [][]string) {
	if i.Problem != "" {
		return [][]string{{"problem", clean(i.File + ": " + i.Problem)}}
	}
	if len(i.Stages) == 0 {
		return nil
	}
	stage := i.Stages[len(i.Stages)-1]
	if a.Target != nil && *a.Target != "" {
		n := slices.IndexFunc(i.Stages, func(s apiv1.OutlineStage) bool { return strings.EqualFold(s.Name, *a.Target) })
		if n < 0 {
			return [][]string{{"problem", clean(i.File + " has no stage " + *a.Target)}}
		}
		stage = i.Stages[n]
	}
	for _, port := range stage.Ports {
		rows = append(rows, []string{"port", fmt.Sprintf("listen=%d", port)})
	}
	for _, arg := range i.Args {
		switch {
		case arg.Optional:
			rows = append(rows, []string{"argument", clean(arg.Name + "=" + arg.Default)})
		case a.Args[arg.Name] == nil && a.Secrets[arg.Name] == nil:
			rows = append(rows, []string{"argument", arg.Name + ", without a default: arg." + arg.Name + "="})
		}
	}
	for _, target := range stage.Volumes {
		rows = append(rows, []string{"volume", clean("volume=NAME:" + target)})
	}
	if i.Example == "" {
		rows = append(rows, []string{"variables", "none found: the repository has no .env.example"})
	} else if len(i.Variables) == 0 {
		rows = append(rows, []string{"variables", clean("none found in " + i.Example)})
	}
	for _, v := range i.Variables {
		if _, there := given[v.Name]; there || slices.Contains(stage.Env, v.Name) {
			continue
		}
		text := envPrefix + v.Name + "=" + v.Default
		if v.Secret {
			text = envPrefix + v.Name + "=, a secret to give"
		}
		rows = append(rows, []string{"variable", clean(text)})
	}
	return rows
}
