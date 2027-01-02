package core

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func TestMaintenanceAndVisitorLimit(t *testing.T) {
	n := newNode(t)
	site, port := n.site(page), freePort(t)
	n.create("web")
	req := entry("front", "web", port, site)
	for says, change := range map[string]func(*EntrypointRequest){
		"between 10 and 100000": func(r *EntrypointRequest) { r.VisitorLimit = new(3) },
		"at most":               func(r *EntrypointRequest) { r.Message = new(strings.Repeat("é", 501)) },
		"plain text":            func(r *EntrypointRequest) { r.Message = new("a\x1b[31m") },
		"only a site": func(r *EntrypointRequest) {
			r.Protocol, r.Check, r.Maintenance = new(traffic.TCP), &traffic.Check{Kind: traffic.CheckTCP}, new(true)
		},
	} {
		wrong := req
		change(&wrong)
		_, err := n.CreateEntrypoint(t.Context(), wrong)
		n.refuses(instance.CodeInvalid, says, err)
	}
	n.open(req)
	get := func() int {
		r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	change := func(req EntrypointRequest) Entrypoint {
		t.Helper()
		req.Name = "front"
		if _, err := n.ChangeEntrypoint(t.Context(), req); err != nil {
			t.Fatal(err)
		}
		return n.entrypoint("front")
	}
	on := EntrypointRequest{Name: "front", Maintenance: new(true), Message: new(" Back\r\nsoon \n"), VisitorLimit: new(10)}
	plan, err := n.PlanChangeEntrypoint(t.Context(), on)
	if said := strings.Join(plan.Actions, "\n"); err != nil || !strings.Contains(said, "maintenance page") || !strings.Contains(said, "10 requests a minute") {
		t.Errorf("plan = %q %v", said, err)
	}
	if e := change(on); e.State != InMaintenance || e.Spec.Message != "Back\nsoon" || e.Spec.VisitorLimit != 10 {
		t.Errorf("in maintenance: %s %+v", e.State, e.Spec)
	}
	if code := get(); code != http.StatusServiceUnavailable {
		t.Errorf("in maintenance: %d", code)
	}
	// The instances may stop meanwhile: this is what the page is for.
	n.act(instance.Stop, "web")
	n.eventually("the instance is down", func() bool { return n.entrypoint("front").Instances[0].Role == Down })
	if e := n.entrypoint("front"); e.State != InMaintenance {
		t.Errorf("without an instance: %s", e.State)
	}
	n.act(instance.Start, "web")

	// The words stay for the next time.
	if e := change(EntrypointRequest{Maintenance: new(false)}); e.Spec.Message != "Back\nsoon" {
		t.Errorf("once over: %+v", e.Spec)
	}
	n.eventually("the site is back", func() bool { return n.entrypoint("front").State == Serving })
	last := 0
	for range 10 {
		last = get()
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("one request too many: %d", last)
	}

	// Another protocol has neither.
	e := change(EntrypointRequest{Protocol: new(traffic.TCP), Check: &traffic.Check{Kind: traffic.CheckTCP}})
	if e.Spec.VisitorLimit != 0 || e.Spec.Message != "" {
		t.Errorf("in TCP: %+v", e.Spec)
	}
}
