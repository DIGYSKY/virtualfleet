package nodebridge

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/DIGYSKY/virtualfleet/internal/roothelper"
)

// Plan is everything that a trial needs, so that another process can end it.
type Plan struct {
	Action  Action `json:"action"`
	Manager string `json:"manager"`
	Card    string `json:"card"`
	Bridge  string `json:"bridge"`
	MAC     string `json:"mac"`
	// Before is what the card, or the bridge, had.
	Before Standing `json:"before"`
	// Trial is the files of the trial, all of them in directories that the node forgets
	// when it starts. Kept is those that replace them for good.
	Trial []File `json:"trial,omitempty"`
	Kept  []File `json:"kept,omitempty"`
	// Profiles are those of NetworkManager: the one of the card, the bridge, its port.
	Profiles []string `json:"profiles,omitempty"`
	// Sources are the files that set the card before.
	Sources []string `json:"sources,omitempty"`
	// Commands add ours. Only the program that prepared them runs them.
	Commands [][]string `json:"-"`
}

// ends returns the interface that holds the address before the trial, and during it.
func (p Plan) ends() (before, after string) {
	if p.Action == Remove {
		return p.Bridge, p.Card
	}
	return p.Card, p.Bridge
}

// File is a file to write, or to delete when it has no text.
type File struct {
	Path string      `json:"path"`
	Text string      `json:"text,omitempty"`
	Mode fs.FileMode `json:"mode,omitempty"`
	// Group may read it, when it is not the one of root.
	Group int `json:"group,omitempty"`
	// Before is what it held, when it is not ours.
	Before string `json:"before,omitempty"`
}

// Record is what the helper remembers of a bridge, to remove it one day.
type Record struct {
	Bridge
	MAC      string   `json:"mac"`
	Kept     []File   `json:"kept,omitempty"`
	Profiles []string `json:"profiles,omitempty"`
	// Sources are the files that set the card before.
	Sources []string `json:"sources,omitempty"`
}

// manager is one of the programs that set the network of a node.
type manager interface {
	name() string
	// manages says whether it sets this interface now.
	manages(ctx context.Context, n Node, link string) bool
	// create and remove prepare a trial. They change nothing.
	create(ctx context.Context, n Node, p *Plan) error
	remove(ctx context.Context, n Node, r Record, p *Plan) error
	// apply starts the trial, and undo puts back what was there. undo also ends a trial
	// that stopped half way.
	apply(ctx context.Context, n Node, p Plan) error
	undo(ctx context.Context, n Node, p Plan) error
	// keep makes it last. The network does not change.
	keep(ctx context.Context, n Node, p Plan) error
}

func managers() []manager { return []manager{networkManager{}, networkd{}, ifupdown{}} }

func managerNamed(name string) (manager, error) {
	for _, m := range managers() {
		if m.name() == name {
			return m, nil
		}
	}
	return nil, fmt.Errorf("unknown manager %q", name)
}

// write puts files in place.
func (n Node) write(files []File) error {
	for _, f := range files {
		at := n.path(f.Path)
		if f.Text == "" {
			if err := roothelper.Erase(at); err != nil {
				return err
			}
			continue
		}
		mode := f.Mode
		if mode == 0 {
			mode = 0o644
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil { //nolint:gosec // the programs of the network read it
			return err
		}
		if err := roothelper.Save(at, []byte(f.Text), mode, f.Group); err != nil {
			return err
		}
	}
	return nil
}

func gone(files []File) []File {
	out := make([]File, len(files))
	for i, f := range files {
		out[i] = File{Path: f.Path}
	}
	return out
}

// moved gives the same files in another directory.
func moved(files []File, dir string) []File {
	out := make([]File, len(files))
	for i, f := range files {
		out[i] = f
		out[i].Path = path.Join(dir, path.Base(f.Path))
	}
	return out
}

// deleteBridge deletes a bridge that may be gone.
func (n Node) deleteBridge(ctx context.Context, name string) error {
	if !n.exists("sys/class/net", name) {
		return nil
	}
	if _, err := n.Run(ctx, "ip", "link", "delete", "dev", name, "type", "bridge"); err != nil && n.exists("sys/class/net", name) {
		return err
	}
	return nil
}
