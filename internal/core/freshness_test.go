package core

import (
	"slices"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func (n *node) with(name, image, pull string) {
	n.t.Helper()
	n.wait(n.Create(n.t.Context(), CreateRequest{Name: name, Kind: instance.Container, Spec: instance.Spec{Image: image, Pull: pull}}))
}

func tagAt(name, version string, users ...string) instance.StoredImage {
	return instance.StoredImage{Kind: instance.Container, ID: name, Name: name, Version: version, UsedBy: users}
}

// ask compares the images at once, without waiting for the day or the minute.
func (n *node) ask() {
	n.t.Helper()
	if err := n.freshness.look(n.t.Context()); err != nil {
		n.t.Fatal(err)
	}
	if err := n.freshness.turn(n.t.Context()); err != nil {
		n.t.Fatal(err)
	}
}

func TestAlertOfNewerImages(t *testing.T) {
	n := newNode(t)
	n.with("web", "nginx", "")
	n.with("api", "nginx:latest", "")
	n.with("db", "redis:8", "")
	n.with("kept", "nginx", "never") // told never to download: it is left alone
	n.ctrs.SetStoredImages(tagAt("nginx:latest", "v1", "web", "api", "kept"), tagAt("redis:8", "r1", "db"))
	n.ctrs.Publish("nginx:latest", "v1")
	n.ctrs.Publish("redis:8", "r1")
	n.quiet()
	n.ask()
	n.look()
	n.none("everything is the latest")

	n.ctrs.Publish("nginx:latest", "v2")
	n.ask()
	n.look()
	a := n.one(ImageAlert)
	if a.Images != "nginx:latest" || a.Containers != "api, web" {
		t.Fatalf("alert = %+v", a)
	}
	n.mark(a, true)

	// A registry that refuses changes nothing: what was found stands.
	n.ctrs.Publish("nginx:latest", "")
	n.ask()
	n.look()
	if a := n.one(ImageAlert); a.SeenAt.IsZero() {
		t.Errorf("after a refusal: %+v", a)
	}
	n.ctrs.Publish("nginx:latest", "v2")

	// Another image makes the same alert news again.
	n.ctrs.Publish("redis:8", "r2")
	n.ask()
	n.look()
	if a := n.one(ImageAlert); a.Images != "nginx:latest, redis:8" || a.Containers != "api, db, web" || !a.SeenAt.IsZero() {
		t.Errorf("alert = %+v", a)
	}

	// Downloaded, but not yet run.
	old := instance.StoredImage{Kind: instance.Container, ID: "sha256:r1", Title: "redis", Version: "r1", Old: true, UsedBy: []string{"db"}}
	n.ctrs.SetStoredImages(tagAt("nginx:latest", "v2", "web", "api"), tagAt("redis:8", "r2"), old)
	n.ask()
	n.look()
	if a := n.one(ImageAlert); a.Images != "redis:8" || a.Containers != "db" {
		t.Errorf("alert = %+v", a)
	}

	// Off, the alert ends, and the registries are not asked.
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{Image: new(false)}); err != nil {
		t.Fatal(err)
	}
	if err := n.freshness.turn(t.Context()); err != nil {
		t.Fatal(err)
	}
	n.look()
	n.none("the alert is off")
}

func TestUpdateOfAnImage(t *testing.T) {
	n := newNode(t)
	n.with("web", "nginx", "")
	n.with("api", "nginx", "")
	n.ctrs.SetStoredImages(tagAt("nginx:latest", "v1", "web", "api"))
	n.ctrs.Publish("nginx:latest", "v1")
	refused(t, second(n.UpdateImage(t.Context(), "nginx")), instance.CodeInvalid, "no container")

	n.ctrs.Publish("nginx:latest", "v2")
	if _, _, err := n.CheckImages(t.Context()); err != nil {
		t.Fatal(err)
	}
	if i := n.image("nginx:latest"); !slices.Equal(i.Outdated, []string{"api", "web"}) {
		t.Errorf("image = %+v", i)
	}
	plan, err := n.PlanUpdateImage(t.Context(), "nginx")
	if err != nil || len(plan.Actions) != 3 || !slices.Equal(plan.Interrupts, []string{"api", "web"}) || !strings.Contains(plan.Actions[1], "api") {
		t.Fatalf("plan = %q %q %v", plan.Actions, plan.Interrupts, err)
	}
	ops, err := n.UpdateImage(t.Context(), "nginx")
	if err != nil || len(ops) != 2 {
		t.Fatalf("operations = %+v %v", ops, err)
	}
	for at, op := range ops {
		done := n.wait(op, nil)
		if done.Status != store.Succeeded || done.Action != instance.Change || !done.Params.Renew || !done.Params.Restart {
			t.Errorf("operation = %+v", done)
		}
		if at > 0 && !slices.Equal(done.Params.Needs, []string{ops[at-1].ID}) {
			t.Errorf("one after another: %+v", done.Params)
		}
	}
	if i := n.get("web"); i.State != instance.Running {
		t.Errorf("web = %s", i.State)
	}
}

// second keeps the error of a call.
func second[T any](_ T, err error) error { return err }
