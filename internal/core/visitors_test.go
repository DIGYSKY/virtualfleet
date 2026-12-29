package core

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func TestOnlySomeAddresses(t *testing.T) {
	n := newNode(t)
	site, port := n.site(hello), freePort(t)
	n.create("web")
	req := entry("front", "web", port, site)
	req.Allow = &[]string{"203.0.113.7"}
	if plan, err := n.PlanEntrypoint(t.Context(), req); err != nil || !slices.Contains(plan.Actions, "only let in 203.0.113.7") {
		t.Errorf("plan = %+v %v", plan, err)
	}
	n.open(req)
	if code, _ := fetch(port, "x"); code != http.StatusNotFound {
		t.Errorf("from another address: %d", code)
	}
	change := func(allow ...string) error {
		_, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Allow: &allow})
		return err
	}
	if err := change(" 127.0.0.1", "::ffff:127.0.0.1", "2001:DB8::1/48", "10.0.0.9/8"); err != nil {
		t.Fatal(err)
	}
	if got := n.entrypoint("front").Spec.Allow; !slices.Equal(got, []string{"10.0.0.0/8", "127.0.0.1", "2001:db8::/48"}) {
		t.Errorf("addresses = %q", got)
	}
	if code, _ := fetch(port, "x"); code != http.StatusOK {
		t.Errorf("from an allowed address: %d", code)
	}
	for _, wrong := range []string{"", "here", "203.0.113", "203.0.113.7:80", "203.0.113.0/33", "fe80::1%eth0", "::ffff:203.0.113.0/120", "0.0.0.0/0", "::/0"} {
		says := "nor a network"
		if strings.HasSuffix(wrong, "/0") {
			says = "is everybody"
		}
		n.refuses(instance.CodeInvalid, says, change(wrong))
	}
	if got := n.entrypoint("front").Spec.Allow; len(got) != 3 {
		t.Errorf("a refusal changed the addresses: %q", got)
	}
	n.shutdown()
	n.boot()
	n.eventually("it still answers after a restart", func() bool { code, _ := fetch(port, "x"); return code == http.StatusOK })
	if err := change(); err != nil || len(n.entrypoint("front").Spec.Allow) > 0 {
		t.Errorf("for everybody again: %v", err)
	}

	// What was damaged lets nobody in.
	if restricted, from := visitors(store.EntrypointSpec{Allow: []string{"?"}}, nil); !restricted || len(from) > 0 {
		t.Errorf("damaged: %v %v", restricted, from)
	}
}

func TestAPasswordForVisitors(t *testing.T) {
	n := newNode(t)
	site, port := n.site(hello), freePort(t)
	n.create("web")
	const host, password = "shop.example.org", "open sesame"
	req := entry("front", "web", port, site)
	req.Password = new(password)
	_, err := n.CreateEntrypoint(t.Context(), req)
	n.refuses(instance.CodeInvalid, "HTTPS", err)
	pair := selfSigned(t, host)
	req.Protocol, req.Host, req.Keys = new(traffic.HTTPS), new(host), &pair
	for _, wrong := range []string{"short", strings.Repeat("x", maxPassword+1)} {
		req.Password = &wrong
		_, err := n.CreateEntrypoint(t.Context(), req)
		n.refuses(instance.CodeInvalid, "between", err)
	}
	req.Password = new(password)
	opened := n.open(req)
	first := opened.Spec.Password
	if opened.Preview {
		t.Error("an ordinary entrypoint is taken for the one of a preview")
	}
	if bcrypt.CompareHashAndPassword([]byte(first), []byte(password)) != nil {
		t.Errorf("the password is not hashed: %q", first)
	}
	v, err := n.Service.look(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if routes, err := n.router.routes(t.Context(), v); err != nil || routes[0].Password != first {
		t.Errorf("the proxy does not ask for it: %v", err)
	}

	change := func(req EntrypointRequest) (Entrypoint, error) {
		req.Name = "front"
		return n.ChangeEntrypoint(t.Context(), req)
	}
	if e, err := change(EntrypointRequest{Queue: new(7)}); err != nil || e.Spec.Password != first {
		t.Errorf("another change moves the password: %v", err)
	}
	_, err = change(EntrypointRequest{Protocol: new(traffic.HTTP)})
	n.refuses(instance.CodeInvalid, "remove the password too", err)
	if e, err := change(EntrypointRequest{Password: new("another one")}); err != nil || e.Spec.Password == first {
		t.Errorf("another password: %v", err)
	}
	if e, err := change(EntrypointRequest{Protocol: new(traffic.HTTP), Password: new("")}); err != nil || e.Spec.Password != "" {
		t.Errorf("without a password: %v", err)
	}
}

// An entrypoint that somebody protected is not the one of a preview, even with its name.
func TestWhoseEntrypoint(t *testing.T) {
	preview := store.App{Name: "web-pr-12", Config: store.AppConfig{Domain: "web-12.preview.example.org", Preview: &store.AppPreview{}}}
	theirs := store.Entrypoint{Name: "web-pr-12", Spec: store.EntrypointSpec{Host: "shop.example.org", Password: "x"}}
	if opensPreview(preview, theirs) {
		t.Error("an ordinary entrypoint is taken for the one of a preview")
	}
	theirs.Spec.Host = preview.Config.Domain
	if !opensPreview(preview, theirs) {
		t.Error("the entrypoint of a preview is not known")
	}
}
