package setup

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"
	"time"
)

func TestStale(t *testing.T) {
	started := time.Date(2026, 12, 28, 11, 0, 0, 400_000_000, time.UTC)
	const shown = "MainPID=42\nExecMainStartTimestamp=Mon 2026-12-28 11:00:00.400000 UTC\n"
	for name, tt := range map[string]struct {
		shown  string
		failed error
		chosen time.Time // when the address of the interface was
		groups string    // of the node
		want   bool
	}{
		"nothing changed":            {shown: shown, chosen: started.Add(-time.Hour), groups: "root:x:0:\ndocker:x:990:virtualfleet\n"},
		"no address was chosen":      {shown: shown, groups: "docker:x:990:virtualfleet\n"},
		"chosen just before":         {shown: shown, chosen: started.Add(-300 * time.Millisecond), groups: "docker:x:990:\n"},
		"chosen just after":          {shown: shown, chosen: started.Add(300 * time.Millisecond), groups: "docker:x:990:\n", want: true},
		"the address changed":        {shown: shown, chosen: started.Add(time.Hour), groups: "docker:x:990:\n", want: true},
		"libvirt came since":         {shown: shown, chosen: started.Add(-time.Hour), groups: "docker:x:990:\nlibvirt:x:991:\n", want: true},
		"it does not run":            {shown: "MainPID=0\nExecMainStartTimestamp=\n", groups: "docker:x:990:\n", want: true},
		"systemd does not answer":    {shown: shown, failed: errors.New("no bus"), groups: "docker:x:990:\n", want: true},
		"an older systemd says else": {shown: "MainPID=42\nExecMainStartTimestamp=Mon 2026-12-28 12:00:00 CET\n", groups: "docker:x:990:\n", want: true},
	} {
		t.Run(name, func(t *testing.T) {
			files := fstest.MapFS{
				"etc/group":      {Data: []byte(tt.groups)},
				"proc/42/status": {Data: []byte("Name:\tvfctl\nGroups:\t990 999 \n")},
			}
			if !tt.chosen.IsZero() {
				files[Environment] = &fstest.MapFile{Data: []byte("VF_LISTEN=0.0.0.0:7443\n"), ModTime: tt.chosen}
			}
			got := Stale(t.Context(), files, func(context.Context, string, ...string) (string, error) { return tt.shown, tt.failed })
			if got != tt.want {
				t.Errorf("stale = %v", got)
			}
		})
	}
}
