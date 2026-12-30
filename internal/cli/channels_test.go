package cli

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChannelsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	var received atomic.Int32
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/s3cret" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		received.Add(1)
	}))
	defer hook.Close()
	file := func(name, content string) string {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	url := file("url", hook.URL+"/s3cret")
	out := h.ok("add channel team type=webhook url-file=" + url + " alerts=backup,deployment language=fr")
	if strings.Contains(out, "s3cret") || !strings.Contains(out, "team tells the alerts to 127.0.0.1") || received.Load() != 1 {
		t.Errorf("add channel = %s, %d messages", out, received.Load())
	}
	if out := h.ok("list channel"); !strings.Contains(out, "backup,deployment") || strings.Contains(out, "s3cret") || !strings.Contains(out, "ready") {
		t.Errorf("list channel = %s", out)
	}
	h.ok("add channel team type=webhook ended=no paused=yes") // the address stays
	if out := h.ok("list channel"); !strings.Contains(out, "paused") || !strings.Contains(out, " all ") || received.Load() != 1 {
		t.Errorf("list channel = %s, %d messages", out, received.Load())
	}
	if out := h.ok("test-channel team"); !strings.Contains(out, "went through team") || received.Load() != 2 {
		t.Errorf("test-channel = %s", out)
	}
	if code, _, stderr := h.run("", "add channel other type=webhook url-file="+file("bad", hook.URL+"/n0where")); code == ExitOK || !strings.Contains(stderr, "nothing is kept") || strings.Contains(stderr, "n0where") {
		t.Errorf("a webhook that does not exist: exit %d %s", code, stderr)
	}
	for args, words := range map[string]string{
		"add channel x":                                    "type= is missing",
		"add channel x type=pigeon":                        "use webhook, discord, slack, telegram, ntfy or email",
		"add channel x type=webhook chat=42":               "goes with type=telegram",
		"add channel x type=email":                         "go with type=email",
		"add channel x type=webhook to=a@b.c":              "go with type=email",
		"add channel x type=email server=smtp.example.org": "with its port",
		"add channel x type=webhook ended=maybe":           "yes or no",
	} {
		if code, _, stderr := h.run("", args); code != ExitUsage || !strings.Contains(stderr, words) {
			t.Errorf("%s: exit %d %s", args, code, stderr)
		}
	}
	h.ok("delete channel team --yes")
	if code, _, _ := h.run("", "test-channel team"); code == ExitOK {
		t.Error("the channel is still there")
	}
}

func TestHeartbeatFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	var received atomic.Int32
	monitor := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { received.Add(1) }))
	defer monitor.Close()
	address := filepath.Join(t.TempDir(), "heartbeat")
	if err := os.WriteFile(address, []byte(monitor.URL+"/ping/s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out := h.ok("settings"); !strings.Contains(out, "heartbeat ") || !strings.Contains(out, " off") {
		t.Errorf("by default = %s", out)
	}
	out := h.ok("settings heartbeat-file=" + address + " heartbeat-every=2m")
	if received.Load() != 1 || !strings.Contains(out, "127.0.0.1") || !strings.Contains(out, ", sent ") || !strings.Contains(out, "2m") || strings.Contains(out, "s3cret") {
		t.Errorf("settings = %s, %d calls", out, received.Load())
	}
	if out := h.ok("audit"); strings.Contains(out, "s3cret") {
		t.Errorf("audit = %s", out)
	}
	if code, _, stderr := h.run("", "settings heartbeat=on"); code != ExitUsage || !strings.Contains(stderr, "heartbeat-file=") {
		t.Errorf("heartbeat=on: exit %d %s", code, stderr)
	}
	if out := h.ok("settings heartbeat=off"); strings.Contains(out, "127.0.0.1") {
		t.Errorf("off = %s", out)
	}
}
