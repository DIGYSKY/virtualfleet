package core

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/job/jobtest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// library adds scripts, by name.
func (n *node) library(scripts map[string]string) {
	n.t.Helper()
	for name, body := range scripts {
		if _, err := n.PutScript(n.t.Context(), store.Script{Name: name, Body: body}); err != nil {
			n.t.Fatal(err)
		}
	}
}

func newVM(name string, values map[string]string, scripts ...string) CreateRequest {
	return CreateRequest{Name: name, Kind: instance.VM, Spec: instance.Spec{Image: "debian-13"}, Scripts: scripts, Values: values}
}

// runs tells what became of the scripts of a VM, once they have all ended.
func (n *node) runs(name string) string {
	n.t.Helper()
	var out []string
	n.eventually("the scripts end", func() bool {
		out = nil
		for _, r := range n.get(name).Scripts {
			if !r.Status.Done() {
				return false
			}
			out = append(out, r.Script+" "+string(r.Status))
		}
		return true
	})
	return strings.Join(out, ", ")
}

func (n *node) scriptLog(name string, number int) string {
	n.t.Helper()
	lines, err := n.ScriptLog(n.t.Context(), name, number, time.Time{}, true)
	if err != nil {
		n.t.Fatal(err)
	}
	var out []string
	for line, err := range lines {
		if err != nil {
			n.t.Fatal(err)
		}
		out = append(out, line.Text)
	}
	return strings.Join(out, "\n")
}

func TestLibrary(t *testing.T) {
	n := newNode(t)
	n.library(map[string]string{"docker": "#!/bin/sh\r\n# vf-input VERSION=29: The version\r\necho\r\n", "site": "echo"})
	n.library(map[string]string{"site": "# vf-secret TOKEN: Opens it\necho"})
	list, err := n.Scripts(t.Context())
	if err != nil || len(list) != 2 || list[0].Name != "docker" || strings.Contains(list[0].Body, "\r") || list[0].Inputs[0].Default != "29" ||
		len(list[1].Inputs) != 1 || !list[1].Inputs[0].Secret {
		t.Fatalf("library = %+v %v", list, err)
	}
	for body, words := range map[string]string{
		" \n":                        "empty",
		"\x00":                       "a program",
		strings.Repeat("a", 101<<10): "too long",
		"# vf-input A B: x\necho\n":  "cannot be the name",
	} {
		_, err := n.PutScript(t.Context(), store.Script{Name: "bad", Body: body})
		n.refuses(instance.CodeInvalid, words, err)
	}
	_, err = n.PutScript(t.Context(), store.Script{Name: "Bad name", Body: "echo"})
	n.refuses(instance.CodeInvalid, "invalid script", err)
	if _, err := n.PlanDeleteScript(t.Context(), "site"); err != nil {
		t.Fatal(err)
	}
	if err := n.DeleteScript(t.Context(), "site"); err != nil {
		t.Fatal(err)
	}
	n.refuses(instance.CodeNotFound, "site", n.DeleteScript(t.Context(), "site"))
}

func TestNewVMRunsItsScripts(t *testing.T) {
	n := newNode(t)
	n.library(map[string]string{
		"first":  "# vf-input DOMAIN: The domain\n# vf-input PORT=80: The port\n# vf-secret TOKEN: Opens it\necho",
		"second": "# vf-input DOMAIN: The same\n# vf-input NOTE=\necho",
	})
	seen := make(chan jobtest.Script, 2)
	n.vms.OnScript(func(_ string, s jobtest.Script) (string, int) {
		seen <- s
		return "hello " + s.Env["TOKEN"] + "\n", 0
	})
	req := newVM("web", map[string]string{"DOMAIN": "a.fr", "TOKEN": "hunter2"}, "second", "first")
	plan, err := n.PlanCreate(t.Context(), req)
	if err != nil || !slices.Contains(plan.Actions, "run the script second in it, as root") {
		t.Fatalf("plan = %+v %v", plan, err)
	}
	if op := n.wait(n.Create(t.Context(), req)); op.Status != store.Succeeded {
		t.Fatalf("operation = %+v", op)
	}
	if got := n.runs("web"); got != "second succeeded, first succeeded" {
		t.Fatalf("scripts: %s", got)
	}
	second, first := <-seen, <-seen
	if second.Env["DOMAIN"] != "a.fr" || second.Env["TOKEN"] != "" || second.Env["VF_VM"] != "web" {
		t.Errorf("second had %v", second.Env)
	}
	if first.Env["PORT"] != "80" || first.Env["TOKEN"] != "hunter2" || !strings.HasSuffix(first.Script, "echo") || first.File != "" {
		t.Errorf("first had %+v", first)
	}
	if log := n.scriptLog("web", 2); !strings.Contains(log, "hello") || strings.Contains(log, "hunter2") {
		t.Errorf("log = %s", log)
	}
	for _, r := range n.get("web").Scripts {
		if r.Work.Body != "" || len(r.Work.Secrets) > 0 {
			t.Errorf("%s keeps its work: %+v", r.Script, r.Work)
		}
	}
	_, err = n.ScriptLog(t.Context(), "web", 3, time.Time{}, false)
	n.refuses(instance.CodeNotFound, "number 3", err)
	_, err = n.RetryScripts(t.Context(), "web")
	n.refuses(instance.CodeInvalid, "no script has failed", err)
}

func TestNewVMRefusesScripts(t *testing.T) {
	n := newNode(t)
	n.library(map[string]string{"site": "# vf-input DOMAIN: The domain\n# vf-secret TOKEN: Opens it\necho"})
	all := map[string]string{"DOMAIN": "a.fr", "TOKEN": "x"}
	ctr := newVM("web", all, "site")
	ctr.Kind, ctr.Spec.Image = instance.Container, "nginx"
	iso := newVM("web", all, "site")
	iso.Spec.Source = instance.SourceISO
	for words, req := range map[string]CreateRequest{
		"a value for DOMAIN, TOKEN": newVM("web", nil, "site"),
		"asks for the value OTHER":  newVM("web", map[string]string{"DOMAIN": "a", "TOKEN": "b", "OTHER": "c"}, "site"),
		"there twice":               newVM("web", all, "site", "site"),
		"there is none":             newVM("web", all),
		"only apply to a new VM":    ctr,
		"ready-made image":          iso,
	} {
		_, err := n.PlanCreate(t.Context(), req)
		n.refuses(instance.CodeInvalid, words, err)
	}
	_, err := n.PlanCreate(t.Context(), newVM("web", nil, "none"))
	n.refuses(instance.CodeNotFound, "none", err)
}

func TestFailedScriptRunsAgain(t *testing.T) {
	n := newNode(t)
	n.library(map[string]string{"a": "echo a", "b": "echo b", "c": "echo c"})
	var broken atomic.Bool
	var count atomic.Int32
	broken.Store(true)
	n.vms.OnScript(func(_ string, s jobtest.Script) (string, int) {
		count.Add(1)
		if s.Script == "echo b" && broken.Load() {
			return "no\n", 3
		}
		return "", 0
	})
	n.wait(n.Create(t.Context(), newVM("web", nil, "a", "b", "c")))
	if got := n.runs("web"); got != "a succeeded, b failed, c skipped" {
		t.Fatalf("scripts: %s", got)
	}
	n.eventually("an alert", func() bool { return len(n.alerts()) == 1 })
	if a := n.one(ScriptAlert); a.Instance != "web" || a.Script != "b" {
		t.Errorf("alert = %+v", a)
	}
	// The script of the library changes: the VM keeps the one that it had.
	n.library(map[string]string{"b": "echo other"})
	broken.Store(false)
	if _, err := n.RetryScripts(t.Context(), "web"); err != nil {
		t.Fatal(err)
	}
	if got := n.runs("web"); got != "a succeeded, b succeeded, c succeeded" || count.Load() != 4 {
		t.Errorf("scripts: %s, %d ran", got, count.Load())
	}
	n.eventually("the alert ends", func() bool { return len(n.alerts()) == 0 })
}

func TestScriptsSurviveARestart(t *testing.T) {
	n := newNode(t)
	n.library(map[string]string{"a": "echo a", "b": "echo b"})
	running, release := make(chan struct{}), make(chan struct{})
	n.vms.OnScript(func(_ string, s jobtest.Script) (string, int) {
		if s.Script == "echo a" {
			close(running)
			<-release
		}
		return "", 0
	})
	n.wait(n.Create(t.Context(), newVM("web", nil, "a", "b")))
	<-running
	n.shutdown()
	close(release)
	n.boot()
	if got := n.runs("web"); got != "a succeeded, b succeeded" {
		t.Errorf("scripts: %s", got)
	}
	if got := n.vms.Scripts(); len(got) != 2 {
		t.Errorf("ran %v", got)
	}
}
