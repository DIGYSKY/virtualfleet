package cli

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/job/jobtest"
)

func TestScriptsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	var broken atomic.Bool
	broken.Store(true)
	h.vms.OnScript(func(_ string, s jobtest.Script) (string, int) {
		if s.Env["DOMAIN"] != "" && broken.Load() {
			return "no network\n", 7
		}
		return "for " + s.Env["DOMAIN"] + " with " + s.Env["TOKEN"] + "\n", 0
	})
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	token := write("token", "hunter2\n")
	if out := h.ok("add script docker file=" + write("docker.sh", "echo")); out != "new VMs can now run docker, with script=docker\n" {
		t.Errorf("add = %s", out)
	}
	h.ok("add script site about=Site file=" + write("site.sh", "# vf-input DOMAIN: The domain\n# vf-input PORT=80\n# vf-secret TOKEN: Opens it\necho"))
	if out := h.ok("list script"); !strings.Contains(out, "DOMAIN,PORT,TOKEN") || !strings.Contains(out, "Site") {
		t.Errorf("list = %s", out)
	}
	if out := h.ok("status script site"); !strings.Contains(out, "DOMAIN (required): The domain") || !strings.Contains(out, "PORT (optional, 80 by default)") ||
		!strings.Contains(out, "TOKEN (required, secret)") || !strings.HasSuffix(out, "echo\n") {
		t.Errorf("status = %s", out)
	}
	create := "add vm web image=debian-13 script=docker script=site value.DOMAIN=a.fr value-file.TOKEN=" + token
	if out := h.ok(create + " --dry-run"); !strings.Contains(out, "run the script site in it, as root") {
		t.Errorf("plan = %s", out)
	}
	h.ok(create)
	if code, out, stderr := h.run("", "script-log web"); code != ExitError || !strings.Contains(out, "no network") || !strings.Contains(stderr, "the script site failed") {
		t.Errorf("log: exit %d %s %s", code, out, stderr)
	}
	if out := h.ok("status web"); !strings.Contains(out, "docker") || !strings.Contains(out, "failed") {
		t.Errorf("status = %s", out)
	}
	broken.Store(false)
	if out := h.ok("retry-scripts web"); !strings.Contains(out, "for a.fr with") || strings.Contains(out, "hunter2") || strings.Contains(out, "docker") {
		t.Errorf("retry = %s", out)
	}
	if out := h.ok("script-log web docker"); !strings.Contains(out, "--- docker") || strings.Contains(out, "site") {
		t.Errorf("one log = %s", out)
	}
	for line, want := range map[string]string{
		"add script x":                                       "file=",
		"add script x file=/none/here":                       "none",
		"add vm b image=debian-13 value.A=1 value.A=2":       "given twice",
		"add vm b image=debian-13 value.A=1":                 "there is none",
		"add vm b image=debian-13 script=site value.TOKEN=x": "a value for DOMAIN",
		"add ctr b image=nginx script=docker":                "script",
		"set vm web script=docker":                           "script",
		"script-log web other":                               "without the script other",
		"status script none":                                 "none",
		"retry-scripts web":                                  "no script has failed",
	} {
		if code, _, stderr := h.run("", line); code == ExitOK || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	if out := h.ok("delete script site --yes"); out != "site deleted\n" {
		t.Errorf("delete = %s", out)
	}
}
