package server

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ticks is how many parts the kernel makes of a second, for the processes.
const ticks = 100

// sessionStart tells when whoever runs a process logged in, such as by SSH. sudo and tmux
// make other sessions of the terminal, hence the number that the kernel gives to a login,
// which everything that it starts keeps: the oldest process that has it tells when. Without
// a login, it is the first of the ancestors of the process, but the init of the node.
func sessionStart(proc string, pid int) time.Time {
	login := loginOf(proc, pid)
	if login == "" {
		began, ok := uint64(0), false
		for range 100 { // an ancestor may end meanwhile, and its number serve again
			if pid <= 1 {
				break
			}
			parent, start, found := process(proc, pid)
			if !found {
				return time.Time{}
			}
			pid, began, ok = parent, start, true
		}
		return since(proc, began, ok)
	}
	entries, err := os.ReadDir(proc)
	if err != nil {
		return time.Time{}
	}
	oldest, ok := uint64(math.MaxUint64), false
	for _, e := range entries {
		other, err := strconv.Atoi(e.Name())
		if err != nil || loginOf(proc, other) != login {
			continue
		}
		if _, start, found := process(proc, other); found {
			oldest, ok = min(oldest, start), true
		}
	}
	return since(proc, oldest, ok)
}

// loginOf gives the number of a login, or nothing for what no login started.
func loginOf(proc string, pid int) string {
	data, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "sessionid")) //nolint:gosec // of a process
	text := strings.TrimSpace(string(data))
	if err != nil || text == strconv.FormatUint(math.MaxUint32, 10) {
		return ""
	}
	return text
}

// process gives the parent of a process, and when it started since the node did.
func process(proc string, pid int) (parent int, start uint64, ok bool) {
	data, err := os.ReadFile(filepath.Join(proc, strconv.Itoa(pid), "stat")) //nolint:gosec // of a process
	if err != nil {
		return 0, 0, false
	}
	// The name, which may hold anything, is between parentheses.
	text := string(data)
	fields := strings.Fields(text[strings.LastIndex(text, ")")+1:]) // from the third one
	if len(fields) < 20 {
		return 0, 0, false
	}
	parent, err = strconv.Atoi(fields[1])
	if err != nil {
		return 0, 0, false
	}
	start, err = strconv.ParseUint(fields[19], 10, 64)
	return parent, start, err == nil
}

// since turns a moment counted from the start of the node into a date.
func since(proc string, began uint64, ok bool) time.Time {
	text, err := os.ReadFile(filepath.Join(proc, "uptime")) //nolint:gosec // idem
	if err != nil || !ok {
		return time.Time{}
	}
	up, _, _ := strings.Cut(string(text), " ")
	seconds, err := strconv.ParseFloat(up, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Now().Add(-time.Duration((seconds - float64(began)/ticks) * float64(time.Second)))
}
