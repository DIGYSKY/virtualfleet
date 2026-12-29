package cli

import (
	"strings"
	"testing"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
)

func TestVersionCheck(t *testing.T) {
	h := newHost(t)
	if out := h.ok("version --check"); !strings.Contains(out, "test") || !strings.Contains(out, "built by hand") {
		t.Errorf("version --check: %s", out)
	}
	h.ok("settings update-check=off")
	if out := h.ok("version --check -o json"); !strings.Contains(out, `"automatic": false`) {
		t.Errorf("json: %s", out)
	}
	for _, c := range []struct {
		is   apiv1.Updates
		want string
		not  string
	}{
		{apiv1.Updates{Version: "v1.0.0", Published: true, Latest: "1.0.1", Available: true, Repository: true}, updateCommand, installCommand},
		{apiv1.Updates{Version: "v1.0.0", Published: true, Latest: "1.0.1", Available: true}, installCommand, updateCommand},
		{apiv1.Updates{Version: "v1.0.1", Published: true, Latest: "1.0.1"}, "up to date", "available"},
		{apiv1.Updates{Version: "v1.0.1", Published: true, Latest: "1.0.1", Error: "no route"}, "no route", "up to date"},
	} {
		var out strings.Builder
		describeUpdates(&out, c.is)
		if !strings.Contains(out.String(), c.want) || strings.Contains(out.String(), c.not) {
			t.Errorf("%+v gives %s", c.is, out.String())
		}
	}
}
