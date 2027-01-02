package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/client"
	"github.com/DIGYSKY/virtualfleet/internal/mcp"
)

func newMCPCommand() *cobra.Command {
	var conn connection
	var file string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Let an AI agent use VirtualFleet, through the Model Context Protocol",
		Long: "Let an AI agent use VirtualFleet, through the Model Context Protocol, on the standard input and output. A program such\n" +
			"as Claude Code starts this command, here or through SSH.\n\n" +
			"It takes the token of an agent, which \"vfctl add token NAME agent=yes\" makes: in a file that only you can read, in the\n" +
			"variable " + tokenVariable + ", or in the configuration that reaches a remote server.\n\n" +
			"An agent that may run any command as root on the node does not need this one, nor its limits. Give its SSH key this\n" +
			"command only, in authorized_keys: command=\"vfctl mcp --token-file FILE\",restrict ssh-ed25519 ...",
		Example: "  vfctl mcp --token-file /etc/virtualfleet/claude.token\n" +
			"  claude mcp add virtualfleet -- ssh my-server sudo vfctl mcp --token-file /etc/virtualfleet/claude.token",
		Args: usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if file != "" {
				token, err := readToken(file)
				if err != nil {
					return err
				}
				conn.token = token
			}
			api, err := conn.open()
			if err != nil {
				return err
			}
			who, err := api.GetSessionWithResponse(cmd.Context())
			if err != nil {
				return client.Check(err, nil, nil)
			}
			if err := client.Check(nil, who.HTTPResponse, who.JSONDefault); err != nil {
				return err
			}
			if who.JSON200.Actor.Kind != apiv1.ActorAgent {
				return fmt.Errorf("this is for the token of an AI agent, and the server takes you for %s: make one with \"vfctl add token NAME agent=yes\", then give it with --token-file", describeActor(who.JSON200.Actor))
			}
			// The standard output belongs to the protocol.
			log := slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: slog.LevelWarn}))
			return mcp.New(api.Raw, log).Run(cmd.Context(), &sdk.IOTransport{Reader: io.NopCloser(cmd.InOrStdin()), Writer: open{cmd.OutOrStdout()}})
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
	conn.addFlags(cmd)
	cmd.Flags().StringVar(&file, "token-file", "", "the file that holds the token of the agent")
	return cmd
}

// open never closes what it writes to.
type open struct{ io.Writer }

func (open) Close() error { return nil }

// readToken reads a file that only its owner can read.
func readToken(path string) (string, error) {
	info, err := os.Stat(path) //nolint:gosec // the user names their own file
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%s does not exist", path)
	}
	if err != nil {
		return "", err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s holds a token and others can read it: run chmod 600 on it", path)
	}
	data, err := os.ReadFile(path) //nolint:gosec // as above
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", fmt.Errorf("%s holds no token", path)
	}
	return token, nil
}
