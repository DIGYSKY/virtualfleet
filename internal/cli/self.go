package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"
	"rsc.io/qr"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const secretsHelp = "The passwords and the codes are asked in the terminal. Without a terminal, they are read from the input, one by line, in\n" +
	"the same order."

func newPasswordCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:     "passwd [ACCOUNT]",
		Short:   "Change your own password",
		Long:    "Change your own password. The other sessions of your account are closed. If you forgot it, an administrator can invite you\nagain: \"vfctl invite ACCOUNT\".\n\n" + secretsHelp,
		Example: "  vfctl passwd dora",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ask := newQuestions(cmd)
			me, err := logIn(cmd.Context(), &conn, ask, args)
			if err != nil {
				return err
			}
			defer me.logOut()
			next, err := ask.secret("New password: ")
			if err != nil {
				return err
			}
			again, err := ask.secret("New password, again: ")
			if err != nil {
				return err
			}
			if next != again {
				return usageError{errors.New("the two passwords differ: nothing has changed")}
			}
			resp, err := me.api.ChangePasswordWithResponse(cmd.Context(), apiv1.PasswordChange{Current: me.password, New: next})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "The password of %s is changed\n", me.account)
			return nil
		},
		ValidArgsFunction: completeAccount(&conn),
	}
	conn.addFlags(cmd)
	return cmd
}

func newTotpCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "totp",
		Short: "Turn your own double authentication on or off",
		Long: "Turn your own double authentication on or off. Once it is on, a login also asks for a code from an authenticator app,\n" +
			"such as Aegis, 2FAS or Google Authenticator.",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newTotpOnCommand(), newTotpOffCommand())
	return cmd
}

func newTotpOnCommand() *cobra.Command {
	var conn connection
	var out output
	cmd := &cobra.Command{
		Use:     "on [ACCOUNT]",
		Short:   "Turn your own double authentication on",
		Long:    "Turn your own double authentication on. Nothing changes until a code of the app confirms its new key.\n\n" + secretsHelp,
		Example: "  vfctl totp on dora",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			ask := newQuestions(cmd)
			me, err := logIn(cmd.Context(), &conn, ask, args)
			if err != nil {
				return err
			}
			defer me.logOut()
			key, err := me.api.PrepareTotpWithResponse(cmd.Context(), apiv1.PasswordProof{Password: me.password})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, key.HTTPResponse, key.JSONDefault); err != nil {
				return err
			}
			if key.JSON200 == nil {
				return errors.New("the server gave an unexpected answer")
			}
			errs, how := cmd.ErrOrStderr(), "Type"
			if ask.terminal != nil {
				if err := drawCode(errs, key.JSON200.Uri); err != nil {
					return err
				}
				how = "Scan this code with your authenticator app, or type"
			}
			_, _ = fmt.Fprintf(errs, "%s this key in the app: %s\n", how, key.JSON200.Key)
			code, err := ask.line("Code of the app: ")
			if err != nil {
				return err
			}
			resp, err := me.api.EnableTotpWithResponse(cmd.Context(), apiv1.TotpCode{Code: code})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(errs, "The double authentication of %s is on. Keep these recovery codes away from your phone: each one replaces a code of\n"+
				"the app once, and they are not shown again.\n", me.account)
			return out.print(cmd.OutOrStdout(), resp.JSON200, func(w io.Writer) {
				for _, code := range resp.JSON200.Codes {
					_, _ = fmt.Fprintln(w, code)
				}
			})
		},
		ValidArgsFunction: completeAccount(&conn),
	}
	conn.addFlags(cmd)
	out.addFlag(cmd)
	return cmd
}

func newTotpOffCommand() *cobra.Command {
	var conn connection
	cmd := &cobra.Command{
		Use:   "off [ACCOUNT]",
		Short: "Turn your own double authentication off",
		Long: "Turn your own double authentication off: the password is enough again. This login still needs a code, or a recovery code.\n" +
			"Without any, an administrator can invite you again: \"vfctl invite ACCOUNT\".\n\n" + secretsHelp,
		Example: "  vfctl totp off dora",
		Args:    usageArgs(cobra.MaximumNArgs(1)),
		RunE: func(cmd *cobra.Command, args []string) error {
			me, err := logIn(cmd.Context(), &conn, newQuestions(cmd), args)
			if err != nil {
				return err
			}
			defer me.logOut()
			resp, err := me.api.DisableTotpWithResponse(cmd.Context(), apiv1.PasswordProof{Password: me.password})
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, resp.HTTPResponse, resp.JSONDefault); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "The double authentication of %s is off\n", me.account)
			return nil
		},
		ValidArgsFunction: completeAccount(&conn),
	}
	conn.addFlags(cmd)
	return cmd
}

func completeAccount(conn *connection) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completeAccounts(cmd, conn)
	}
}

// person is someone logged in with their own account, for one command.
type person struct {
	api      *client.Client
	account  string
	password string
	logOut   func()
}

func logIn(ctx context.Context, conn *connection, ask *questions, args []string) (*person, error) {
	api, err := conn.open()
	if err != nil {
		return nil, err
	}
	me := &person{}
	if len(args) > 0 {
		me.account = args[0]
	} else if me.account, err = ask.line("Account: "); err != nil {
		return nil, err
	}
	if me.password, err = ask.secret("Password of " + me.account + ": "); err != nil {
		return nil, err
	}
	who := apiv1.SessionOpen{Account: me.account, Password: me.password}
	me.api, me.logOut, err = api.LogIn(ctx, who)
	var refusal *client.Error
	if errors.As(err, &refusal) && refusal.Code == apiv1.CodeRequired {
		if who.Code, err = ask.line("Code of the authenticator app, or a recovery code: "); err != nil {
			return nil, err
		}
		me.api, me.logOut, err = api.LogIn(ctx, who)
	}
	return me, err
}

// questions asks for what must not be among the arguments.
type questions struct {
	ctx      context.Context //nolint:containedctx // it lives as long as the command
	terminal *os.File        // nil without one
	in       *bufio.Reader
	out      io.Writer
}

func newQuestions(cmd *cobra.Command) *questions {
	q := &questions{ctx: cmd.Context(), in: bufio.NewReader(cmd.InOrStdin()), out: cmd.ErrOrStderr()}
	if file, ok := cmd.InOrStdin().(*os.File); ok && term.IsTerminal(int(file.Fd())) { //nolint:gosec // a descriptor is small
		q.terminal = file
	}
	return q
}

func (q *questions) line(question string) (string, error) {
	text, err := q.ask(question, func() (string, error) {
		text, err := q.in.ReadString('\n')
		if text != "" {
			err = nil // the last line may have no end
		}
		return text, err
	})
	return strings.TrimSpace(text), err
}

// secret does not show what is typed.
func (q *questions) secret(question string) (string, error) {
	if q.terminal == nil {
		text, err := q.ask(question, func() (string, error) {
			text, err := q.in.ReadString('\n')
			if text != "" {
				err = nil
			}
			return text, err
		})
		return strings.TrimRight(text, "\r\n"), err
	}
	fd := int(q.terminal.Fd()) //nolint:gosec // a descriptor is small
	before, err := term.GetState(fd)
	if err != nil {
		return "", fmt.Errorf("prepare the terminal: %w", err)
	}
	defer func() { _ = term.Restore(fd, before) }() // Ctrl + C comes in the middle
	defer func() { _, _ = fmt.Fprintln(q.out) }()
	return q.ask(question, func() (string, error) {
		text, err := term.ReadPassword(fd)
		return string(text), err
	})
}

func (q *questions) ask(question string, read func() (string, error)) (string, error) {
	_, _ = fmt.Fprint(q.out, question)
	type answer struct {
		text string
		err  error
	}
	given := make(chan answer, 1)
	go func() {
		text, err := read()
		given <- answer{text, err}
	}()
	select {
	case <-q.ctx.Done():
		return "", q.ctx.Err()
	case a := <-given:
		if a.err != nil || strings.TrimSpace(a.text) == "" {
			return "", usageError{errors.New("an answer is required: nothing has changed")}
		}
		return a.text, nil
	}
}

const quiet = 2 // the white modules that a reader needs around a code

// drawCode shows an address as a QR code, two rows of modules by line. It is
// black on white whatever the colours of the terminal: some apps read no other.
func drawCode(w io.Writer, address string) error {
	code, err := qr.Encode(address, qr.L)
	if err != nil {
		return fmt.Errorf("draw the key: %w", err)
	}
	var b strings.Builder
	for y := -quiet; y < code.Size+quiet; y += 2 {
		b.WriteString("\x1b[30;107m")
		for x := -quiet; x < code.Size+quiet; x++ {
			switch top, bottom := code.Black(x, y), code.Black(x, y+1); {
			case top && bottom:
				b.WriteRune('█')
			case top:
				b.WriteRune('▀')
			case bottom:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	_, err = io.WriteString(w, b.String())
	return err
}
