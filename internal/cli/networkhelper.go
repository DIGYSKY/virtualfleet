package cli

import (
	"errors"
	"fmt"
	"net"
	"os"
	osuser "os/user"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/DIGYSKY/virtualfleet/internal/nodebridge"
	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
	"github.com/DIGYSKY/virtualfleet/internal/server"
)

// newNetworkHelperCommand is for systemd, which starts it as root when the server needs
// it (ADR-0059).
func newNetworkHelperCommand() *cobra.Command {
	var recoverOnly, boot bool
	cmd := &cobra.Command{
		Use:    "network-helper",
		Short:  "Change the network of the node, for the server",
		Hidden: true,
		Args:   usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			logger, err := newLogger(cmd.ErrOrStderr(), "info", "text")
			if err != nil {
				return err
			}
			helper := nodebridge.NewHelper(logger)
			if boot {
				return helper.Boot(cmd.Context())
			}
			if recoverOnly {
				return helper.Recover(cmd.Context())
			}
			socket, allowed, err := givenSocket(nodebridge.Socket)
			if err != nil {
				return err
			}
			return helper.Serve(cmd.Context(), socket, allowed)
		},
	}
	cmd.Flags().BoolVar(&recoverOnly, "recover", false, "only undo a change that was interrupted")
	cmd.Flags().BoolVar(&boot, "boot", false, "only repair the files of the network, before it starts")
	return cmd
}

// givenSocket returns the one that systemd opened, for the server alone.
func givenSocket(name string) (*net.UnixListener, roothelper.Allowed, error) {
	const first = 3
	if os.Getenv("LISTEN_FDS") != "1" || os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) {
		return nil, nil, errors.New("only systemd starts this command")
	}
	file := os.NewFile(first, name)
	defer func() { _ = file.Close() }()
	l, err := net.FileListener(file)
	if err != nil {
		return nil, nil, fmt.Errorf("open the socket of systemd: %w", err)
	}
	socket, ok := l.(*net.UnixListener)
	if !ok {
		return nil, nil, errors.New("systemd gave another kind of socket")
	}
	account, err := osuser.Lookup(serviceAccount)
	if err != nil {
		return nil, nil, err
	}
	return socket, func(conn *net.UnixConn) bool {
		id, ok := server.PeerID(conn)
		return ok && (id == 0 || strconv.FormatUint(uint64(id), 10) == account.Uid)
	}, nil
}
