package sharing

import (
	"strings"
	"sync"
)

const (
	journalLines = 100
	journalLine  = 1000 // characters
)

// Journal remembers the last lines that the server logged, for a report. It never writes
// them anywhere.
type Journal struct {
	mu    sync.Mutex
	lines []string
}

// Write takes what a logger writes: one line each time.
func (j *Journal) Write(p []byte) (int, error) {
	line := strings.TrimSpace(string(p))
	if len(line) > journalLine {
		line = strings.ToValidUTF8(line[:journalLine], "") + "…"
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.lines) == journalLines {
		j.lines = append(j.lines[:0], j.lines[1:]...)
	}
	j.lines = append(j.lines, line)
	return len(p), nil
}

// Lines returns them, the oldest first.
func (j *Journal) Lines() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]string(nil), j.lines...)
}
