package docker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"

	"github.com/DIGYSKY/virtualfleet/internal/driver"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// What VirtualFleet writes, it must read back: an adopted container would otherwise
// change with the first setting that someone touches.
func TestSpecOfBlueprint(t *testing.T) {
	for name, spec := range map[string]instance.Spec{
		"nothing": {Image: "nginx", Restart: "no"},
		"program": {
			Image: "nginx:1.29", Command: []string{"a", "b c"}, Entrypoint: []string{"/run.sh"}, User: "1000:1000", Directory: "/srv", Hostname: "box",
			Restart: "always", Init: true, ReadOnly: true, Env: map[string]string{"A": "1", "B": "x=y", "C": ""}, SharedMemory: 1 << 30,
			Health:  &instance.HealthCheck{Command: "curl -f http://localhost || exit 1", Interval: 10, Retries: 4},
			LogSize: 5 << 20, LogFiles: 2, StopTimeout: 0,
		},
		"limits":          {Image: "x", Restart: "on-failure", VCPU: 1.5, Memory: 1 << 30, Swap: new(int64(1 << 20)), CPUSet: "0,2-3", Pids: 50},
		"no health check": {Image: "x", Restart: "unless-stopped", Health: &instance.HealthCheck{Command: "none"}},
		"rights": {
			Image: "x", Restart: "no", Capabilities: []string{"NET_ADMIN", "ALL"}, Devices: []string{"/dev/net/tun", "/dev/ttyUSB0:/dev/tty0"}, GPU: "dri",
			NoNewPrivileges: new(true), Privileged: true,
		},
		"nvidia": {Image: "x", Restart: "no", GPU: "nvidia"},
		"files": {Image: "x", Restart: "no", Mounts: []instance.Mount{
			{Source: "data", Target: "/data"}, {Source: "/srv/media", Target: "/media", ReadOnly: true},
		}},
		"network": {
			Image: "x", Restart: "no", Network: "lan", IP: "10.0.0.5", DNS: []string{"1.1.1.1", "fd00::1"},
			Ports: []instance.Port{
				{Container: 53, Host: 53, HostIP: "10.0.0.1", Protocol: "udp"}, {Container: 80, Protocol: "tcp"}, {Container: 443, Host: 8443, Protocol: "tcp"},
			},
		},
	} {
		b := newBlueprint()
		if err := b.apply(instance.Spec{}, spec, surroundings{rotates: true}, everything); err != nil {
			t.Fatal(err)
		}
		got, _ := json.Marshal(b.spec())
		want, _ := json.Marshal(spec)
		if string(got) != string(want) {
			t.Errorf("%s:\n got %s\nwant %s", name, got, want)
		}
	}
	shared := newBlueprint()
	if err := shared.apply(instance.Spec{}, instance.Spec{Image: "x", ShareNetwork: "vpn"}, surroundings{holder: "abc"}, everything); err != nil {
		t.Fatal(err)
	}
	if got := shared.spec(); got.ShareNetwork != "abc" || got.Network != "" {
		t.Errorf("shared = %+v", got)
	}
}

func TestReadContainer(t *testing.T) {
	b := newBlueprint()
	b.host.Binds = []string{"/srv/a:/a:ro,z", "conf:/conf"}
	b.host.LogConfig = container.LogConfig{Type: "json-file", Config: map[string]string{"max-size": "20m"}}
	b.config.Healthcheck = &container.HealthConfig{Test: []string{"CMD", "test", "-f", "/it's here"}}
	b.host.Memory, b.host.MemorySwap, b.host.ShmSize = 1<<20, -1, defaultSharedMemory
	got := b.spec()
	if len(got.Mounts) != 2 || got.Mounts[0] != (instance.Mount{Source: "/srv/a", Target: "/a", ReadOnly: true}) {
		t.Errorf("mounts = %+v", got.Mounts)
	}
	if got.LogSize != 20<<20 || got.LogFiles != 1 || got.Swap != nil || got.SharedMemory != 0 {
		t.Errorf("spec = %+v", got)
	}
	if got.Health == nil || got.Health.Command != `test -f '/it'\''s here'` {
		t.Errorf("health = %+v", got.Health)
	}
}

func TestPauses(t *testing.T) {
	running := func(h *container.HealthConfig) container.InspectResponse {
		c := container.InspectResponse{Config: &container.Config{Healthcheck: h}, State: &container.State{Running: true}}
		if h != nil {
			c.State.Health = &container.Health{Status: container.Healthy}
		}
		return c
	}
	for want, c := range map[time.Duration]container.InspectResponse{
		0:                {State: &container.State{}},
		usualPause:       running(nil),
		40 * time.Second: running(&container.HealthConfig{}),
		15 * time.Second: running(&container.HealthConfig{StartPeriod: time.Minute}),
	} {
		if got := stopPause(c); got != want {
			t.Errorf("pause = %s, want %s", got, want)
		}
	}
	if got := patience(running(&container.HealthConfig{StartPeriod: 5 * time.Minute, Interval: time.Minute})); got != 5*time.Minute+10*time.Second {
		t.Errorf("patience = %s", got)
	}
}

// An adoption is the only write to a container without a marker. It must stay
// away from what another VirtualFleet, or another instance, manages.
func TestAdoptionRespectsOtherMarkers(t *testing.T) {
	d, f := fake(t, `[]`)
	f.inspected = `{"Id":"c1","Name":"/web","Config":{"Labels":{"virtualfleet.managed":"true","virtualfleet.id":"id2"}},"State":{"Running":true}}`
	a := driver.Adoption{Origin: instance.Origin{EngineID: "c1", Name: "web", Running: true}}
	for name, act := range map[string]func(context.Context, instance.Managed, driver.Adoption) error{"adopt": d.Adopt, "release": d.Release} {
		if err := act(t.Context(), web, a); instance.CodeOf(err) != instance.CodeReadOnly {
			t.Errorf("%s: %v", name, err)
		}
		if err := act(t.Context(), instance.Managed{}, a); instance.CodeOf(err) != instance.CodeReadOnly {
			t.Errorf("%s by nobody: %v", name, err)
		}
	}
	if len(f.writes) != 0 {
		t.Errorf("writes reached docker: %v", f.writes)
	}
}

func TestLastCheck(t *testing.T) {
	said := func(output string) *container.State {
		return &container.State{Health: &container.Health{Log: []*container.HealthcheckResult{{Output: "first"}, {ExitCode: 7, Output: output}}}}
	}
	for want, state := range map[string]*container.State{
		"":                            {},
		": no answer from the server": said("no answer\n  from the server\n"),
		": it ends with the code 7":   said("\n"),
		": " + strings.Repeat("é", shownCheck) + "…": said(strings.Repeat("é", 4096)),
	} {
		if got := lastCheck(state); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
