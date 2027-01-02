package visits

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

var (
	zone  = time.FixedZone("here", 2*60*60)
	paris = traffic.Place{Country: "FR", City: "Paris", Provider: "Orange"}
	nice  = traffic.Place{Country: "FR", City: "Nice", Provider: "Free"}
	rome  = traffic.Place{Country: "IT", City: "Rome", Provider: "TIM"}
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, aside, err := Open(t.Context(), filepath.Join(t.TempDir(), "visits.db"))
	if err != nil || aside != "" {
		t.Fatal(aside, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func (s *Store) add(t *testing.T, now time.Time, seen traffic.Visits) {
	t.Helper()
	if err := s.Add(t.Context(), now, seen); err != nil {
		t.Fatal(err)
	}
}

func (s *Store) report(t *testing.T, entrypoint string, now time.Time, days int) Report {
	t.Helper()
	out, err := s.Report(t.Context(), entrypoint, now, days)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func view(mark string, place traffic.Place, at time.Time, path string) traffic.View {
	return traffic.View{Guest: traffic.Guest{Entrypoint: "e", Mark: mark, Place: place}, Time: at, Path: path}
}

func TestReport(t *testing.T) {
	s := newStore(t)
	// In UTC, this is still the day before.
	midnight := time.Date(2027, 1, 10, 0, 0, 0, 0, zone)
	now := midnight.Add(15 * time.Hour)
	s.add(t, now, traffic.Visits{
		Views: []traffic.View{
			view("a", paris, midnight.AddDate(0, 0, -20), "/"), // before the period
			view("a", paris, midnight.Add(-10*time.Minute), "/"),
			view("a", paris, midnight.Add(5*time.Minute), "/shop"), // the same visit, on another day
			view("a", paris, midnight.Add(40*time.Minute), "/"),    // another one
			view("b", nice, midnight.Add(time.Hour), "/"),
			view("c", rome, midnight.AddDate(0, 0, -3), "/shop"),
		},
		Apart: map[string]traffic.Apart{"e": {Robots: 3, Errors: 2, Files: 1}},
	})
	s.add(t, now, traffic.Visits{Apart: map[string]traffic.Apart{"e": {Robots: 1}, "other": {Files: 9}}})

	got := s.report(t, "e", now, 7)
	if got.Total != (Count{Visitors: 3, Visits: 4, Views: 5}) {
		t.Errorf("total: %+v", got.Total)
	}
	if got.Today != (Count{Visitors: 2, Visits: 2, Views: 3}) {
		t.Errorf("today: %+v", got.Today)
	}
	if got.Apart != (traffic.Apart{Robots: 4, Errors: 2, Files: 1}) {
		t.Errorf("apart: %+v", got.Apart)
	}
	if len(got.Days) != 7 || got.Days[0].Date != "2027-01-04" || got.Days[6].Date != "2027-01-10" || got.Days[6].Views != 3 || got.Days[5].Views != 1 || got.Days[4].Views != 0 {
		t.Errorf("days: %+v", got.Days)
	}
	if len(got.Countries) != 2 || got.Countries[0].Country != "FR" || got.Countries[0].Visitors != 2 || got.Countries[0].Views != 4 {
		t.Errorf("countries: %+v", got.Countries)
	}
	if len(got.Cities) != 3 || got.Cities[0].City != "Paris" || got.Cities[0].Country != "FR" || len(got.Providers) != 3 || got.Providers[0].Provider != "Orange" {
		t.Errorf("cities and providers: %+v %+v", got.Cities, got.Providers)
	}
	if len(got.Pages) != 2 || got.PagesSeen != 2 || got.Pages[0].Path != "/" || got.Pages[0].Visitors != 2 || got.Pages[0].Views != 3 || got.Pages[1].Visitors != 2 {
		t.Errorf("pages: %+v", got.Pages)
	}
	if len(got.Visitors) != 3 || got.Visitors[0].Mark != "b" || got.Visitors[1].Mark != "a" || got.Visitors[1].Visits != 2 || !got.Visitors[1].First.Equal(midnight.AddDate(0, 0, -20)) {
		t.Errorf("visitors: %+v", got.Visitors)
	}
	if len(got.Latest) != 5 || got.Latest[0].Path != "/" || got.Latest[0].Place != nice || got.Latest[4].Mark != "c" {
		t.Errorf("latest: %+v", got.Latest)
	}
	if !got.Since.Equal(midnight.AddDate(0, 0, -20)) {
		t.Errorf("since: %s", got.Since)
	}
	if all := s.report(t, "e", now, 0); len(all.Days) != 21 || all.Total != (Count{Visitors: 3, Visits: 5, Views: 6}) {
		t.Errorf("everything: %d days, %+v", len(all.Days), all.Total)
	}
	if none := s.report(t, "nobody", now, 0); len(none.Days) != 1 || none.Total != (Count{}) || !none.Since.IsZero() {
		t.Errorf("nothing yet: %+v", none)
	}

	who, steps, more, err := s.Trail(t.Context(), "e", "a", now, 7)
	if err != nil || more || len(steps) != 3 || steps[0].Path != "/" || steps[1].Path != "/shop" || !steps[0].Begins || steps[1].Begins || !steps[2].Begins {
		t.Errorf("trail: %+v %v %v", steps, more, err)
	}
	if who.Place != paris || who.Count != (Count{Visitors: 1, Visits: 2, Views: 3}) {
		t.Errorf("who: %+v", who)
	}
	if _, _, _, err := s.Trail(t.Context(), "other", "a", now, 7); err != ErrUnknown { //nolint:errorlint // it comes as it is
		t.Errorf("the visitor of another entrypoint: %v", err)
	}
}

func TestVolumes(t *testing.T) {
	s, now := newStore(t), time.Date(2027, 1, 10, 12, 0, 0, 0, zone)
	flow := func(at time.Time, sessions int, in, out uint64) traffic.Flow {
		return traffic.Flow{Guest: traffic.Guest{Entrypoint: "e", Mark: "a", Place: paris}, Time: at, Sessions: sessions, In: in, Out: out}
	}
	s.add(t, now, traffic.Visits{Flows: []traffic.Flow{flow(now, 1, 0, 0), flow(now.Add(time.Minute), 0, 10, 20), flow(now.Add(time.Hour), 1, 1, 2)}})
	if got := s.report(t, "e", now, 7); got.Total != (Count{Visitors: 1, Visits: 2, In: 11, Out: 22}) || got.Countries[0].Out != 22 {
		t.Errorf("volumes: %+v", got)
	}
}

func TestAPlaceKnownLater(t *testing.T) {
	s, now := newStore(t), time.Date(2027, 1, 10, 12, 0, 0, 0, zone)
	s.add(t, now, traffic.Visits{Views: []traffic.View{view("a", traffic.Place{}, now, "/")}})
	s.add(t, now, traffic.Visits{Views: []traffic.View{view("a", paris, now.Add(time.Minute), "/")}})
	s.add(t, now, traffic.Visits{Views: []traffic.View{view("a", traffic.Place{}, now.Add(2*time.Minute), "/")}})
	if got := s.report(t, "e", now, 7); len(got.Visitors) != 1 || got.Visitors[0].Place != paris {
		t.Errorf("visitors: %+v", got.Visitors)
	}
}

func TestTidy(t *testing.T) {
	s, now := newStore(t), time.Date(2027, 1, 10, 12, 0, 0, 0, zone)
	everyone := func(string) bool { return true }
	var seen traffic.Visits
	for day := range 100 {
		for i := range 20 {
			seen.Views = append(seen.Views, view(fmt.Sprint(day, "-", i), paris, now.AddDate(0, 0, -day), fmt.Sprintf("/%d/%d", day, i)))
		}
	}
	gone := view("x", paris, now, "/")
	gone.Entrypoint = "gone"
	seen.Views = append(seen.Views, gone)
	s.add(t, now, seen)

	size, err := s.Tidy(t.Context(), now, 2, 1<<30, func(id string) bool { return id != "gone" })
	if err != nil {
		t.Fatal(err)
	}
	if got := s.report(t, "e", now, 0); len(got.Days) != 62 || got.Total.Visitors != 62*20 || got.PagesSeen != 62*20 {
		t.Errorf("after two months: %d days, %+v", len(got.Days), got.Total)
	}
	if got := s.report(t, "gone", now, 0); got.Total.Visitors != 0 {
		t.Errorf("an entrypoint that is gone: %+v", got.Total)
	}
	after, err := s.Tidy(t.Context(), now, 2, size/2, everyone)
	if err != nil || after > size/2 {
		t.Errorf("%d bytes of %d: %v", after, size/2, err)
	}
	if got := s.report(t, "e", now, 0); len(got.Days) < 10 || len(got.Days) > 50 {
		t.Errorf("with half of the room: %d days", len(got.Days))
	}
	if _, err := s.Tidy(t.Context(), now, 2, 0, everyone); err != nil {
		t.Fatal(err)
	}
	if got := s.report(t, "e", now, 0); len(got.Days) != 1 || got.Total.Visitors != 20 {
		t.Errorf("without room: today goes too: %+v", got.Total)
	}
	if err := s.Erase(t.Context(), "e"); err != nil {
		t.Fatal(err)
	}
	if got := s.report(t, "e", now, 0); got.Total.Visitors != 0 || len(got.Latest) != 0 {
		t.Errorf("once erased: %+v", got)
	}
}

func TestACrowdOfRobots(t *testing.T) {
	s, now := newStore(t), time.Date(2027, 1, 10, 12, 0, 0, 0, zone)
	s.crowd = 100
	s.add(t, now, traffic.Visits{Views: []traffic.View{view("known", paris, now, "/")}})
	if _, err := s.db.ExecContext(t.Context(), `WITH RECURSIVE n(i) AS (SELECT 1000 UNION ALL SELECT i + 1 FROM n WHERE i < 1000 + ?)
		INSERT INTO days SELECT 1, ?, i, 1, 1, 0, 0 FROM n`, s.crowd, dayOf(now)); err != nil {
		t.Fatal(err)
	}
	s.add(t, now, traffic.Visits{Views: []traffic.View{view("new", paris, now, "/"), view("known", paris, now.Add(time.Minute), "/")}})
	if got := s.report(t, "e", now, 7); got.Apart.Robots != 1 || len(got.Visitors) != 1 || got.Visitors[0].Views != 2 {
		t.Errorf("visitors: %+v, %+v", got.Visitors, got.Apart)
	}
}

func TestAnUnreadableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "visits.db")
	if err := os.WriteFile(path, []byte("this is no database, whatever its name says"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, aside, err := Open(t.Context(), path)
	if err != nil || aside == "" {
		t.Fatalf("%q %v", aside, err)
	}
	_ = s.Close()
}

// BenchmarkReport reads a year of a busy site: 3 million pages, 300,000 visitors.
func BenchmarkReport(b *testing.B) {
	s, _, err := Open(b.Context(), filepath.Join(b.TempDir(), "visits.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, zone)
	for _, sql := range []string{
		`INSERT INTO entrypoints VALUES (1, 'e')`,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 300000)
			INSERT INTO visitors SELECT i, 1, printf('%016x', i), 'C' || (i % 90), 'city ' || (i % 5000), 'provider ' || (i % 900), 0, i FROM n`,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2000) INSERT INTO pages SELECT i, 1, '/page/' || i FROM n`,
		fmt.Sprintf(`WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM n WHERE i < 2999999)
			INSERT INTO views SELECT 1 + (i / 5 * 7919) %% 300000, (%d - 364 + i / 8220) * 86400000 + i %% 8220 * 10000, 1 + i %% 2000, 1, %[1]d - 364 + i / 8220, i %% 5 = 0 FROM n`, dayOf(now)),
		`INSERT INTO days SELECT entrypoint, day, visitor, sum(began), count(*), 0, 0 FROM views GROUP BY 1, 2, 3`,
	} {
		if _, err := s.db.ExecContext(b.Context(), sql); err != nil {
			b.Fatal(err)
		}
	}
	if size, err := s.Size(b.Context()); err == nil {
		b.Logf("%d MiB", size>>20)
	}
	for _, days := range []int{7, 30, 365} {
		b.Run(fmt.Sprint(days, " days"), func(b *testing.B) {
			for b.Loop() {
				if _, err := s.Report(b.Context(), "e", now, days); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	b.Run("writing", func(b *testing.B) {
		var seen traffic.Visits
		for i := range 1000 {
			seen.Views = append(seen.Views, view(fmt.Sprintf("%016x", 1+i*17), paris, now.Add(time.Duration(i)*time.Second), fmt.Sprint("/page/", i)))
		}
		for b.Loop() {
			if err := s.Add(b.Context(), now, seen); err != nil {
				b.Fatal(err)
			}
		}
	})
}
