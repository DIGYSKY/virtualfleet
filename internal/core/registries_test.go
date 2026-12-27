package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

func TestLifeOfARegistry(t *testing.T) {
	n := newNode(t)
	n.ctrs.Expect("right")
	account := instance.RegistryAccount{Host: "https://GIT.lan:5000/team/api", Username: " camille ", Password: "wrong"}
	_, err := n.SetRegistry(t.Context(), account)
	refused(t, err, instance.CodeInvalid, "refuses this account")
	if list, err := n.Registries(t.Context()); err != nil || len(list) != 0 {
		t.Errorf("registries = %+v %v", list, err)
	}
	account.Password = "right"
	kept, err := n.SetRegistry(t.Context(), account)
	if err != nil || kept.Host != "git.lan:5000" || kept.Username != "camille" {
		t.Fatalf("registry = %+v %v", kept, err)
	}
	want := []instance.RegistryAccount{{Host: "git.lan:5000", Username: "camille", Password: "right"}}
	if got := n.ctrs.Registries(); !slices.Equal(got, want) {
		t.Errorf("the engine has %+v", got)
	}

	// The node must know the accounts again before anything downloads an image.
	n.ctrs.SetRegistries(nil)
	n.shutdown()
	n.boot()
	n.wait(n.Create(t.Context(), CreateRequest{Name: "api", Kind: instance.Container, Spec: instance.Spec{Image: "git.lan:5000/team/api"}}))
	if got := n.ctrs.Registries(); !slices.Equal(got, want) {
		t.Errorf("after a restart, the engine has %+v", got)
	}

	plan, err := n.PlanDeleteRegistry(t.Context(), "git.lan:5000")
	if err != nil || len(plan.Actions) != 2 || !strings.Contains(plan.Actions[1], "keep api running") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	if err := n.DeleteRegistry(t.Context(), "git.lan:5000"); err != nil {
		t.Fatal(err)
	}
	if got := n.ctrs.Registries(); len(got) != 0 {
		t.Errorf("the engine kept %+v", got)
	}
	refused(t, n.DeleteRegistry(t.Context(), "git.lan:5000"), instance.CodeNotFound, "no account")
}

func TestEnginesInsideGetTheAccounts(t *testing.T) {
	n := newNode(t)
	n.ctrs.Expect("right")
	set := func(host string) {
		if _, err := n.SetRegistry(t.Context(), instance.RegistryAccount{Host: host, Username: "a", Password: "right"}); err != nil {
			t.Fatal(err)
		}
	}
	set("ghcr.io")
	n.parent("home/mqtt") // opened after the first account, and before the second
	if got := n.innerCtrs.Registries(); len(got) != 1 {
		t.Errorf("the engine inside has %+v", got)
	}
	set("git.lan")
	if got := n.innerCtrs.Registries(); len(got) != 2 {
		t.Errorf("the engine inside has %+v", got)
	}
}

func TestRegistryName(t *testing.T) {
	for given, want := range map[string]string{
		"ghcr.io": "ghcr.io", "https://index.docker.io/v1/": "docker.io", "hub.docker.com": "docker.io",
		"localhost": "localhost", "http://192.168.1.4:5000/": "192.168.1.4:5000",
		"": "", "team": "", "ghcr.io:x": "", "a b.fr": "", "-a.fr": "",
	} {
		if got, err := registryName(given); got != want || (err == nil) != (want != "") {
			t.Errorf("registryName(%q) = %q %v, want %q", given, got, err, want)
		}
	}
	for image, want := range map[string]string{
		"nginx": "docker.io", "team/api:1.2": "docker.io", "docker.io/library/nginx": "docker.io",
		"GHCR.io/team/api": "ghcr.io", "localhost/api": "localhost", "git.lan:5000/api": "git.lan:5000",
	} {
		if got := instance.RegistryOf(image); got != want {
			t.Errorf("RegistryOf(%q) = %q, want %q", image, got, want)
		}
	}
}
