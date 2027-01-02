package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSessionStart(t *testing.T) {
	proc := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		path := filepath.Join(proc, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const nobody = "4294967295"
	add := func(pid, parent, start int, login string) {
		put(fmt.Sprintf("%d/stat", pid), fmt.Sprintf("%d (a) b) S %d 1 1 0 -1 4 0 0 0 0 0 0 0 0 20 0 1 0 %d 0 0", pid, parent, start*ticks))
		put(fmt.Sprintf("%d/sessionid", pid), login)
	}
	put("uptime", "1000.00 5000.00\n")
	put("self/stat", "")
	add(1, 0, 0, nobody)
	add(10, 1, 5, nobody) // what listens for SSH
	add(20, 10, 100, "3") // an old login
	add(21, 20, 101, "3")
	add(30, 1, 900, "3") // tmux, that the old login has just started
	add(31, 30, 950, "3")
	add(40, 10, 960, "4") // a new one
	add(41, 40, 970, "4") // sudo
	add(50, 10, 980, nobody)
	for pid, want := range map[int]int{21: 100, 31: 100, 41: 960, 50: 5} {
		got := time.Since(sessionStart(proc, pid))
		if wait := time.Duration(1000-want) * time.Second; got < wait-time.Second || got > wait+5*time.Second {
			t.Errorf("%d started %s ago, want %s", pid, got, wait)
		}
	}
	if at := sessionStart(proc, 99); !at.IsZero() {
		t.Errorf("a process that ended: %s", at)
	}
	put("60/stat", strconv.Itoa(60))
	if at := sessionStart(proc, 60); !at.IsZero() {
		t.Errorf("a file that says nothing: %s", at)
	}
}
