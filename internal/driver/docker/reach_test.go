package docker

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Who may not reach the node gets no terminal in a container that does, whatever
// option of Docker gives this access. No program starts in it.
func TestConfinedConsole(t *testing.T) {
	const paths = `"MaskedPaths":["/proc/kcore"],"ReadonlyPaths":["/proc/sys"]`
	volume := func(name string) string {
		return `"HostConfig":{` + paths + `},"Mounts":[{"Type":"volume","Name":"` + name + `","Source":"/var/lib/docker/volumes/x"}]`
	}
	host := func(option string) string { return `"HostConfig":{` + paths + `,` + option + `}` }
	others := map[string]string{
		"plain":   host(`"NetworkMode":"bridge"`),
		"nethost": host(`"NetworkMode":"host"`),
		"socket":  `"HostConfig":{` + paths + `},"Mounts":[{"Type":"bind","Source":"/run/docker.sock"}]`,
		"loop":    host(`"NetworkMode":"container:loop"`),
	}
	volumes := map[string]string{
		"data":   `{"Name":"data"}`,
		"nfs":    `{"Name":"nfs","Options":{"type":"nfs","device":":/share"}}`,
		"pool":   `{"Name":"pool","Options":{"o":"bind","device":"/srv/pool/a"},"Labels":{"virtualfleet.managed":"true","virtualfleet.id":"v"}}`,
		"folder": `{"Name":"folder","Options":{"o":"bind","device":"/"}}`,
	}
	for name, tt := range map[string]struct {
		container string
		reaches   bool
	}{
		"plain":             {others["plain"], false},
		"usual capability":  {host(`"CapAdd":["CAP_CHOWN"]`), false},
		"no new privileges": {host(`"SecurityOpt":["no-new-privileges"]`), false},
		"volume":            {volume("data"), false},
		"volume of a share": {volume("nfs"), false},
		"volume of a pool":  {volume("pool"), false},
		"shared network":    {host(`"NetworkMode":"container:socket"`), false},
		"shared processes":  {host(`"PidMode":"container:plain"`), false},

		"privileged":                   {host(`"Privileged":true`), true},
		"socket":                       {others["socket"], true},
		"capability":                   {host(`"CapAdd":["CAP_SYS_ADMIN"]`), true},
		"every capability":             {host(`"CapAdd":["ALL"]`), true},
		"device":                       {host(`"Devices":[{"PathOnHost":"/dev/sda"}]`), true},
		"rule of devices":              {host(`"DeviceCgroupRules":["b *:* rwm"]`), true},
		"gpu":                          {host(`"DeviceRequests":[{"Driver":"nvidia"}]`), true},
		"network":                      {others["nethost"], true},
		"processes":                    {host(`"PidMode":"host"`), true},
		"memory":                       {host(`"IpcMode":"host"`), true},
		"no apparmor":                  {host(`"SecurityOpt":["apparmor=unconfined"]`), true},
		"open paths":                   {`"HostConfig":{"MaskedPaths":[],"ReadonlyPaths":[]}`, true},
		"volume of a folder":           {volume("folder"), true},
		"unknown volume":               {volume("gone"), true},
		"network of the node, by one":  {host(`"NetworkMode":"container:nethost"`), true},
		"processes that have a socket": {host(`"PidMode":"container:socket"`), true},
		"processes of nobody":          {host(`"PidMode":"container:gone"`), true},
		"endless":                      {host(`"NetworkMode":"container:loop"`), true},
		"nothing known":                {`"Name":"web"`, true},
	} {
		t.Run(name, func(t *testing.T) {
			started := false
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Api-Version", "1.52")
				w.Header().Set("Content-Type", "application/json")
				last := path.Base(r.URL.Path)
				id := path.Base(path.Dir(r.URL.Path))
				body, known := "{}", true
				switch {
				case strings.HasSuffix(r.URL.Path, "/containers/json"):
					body = `[{"Id":"c1","Names":["/web"],"State":"running",` + mine + `}]`
				case last == "exec":
					started, known = true, false
				case strings.Contains(r.URL.Path, "/volumes/"):
					body, known = volumes[last], volumes[last] != ""
				case strings.Contains(r.URL.Path, "/containers/"):
					found := others[id]
					if id == "c1" {
						found = tt.container
					}
					body, known = `{"Id":"`+id+`",`+found+`}`, found != ""
				}
				if !known {
					w.WriteHeader(http.StatusNotFound)
					body = `{"message":"no such thing"}`
				}
				_, _ = fmt.Fprint(w, body)
			}))
			t.Cleanup(srv.Close)
			d, err := New("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = d.Close() })

			_, err = d.Console(t.Context(), web, instance.ConsoleOptions{Mode: instance.Shell, Confined: true})
			if refused := instance.CodeOf(err) == instance.CodeForbidden; refused != tt.reaches || started == refused {
				t.Errorf("confined: %v, started %v", err, started)
			}
			if out, err := d.Describe(t.Context(), "c1"); err != nil || out.ReachesNode != tt.reaches {
				t.Errorf("described as %v, %v", out.ReachesNode, err)
			}
			started = false
			if _, err = d.Console(t.Context(), web, instance.ConsoleOptions{Mode: instance.Shell}); !started {
				t.Errorf("an administrator gets %v", err)
			}
		})
	}
}
