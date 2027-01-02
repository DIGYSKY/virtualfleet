package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/BurntSushi/toml"
	"github.com/spf13/cobra"

	"github.com/DIGYSKY/virtualfleet/internal/client"
)

// connection says how to reach the server (ADR-0010).
type connection struct {
	socket string
	config string
	token  string // of an agent, which then has its rights and no more
}

// tokenVariable holds a token to use instead of the rights that the socket gives.
const tokenVariable = "VIRTUALFLEET_TOKEN"

func (c *connection) addFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&c.socket, "socket", "", "Unix socket of the server (default "+defaultSocket+")")
	cmd.Flags().StringVar(&c.config, "config", "", "how to reach a remote server (default ~/.config/virtualfleet/config.toml)")
	cmd.MarkFlagsMutuallyExclusive("socket", "config")
}

// remote is the content of the configuration file.
type remote struct {
	Server      string `toml:"server"`
	Token       string `toml:"token"`
	Fingerprint string `toml:"fingerprint"`
}

// open prefers what was asked, then the local socket, then the configuration.
func (c *connection) open() (*client.Client, error) {
	token := cmp.Or(c.token, strings.TrimSpace(os.Getenv(tokenVariable)))
	if c.socket != "" {
		return client.Unix(c.socket, token)
	}
	refused := false
	if c.config == "" {
		_, err := os.Stat(defaultSocket)
		if err == nil {
			return client.Unix(defaultSocket, token)
		}
		refused = errors.Is(err, fs.ErrPermission)
	}
	path := c.config
	if path == "" {
		dir := os.Getenv("XDG_CONFIG_HOME")
		if dir == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			dir = filepath.Join(home, ".config")
		}
		path = filepath.Join(dir, "virtualfleet", "config.toml")
	}
	r, err := readRemote(path)
	if errors.Is(err, fs.ErrNotExist) && refused {
		return nil, errors.New("your account may not talk to the server of this node: use sudo, or join the group virtualfleet")
	}
	if errors.Is(err, fs.ErrNotExist) && c.config == "" {
		return nil, fmt.Errorf("no server found: %s does not exist (is \"vfctl serve\" running here?) and neither does %s", defaultSocket, path)
	}
	if err != nil {
		return nil, err
	}
	return client.HTTPS(r.Server, cmp.Or(token, r.Token), r.Fingerprint)
}

func readRemote(path string) (remote, error) {
	var r remote
	info, err := os.Stat(path) //nolint:gosec // the user names their own file
	if err != nil {
		return r, err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return r, fmt.Errorf("%s holds a token and others can read it: run chmod 600 on it", path)
	}
	meta, err := toml.DecodeFile(path, &r)
	if err != nil {
		return r, fmt.Errorf("read %s: %w", path, err)
	}
	if unknown := meta.Undecoded(); len(unknown) > 0 {
		return r, fmt.Errorf("read %s: unknown key %q", path, unknown[0])
	}
	if r.Server == "" || strings.TrimSpace(r.Token) == "" {
		return r, fmt.Errorf("%s must set server and token", path)
	}
	r.Token = strings.TrimSpace(r.Token)
	return r, nil
}

// explain adds what to do next to the errors that need it.
func explain(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return errors.New("interrupted")
	case !errors.Is(err, client.ErrUnreachable):
		return err
	case errors.Is(err, syscall.EACCES):
		return fmt.Errorf("%w\nYour account may not use this socket: ask the administrator, or use sudo", err)
	default:
		return fmt.Errorf("%w\nIs \"vfctl serve\" running?", err)
	}
}
