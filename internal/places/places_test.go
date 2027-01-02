package places

import (
	"log/slog"
	"net/netip"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/places/placestest"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

func find(b *Base, address string) traffic.Place { return b.Find(netip.MustParseAddr(address)) }

func files(t *testing.T, b *Base) []string {
	t.Helper()
	all, err := os.ReadDir(b.dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, f := range all {
		out = append(out, f.Name())
	}
	return out
}

func TestPlacesOfTheMonth(t *testing.T) {
	site := placestest.New(t, "2026-12")
	now := time.Date(2027, 1, 1, 3, 0, 0, 0, time.UTC)
	b := New(t.TempDir()+"/places", site.URL, slog.New(slog.DiscardHandler))
	b.now = func() time.Time { return now }
	refresh := func() []string { b.Refresh(t.Context(), true); return site.Asked() }

	if got := find(b, "203.0.113.7"); got != (traffic.Place{}) {
		t.Errorf("without a base: %+v", got)
	}
	// The one of January is not there yet.
	if asked := refresh(); !slices.Equal(asked, []string{"/dbip-asn-lite-2027-01.mmdb.gz", "/dbip-asn-lite-2026-12.mmdb.gz", "/dbip-city-lite-2026-12.mmdb.gz"}) {
		t.Errorf("asked = %q", asked)
	}
	if s := b.State(); s.Month != "2026-12" || s.Loading || s.Failure != "" {
		t.Fatalf("state = %+v", s)
	}
	paris := traffic.Place{Country: "FR", City: "Paris", Provider: "Example Télécom"}
	for address, want := range map[string]traffic.Place{
		"203.0.113.7": paris, "::ffff:203.0.113.7": paris,
		"2a01:4f8::1": {Country: "NO", City: "Oslo", Provider: "Nordic Example"},
		"9.9.9.9":     {}, "192.168.1.4": {Country: traffic.LocalNetwork}, "fe80::1%eth0": {Country: traffic.LocalNetwork}, "127.0.0.1": {Country: traffic.LocalNetwork},
	} {
		if got := find(b, address); got != want {
			t.Errorf("%s: %+v, want %+v", address, got, want)
		}
	}

	if asked := refresh(); len(asked) > 0 {
		t.Errorf("asked again at once: %q", asked)
	}
	now = now.Add(again)
	if asked := refresh(); len(asked) != 1 {
		t.Errorf("asked = %q, want the next one only", asked)
	}

	// A damaged one does not replace the one that works.
	site.Publish("2027-01")
	site.Break(true)
	now = now.Add(again)
	refresh()
	if s := b.State(); s.Month != "2026-12" || s.Failure == "" || find(b, "203.0.113.7") != paris || len(files(t, b)) != 2 {
		t.Errorf("state = %+v, files = %q", s, files(t, b))
	}
	site.Break(false)
	now = now.Add(retry)
	refresh()
	if s := b.State(); s.Month != "2027-01" || s.Failure != "" || find(b, "203.0.113.7") != paris {
		t.Errorf("state = %+v", s)
	}
	if got := files(t, b); !slices.Equal(got, []string{"dbip-asn-lite-2027-01.mmdb", "dbip-city-lite-2027-01.mmdb"}) {
		t.Errorf("files = %q", got)
	}

	// Another run finds it again, without the network.
	b.Close()
	if asked := refresh(); len(asked) > 0 || b.State().Month != "2027-01" || find(b, "203.0.113.7") != paris {
		t.Errorf("after a restart: asked %q, state %+v", asked, b.State())
	}
	b.Refresh(t.Context(), false)
	if got := files(t, b); len(got) > 0 || b.State() != (traffic.PlacesState{}) || find(b, "203.0.113.7") != (traffic.Place{}) {
		t.Errorf("unwanted: files %q, state %+v", got, b.State())
	}
}

func TestNoBaseToDownload(t *testing.T) {
	site := placestest.New(t)
	b := New(t.TempDir(), site.URL, slog.New(slog.DiscardHandler))
	b.Refresh(t.Context(), true)
	if s := b.State(); s.Month != "" || s.Failure == "" || s.Loading {
		t.Errorf("state = %+v", s)
	}
	site.Asked()
	b.Refresh(t.Context(), true)
	if asked := site.Asked(); len(asked) > 0 {
		t.Errorf("asked again at once: %q", asked)
	}
}
