package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestSecretsFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	h.ok("add group lab")
	if out := h.ok("add secret lab/db desc=opens-it file=" + write("one", "hunter2\n")); !strings.Contains(out, "env-secret.VARIABLE=db") || strings.Contains(out, "hunter2") {
		t.Errorf("add = %s", out)
	}
	h.ok("add secret lab/random generate=40")
	if out := strings.TrimSpace(h.ok("reveal lab/random")); len(out) != 40 {
		t.Errorf("a random value = %q", out)
	}
	h.ok("add ctr web image=x group=lab env.A=1 env-secret.PASSWORD=db env-file=" + write("env", "PASSWORD=change-me\nB=2\n"))
	if out := h.ok("status web -o json"); strings.Contains(out, "hunter2") || strings.Contains(out, "change-me") || !strings.Contains(out, `"PASSWORD": "db"`) || !strings.Contains(out, `"B": "2"`) {
		t.Errorf("status = %s", out)
	}
	h.ok("set web file-secret.db=db file-secret./etc/key=db --yes")
	if out := h.ok("status web -o json"); !strings.Contains(out, `"/run/secrets/db": "db"`) || !strings.Contains(out, `"/etc/key": "db"`) || strings.Contains(out, "hunter2") {
		t.Errorf("status = %s", out)
	}
	h.ok("set web file-secret./etc/key-= --yes")
	if out := h.ok("status secret lab/db"); !strings.Contains(out, "web: PASSWORD, /run/secrets/db\n") {
		t.Errorf("status = %s", out)
	}
	h.ok("set web file-secret.db-= --yes")
	if out := h.ok("relaunch lab/db --yes"); !strings.Contains(out, "has its value already") {
		t.Errorf("relaunch = %s", out)
	}
	if out := h.ok("set secret lab/db desc= file=" + write("two", "correct horse")); !strings.Contains(out, "still with an earlier value: web") || !strings.Contains(out, "vfctl relaunch lab/db") {
		t.Errorf("set = %s", out)
	}
	if out := h.ok("list secret"); !strings.Contains(out, "lab/db") || strings.Contains(out, "opens-it") || strings.Contains(out, "correct horse") {
		t.Errorf("list = %s", out)
	}
	if out := h.ok("status secret lab/db"); !strings.Contains(out, "web: PASSWORD, still with an earlier value") {
		t.Errorf("status = %s", out)
	}
	if code, _, stderr := h.run("n\n", "relaunch lab/db"); code == 0 || !strings.Contains(stderr, "web") {
		t.Errorf("no agreement: exit %d %s", code, stderr)
	}
	if out := h.ok("relaunch lab/db --dry-run"); !strings.Contains(out, "web") || strings.Contains(out, "correct horse") {
		t.Errorf("plan = %s", out)
	}
	if out := h.ok("relaunch lab/db web --yes"); !strings.Contains(out, "web changed") {
		t.Errorf("relaunch = %s", out)
	}
	if out := h.ok("status secret lab/db"); strings.Contains(out, "earlier") {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("reveal lab/db"); out != "correct horse\n" {
		t.Errorf("reveal = %q", out)
	}
	for line, want := range map[string]string{
		"add secret db generate=32":                         "name its group too",
		"add secret lab/x":                                  "file=",
		"add secret lab/x generate=4":                       "between 16",
		"add secret lab/x generate=32 file=" + dir + "/one": "choose between",
		"add secret gone/x generate=32":                     "gone",
		"add secret lab/x generate=32 --dry-run":            "no plan",
		"delete secret lab/db --yes":                        "web",
		"delete secret lab/db":                              "still used by web",
		"reveal lab/gone":                                   "gone",
		"add ctr b image=x group=lab env-secret.P=gone":     "gone",
		"add ctr b image=x group=lab env-secret.P=":         "one secret",
		"set web env-secret.P=":                             "name of a secret",
		"set web env-secret.P=db env.P=1":                   "choose one",
		"add vm v image=debian-13 env-secret.P=db":          "env-secret.P",
		"add vm v image=debian-13 file-secret.p=db":         "file-secret.p",
		"add ctr b image=x group=lab file-secret.p=":        "one secret",
		"set web file-secret.p=":                            "name of a secret",
	} {
		if code, _, stderr := h.run("", line); code == 0 || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	h.ok("set web env-secret.PASSWORD-= env-secret.A=random --yes")
	if out := h.ok("status web -o json"); strings.Contains(out, "PASSWORD") || !strings.Contains(out, `"A": "random"`) {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("delete secret lab/db --yes"); out != "lab/db deleted\n" {
		t.Errorf("delete = %s", out)
	}
}

func TestSecretsOfAnAppFromTheCommandLine(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	f.Repository("front", map[string]string{"Dockerfile": "FROM scratch"})
	h.ok("add project shop")
	h.ok("add secret shop/npm generate=32")
	h.ok("add secret shop/key generate=32")
	h.ok("add app front project=shop repo=" + f.URL + "/front on=manual shared-secret.npm=npm env-secret.API_KEY=key")
	if out := h.ok("status app front"); !strings.Contains(out, "npm: npm") {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("list secret"); !strings.Contains(out, "app front") {
		t.Errorf("list = %s", out)
	}
	h.ok("set secret shop/npm generate=32")
	h.ok("set secret shop/key generate=32")
	if out := h.ok("relaunch shop/npm app/front --yes"); !strings.HasSuffix(out, "version 2 of front is online\n") {
		t.Errorf("relaunch = %s", out)
	}
	if out := h.ok("list secret"); strings.Contains(out, "npm  app front  app front") {
		t.Errorf("list = %s", out)
	}
	h.ok("set app front shared-secret.npm-=")
	h.ok("delete secret shop/npm --yes")

	f.Commit("front", "asks", map[string]string{"Dockerfile": "FROM scratch", ".env.example": "TOKEN=abc\n"})
	h.ok("deploy front")
	if out := h.ok("suggestions front accept env-secret.TOKEN=key"); !strings.Contains(out, "is online") {
		t.Errorf("suggestion = %s", out)
	}
	if out := h.ok("status front -o json"); !strings.Contains(out, `"TOKEN": "key"`) {
		t.Errorf("status = %s", out)
	}
}
