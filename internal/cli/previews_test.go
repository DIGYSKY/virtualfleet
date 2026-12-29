package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/porttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestPreviewsFromTheCommandLine(t *testing.T) {
	porttest.HTTPS(t)
	h, f := newHost(t), sourcetest.New(t)
	write := func(name, text string) string {
		file := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	a := h.names.Account
	h.ok("add dns perso type=ovh keys-file=" + write("keys", a.ApplicationKey+"\n"+a.ApplicationSecret+"\n"+a.ConsumerKey+"\n"))
	h.ok("add domain example.org dns=perso to=203.0.113.7")
	f.Repository("dora/front", map[string]string{"Dockerfile": "FROM scratch"})
	f.Git(filepath.Join(f.Root, "dora/front"), "branch", "cart")
	h.ok("add forge home type=gitea url=" + f.URL + " token-file=" + write("token", sourcetest.Token))
	h.ok("add project shop")
	h.ok("add app front project=shop on=manual forge=home listen=8080 env.API_KEY=production repo=" + f.URL + "/dora/front")

	for line, want := range map[string]string{
		"previews front begin":                  "use on, off",
		"previews front set":                    "needs what to change",
		"previews front off max=2":              "nothing",
		"previews front deploy cart":            "the number of a pull request",
		"previews front deploy b-try fresh now": "the number of a pull request",
		"previews front set max=two":            "whole number",
		"previews front set follow=perhaps":     "yes or no",
		"previews front password password=x":    "password-file=",
	} {
		if code, _, stderr := h.run("", line); code != ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	if out := h.ok("previews front"); !strings.Contains(out, "has no previews") || !strings.Contains(out, "API_KEY") {
		t.Errorf("previews = %s", out)
	}
	f.Propose(sourcetest.Pull{Number: 12, Title: "A cart", Branch: "cart"}, sourcetest.Pull{Number: 13, Title: "Mine", Branch: "cart", Fork: true})
	h.ok("previews front on domain=preview.example.org var.MODE=test secret-file.API_KEY=" + write("key", "hunter2\n"))
	var out string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && !strings.Contains(out, "live"); time.Sleep(20 * time.Millisecond) {
		out = h.ok("previews front")
	}
	for _, want := range []string{"https://front-12.preview.example.org", "A cart", "live", "API_KEY, MODE", "another repository"} {
		if !strings.Contains(out, want) {
			t.Errorf("previews without %q: %s", want, out)
		}
	}
	if strings.Contains(out, "hunter2") || strings.Contains(out, "missing") {
		t.Errorf("previews = %s", out)
	}
	if out := h.ok("status app front"); !strings.Contains(out, "vfctl previews front") {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("status app front-pr-12"); !strings.Contains(out, "of the pull request 12 of front: A cart") {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("list app"); strings.Contains(out, "front-pr-12") {
		t.Errorf("list = %s", out)
	}

	password := h.ok("previews front password")
	if len(password) < 16 || h.ok("previews front password new") == password {
		t.Errorf("password = %q", password)
	}
	if out := h.ok("previews front password password-file=" + write("password", "come and see")); out != "come and see\n" {
		t.Errorf("password = %q", out)
	}
	if out := h.ok("previews front deploy 12"); !strings.Contains(out, "A cart") {
		t.Errorf("deploy = %s", out)
	}
	if code, _, stderr := h.run("n\n", "previews front off"); code != ExitError || !strings.Contains(stderr, "delete the preview of the pull request 12") {
		t.Errorf("off: exit %d %s", code, stderr)
	}
	// A preview cannot be deleted while it is being put online.
	online := func() {
		out := ""
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && !strings.Contains(out, "live"); time.Sleep(20 * time.Millisecond) {
			out = h.ok("previews front")
		}
	}
	online()
	if out := h.ok("previews front delete 12 --yes"); !strings.Contains(out, "the preview 12 is gone") {
		t.Errorf("delete = %s", out)
	}
	out = h.ok("previews front set max=5 drafts=no label=preview branches=develop,feat/* tags=v*-rc* follow=no")
	for _, want := range []string{"that is not a draft with the label preview; the branches develop, feat/*; the newest tag v*-rc*", "waits for"} {
		if !strings.Contains(out, want) {
			t.Errorf("triggers without %q: %s", want, out)
		}
	}
	if out := h.ok("previews front set pulls=no branches=none tags=none label=none follow=yes"); !strings.Contains(out, "what you ask for\n") {
		t.Errorf("triggers = %s", out)
	}
	if out := h.ok("previews front deploy branch=cart"); !strings.Contains(out, "b-cart") || !strings.Contains(out, "https://front-b-cart.preview.example.org") {
		t.Errorf("by hand = %s", out)
	}
	if out := h.ok("status app front-b-cart"); !strings.Contains(out, "of the branch cart of front\n") {
		t.Errorf("status = %s", out)
	}
	online()
	h.ok("previews front delete b-cart --yes")
	if out := h.ok("previews front set max=1 var.MODE-="); !strings.Contains(out, "1 at the same time") || strings.Contains(out, "MODE") {
		t.Errorf("set = %s", out)
	}
	if out := h.ok("previews front off"); !strings.Contains(out, "has no previews") {
		t.Errorf("off = %s", out)
	}
}
