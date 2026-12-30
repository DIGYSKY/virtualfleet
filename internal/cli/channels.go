package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const (
	channelWord  = "channel"
	channelTypes = "webhook, discord, slack, telegram, ntfy or email"
)

const channelHelp = "  VirtualFleet sends a test message before it keeps a channel. Addresses and tokens are secrets."

func mailOf(c *apiv1.ChannelChange) *apiv1.MailServer {
	if c.Mail == nil {
		c.Mail = &apiv1.MailServer{}
	}
	return c.Mail
}

var channelSettings = []keyed[apiv1.ChannelChange]{
	{"type", channelTypes, func(c *apiv1.ChannelChange, v string) error {
		c.Type = apiv1.ChannelType(v)
		if !c.Type.Valid() {
			return errors.New("use " + channelTypes)
		}
		return nil
	}},
	{"url-file", "a file that holds the address of the webhook or of the topic of ntfy, or /dev/stdin", func(c *apiv1.ChannelChange, v string) (err error) {
		c.Url, err = readSecret(v)
		return err
	}},
	{"secret-file", "a file that holds what signs the messages to a webhook", func(c *apiv1.ChannelChange, v string) (err error) {
		c.Secret, err = readSecret(v)
		return err
	}},
	{"token-file", "a file that holds the token of the Telegram bot, or of ntfy if it asks for one", func(c *apiv1.ChannelChange, v string) (err error) {
		c.Secret, err = readSecret(v)
		return err
	}},
	{"chat", "the discussion of Telegram: its number, or @name of a public channel", func(c *apiv1.ChannelChange, v string) error {
		c.Chat = v
		return nil
	}},
	{"server", "smtp.example.org:465, for the e-mails", func(c *apiv1.ChannelChange, v string) error {
		host, port, err := net.SplitHostPort(v)
		if err != nil {
			return errors.New("give the server with its port, such as smtp.example.org:465")
		}
		m := mailOf(c)
		m.Host = host
		if err := setPort(&m.Port, port); err != nil {
			return err
		}
		return nil
	}},
	{"security", "tls (default on port 465), starttls (default on the others) or none", func(c *apiv1.ChannelChange, v string) error {
		mailOf(c).Security = apiv1.MailServerSecurity(v)
		return nil
	}},
	{"user", "the account on the mail server", func(c *apiv1.ChannelChange, v string) error {
		mailOf(c).Username = v
		return nil
	}},
	{"password-file", "a file that holds its password, or /dev/stdin", func(c *apiv1.ChannelChange, v string) (err error) {
		mailOf(c).Password, err = readSecret(v)
		return err
	}},
	{"from", "who sends the e-mails", func(c *apiv1.ChannelChange, v string) error {
		mailOf(c).From = v
		return nil
	}},
	{"to", "who receives them: a@example.org,b@example.org", func(c *apiv1.ChannelChange, v string) error {
		mailOf(c).To = listed(v)
		return nil
	}},
	{"alerts", "the kinds to tell, such as backup,deployment,operation. All of them by default", func(c *apiv1.ChannelChange, v string) error {
		for _, k := range listed(v) {
			c.Kinds = append(c.Kinds, apiv1.AlertKind(k))
		}
		return nil
	}},
	{"ended", "no to only tell what begins", func(c *apiv1.ChannelChange, v string) error {
		var on *bool
		err := yesOrNo(&on, v)
		c.OnlyNew = on != nil && !*on
		return err
	}},
	{"language", "en (default) or fr", func(c *apiv1.ChannelChange, v string) error {
		c.Language = apiv1.Language(v)
		return nil
	}},
	{"paused", "yes to stop it for now", func(c *apiv1.ChannelChange, v string) error {
		var on *bool
		err := yesOrNo(&on, v)
		c.Paused = on != nil && *on
		return err
	}},
}

func setPort(to *int, v string) error {
	var n *int
	if err := setNumber(&n, v); err != nil {
		return err
	}
	*to = *n
	return nil
}

func addChannel(cmd *cobra.Command, c *change, args []string) error {
	var body apiv1.ChannelChange
	if err := apply(channelSettings, &body, args[1:]); err != nil {
		return usageError{err}
	}
	switch {
	case body.Type == "":
		return usageError{errors.New("type= is missing: use " + channelTypes)}
	case (body.Type == apiv1.ChannelEmail) != (body.Mail != nil):
		return usageError{errors.New("server=, from= and to= go with type=email, and only with it")}
	case body.Type != apiv1.ChannelTelegram && body.Chat != "":
		return usageError{errors.New("chat= goes with type=telegram")}
	case c.dryRun:
		return usageError{errors.New("a channel has no plan: --dry-run does not apply")}
	}
	if m := body.Mail; m != nil && m.Security == "" {
		m.Security = apiv1.MailStartTls
		if m.Port == 465 {
			m.Security = apiv1.MailTls
		}
	}
	api, err := c.conn.open()
	if err != nil {
		return err
	}
	resp, err := api.SetChannelWithResponse(cmd.Context(), args[0], body)
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	if resp.JSON200 == nil {
		return errAnswer
	}
	return c.out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s tells the alerts to %s\n", args[0], clean(resp.JSON200.Target))
	})
}

func deleteChannel(ctx context.Context, api *client.Client, name string, dryRun bool) (*apiv1.Plan, error) {
	resp, err := api.DeleteChannelWithResponse(ctx, name, &apiv1.DeleteChannelParams{DryRun: dryRun})
	if err != nil {
		return nil, client.Check(err, nil, nil)
	}
	return resp.JSON200, client.Check(nil, resp.HTTPResponse, resp.JSONDefault)
}

func listChannels(cmd *cobra.Command, c *client.Client, out *output) error {
	resp, err := c.ListChannelsWithResponse(cmd.Context())
	if err != nil {
		return client.Check(err, nil, nil)
	}
	if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
		return err
	}
	return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
		rows := [][]string{{"NAME", "TYPE", "TO", "ALERTS", "LAST SENT", "STATE"}}
		for _, one := range resp.JSON200.Items {
			state, kinds := "ready", "all"
			switch {
			case one.Paused:
				state = "paused"
			case one.Error != "":
				state = one.Error
			}
			if len(one.Kinds) > 0 {
				names := make([]string, 0, len(one.Kinds))
				for _, k := range one.Kinds {
					names = append(names, string(k))
				}
				kinds = strings.Join(names, ",")
			}
			rows = append(rows, []string{one.Name, string(one.Type), one.Target, kinds, moment(one.SentAt), state})
		}
		table(w, rows)
	})
}

func completeChannels(cmd *cobra.Command, conn *connection) ([]cobra.Completion, cobra.ShellCompDirective) {
	const directive = cobra.ShellCompDirectiveNoFileComp
	c, err := conn.open()
	if err != nil {
		return nil, directive
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), completionTimeout)
	defer cancel()
	resp, err := c.ListChannelsWithResponse(ctx)
	if err != nil || resp.JSON200 == nil {
		return nil, directive
	}
	var out []cobra.Completion
	for _, one := range resp.JSON200.Items {
		out = append(out, cobra.CompletionWithDesc(one.Name, string(one.Type)))
	}
	return out, directive
}

func newTestChannelCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "test-channel NAME",
		Short:   "Send a test message through a channel of notifications",
		Example: "  vfctl list channel\n  vfctl test-channel team",
		Args:    usageArgs(cobra.ExactArgs(1)),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return completeChannels(cmd, &conn)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := conn.open()
			if err != nil {
				return err
			}
			resp, err := c.TestChannelWithResponse(cmd.Context(), args[0])
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "a test message went through %s\n", args[0])
			return nil
		},
	}
	conn.addFlags(cmd)
	return cmd
}
