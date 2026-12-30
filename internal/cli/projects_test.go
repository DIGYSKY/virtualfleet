package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestDeployFromTheCommandLine(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	h.ctrs.OnBuild(func(b instance.Build, log func(string)) error {
		log("made with " + b.Args["MODE"])
		if b.Args["MODE"] == "broken" {
			return instance.Errorf(instance.CodeInvalid, "the build failed")
		}
		return nil
	})
	f.Repository("front", map[string]string{"Dockerfile": "FROM scratch"})
	secret := filepath.Join(t.TempDir(), "npm")
	if err := os.WriteFile(secret, []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ok("add project shop desc=sells")
	out := h.ok("add app front project=shop repo=" + f.URL + "/front listen=8080 on=manual arg.MODE=live secret-file.npm=" + secret + " env.TZ=Europe/Paris mem=512M")
	if !strings.Contains(out, "\nmade with live\n") || !strings.HasSuffix(out, "\nversion 1 of front is online\n") {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("status front -o json"); !strings.Contains(out, "Europe/Paris") || !strings.Contains(out, "536870912") {
		t.Errorf("instance = %s", out)
	}
	if out := h.ok("list project"); !strings.Contains(out, "front") || !strings.Contains(out, "sells") {
		t.Errorf("projects = %s", out)
	}
	if out := h.ok("list app"); !strings.Contains(out, "running") || !strings.Contains(out, "1 live") {
		t.Errorf("apps = %s", out)
	}

	f.Commit("front", "second", map[string]string{"index": "2"})
	h.ok("set app front arg.MODE=test secret-file.npm-= branch=")
	if out := h.ok("deploy front"); !strings.Contains(out, "made with test") || !strings.HasSuffix(out, "version 2 of front is online\n") {
		t.Errorf("deploy = %s", out)
	}
	if out := h.ok("rollback front"); !strings.HasSuffix(out, "version 3 of front is online\n") {
		t.Errorf("rollback = %s", out)
	}
	if code, _, stderr := h.run("", "rollback front"); code != ExitError || !strings.Contains(stderr, "no earlier version") {
		t.Errorf("nothing before the first one: exit %d %s", code, stderr)
	}
	h.ok("set app front arg.MODE=broken")
	if code, out, stderr := h.run("", "deploy front"); code != ExitError || !strings.Contains(stderr, "version 4 of front failed: the build failed") || !strings.Contains(out, "made with broken") {
		t.Errorf("failure: exit %d %s %s", code, out, stderr)
	}
	out = h.ok("status app front")
	for _, want := range []string{"back to 1: first", "previous", "the build failed", "MODE=broken", "8080", "front, running"} {
		if !strings.Contains(out, want) {
			t.Errorf("status without %q: %s", want, out)
		}
	}
	if strings.Contains(out, "npm") {
		t.Errorf("the secret must be gone: %s", out)
	}
	if out := h.ok("deploy-log front 1"); !strings.Contains(out, "made with live") {
		t.Errorf("log = %s", out)
	}
	if out := h.ok("deploy front --no-wait"); !strings.HasPrefix(out, "version 5 of front requested") {
		t.Errorf("no wait = %s", out)
	}
	h.ok("deploy-log front") // until its end
	for line, want := range map[string]string{
		"add app x repo=https://a/b":                      "project=",
		"add app x project=shop repo=https://a/b image=y": "comes from the repository",
		"set app front mem=1G":                            "vfctl set ctr front",
		"set app front keep=many":                         "whole number",
		"rollback front zero":                             "number of a version",
	} {
		if code, _, stderr := h.run("", line); code != ExitUsage || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	h.ctrs.BuildElsewhere("theirs")
	if out := h.ok("list build-cache"); !strings.Contains(out, "the node") || !strings.Contains(out, "BY VIRTUALFLEET") {
		t.Errorf("cache = %s", out)
	}
	if out := h.ok("clear-cache --dry-run"); !strings.Contains(out, "builds of VirtualFleet left") || len(h.ctrs.Cache()) < 2 {
		t.Errorf("plan of the cache = %s", out)
	}
	h.ok("clear-cache --yes")
	if got := h.ctrs.Cache(); len(got) != 1 || got[0] != "theirs" {
		t.Errorf("cache = %v", got)
	}
	h.ok("clear-cache --all --yes")
	if got := h.ctrs.Cache(); len(got) != 0 {
		t.Errorf("all the cache = %v", got)
	}
	if code, _, stderr := h.run("", "clear-cache shop --yes"); code == ExitOK || !strings.Contains(stderr, "no VM of its own") {
		t.Errorf("project without a VM: exit %d %s", code, stderr)
	}
	if code, _, stderr := h.run("", "cancel front"); code != ExitError || !strings.Contains(stderr, "is being built") {
		t.Errorf("cancel: exit %d %s", code, stderr)
	}
	if code, _, stderr := h.run("", "delete project shop --yes"); code == ExitOK || !strings.Contains(stderr, "still has apps") {
		t.Errorf("project in use: exit %d %s", code, stderr)
	}
	if code, out, stderr := h.run("y\n", "delete app front"); code != ExitOK || out != "front deleted\n" || !strings.Contains(stderr, "forget the app front") {
		t.Errorf("delete: exit %d %s %s", code, out, stderr)
	}
	if h.ctrs.Get("front") != nil {
		t.Error("the container stays")
	}
	h.ok("delete project shop --yes")
}

func TestPrivateRepositories(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	f.Repository("private/front", map[string]string{"Dockerfile": "FROM scratch"})
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte(sourcetest.Token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.ok("add project shop")
	if code, _, stderr := h.run("", "add forge home type=svn token-file="+token); code != ExitUsage || !strings.Contains(stderr, "gitea") {
		t.Errorf("unknown type: exit %d %s", code, stderr)
	}
	h.ok("add forge home type=gitea url=" + f.URL + " token-file=" + token)
	if out := h.ok("repositories home fro"); !strings.Contains(out, "private/front") || !strings.Contains(out, "private") {
		t.Errorf("repositories = %s", out)
	}
	if out := h.ok("add app front project=shop forge=home on=tag tags=v* repo=" + f.URL + "/private/front"); !strings.Contains(out, "with the first tag") {
		t.Errorf("add = %s", out)
	}
	f.Git(filepath.Join(f.Root, "private/front"), "tag", "v1.0")
	h.ok("deploy front")
	if out := h.ok("list forge"); !strings.Contains(out, "front") || strings.Contains(out, sourcetest.Token) {
		t.Errorf("forges = %s", out)
	}
	h.ok("set app front paused=yes")
	if out := h.ok("status app front"); !strings.Contains(out, "tags v*, paused") || !strings.Contains(out, "home") {
		t.Errorf("status = %s", out)
	}
	h.ok("set app front paused=no on=commit tags= approve=yes")
	if out := h.ok("status app front"); !strings.Contains(out, "main") || !strings.Contains(out, "wait for") {
		t.Errorf("status = %s", out)
	}
	if code, _, stderr := h.run("", "delete forge home --yes"); code != ExitError || !strings.Contains(stderr, "front still deploys") {
		t.Errorf("in use: exit %d %s", code, stderr)
	}
}

func TestVersionBefore(t *testing.T) {
	list := func(all ...apiv1.Release) []apiv1.Release { return all }
	live, old := apiv1.ReleaseLive, apiv1.ReleasePrevious
	for _, tt := range []struct {
		releases []apiv1.Release
		want     int
	}{
		{nil, 0},
		{list(apiv1.Release{Number: 1, Status: live}), 0},
		{list(apiv1.Release{Number: 3, Status: live, Commit: "c"}, apiv1.Release{Number: 2, Status: apiv1.ReleaseFailed}, apiv1.Release{Number: 1, Status: old}), 1},
		// Back from 3 to 2: once more goes to 1.
		{list(apiv1.Release{Number: 4, Status: live, Restores: 2, Commit: "b"}, apiv1.Release{Number: 3, Status: old, Commit: "c"},
			apiv1.Release{Number: 2, Status: old, Commit: "b"}, apiv1.Release{Number: 1, Status: old, Commit: "a"}), 1},
	} {
		if got := before(tt.releases); got != tt.want {
			t.Errorf("before(%+v) = %d, want %d", tt.releases, got, tt.want)
		}
	}
}

func TestDeployComposeFromTheCommandLine(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	f.Repository("front", map[string]string{
		"Dockerfile":   "FROM scratch",
		"compose.yaml": "services:\n  web: {build: ., environment: {KEY: '${KEY}', MODE: '${MODE:-live}'}, ports: ['" + freePort(t) + ":8080'], devices: [/dev/dri]}\n  db: {image: postgres}\n",
	})
	h.ok("add project shop")
	base := "add app front project=shop on=manual repo=" + f.URL + "/front "
	out := h.ok(base + "--dry-run")
	for _, want := range []string{"compose.yaml", "web: built here, 8080", "db: postgres", "KEY, to give with var.KEY=", "MODE=live", "devices, for web: /dev/dri", "is not published on the node"} {
		if !strings.Contains(out, want) {
			t.Errorf("outline without %q: %s", want, out)
		}
	}
	code, _, stderr := h.run("", base+"compose=compose.yaml service=web listen=8080 var.KEY=v")
	if want := "vfctl set project shop rights+=devices"; code != ExitError || !strings.Contains(stderr, want) {
		t.Errorf("exit %d without %q: %s", code, want, stderr)
	}
	h.ok("set project shop rights=node_ports")
	if out := h.ok("set project shop rights+=devices"); !strings.Contains(out, "devices,node_ports") {
		t.Errorf("rights = %s", out)
	}
	if out := h.ok("deploy front"); !strings.HasSuffix(out, "version 2 of front is online\n") {
		t.Errorf("deploy = %s", out)
	}
	if out := h.ok("status app front"); !strings.Contains(out, "web: front-web, running") || !strings.Contains(out, "KEY=v") {
		t.Errorf("status = %s", out)
	}
	if out := h.ok("set project shop rights=none desc="); !strings.Contains(out, "nothing special") {
		t.Errorf("rights = %s", out)
	}
	if code, _, stderr := h.run("", "set project shop rights=all"); code != ExitUsage || !strings.Contains(stderr, "is not a right") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestDeployAScriptFromTheCommandLine(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	f.Repository("front", map[string]string{"deploy-vm.sh": "#!/bin/sh\n# vf: vcpu=2 mem=2G data=20G\n"})
	h.ok("add project shop")
	base := "add app front project=shop on=manual repo=" + f.URL + "/front "
	if out := h.ok(base + "--dry-run"); !strings.Contains(out, "deploy-vm.sh, which asks for vcpu=2 mem=2G data=20G") {
		t.Errorf("outline = %s", out)
	}
	if out := h.ok(base + "script=deploy-vm.sh vm.mem=1G var.MODE=live"); !strings.HasSuffix(out, "version 1 of front is online\n") {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("status app front"); !strings.Contains(out, "mem=1G") || !strings.Contains(out, "front-v1, running") || !strings.Contains(out, "MODE=live") {
		t.Errorf("status = %s", out)
	}
	f.Commit("front", "more", map[string]string{"deploy-vm.sh": "# vf: vcpu=4 mem=2G data=20G\n"})
	if code, _, stderr := h.run("", "deploy front"); code != ExitError || !strings.Contains(stderr, "vcpu 4 instead of 2") || !strings.Contains(stderr, "vfctl deploy front --accept") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	h.ok("deploy front --accept")
	h.ok("set app front vm.mem=0 vm.image= vm.vcpu=1")
	if code, _, stderr := run(t, "", "--socket", h.socket, "set", "app", "front", "vm.ssh-key=ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGxhIGNsZSBwdWJsaXF1ZSBkZSB0ZXN0IGljaSE= me"); code != 0 {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if out := h.ok("status app front"); strings.Contains(out, "mem=1G") || !strings.Contains(out, "vcpu=1") {
		t.Errorf("status = %s", out)
	}
	if code, _, stderr := h.run("", "set app front vm.cpu=1"); code != ExitUsage || !strings.Contains(stderr, "use vm.image") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestNetworkOfAProjectFromTheCommandLine(t *testing.T) {
	h := newHost(t)
	h.ok("add group old")
	for line, warned := range map[string]bool{"add project shop": false, "add project plain isolated=off": false, "add project old": true} {
		if out := h.ok(line); strings.Contains(out, "vfctl set group old isolated=on") != warned {
			t.Errorf("%s: %s", line, out)
		}
	}
	rows := map[string]string{}
	for line := range strings.Lines(h.ok("list project")) {
		if words := strings.Fields(line); len(words) > 1 {
			rows[words[0]] = line
		}
	}
	for name, want := range map[string]string{"shop": "isolated", "plain": "shared", "old": "shared"} {
		if !strings.Contains(rows[name], want) {
			t.Errorf("%s = %q, want %s", name, rows[name], want)
		}
	}
	if code, _, stderr := h.run("", "add project x isolated=maybe"); code != ExitUsage || !strings.Contains(stderr, "isolated") {
		t.Errorf("exit %d %s", code, stderr)
	}
}

func TestProjectInItsOwnVMFromTheCommandLine(t *testing.T) {
	h, f := newHost(t), sourcetest.New(t)
	f.Repository("front", map[string]string{"Dockerfile": "FROM scratch"})
	if out := h.ok("add project plain vm=no"); strings.Contains(out, "VM") {
		t.Errorf("add = %s", out)
	}
	if out := h.ok("add project shop vm.mem=3G"); !strings.Contains(out, "will run in the VM shop-vm") {
		t.Errorf("add = %s", out)
	}
	keys := filepath.Join(t.TempDir(), "keys.pub")
	if err := os.WriteFile(keys, []byte("ssh-ed25519 AAAA one\nssh-ed25519 BBBB two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var body apiv1.ProjectCreate
	if err := apply(projectSettings, &body, []string{"vm.vcpu=1", "vm.ssh-key=" + keys}); err != nil || body.Vm == nil || len(body.Vm.SshKeys) != 2 || body.Vm.Vcpu != 1 {
		t.Errorf("body = %+v %v", body.Vm, err)
	}
	if err := apply(projectSettings, &body, []string{"vm.ssh-key=ssh-ed25519 AAAA one"}); err != nil || len(body.Vm.SshKeys) != 1 {
		t.Errorf("body = %+v %v", body.Vm, err)
	}
	if out := h.ok("list project"); !strings.Contains(out, "shop-vm") {
		t.Errorf("list = %s", out)
	}
	h.ok("add app front project=shop on=manual repo=" + f.URL + "/front")
	if out := h.ok("status app front"); !strings.Contains(out, "shop-vm/front, running") || h.ctrs.Get("front") != nil {
		t.Errorf("status = %s", out)
	}
	if code, _, stderr := h.run("", "delete shop-vm --yes"); code == ExitOK || !strings.Contains(stderr, "delete the project") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	h.ok("delete app front --yes")
	if out := h.ok("delete project shop --dry-run"); !strings.Contains(out, "delete its VM shop-vm") {
		t.Errorf("plan = %s", out)
	}
	h.ok("delete project shop --yes")
}
