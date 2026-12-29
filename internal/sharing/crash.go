package sharing

import (
	"regexp"
	"strings"
)

// The kinds of problems. The site knows them all: add one there first.
const (
	KindInternal = "internal" // a request that failed for a reason that nobody expected
	KindOther    = "other"
)

// kinds are what Go says of a crash, without the values that may follow.
var kinds = []struct{ text, kind string }{
	{"nil pointer dereference", "nil-pointer"},
	{"index out of range", "out-of-range"},
	{"slice bounds out of range", "out-of-range"},
	{"assignment to entry in nil map", "nil-map"},
	{"concurrent map", "concurrent-map"},
	{"all goroutines are asleep", "deadlock"},
	{"interface conversion", "conversion"},
	{"integer divide by zero", "division"},
	{"send on closed channel", "closed-channel"},
	{"close of closed channel", "closed-channel"},
	{"stack overflow", "stack-overflow"},
	{"out of memory", "out-of-memory"},
}

// KindOf classes the first line of a crash. What it says beyond that never leaves.
func KindOf(message string) string {
	for _, k := range kinds {
		if strings.Contains(message, k.text) {
			return k.kind
		}
	}
	return KindOther
}

const mostPlaces = 10

// place is a function of VirtualFleet in a stack, then its line. The name of the function
// tells whose code it is: the folder depends on where the program was built.
var place = regexp.MustCompile(`(?m)^(?:created by )?(?:github\.com/DIGYSKY/virtualfleet/|main\.).*\n\t(?:.*/)?((?:internal|cmd)/[a-z0-9_/]+\.go:\d{1,6})(?: \+0x[0-9a-f]+)?$`)

// Places finds in a stack where the code of VirtualFleet was, and nothing else.
func Places(stack string) []string {
	out := []string{}
	for _, found := range place.FindAllStringSubmatch(stack, mostPlaces) {
		out = append(out, found[1])
	}
	return out
}

// ReadCrash understands what Go wrote when the server crashed. It is false when it was
// stopped by a signal, or when there is nothing.
func ReadCrash(text string) (kind string, where []string, crashed bool) {
	start := strings.Index(text, "panic: ")
	if fatal := strings.Index(text, "fatal error: "); start < 0 || fatal >= 0 && fatal < start {
		start = fatal
	}
	if start < 0 {
		return "", nil, false
	}
	head, stacks, _ := strings.Cut(text[start:], "\n\ngoroutine ")
	// The other goroutines were only there.
	first, _, _ := strings.Cut(stacks, "\n\n")
	return KindOf(head), Places(first), true
}
