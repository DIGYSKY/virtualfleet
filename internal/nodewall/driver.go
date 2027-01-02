package nodewall

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

const commandPatience = time.Minute

// driver writes the files of a firewall, and loads them. Everything that it applies is in
// files: to go back is to put them back, and to load again.
type driver interface {
	name() string
	pack() string
	can() Capabilities
	// supports says why it cannot have a rule.
	supports(r Rule) error
	installed(n Node) bool
	// files are those that it may change, from the root of the node.
	files() []string
	// read says what the files hold. A rule that is off is not there.
	read(n Node) (Config, error)
	// write puts a configuration in the files. An empty one turns the firewall off.
	write(ctx context.Context, n Node, c Config) error
	// load makes the node do what the files say.
	load(ctx context.Context, n Node) error
}

func drivers() []driver { return []driver{ufw{}, nftables{}} }

func driverNamed(name string) (driver, error) {
	for _, d := range drivers() {
		if d.name() == name {
			return d, nil
		}
	}
	return nil, fmt.Errorf("unknown firewall %q: use ufw or nftables", name)
}

func supports(can Capabilities, name string, r Rule) error {
	if r.Protocol != "" && !slices.Contains(can.Protocols, r.Protocol) {
		return fmt.Errorf("%s has no protocol %q: use %s", name, r.Protocol, strings.Join(can.Protocols, ", "))
	}
	if r.Log == LogAll && !can.LogAll {
		return fmt.Errorf("%s only logs the connections that begin", name)
	}
	return nil
}

// Node is the machine whose firewall it is.
type Node struct {
	Root  string
	State string // StateDir
	Run   func(ctx context.Context, input, name string, args ...string) (string, error)
}

func (n Node) path(parts ...string) string {
	return filepath.Join(append([]string{n.Root}, parts...)...)
}

func (n Node) has(program string) bool {
	return slices.ContainsFunc([]string{"usr/sbin", "usr/bin", "sbin", "bin"}, func(dir string) bool {
		info, err := os.Stat(n.path(dir, program))
		return err == nil && !info.IsDir()
	})
}

func (n Node) text(path string) (string, error) {
	data, err := os.ReadFile(n.path(path))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

// File is one that a change may replace, as it was.
type File struct {
	Path    string      `json:"path"`
	Text    string      `json:"text"`
	Mode    fs.FileMode `json:"mode"`
	Group   int         `json:"group,omitempty"`
	Missing bool        `json:"missing,omitempty"`
}

func (n Node) keep(paths []string) ([]File, error) {
	out := make([]File, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(n.path(path))
		if errors.Is(err, fs.ErrNotExist) {
			out = append(out, File{Path: path, Missing: true})
			continue
		}
		if err != nil {
			return nil, err
		}
		text, err := n.text(path)
		if err != nil {
			return nil, err
		}
		out = append(out, File{Path: path, Text: text, Mode: info.Mode().Perm(), Group: roothelper.GroupOf(n.path(path))})
	}
	return out, nil
}

func (n Node) putBack(files []File) error {
	var failures []error
	for _, f := range files {
		if f.Missing {
			failures = append(failures, roothelper.Erase(n.path(f.Path)))
			continue
		}
		failures = append(failures, roothelper.Save(n.path(f.Path), []byte(f.Text), f.Mode, f.Group))
	}
	return errors.Join(failures...)
}

// replace changes the text of a file, and nothing else of it.
func (n Node) replace(path, text string, mode fs.FileMode) error {
	group := 0
	if info, err := os.Stat(n.path(path)); err == nil {
		mode, group = info.Mode().Perm(), roothelper.GroupOf(n.path(path))
	}
	return roothelper.Save(n.path(path), []byte(text), mode, group)
}

func run(ctx context.Context, input, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandPatience)
	defer cancel()
	path := ""
	for _, dir := range []string{"/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			path = filepath.Join(dir, name)
			break
		}
	}
	if path == "" {
		return "", fmt.Errorf("%s: %w", name, exec.ErrNotFound)
	}
	cmd := exec.CommandContext(ctx, path, args...) //nolint:gosec // our own words
	cmd.Env = []string{"LC_ALL=C.UTF-8", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	cmd.WaitDelay = time.Second
	cmd.Stdin = strings.NewReader(input)
	var out, failure bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &failure
	if err := cmd.Run(); err != nil {
		text := cmp.Or(strings.TrimSpace(failure.String()), strings.TrimSpace(out.String()), err.Error())
		first, _, _ := strings.Cut(text, "\n")
		return out.String(), fmt.Errorf("%s: %s", name, first)
	}
	return out.String(), nil
}
