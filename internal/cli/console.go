package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
)

const (
	leaveKey   = 0x1d // Ctrl + ], as in telnet and virsh
	typeBuffer = 4 << 10

	// The close codes of a console, from api/openapi.yaml.
	consoleFailed    websocket.StatusCode = 4000
	consoleLoggedOut websocket.StatusCode = 4001
	consoleIdle      websocket.StatusCode = 4002
	consoleTaken     websocket.StatusCode = 4003
)

func newConsoleCommand() *cobra.Command {
	var conn connection
	var shell, user string
	cmd := &cobra.Command{
		Use:   "console [vm|ctr] NAME",
		Short: "Open the serial console of a VM, or a shell in a container",
		Long: "Open the serial console of a VM, or a shell in a container. Ctrl + ] leaves it.\n\n" +
			"The serial console of a VM asks for an account and its password. Press Enter if it shows nothing.",
		Example: "  vfctl console web\n  vfctl console web --user root --shell bash",
		Args:    usageArgs(cobra.RangeArgs(1, 2)),
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := parseTarget(args)
			if err != nil {
				return err
			}
			in, ok := cmd.InOrStdin().(*os.File)
			if !ok || !term.IsTerminal(int(in.Fd())) { //nolint:gosec // a descriptor is small
				return usageError{errors.New("a console needs a terminal")}
			}
			c, err := conn.open()
			if err != nil {
				return err
			}
			params := apiv1.OpenConsoleParams{Type: target.kind, Shell: shell, User: user}
			if params.Columns, params.Rows, err = term.GetSize(int(in.Fd())); err != nil { //nolint:gosec // see above
				return fmt.Errorf("read the size of the terminal: %w", err)
			}
			link, err := c.Console(cmd.Context(), target.name, params)
			if err != nil {
				return err
			}
			return useConsole(cmd, link, in, target.name)
		},
		ValidArgsFunction: completeNames(&conn, "managed"),
	}
	conn.addFlags(cmd)
	cmd.Flags().StringVar(&shell, "shell", "", "program to run in a container (default bash, or sh)")
	cmd.Flags().StringVar(&user, "user", "", "account to use in a container (default the one of its image)")
	return cmd
}

// useConsole links the terminal and the console until one of them ends.
func useConsole(cmd *cobra.Command, link *websocket.Conn, in *os.File, name string) error {
	defer func() { _ = link.CloseNow() }()
	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()
	fd := int(in.Fd()) //nolint:gosec // a descriptor is small
	before, err := term.MakeRaw(fd)
	if err != nil {
		return fmt.Errorf("prepare the terminal: %w", err)
	}
	defer func() { _ = term.Restore(fd, before) }()
	tell := func(text string) { _, _ = fmt.Fprintf(cmd.ErrOrStderr(), "\r\n%s\r\n", text) }
	tell(fmt.Sprintf("Connected to %s. Ctrl + ] leaves.", name))

	resized := make(chan os.Signal, 1)
	signal.Notify(resized, syscall.SIGWINCH)
	defer signal.Stop(resized)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-resized:
			}
			if columns, rows, err := term.GetSize(fd); err == nil {
				data, _ := json.Marshal(map[string]any{"type": "resize", "columns": columns, "rows": rows}) // cannot fail
				_ = link.Write(ctx, websocket.MessageText, data)
			}
		}
	}()

	left := make(chan struct{})
	go func() { // it may stay blocked on the terminal: the process is about to end
		if typeKeys(ctx, link, in) {
			close(left)
			_ = link.Close(websocket.StatusNormalClosure, "")
		}
	}()
	for {
		kind, data, err := link.Read(ctx)
		if err != nil {
			select {
			case <-left:
				tell("Left " + name + ".")
				return nil
			default:
				return explainEnd(err)
			}
		}
		if kind == websocket.MessageBinary {
			if _, err := cmd.OutOrStdout().Write(data); err != nil {
				return err
			}
			continue
		}
		var message struct {
			Type    string `json:"type"`
			Seconds int    `json:"seconds"`
		}
		if json.Unmarshal(data, &message) == nil && message.Type == "idle" {
			tell(fmt.Sprintf("Nobody is using this console: it closes in %s. Press a key to keep it.", time.Duration(message.Seconds)*time.Second))
		}
	}
}

// typeKeys sends what is typed. It returns true when the user wants to leave.
func typeKeys(ctx context.Context, link *websocket.Conn, in io.Reader) bool {
	keys := make([]byte, typeBuffer)
	for {
		n, err := in.Read(keys)
		typed, _, leave := bytes.Cut(keys[:n], []byte{leaveKey})
		if len(typed) > 0 && link.Write(ctx, websocket.MessageBinary, typed) != nil {
			return false
		}
		if leave || err != nil {
			return true
		}
	}
}

// explainEnd turns the end of a console into an error, or nil when it is normal.
func explainEnd(err error) error {
	var closed websocket.CloseError
	if !errors.As(err, &closed) {
		return fmt.Errorf("the console was cut: %w", err)
	}
	switch closed.Code {
	case websocket.StatusNormalClosure:
		return nil
	case consoleFailed:
		code, message, _ := strings.Cut(closed.Reason, ": ")
		return &client.Error{Code: apiv1.ErrorCode(code), Message: message}
	case consoleIdle:
		return errors.New("the console was closed: nobody used it for too long")
	case consoleTaken:
		return errors.New("the console was closed: it was opened elsewhere")
	case consoleLoggedOut:
		return errors.New("the console was closed: the session ended")
	case websocket.StatusGoingAway:
		return errors.New("the console was closed: the server stops")
	default:
		return fmt.Errorf("the console was cut: %w", closed)
	}
}
