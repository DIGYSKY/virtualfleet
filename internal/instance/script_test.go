package instance

import (
	"strings"
	"testing"
)

func TestInlineCommand(t *testing.T) {
	for script, want := range map[string]string{
		"echo a":                          "/bin/sh|-c|",
		"#!/bin/bash -eu\necho":           "/bin/bash|-eu|-c|",
		"#!/usr/bin/env python3\nprint()": "python3|-c|",
		"#!/usr/bin/env -S perl -w\n1":    "perl|-w|-e|",
		"#!/usr/bin/python3.13\r\n1":      "/usr/bin/python3.13|-c|",
	} {
		got, err := InlineCommand(script)
		if err != nil || strings.Join(got, "|") != want+script {
			t.Errorf("%q: %q %v", script, got, err)
		}
	}
	for _, script := range []string{"#!\necho", "#!/usr/bin/awk -f\n1"} {
		if _, err := InlineCommand(script); CodeOf(err) != CodeInvalid {
			t.Errorf("%q: %v", script, err)
		}
	}
}
