// Package dockerfile reads what a Dockerfile says of the program that it makes, and
// the variables that the repository gives as an example.
package dockerfile

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

const (
	// Usual is the name of the Dockerfile that a build looks for.
	Usual = "Dockerfile"

	maxSize = 1 << 20 // bytes, of a file
	maxKept = 100     // things of a kind
)

// ErrTooLarge says that a file is not what its name tells.
var ErrTooLarge = errors.New("it is larger than 1 MiB")

// variablePattern is the one of the arguments of a build (internal/core/projects.go).
var variablePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,99}$`)

// given are the arguments that every build has.
var given = regexp.MustCompile(`^(?i:(http|https|ftp|no|all)_proxy|(target|build)(platform|os|osversion|arch|variant|stage)|buildkit_.*|source_date_epoch)$`)

// File is what a Dockerfile says.
type File struct {
	Name    string `json:"name"`
	Problem string `json:"problem,omitempty"` // why it cannot be read
	// Args are the arguments of the build, in the order of the file.
	Args []Arg `json:"args,omitempty"`
	// Stages are the images that it makes. A build stops at the last one, unless it
	// is told otherwise.
	Stages []Stage `json:"stages,omitempty"`
	// Example is the file that gives Variables, the ones that the program expects.
	Example   string     `json:"example,omitempty"`
	Variables []Variable `json:"variables,omitempty"`
}

// Arg is an argument of a build.
type Arg struct {
	Name     string `json:"name"`
	Default  string `json:"default,omitempty"`
	Optional bool   `json:"optional,omitempty"` // it has a default, which may be empty
}

// Stage is an image that a Dockerfile makes, with what it has from its base.
type Stage struct {
	Name    string   `json:"name,omitempty"`
	Ports   []uint16 `json:"ports,omitempty"` // in TCP
	Volumes []string `json:"volumes,omitempty"`
	Env     []string `json:"env,omitempty"` // the names of the variables that it sets
}

// Stage gives the one that a build stops at.
func (f File) Stage(target string) (Stage, bool) {
	if len(f.Stages) == 0 {
		return Stage{}, false
	}
	if target == "" {
		return f.Stages[len(f.Stages)-1], true
	}
	i := slices.IndexFunc(f.Stages, func(s Stage) bool { return strings.EqualFold(s.Name, target) })
	if i < 0 {
		return Stage{}, false
	}
	return f.Stages[i], true
}

// Read reads a Dockerfile of a repository, and the example of variables that is the
// closest to it. What is wrong with it is a Problem.
func Read(root *os.Root, name string) File {
	out := File{Name: name}
	text, err := readFile(root, name)
	if err == nil {
		out.Args, out.Stages, err = parse(text)
	}
	if err != nil {
		first, _, _ := strings.Cut(err.Error(), "\n")
		out.Problem = first
		return out
	}
	out.Example, out.Variables = readExample(root, path.Dir(name))
	for _, v := range out.Variables {
		if port, ok := portIn(v.Default); ok && v.Name == "PORT" {
			for i := range out.Stages {
				if len(out.Stages[i].Ports) == 0 {
					out.Stages[i].Ports = []uint16{port}
				}
			}
		}
	}
	return out
}

func readFile(root *os.Root, name string) (string, error) {
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return "", errors.Join(err, fmt.Errorf("%s is not a file", name))
	}
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err == nil && len(data) > maxSize {
		err = ErrTooLarge
	}
	return string(data), err
}

func parse(text string) ([]Arg, []Stage, error) {
	parsed, err := parser.Parse(strings.NewReader(text))
	if err != nil {
		return nil, nil, err
	}
	found, before, err := instructions.Parse(parsed.AST, nil)
	if err != nil {
		return nil, nil, err
	}
	lex := shell.NewLex(parsed.EscapeToken)
	var args []Arg
	keep := func(a instructions.KeyValuePairOptional, value string) {
		if given.MatchString(a.Key) || !variablePattern.MatchString(a.Key) {
			return
		}
		one := Arg{Name: a.Key, Default: value, Optional: a.Value != nil}
		switch i := slices.IndexFunc(args, func(o Arg) bool { return o.Name == a.Key }); {
		case i >= 0 && !args[i].Optional:
			args[i] = one
		case i < 0 && len(args) < maxKept:
			args = append(args, one)
		}
	}
	// scope is what the variables are worth, at some point of the file.
	type scope map[string]string
	expand := func(word string, in scope) string {
		pairs := make([]string, 0, len(in))
		for k, v := range in {
			pairs = append(pairs, k+"="+v)
		}
		out, _, err := lex.ProcessWord(word, shell.EnvsFromSlice(pairs))
		if err != nil {
			return ""
		}
		return out
	}
	global := scope{}
	for _, c := range before {
		for _, a := range c.Args {
			value := ""
			if a.Value != nil {
				value = expand(*a.Value, global)
				global[a.Key] = value
			}
			keep(a, value)
		}
	}
	stages, sets := []Stage{}, []scope{} // sets is what the images set, by stage
	for _, s := range found {
		one, set := Stage{Name: s.Name}, scope{}
		base := expand(s.BaseName, global)
		// The last one of this name wins, as in a build.
		for i, o := range slices.Backward(stages) {
			if o.Name != "" && strings.EqualFold(o.Name, base) {
				one.Ports, one.Volumes, one.Env = slices.Clone(o.Ports), slices.Clone(o.Volumes), slices.Clone(o.Env)
				for k, v := range sets[i] {
					set[k] = v
				}
				break
			}
		}
		here := scope{}
		for k, v := range set {
			here[k] = v
		}
		for _, c := range s.Commands {
			switch c := c.(type) {
			case *instructions.ArgCommand:
				for _, a := range c.Args {
					value, known := global[a.Key]
					if a.Value != nil {
						value, known = expand(*a.Value, here), true
					}
					if _, fixed := set[a.Key]; known && !fixed { // ENV wins over ARG
						here[a.Key] = value
					}
					keep(a, value)
				}
			case *instructions.EnvCommand:
				next := scope{}
				for _, e := range c.Env { // each one sees what was there before the line
					next[e.Key] = expand(e.Value, here)
					if !slices.Contains(one.Env, e.Key) && len(one.Env) < maxKept {
						one.Env = append(one.Env, e.Key)
					}
				}
				for k, v := range next {
					set[k], here[k] = v, v
				}
			case *instructions.ExposeCommand:
				for _, p := range c.Ports {
					for _, word := range strings.Fields(expand(p, here)) {
						if port, ok := portIn(word); ok && !slices.Contains(one.Ports, port) && len(one.Ports) < maxKept {
							one.Ports = append(one.Ports, port)
						}
					}
				}
			case *instructions.VolumeCommand:
				for _, v := range c.Volumes {
					v = expand(v, here)
					if v = path.Clean(v); path.IsAbs(v) && v != "/" && !slices.Contains(one.Volumes, v) && len(one.Volumes) < maxKept {
						one.Volumes = append(one.Volumes, v)
					}
				}
			}
		}
		stages, sets = append(stages, one), append(sets, set)
	}
	// Many programs read PORT, and their Dockerfile exposes nothing.
	for i := range stages {
		if port, ok := portIn(sets[i]["PORT"]); ok && len(stages[i].Ports) == 0 {
			stages[i].Ports = []uint16{port}
		}
	}
	return args, stages, nil
}

// portIn reads « 8080 » or « 8080/tcp ». A range says nothing of the one to publish.
func portIn(word string) (uint16, bool) {
	number, protocol, _ := strings.Cut(word, "/")
	port, err := strconv.ParseUint(number, 10, 16)
	return uint16(port), err == nil && port > 0 && (protocol == "" || strings.EqualFold(protocol, "tcp"))
}
