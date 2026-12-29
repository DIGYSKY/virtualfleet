package instance

import (
	"path"
	"slices"
	"strings"
)

// ScriptCommand says how to run a script that is in a file.
func ScriptCommand(script, file string) []string {
	if strings.HasPrefix(script, "#!") {
		return []string{file}
	}
	return []string{"/bin/sh", file}
}

// inline is the option that gives its program to an interpreter.
var inline = map[string]string{
	"sh": "-c", "bash": "-c", "dash": "-c", "ash": "-c", "zsh": "-c", "ksh": "-c", "python": "-c", "perl": "-e", "ruby": "-e", "node": "-e",
}

// InlineCommand says how to run a script without any file: a container may have no
// place to write one.
func InlineCommand(script string) ([]string, error) {
	first, _, _ := strings.Cut(script, "\n")
	line, ok := strings.CutPrefix(first, "#!")
	if !ok {
		return []string{"/bin/sh", "-c", script}, nil
	}
	command := strings.Fields(line)
	if len(command) > 1 && path.Base(command[0]) == "env" {
		command = slices.DeleteFunc(command[1:], func(word string) bool { return word == "-S" })
	}
	if len(command) == 0 {
		return nil, Errorf(CodeInvalid, "the first line of the script names no program")
	}
	name := strings.TrimRight(path.Base(command[0]), "0123456789.") // python3.13
	option, ok := inline[name]
	if !ok {
		return nil, Errorf(CodeInvalid, "a script that runs in a container may be for sh, bash, python, perl, ruby or node, and not for %s", command[0])
	}
	return append(command, option, script), nil
}
