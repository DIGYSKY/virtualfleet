package metrics

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, aside, err := Open(t.Context(), filepath.Join(t.TempDir(), "metrics.db"))
	if err != nil || aside != "" {
		t.Fatal(aside, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func (s *Store) add(t *testing.T, at time.Time, subject string, value float64) {
	t.Helper()
	if err := s.Add(t.Context(), at, []Sample{{subject, CPU, value}}); err != nil {
		t.Fatal(err)
	}
}

func (s *Store) read(t *testing.T, subject string, from, to time.Time) History {
	t.Helper()
	h, err := s.Read(t.Context(), subject, from, to)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestEachPeriodHasItsDetail(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	s.add(t, now, "node", 1)
	for _, c := range []struct {
		back, until, step time.Duration
	}{
		{time.Hour, 0, 15 * time.Second},
		{24 * time.Hour, 0, 5 * time.Minute},
		{30 * 24 * time.Hour, 0, 2 * time.Hour},
		{365 * 24 * time.Hour, 0, 24 * time.Hour},
		{25 * time.Hour, 24 * time.Hour, 5 * time.Minute},            // an hour of yesterday
		{241 * time.Hour, 240 * time.Hour, 2 * time.Hour},            // an hour ten days ago
		{1000 * 24 * time.Hour, 0, 24 * time.Hour},                   // more than a chart shows
		{100*24*time.Hour + 1, 100 * 24 * time.Hour, 24 * time.Hour}, // an instant long ago
	} {
		h := s.read(t, "node", now.Add(-c.back), now.Add(-c.until))
		if h.Step != c.step {
			t.Errorf("from %s ago to %s ago: step = %s, want %s", c.back, c.until, h.Step, c.step)
		}
	}
}

func TestMeanPeakAndHoles(t *testing.T) {
	s := newStore(t)
	start := time.Now().Truncate(5 * time.Minute).Add(-20 * time.Minute)
	for i, v := range []float64{1, 2, 6} {
		s.add(t, start.Add(time.Duration(i)*Interval), "node", v)
	}
	s.add(t, start.Add(10*time.Minute), "node", 4)
	s.add(t, start, "other", 100)

	h := s.read(t, "node", start.Add(-3*time.Hour), start.Add(12*time.Minute))
	if len(h.Series) != 1 || h.Step != 5*time.Minute {
		t.Fatalf("history = %+v", h)
	}
	mean, peak := h.Series[0].Mean, h.Series[0].Peak
	n := len(mean)
	if n != 39 || math.Abs(mean[n-3]-3) > 1e-9 || peak[n-3] != 6 || !math.IsNaN(mean[n-2]) || mean[n-1] != 4 {
		t.Errorf("%d points, means = %v, peaks = %v", n, mean[n-3:], peak[n-3:])
	}
	if at := h.From.Add(time.Duration(n-3) * h.Step); !at.Equal(start) {
		t.Errorf("the first measure is at %s, want %s", at, start)
	}
}

func TestEverything(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	if h := s.read(t, "node", time.Time{}, now); len(h.Series) != 0 {
		t.Errorf("without any measure: %+v", h)
	}
	s.add(t, now.Add(-1000*24*time.Hour), "node", 1)
	s.add(t, now, "node", 2)
	h := s.read(t, "node", time.Time{}, now)
	if len(h.Series) != 1 || len(h.Series[0].Mean) != 1001 {
		t.Errorf("history = %+v", h)
	}
}

func TestPrune(t *testing.T) {
	s := newStore(t)
	now := time.Now()
	count := func(where string) (n int) {
		if err := s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM "+where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	s.add(t, now, "node", 1)
	s.add(t, now.Add(-3*time.Hour), "node", 1)
	s.add(t, now.Add(-100*24*time.Hour), "node", 1)
	s.add(t, now.Add(-400*24*time.Hour), "gone", 1)

	if err := s.Prune(t.Context(), now, 365*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if n := count("series"); n != 1 {
		t.Errorf("%d series left, want 1", n)
	}
	if n := count("points WHERE step = 15"); n != 1 {
		t.Errorf("%d fine points left, want 1", n)
	}
	h := s.read(t, "node", now.Add(-101*24*time.Hour), now)
	if math.IsNaN(h.Series[0].Mean[1]) {
		t.Error("the measure of 100 days ago is gone")
	}
	if err := s.Prune(t.Context(), now, 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	h = s.read(t, "node", now.Add(-101*24*time.Hour), now)
	if !math.IsNaN(h.Series[0].Mean[1]) {
		t.Error("the measure of 100 days ago is still there")
	}
}

func TestAnUnreadableHistoryIsPutAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics.db")
	if err := os.WriteFile(path, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	s, aside, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := os.Stat(aside); err != nil {
		t.Error(err)
	}
	s.add(t, time.Now(), "node", 1)
}

func TestTheHistorySurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "metrics.db")
	now := time.Now()
	for range 2 {
		s, _, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		s.add(t, now, "node", 1)
		if h := s.read(t, "node", now.Add(-time.Hour), now); len(h.Series) != 1 {
			t.Errorf("history = %+v", h)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func BenchmarkAdd(b *testing.B) {
	s, _, err := Open(b.Context(), filepath.Join(b.TempDir(), "metrics.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	var samples []Sample
	for i := range 50 {
		for _, m := range []Metric{CPU, Memory, NetworkIn, NetworkOut, DiskRead, DiskWrite} {
			samples = append(samples, Sample{"ctr/" + string(rune('a'+i)), m, 1})
		}
	}
	now := time.Now()
	for i := range b.N {
		if err := s.Add(b.Context(), now.Add(time.Duration(i)*Interval), samples); err != nil {
			b.Fatal(err)
		}
	}
}
