package recipe

import (
	"slices"
	"strings"
	"testing"
)

func TestInputs(t *testing.T) {
	got, err := Inputs("#!/bin/sh\n# Sets a site up.\n\n# vf-input DOMAIN: The domain\n#vf-input URL=http://a:80/x: Where: it is\n# vf-input NOTE=\n" +
		"# vf-secret TOKEN: Opens it\n# vf-secret OTHER=\n# vf-input LAST\necho\n# vf-input LATE: too late\n")
	want := []Input{
		{Name: "DOMAIN", About: "The domain"},
		{Name: "URL", Default: "http://a:80/x", Optional: true, About: "Where: it is"},
		{Name: "NOTE", Optional: true},
		{Name: "TOKEN", Secret: true, About: "Opens it"},
		{Name: "OTHER", Secret: true, Optional: true},
		{Name: "LAST"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("inputs = %+v %v", got, err)
	}
	for text, reason := range map[string]string{
		"# vf-input 1A: x":                  "cannot be the name",
		"# vf-input":                        "cannot be the name",
		"# vf-input VF_VM: x":               "of VirtualFleet",
		"# vf-secret A=b":                   "would not be one",
		"# vf-input A: x\n# vf-secret A: x": "twice",
	} {
		if _, err := Inputs(text); err == nil || !strings.Contains(err.Error(), reason) {
			t.Errorf("%q: %v", text, err)
		}
	}
}
