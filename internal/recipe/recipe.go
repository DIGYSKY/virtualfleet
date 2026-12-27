// Package recipe reads the scripts that set a VM up for an app, and what they ask
// for in their first lines:
//
//	# vf: image=debian-13 vcpu=2 mem=2G disk=20G port=8080 data=20G
package recipe

import (
	"bufio"
	"cmp"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/units"
)

const (
	// Usual is the name of the script that VirtualFleet looks for.
	Usual = "deploy-vm.sh"

	marker    = "vf:"
	words     = "image, vcpu, mem, disk, port and data"
	maxFound  = 30
	maxDepth  = 3
	maxSeen   = 20000
	maxHeader = 64 << 10 // bytes
)

var imagePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:@/-]*$`)

// Recipe is what a script asks for. What is empty is up to VirtualFleet.
type Recipe struct {
	Image  string `json:"image,omitempty"`
	VCPU   int    `json:"vcpu,omitempty"`
	Memory int64  `json:"memory,omitempty"`
	Disk   int64  `json:"disk,omitempty"`
	Port   uint16 `json:"port,omitempty"`
	Data   int64  `json:"data,omitempty"` // the size of the disk that every version shares
}

// Script is one that a repository offers.
type Script struct {
	File    string `json:"file"`
	Recipe  Recipe `json:"recipe"`
	Problem string `json:"problem,omitempty"` // why it cannot be used as it is
}

// Parse reads the comments at the top of a script.
func Parse(script io.Reader) (Recipe, error) {
	var out Recipe
	seen := map[string]bool{}
	lines := bufio.NewScanner(io.LimitReader(script, maxHeader))
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" {
			continue
		}
		comment, ok := strings.CutPrefix(line, "#")
		if !ok {
			break
		}
		asked, ok := strings.CutPrefix(strings.TrimSpace(comment), marker)
		if !ok {
			continue
		}
		for word := range strings.FieldsSeq(asked) {
			key, value, _ := strings.Cut(word, "=")
			if seen[key] {
				return out, instance.Errorf(instance.CodeInvalid, "the script asks for %s twice", key)
			}
			seen[key] = true
			if err := out.set(key, value); err != nil {
				return out, err
			}
		}
	}
	if err := lines.Err(); err != nil && !errors.Is(err, bufio.ErrTooLong) {
		return out, err
	}
	return out, nil
}

func (r *Recipe) set(key, value string) (err error) {
	switch key {
	case "image":
		if !imagePattern.MatchString(value) {
			err = errors.New("no such image")
		}
		r.Image = value
	case "vcpu":
		if r.VCPU, err = strconv.Atoi(value); r.VCPU < 1 {
			err = errors.New("too few")
		}
	case "mem":
		r.Memory, err = size(value)
	case "disk":
		r.Disk, err = size(value)
	case "data":
		r.Data, err = size(value)
	case "port":
		var port uint64
		if port, err = strconv.ParseUint(value, 10, 16); port == 0 {
			err = errors.New("no such port")
		}
		r.Port = uint16(port) //nolint:gosec // it has 16 bits
	default:
		return instance.Errorf(instance.CodeInvalid, "the script asks for %q, which VirtualFleet does not know: it reads %s", key, words)
	}
	if err != nil {
		return instance.Errorf(instance.CodeInvalid, "the script asks for %s=%s, which VirtualFleet cannot read", key, value)
	}
	return nil
}

func size(value string) (int64, error) {
	n, err := units.ParseSize(value)
	if err == nil && n <= 0 {
		err = errors.New("no size")
	}
	return n, err
}

// Read opens a script of a repository.
func Read(root *os.Root, file string) (Recipe, error) {
	f, err := root.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Recipe{}, instance.Errorf(instance.CodeInvalid, "the repository has no %s", file)
	}
	if err != nil {
		return Recipe{}, err
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil {
		return Recipe{}, err
	} else if !info.Mode().IsRegular() {
		return Recipe{}, instance.Errorf(instance.CodeInvalid, "%s is not a script", file)
	}
	return Parse(f)
}

// Find lists the scripts of a repository that have the usual name, or one such as
// deploy-vm.test.sh. The most likely one comes first.
func Find(root *os.Root) ([]Script, error) {
	var out []Script
	seen := 0
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if seen++; seen > maxSeen || len(out) == maxFound {
			return fs.SkipAll
		}
		base := path.Base(name)
		if d.IsDir() {
			if name != "." && (strings.HasPrefix(base, ".") || base == "node_modules" || strings.Count(name, "/") >= maxDepth) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasPrefix(base, "deploy-vm") || !strings.HasSuffix(base, ".sh") {
			return nil
		}
		script := Script{File: name}
		if script.Recipe, err = Read(root, name); err != nil {
			script.Problem = err.Error()
		}
		out = append(out, script)
		return nil
	})
	slices.SortStableFunc(out, func(a, b Script) int {
		return cmp.Or(
			cmp.Compare(strings.Count(a.File, "/"), strings.Count(b.File, "/")),
			cmp.Compare(len(path.Base(a.File)), len(path.Base(b.File))), cmp.Compare(a.File, b.File),
		)
	})
	return out, err
}
