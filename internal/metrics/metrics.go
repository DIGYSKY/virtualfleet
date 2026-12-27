// Package metrics keeps the history of the measures, apart from the state
// (ADR-0014). It can be lost without consequence.
package metrics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"time"

	_ "modernc.org/sqlite" // the driver
)

// Metric is what a series measures.
type Metric string

// The metrics. Rates are in bytes per second.
const (
	CPU        Metric = "cpu"    // cores in use
	Memory     Metric = "memory" // bytes, without the cache
	NetworkIn  Metric = "network_in"
	NetworkOut Metric = "network_out"
	DiskRead   Metric = "disk_read"
	DiskWrite  Metric = "disk_write"
	Used       Metric = "used" // bytes of a storage

	// Of an entrypoint, with its network.
	Requests Metric = "requests" // per second
	Errors   Metric = "errors"   // per second
	Active   Metric = "active"   // requests in progress or waiting
	Latency  Metric = "latency"  // seconds that 95 % of the requests do not exceed
)

// tier is one level of detail. Every sample goes into all of them.
type tier struct {
	step time.Duration
	keep time.Duration // 0 for the duration the user chose
}

var tiers = []tier{
	{15 * time.Second, 2 * time.Hour},
	{5 * time.Minute, 8 * 24 * time.Hour},
	{2 * time.Hour, 32 * 24 * time.Hour},
	{24 * time.Hour, 0},
}

// Interval is the time between two samples: the finest level of detail.
const Interval = 15 * time.Second

// maxPoints is what a chart can show.
const maxPoints = 400

// Sample is one measure of one subject.
type Sample struct {
	Subject string
	Metric  Metric
	Value   float64
}

// Series is a metric at regular times. NaN marks a time without any measure.
type Series struct {
	Metric Metric
	Mean   []float64
	Peak   []float64
}

// History holds series that share their times: From, From+Step…
type History struct {
	From   time.Time
	Step   time.Duration
	Series []Series
}

const schema = `
CREATE TABLE IF NOT EXISTS series (
    id      INTEGER PRIMARY KEY,
    subject TEXT NOT NULL,
    metric  TEXT NOT NULL,
    UNIQUE (subject, metric)
) STRICT;

CREATE TABLE IF NOT EXISTS points (
    series INTEGER NOT NULL,
    step   INTEGER NOT NULL,
    at     INTEGER NOT NULL,
    n      INTEGER NOT NULL,
    mean   REAL    NOT NULL,
    peak   REAL    NOT NULL,
    PRIMARY KEY (series, step, at)
) STRICT, WITHOUT ROWID;

PRAGMA user_version = 1;`

// Store is the history on disk.
type Store struct{ db *sql.DB }

// Open opens the history, creating it as needed. A file that cannot be read is
// put aside and its new path returned: it must not keep the server from starting.
func Open(ctx context.Context, path string) (s *Store, aside string, err error) {
	if s, err = open(ctx, path); err == nil {
		return s, "", nil
	}
	aside = path + ".unreadable-" + time.Now().UTC().Format("20060102T150405")
	if moved := os.Rename(path, aside); moved != nil {
		return nil, "", errors.Join(err, moved)
	}
	for _, suffix := range []string{"-wal", "-shm"} { // they belong to the old file
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, "", err
		}
	}
	s, err = open(ctx, path)
	return s, aside, err
}

func open(ctx context.Context, path string) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // the path comes from the administrator
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: url.Values{
		// Losing the last samples in a power cut is fine: NORMAL spares the disk.
		"_pragma": {"busy_timeout(5000)", "auto_vacuum(incremental)", "journal_mode(WAL)", "synchronous(NORMAL)"},
		"_txlock": {"immediate"},
	}.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var version int
	err = db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version)
	if err == nil && version > 1 {
		err = fmt.Errorf("written by a newer VirtualFleet")
	}
	if err == nil {
		_, err = db.ExecContext(ctx, schema)
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open history %s: %w", path, err), db.Close())
	}
	return &Store{db}, nil
}

// Close ends the use of the history.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("history: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback() // err is the useful one
		return fmt.Errorf("history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("history: %w", err)
	}
	return nil
}

// Add records samples taken together.
func (s *Store) Add(ctx context.Context, at time.Time, samples []Sample) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		create, err := tx.PrepareContext(ctx, `INSERT INTO series (subject, metric) VALUES (?, ?) ON CONFLICT DO NOTHING`)
		if err != nil {
			return err
		}
		defer func() { _ = create.Close() }()
		add, err := tx.PrepareContext(ctx, `INSERT INTO points (series, step, at, n, mean, peak)
			SELECT id, ?1, ?2, 1, ?3, ?3 FROM series WHERE subject = ?4 AND metric = ?5
			ON CONFLICT DO UPDATE SET n = n + 1, mean = mean + (excluded.mean - mean) / (n + 1), peak = max(peak, excluded.peak)`)
		if err != nil {
			return err
		}
		defer func() { _ = add.Close() }()
		for _, sample := range samples {
			if math.IsNaN(sample.Value) || math.IsInf(sample.Value, 0) {
				continue
			}
			if _, err := create.ExecContext(ctx, sample.Subject, sample.Metric); err != nil {
				return err
			}
			for _, t := range tiers {
				if _, err := add.ExecContext(ctx, seconds(t.step), floor(at, t.step), sample.Value, sample.Subject, sample.Metric); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func seconds(d time.Duration) int64 { return int64(d / time.Second) }

func floor(at time.Time, step time.Duration) int64 {
	s := seconds(step)
	return at.Unix() / s * s
}

// Read returns the history of a subject between two times. It picks the finest
// detail that is still kept at the first one and that a chart can show. A zero
// from means everything.
func (s *Store) Read(ctx context.Context, subject string, from, to time.Time) (History, error) {
	chosen := tiers[len(tiers)-1]
	if from.IsZero() {
		first, err := s.first(ctx, subject, chosen.step, to)
		if err != nil {
			return History{}, err
		}
		from = first
	} else {
		for _, t := range tiers {
			if t.keep > 0 && time.Since(from) <= t.keep && to.Sub(from)/t.step <= maxPoints {
				chosen = t
				break
			}
		}
	}
	start, step := floor(from, chosen.step), seconds(chosen.step)
	out := History{From: time.Unix(start, 0).UTC(), Step: chosen.step}
	size := (floor(to, chosen.step)-start)/step + 1
	if size < 1 {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT metric, at, mean, peak FROM points JOIN series ON series.id = points.series
		WHERE subject = ? AND step = ? AND at BETWEEN ? AND ? ORDER BY metric, at`, subject, step, start, start+(size-1)*step)
	if err != nil {
		return out, fmt.Errorf("history: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var metric Metric
		var at int64
		var mean, peak float64
		if err := rows.Scan(&metric, &at, &mean, &peak); err != nil {
			return out, fmt.Errorf("history: %w", err)
		}
		if n := len(out.Series); n == 0 || out.Series[n-1].Metric != metric {
			out.Series = append(out.Series, Series{Metric: metric, Mean: empty(size), Peak: empty(size)})
		}
		current := out.Series[len(out.Series)-1]
		current.Mean[(at-start)/step], current.Peak[(at-start)/step] = mean, peak
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("history: %w", err)
	}
	return out, nil
}

func empty(size int64) []float64 {
	out := make([]float64, size)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

func (s *Store) first(ctx context.Context, subject string, step time.Duration, otherwise time.Time) (time.Time, error) {
	var at sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT min(at) FROM points WHERE step = ? AND series IN (SELECT id FROM series WHERE subject = ?)`,
		seconds(step), subject).Scan(&at)
	if err != nil {
		return time.Time{}, fmt.Errorf("history: %w", err)
	}
	if !at.Valid {
		return otherwise, nil
	}
	return time.Unix(at.Int64, 0), nil
}

// Prune forgets what is older than keep, and the details that are no longer
// needed before that.
func (s *Store) Prune(ctx context.Context, now time.Time, keep time.Duration) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		for _, t := range tiers {
			kept := keep
			if t.keep > 0 {
				kept = min(keep, t.keep)
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM points WHERE series IN (SELECT id FROM series) AND step = ? AND at < ?`,
				seconds(t.step), floor(now.Add(-kept), t.step))
			if err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM series WHERE NOT EXISTS (SELECT 1 FROM points WHERE points.series = series.id)`)
		return err
	})
	if err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `PRAGMA incremental_vacuum`); err != nil {
		return fmt.Errorf("history: %w", err)
	}
	return nil
}
