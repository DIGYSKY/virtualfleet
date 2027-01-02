package core

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/places"
	"github.com/DIGYSKY/virtualfleet/internal/places/placestest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
	"github.com/DIGYSKY/virtualfleet/internal/visits"
)

// browse opens a page as a browser does, for a visitor behind a relay if there is one.
func browse(t *testing.T, port uint16, path, visitor string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0")
	req.Header.Set("Accept", "text/html")
	if visitor != "" {
		req.Header.Set("X-Forwarded-For", visitor)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
}

func page(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	_, _ = w.Write([]byte("<p>hello</p>"))
}

func (n *node) visits(name string) VisitReport {
	n.t.Helper()
	out, err := n.Visits(n.t.Context(), name, "7d")
	if err != nil {
		n.t.Fatal(err)
	}
	return out
}

func TestVisitsOfAnEntrypoint(t *testing.T) {
	n := newNode(t)
	site, port := n.site(page), freePort(t)
	n.create("web")
	n.open(entry("front", "web", port, site))
	browse(t, port, "/before", "")
	if v := n.visits("front"); v.Counting || v.Total.Views > 0 || len(v.Days) != 7 {
		t.Errorf("nobody asked to count: %+v", v)
	}
	change := func(req EntrypointRequest) {
		t.Helper()
		req.Name = "front"
		if _, err := n.ChangeEntrypoint(t.Context(), req); err != nil {
			t.Fatal(err)
		}
	}
	req := EntrypointRequest{Name: "front", Visits: new(true), Relays: &[]string{"127.0.0.1", "Cloudflare"}, Uncounted: &[]string{"203.0.113.9"}}
	plan, err := n.PlanChangeEntrypoint(t.Context(), req)
	if err != nil || !slices.Contains(plan.Actions, "count the visitors") || !slices.Contains(plan.Actions, "believe 127.0.0.1, cloudflare about the address of the visitors") {
		t.Errorf("plan = %q %v", plan.Actions, err)
	}
	change(req)

	browse(t, port, "/", "203.0.113.7")
	browse(t, port, "/menu?table=4", "203.0.113.7")
	browse(t, port, "/", "2001:db8::1")
	browse(t, port, "/", "203.0.113.9") // not counted
	var v VisitReport
	n.eventually("the visits are counted", func() bool { v = n.visits("front"); return v.Total.Views == 3 })
	if !v.Counting || v.Total.Visitors != 2 || v.Total.Visits != 2 || v.Today != v.Total || len(v.Visitors) != 2 {
		t.Errorf("visits = %+v", v)
	}
	i := slices.IndexFunc(v.Pages, func(p visits.Page) bool { return p.Path == "/menu" })
	if i < 0 || len(v.Pages) != 2 {
		t.Errorf("pages = %+v", v.Pages)
	}
	var two string
	for _, who := range v.Visitors {
		if who.Views == 2 {
			two = who.Mark
		}
	}
	trail, err := n.VisitTrail(t.Context(), "front", two, "all")
	if err != nil || len(trail.Steps) != 2 || trail.Steps[0].Path != "/" || trail.Steps[1].Path != "/menu" {
		t.Errorf("trail = %+v %v", trail, err)
	}
	_, err = n.VisitTrail(t.Context(), "front", "nobody", "all")
	n.refuses(instance.CodeNotFound, "nobody", err)
	_, err = n.Visits(t.Context(), "front", "1h")
	n.refuses(instance.CodeInvalid, "unknown period", err)

	// The same person has the same fingerprint after a restart, and counting no more
	// keeps what was counted.
	n.shutdown()
	n.boot()
	n.eventually("it still answers after a restart", func() bool { code, _ := fetch(port, "x"); return code == http.StatusOK })
	browse(t, port, "/again", "203.0.113.7")
	n.eventually("the visit goes on", func() bool { return n.visits("front").Total.Views == 4 })
	if v := n.visits("front"); v.Total.Visitors != 2 || v.Total.Visits != 2 {
		t.Errorf("after a restart = %+v", v.Total)
	}
	change(EntrypointRequest{Visits: new(false)})
	browse(t, port, "/", "203.0.113.7")
	if v := n.visits("front"); v.Counting || v.Total.Views != 4 {
		t.Errorf("once it is off: %+v", v.Total)
	}

	// Erasing everything also changes the fingerprints.
	change(EntrypointRequest{Visits: new(true)})
	if plan, err := n.PlanEraseVisits(t.Context(), "front"); err != nil || len(plan.Actions) != 2 {
		t.Errorf("plan = %q %v", plan.Actions, err)
	}
	if err := n.EraseVisits(t.Context(), "front"); err != nil {
		t.Fatal(err)
	}
	if v := n.visits("front"); v.Total.Views > 0 || len(v.Visitors) > 0 || !v.Since.IsZero() {
		t.Errorf("once erased: %+v", v)
	}
	browse(t, port, "/", "203.0.113.7")
	n.eventually("it counts again", func() bool { return n.visits("front").Total.Views == 1 })
	if v := n.visits("front"); v.Visitors[0].Mark == two {
		t.Error("the fingerprint did not change")
	}

	id := n.entrypoint("front").ID
	if err := n.DeleteEntrypoint(t.Context(), "front"); err != nil {
		t.Fatal(err)
	}
	if r, err := n.seen.Report(t.Context(), id, time.Now(), 0); err != nil || r.Total.Views > 0 {
		t.Errorf("after the deletion: %+v %v", r.Total, err)
	}
	if text, err := n.state.Secret(t.Context(), visitKeysKey); err != nil || strings.Contains(text, id) {
		t.Errorf("the key stays: %v", err)
	}
	n.refuses(instance.CodeNotFound, "front", n.EraseVisits(t.Context(), "front"))
}

func TestWhoseVisitsAndRelays(t *testing.T) {
	n := newNode(t)
	site, port := n.site(page), freePort(t)
	n.create("web")
	req := entry("front", "web", port, site)
	for says, list := range map[string]string{"anyone could then choose": "0.0.0.0/0", "nor a network": "fastly"} {
		req.Relays = &[]string{list}
		_, err := n.CreateEntrypoint(t.Context(), req)
		n.refuses(instance.CodeInvalid, says, err)
	}
	req.Relays, req.Uncounted = nil, &[]string{"::/0"}
	_, err := n.CreateEntrypoint(t.Context(), req)
	n.refuses(instance.CodeInvalid, "stop counting", err)

	// A relay that is believed gives the address that is let in; anyone else does not.
	req.Uncounted, req.Allow = nil, &[]string{"203.0.113.7"}
	n.open(req)
	from := func(visitor string) int {
		r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
		r.Header.Set("X-Forwarded-For", visitor)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	if code := from("203.0.113.7"); code != http.StatusNotFound {
		t.Errorf("a stranger chose their address: %d", code)
	}
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Relays: &[]string{"127.0.0.0/8"}}); err != nil {
		t.Fatal(err)
	}
	if code := from("203.0.113.7"); code != http.StatusOK {
		t.Errorf("through the relay: %d", code)
	}
	if code := from("203.0.113.8"); code != http.StatusNotFound {
		t.Errorf("somebody else through the relay: %d", code)
	}

	// Only HTTP has relays.
	tcp := traffic.TCP
	_, err = n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Protocol: &tcp, Host: new(""), Relays: &[]string{"127.0.0.1"}})
	n.refuses(instance.CodeInvalid, "only HTTP says", err)
	e, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Protocol: &tcp, Visits: new(true), Allow: &[]string{}})
	if err != nil || len(e.Spec.Relays) > 0 {
		t.Fatalf("in TCP: %+v %v", e.Spec, err)
	}
	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _ = conn.Read(make([]byte, 1024))
	_ = conn.Close()
	n.eventually("the volume is counted", func() bool {
		v := n.visits("front")
		return v.Total.Visitors == 1 && v.Total.In > 0 && v.Total.Out > 0 && v.Total.Views == 0
	})

	for _, spec := range []store.EntrypointSpec{{Relays: []string{Cloudflare, "10.0.0.1"}}, {Relays: []string{"10.0.0.1", Cloudflare}}} {
		if got := relays(spec); len(got) != len(cloudflareNetworks)+1 {
			t.Errorf("%d networks for %q", len(got), spec.Relays)
		}
	}
}

func TestSettingsOfTheVisits(t *testing.T) {
	n := newNode(t)
	s, err := n.Settings(t.Context())
	if err != nil || s.VisitsMonths != 13 || s.VisitsLimit != 500<<20 || !s.VisitsPlaces {
		t.Errorf("by default: %+v %v", s, err)
	}
	_, err = n.ChangeSettings(t.Context(), SettingsChange{VisitsMonths: new(26)})
	n.refuses(instance.CodeInvalid, "visits are kept", err)
	_, err = n.ChangeSettings(t.Context(), SettingsChange{VisitsLimit: new(int64(1 << 20))})
	n.refuses(instance.CodeInvalid, "10 MiB", err)
	s, err = n.ChangeSettings(t.Context(), SettingsChange{VisitsMonths: new(3), VisitsLimit: new(int64(20 << 20)), VisitsPlaces: new(false)})
	if err != nil || s.VisitsMonths != 3 || s.VisitsLimit != 20<<20 || s.VisitsPlaces {
		t.Errorf("changed: %+v %v", s, err)
	}
}

// The base of the places is downloaded only once somebody is counted, and erased once
// nobody wants the places.
func TestPlacesOfTheVisitors(t *testing.T) {
	n := newNode(t)
	now := time.Now().UTC()
	from := placestest.New(t, now.Format("2006-01"), now.AddDate(0, 0, 1-now.Day()).AddDate(0, -1, 0).Format("2006-01"))
	n.local.Base = places.New(t.TempDir()+"/places", from.URL, slog.New(slog.DiscardHandler))
	site, port := n.site(page), freePort(t)
	n.create("web")
	req := entry("front", "web", port, site)
	req.Relays = &[]string{"127.0.0.1"}
	n.open(req)
	if err := n.counter.wantPlaces(t.Context()); err != nil || len(from.Asked()) > 0 {
		t.Errorf("it was downloaded for nobody: %v", err)
	}
	if _, err := n.ChangeEntrypoint(t.Context(), EntrypointRequest{Name: "front", Visits: new(true)}); err != nil {
		t.Fatal(err)
	}
	n.eventually("the base is there", func() bool { return n.visits("front").Places.Month != "" })
	browse(t, port, "/", "203.0.113.7")
	n.eventually("the place is known", func() bool {
		v := n.visits("front")
		return len(v.Cities) == 1 && v.Cities[0].City == "Paris" && v.Countries[0].Country == "FR" && v.Providers[0].Provider == "Example Télécom"
	})
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{VisitsPlaces: new(false)}); err != nil {
		t.Fatal(err)
	}
	n.eventually("the base is erased", func() bool { return n.local.Base.State().Month == "" })
	if v := n.visits("front"); v.Located || v.Places.Month != "" {
		t.Errorf("places = %+v", v.Places)
	}
}

// What the visits of today alone exceed is no longer counted, until there is room.
func TestNoRoomForTheVisits(t *testing.T) {
	n := newNode(t)
	site, port := n.site(page), freePort(t)
	n.create("web")
	req := entry("front", "web", port, site)
	req.Visits = new(true)
	n.open(req) // by now, the first cleaning is over
	n.counter.mu.Lock()
	n.counter.full = true
	n.counter.mu.Unlock()
	browse(t, port, "/", "")
	// A visit is noted after its answer: what comes next must not find it still on its way.
	n.eventually("the visit is not counted", func() bool {
		if v := n.visits("front"); !v.Full || v.Total.Views > 0 {
			t.Fatalf("without room: %+v", v)
		}
		n.counter.mu.Lock()
		defer n.counter.mu.Unlock()
		return !n.counter.warned.IsZero()
	})
	if err := n.counter.tidyUp(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	browse(t, port, "/next", "")
	n.eventually("it counts again", func() bool { v := n.visits("front"); return !v.Full && v.Total.Views == 1 })
	if err := n.counter.tidyUp(t.Context(), false); err != nil {
		t.Fatal(err)
	}
}
