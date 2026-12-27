// Package envfile reads files of variables, such as .env.
//
// Programs do not agree on their grammar, and the parser of Docker Compose refuses a
// whole file for one line. This one takes each line for itself, and says which ones are
// not variables. web/src/app/envText.ts reads the same grammar.
package envfile

import (
	"fmt"
	"regexp"
	"strings"
)

// Entry is a variable of a file. Nothing is replaced in its value.
type Entry struct {
	Name  string
	Value string
	Line  int // from 1
}

// The problems that a line may have.
const (
	NoName    = "name"  // it does not look like NAME=value
	OpenQuote = "quote" // nothing closes its quote: the entry has the text as it is
)

// Problem is a line that is not right.
type Problem struct {
	Line int
	Kind string
}

func (p Problem) Error() string {
	if p.Kind == OpenQuote {
		return fmt.Sprintf("line %d: a quote is never closed", p.Line)
	}
	return fmt.Sprintf("line %d: write NAME=value", p.Line)
}

var (
	assignment = regexp.MustCompile(`^\s*(?:export\s+)?([^\s=#]+)\s*=(.*)$`)
	remark     = regexp.MustCompile(`\s#.*$`)
	closed     = regexp.MustCompile(`^\s*(?:#.*)?$`)
	escaped    = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\$`, `$`, `\n`, "\n", `\r`, "\r", `\t`, "\t")
)

// Parse reads a file. The same name may come back.
func Parse(text string) (entries []Entry, problems []Problem) {
	lines := strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	for i := 0; i < len(lines); i++ {
		if start := strings.TrimSpace(lines[i]); start == "" || start[0] == '#' {
			continue
		}
		found := assignment.FindStringSubmatch(lines[i])
		if found == nil {
			problems = append(problems, Problem{i + 1, NoName})
			continue
		}
		one := Entry{Name: found[1], Line: i + 1}
		value, last, state := quoted(lines, i, strings.TrimSpace(found[2]))
		if state == isQuoted {
			one.Value, i = value, last
		} else {
			one.Value = strings.TrimSpace(remark.ReplaceAllString(found[2], ""))
			if state == isOpen {
				problems = append(problems, Problem{i + 1, OpenQuote})
			}
		}
		entries = append(entries, one)
	}
	return entries, problems
}

type quoting int

const (
	isBare quoting = iota
	isQuoted
	isOpen
)

// quoted reads a value between quotes, which may end on another line.
func quoted(lines []string, first int, start string) (value string, last int, state quoting) {
	if start == "" || start[0] != '"' && start[0] != '\'' {
		return "", first, isBare
	}
	quote, rest := start[0], start[1:]
	var read []string
	for last = first; ; {
		if end := closing(rest, quote); end >= 0 {
			if !closed.MatchString(rest[end+1:]) {
				if last == first { // such as "My site" <me@example.org>
					return "", first, isBare
				}
				return "", first, isOpen // it closes the one of another value
			}
			value = strings.Join(append(read, rest[:end]), "\n")
			if quote == '"' {
				value = escaped.Replace(value)
			}
			return value, last, isQuoted
		}
		read = append(read, rest)
		if last++; last == len(lines) {
			return "", first, isOpen
		}
		rest = lines[last]
	}
}

func closing(text string, quote byte) int {
	for i := 0; i < len(text); i++ {
		switch {
		case text[i] == quote:
			return i
		case text[i] == '\\' && quote == '"':
			i++
		}
	}
	return -1
}
