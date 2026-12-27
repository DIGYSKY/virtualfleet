package docker

import (
	"bufio"
	"strings"
	"testing"
)

func TestReadAnnounce(t *testing.T) {
	for _, tt := range []struct {
		in, pid, output, rest string
		ok                    bool
	}{
		{"\x1b]virtualfleet;42\a/ # ", "42", "", "/ # ", true},
		{"unable to find user bob: no matching entries in passwd file\r\n", "", "unable to find user bob: no matching entries in passwd file", "", false},
		{"no", "", "no", "", false},
		{"\x1b]virtualfleet;missing\a", "missing", "", "", true},
		{"", "", "", "", false},
		{"\x1b]virtualfleet;4", "", "", "", false},
		{"\x1b]virtualfleet;$(reboot)\a", "", "", "", false}, // it goes back to a shell
	} {
		r := bufio.NewReader(strings.NewReader(tt.in))
		pid, output, err := readAnnounce(r)
		rest, _ := r.Peek(r.Buffered())
		if pid != tt.pid || output != tt.output || (err == nil) != tt.ok || string(rest) != tt.rest {
			t.Errorf("%q: %q %q %q %v", tt.in, pid, output, rest, err)
		}
	}
}
