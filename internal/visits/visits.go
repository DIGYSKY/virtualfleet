// Package visits keeps what the visitors of the entrypoints did, apart from the state
// (ADR-0073). It can be lost without consequence.
package visits

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	_ "modernc.org/sqlite" // the driver

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

const (
	// Pause is the silence after which a visitor who comes back begins another visit.
	Pause = 30 * time.Minute

	// maxADay bounds the visitors that an entrypoint counts in a day: a crowd of robots
	// must not take the room of everything else.
	maxADay = 100_000

	daySeconds = 24 * 60 * 60
)

// A day is a number, in the time zone of the server: what people mean by "today".
const schema = `
CREATE TABLE IF NOT EXISTS entrypoints (
    id   INTEGER PRIMARY KEY,
    uuid TEXT NOT NULL UNIQUE
) STRICT;

CREATE TABLE IF NOT EXISTS visitors (
    id         INTEGER PRIMARY KEY,
    entrypoint INTEGER NOT NULL,
    mark       TEXT    NOT NULL,
    country    TEXT    NOT NULL,
    city       TEXT    NOT NULL,
    provider   TEXT    NOT NULL,
    first      INTEGER NOT NULL,
    last       INTEGER NOT NULL,
    UNIQUE (entrypoint, mark)
) STRICT;

CREATE TABLE IF NOT EXISTS pages (
    id         INTEGER PRIMARY KEY,
    entrypoint INTEGER NOT NULL,
    path       TEXT    NOT NULL,
    UNIQUE (entrypoint, path)
) STRICT;

CREATE TABLE IF NOT EXISTS views (
    visitor    INTEGER NOT NULL,
    at         INTEGER NOT NULL,
    page       INTEGER NOT NULL,
    entrypoint INTEGER NOT NULL,
    day        INTEGER NOT NULL,
    began      INTEGER NOT NULL,
    PRIMARY KEY (visitor, at, page)
) STRICT, WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS views_by_day ON views (entrypoint, day, at, visitor, page, began);

CREATE TABLE IF NOT EXISTS days (
    entrypoint INTEGER NOT NULL,
    day        INTEGER NOT NULL,
    visitor    INTEGER NOT NULL,
    visits     INTEGER NOT NULL,
    views      INTEGER NOT NULL,
    bytes_in   INTEGER NOT NULL,
    bytes_out  INTEGER NOT NULL,
    PRIMARY KEY (entrypoint, day, visitor)
) STRICT, WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS apart (
    entrypoint INTEGER NOT NULL,
    day        INTEGER NOT NULL,
    robots     INTEGER NOT NULL,
    errors     INTEGER NOT NULL,
    files      INTEGER NOT NULL,
    PRIMARY KEY (entrypoint, day)
) STRICT, WITHOUT ROWID;

PRAGMA user_version = 1;`

// Store is the history on disk.
type Store struct {
	db    *sql.DB // one connection, which writes
	reads *sql.DB // a long report must not hold the writes back
	crowd int64   // maxADay, lower in a test
}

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
	connect := func(lock string, more ...string) (*sql.DB, error) {
		dsn := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: url.Values{
			// Losing the last visits in a power cut is fine: NORMAL spares the disk.
			"_pragma": append([]string{"busy_timeout(5000)", "auto_vacuum(incremental)", "journal_mode(WAL)", "synchronous(NORMAL)"}, more...),
			"_txlock": {lock},
		}.Encode()}
		return sql.Open("sqlite", dsn.String())
	}
	db, err := connect("immediate")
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
	var reads *sql.DB
	if err == nil {
		reads, err = connect("deferred", "query_only(1)", "temp_store(memory)")
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open visits %s: %w", path, err), db.Close())
	}
	reads.SetMaxOpenConns(2)
	return &Store{db, reads, maxADay}, nil
}

// Close ends the use of the history.
func (s *Store) Close() error { return errors.Join(s.reads.Close(), s.db.Close()) }

func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("visits: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback() // err is the useful one
		return fmt.Errorf("visits: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("visits: %w", err)
	}
	return nil
}

// dayOf numbers the day of a moment, in its time zone.
func dayOf(at time.Time) int64 {
	y, m, d := at.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / daySeconds
}

// dateOf is the date of a day.
func dateOf(day int64) string { return time.Unix(day*daySeconds, 0).UTC().Format(time.DateOnly) }

// batch writes what came together.
type batch struct {
	ctx     context.Context //nolint:containedctx // it ends with the batch
	tx      *sql.Tx
	zone    *time.Location
	known   map[string]int64   // entrypoints by ID
	crowded map[[2]int64]int64 // the visitors of each entrypoint, each day
	most    int64              // of them in a day
}

func (b *batch) entrypoint(id string) (int64, error) {
	if known, ok := b.known[id]; ok {
		return known, nil
	}
	var out int64
	err := b.tx.QueryRowContext(b.ctx, `INSERT INTO entrypoints (uuid) VALUES (?) ON CONFLICT DO UPDATE SET uuid = uuid RETURNING id`, id).Scan(&out)
	b.known[id] = out
	return out, err
}

// visitor finds who came, and says whether they begin another visit.
func (b *batch) visitor(entrypoint int64, guest traffic.Guest, at time.Time) (id int64, began bool, err error) {
	var last int64
	now := at.UnixMilli()
	err = b.tx.QueryRowContext(b.ctx, `SELECT id, last FROM visitors WHERE entrypoint = ? AND mark = ?`, entrypoint, guest.Mark).Scan(&id, &last)
	place := guest.Place
	if errors.Is(err, sql.ErrNoRows) {
		err = b.tx.QueryRowContext(b.ctx, `INSERT INTO visitors (entrypoint, mark, country, city, provider, first, last) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			entrypoint, guest.Mark, place.Country, place.City, place.Provider, now, now).Scan(&id)
		return id, true, err
	}
	if err != nil {
		return 0, false, err
	}
	// The place comes from the last address base: the first visit may have come before it.
	_, err = b.tx.ExecContext(b.ctx, `UPDATE visitors SET last = max(last, ?1),
			country = iif(?2 = '', country, ?2), city = iif(?2 = '', city, ?3), provider = iif(?2 = '', provider, ?4) WHERE id = ?5`,
		now, place.Country, place.City, place.Provider, id)
	return id, now-last >= Pause.Milliseconds(), err
}

// crowd says whether an entrypoint already has too many visitors that day to take a
// new one.
func (b *batch) crowd(entrypoint, day int64, mark string) (bool, error) {
	at := [2]int64{entrypoint, day}
	n, known := b.crowded[at]
	if !known {
		if err := b.tx.QueryRowContext(b.ctx, `SELECT count(*) FROM days WHERE entrypoint = ? AND day = ?`, entrypoint, day).Scan(&n); err != nil {
			return false, err
		}
		b.crowded[at] = n
	}
	if n < b.most {
		return false, nil
	}
	var there bool
	err := b.tx.QueryRowContext(b.ctx, `SELECT EXISTS (SELECT 1 FROM days JOIN visitors ON visitors.id = days.visitor
		WHERE days.entrypoint = ? AND day = ? AND visitors.entrypoint = ? AND mark = ?)`, entrypoint, day, entrypoint, mark).Scan(&there)
	return !there, err
}

// came adds to the day of a visitor. It returns no visitor once there are too many.
func (b *batch) came(guest traffic.Guest, at time.Time, views int, in, out uint64) (entrypoint, visitor, day int64, began bool, err error) {
	day = dayOf(at.In(b.zone))
	if entrypoint, err = b.entrypoint(guest.Entrypoint); err != nil {
		return 0, 0, 0, false, err
	}
	full, err := b.crowd(entrypoint, day, guest.Mark)
	if err != nil {
		return 0, 0, 0, false, err
	}
	if full {
		return entrypoint, 0, day, false, b.apart(entrypoint, day, traffic.Apart{Robots: uint64(views)}) //nolint:gosec // never negative
	}
	if visitor, began, err = b.visitor(entrypoint, guest, at); err != nil {
		return 0, 0, 0, false, err
	}
	visits := 0
	if began {
		visits = 1
	}
	var fresh bool
	err = b.tx.QueryRowContext(b.ctx, `INSERT INTO days (entrypoint, day, visitor, visits, views, bytes_in, bytes_out) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET visits = visits + excluded.visits, views = views + excluded.views,
			bytes_in = bytes_in + excluded.bytes_in, bytes_out = bytes_out + excluded.bytes_out
		RETURNING visits = ?4 AND views = ?5 AND bytes_in = ?6 AND bytes_out = ?7`,
		entrypoint, day, visitor, visits, views, int64(in), int64(out)).Scan(&fresh) //nolint:gosec // nobody exchanges that much
	if fresh {
		b.crowded[[2]int64{entrypoint, day}]++
	}
	return entrypoint, visitor, day, began, err
}

func (b *batch) apart(entrypoint, day int64, n traffic.Apart) error {
	_, err := b.tx.ExecContext(b.ctx, `INSERT INTO apart (entrypoint, day, robots, errors, files) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET robots = robots + excluded.robots, errors = errors + excluded.errors, files = files + excluded.files`,
		entrypoint, day, int64(n.Robots), int64(n.Errors), int64(n.Files)) //nolint:gosec // they never get that far
	return err
}

func (b *batch) view(v traffic.View) error {
	entrypoint, visitor, day, began, err := b.came(v.Guest, v.Time, 1, 0, 0)
	if err != nil || visitor == 0 {
		return err
	}
	var page int64
	err = b.tx.QueryRowContext(b.ctx, `INSERT INTO pages (entrypoint, path) VALUES (?, ?) ON CONFLICT DO UPDATE SET path = path RETURNING id`, entrypoint, v.Path).Scan(&page)
	if err != nil {
		return err
	}
	_, err = b.tx.ExecContext(b.ctx, `INSERT INTO views (visitor, at, page, entrypoint, day, began) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		visitor, v.Time.UnixMilli(), page, entrypoint, day, began)
	return err
}

// Add writes what the visitors did. now tells the time zone, and the day of what has no
// time of its own.
func (s *Store) Add(ctx context.Context, now time.Time, seen traffic.Visits) error {
	if len(seen.Views)+len(seen.Flows)+len(seen.Apart) == 0 {
		return nil
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		b := &batch{ctx: ctx, tx: tx, zone: now.Location(), known: map[string]int64{}, crowded: map[[2]int64]int64{}, most: s.crowd}
		for _, v := range seen.Views {
			if err := b.view(v); err != nil {
				return err
			}
		}
		for _, f := range seen.Flows {
			if _, _, _, _, err := b.came(f.Guest, f.Time, 0, f.In, f.Out); err != nil {
				return err
			}
		}
		for id, n := range seen.Apart {
			entrypoint, err := b.entrypoint(id)
			if err != nil {
				return err
			}
			if err := b.apart(entrypoint, dayOf(now), n); err != nil {
				return err
			}
		}
		return nil
	})
}

// Erase forgets everything about an entrypoint.
func (s *Store) Erase(ctx context.Context, entrypoint string) error {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"views", "days", "apart", "pages", "visitors"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE entrypoint = (SELECT id FROM entrypoints WHERE uuid = ?)`, entrypoint); err != nil { //nolint:gosec // one of our own tables
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM entrypoints WHERE uuid = ?`, entrypoint)
		return err
	})
	if err != nil {
		return err
	}
	return s.shrink(ctx)
}

// shrink gives back the room to the disk, and leaves nothing of what was erased.
func (s *Store) shrink(ctx context.Context) error {
	for _, pragma := range []string{`PRAGMA incremental_vacuum`, `PRAGMA wal_checkpoint(TRUNCATE)`} {
		if _, err := s.db.ExecContext(ctx, pragma); err != nil {
			return fmt.Errorf("visits: %w", err)
		}
	}
	return nil
}

// Size is the room that the history takes, in bytes.
func (s *Store) Size(ctx context.Context) (int64, error) {
	var out int64
	err := s.reads.QueryRowContext(ctx, `SELECT (page_count - freelist_count) * page_size FROM pragma_page_count, pragma_freelist_count, pragma_page_size`).Scan(&out)
	if err != nil {
		return 0, fmt.Errorf("visits: %w", err)
	}
	return out, nil
}

// Tidy forgets the entrypoints that are gone, what is older than some months, then the
// oldest days until the rest fits in a size. Today stays. It returns the size.
func (s *Store) Tidy(ctx context.Context, now time.Time, months int, limit int64, exists func(entrypoint string) bool) (int64, error) {
	known, err := s.entrypoints(ctx)
	if err != nil {
		return 0, err
	}
	for id, uuid := range known {
		if !exists(uuid) {
			if err := s.Erase(ctx, uuid); err != nil {
				return 0, err
			}
			delete(known, id)
		}
	}
	erased := false
	for id := range known {
		some, err := s.forget(ctx, id, dayOf(now.AddDate(0, -months, 0)))
		if err != nil {
			return 0, err
		}
		erased = erased || some
	}
	size, err := s.Size(ctx)
	for err == nil && size > limit {
		var oldest sql.NullInt64
		err = s.db.QueryRowContext(ctx, `SELECT min(day) FROM (SELECT (SELECT min(day) FROM days WHERE entrypoint = entrypoints.id) AS day FROM entrypoints)`).Scan(&oldest)
		if err != nil || !oldest.Valid || oldest.Int64 >= dayOf(now) {
			break
		}
		for id := range known {
			if _, err := s.forget(ctx, id, oldest.Int64+1); err != nil {
				return 0, err
			}
		}
		erased = true
		size, err = s.Size(ctx)
	}
	if err != nil {
		return 0, err
	}
	if erased {
		err = s.shrink(ctx)
	}
	return size, err
}

func (s *Store) entrypoints(ctx context.Context) (map[int64]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, uuid FROM entrypoints`)
	if err != nil {
		return nil, fmt.Errorf("visits: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var uuid string
		if err := rows.Scan(&id, &uuid); err != nil {
			return nil, fmt.Errorf("visits: %w", err)
		}
		out[id] = uuid
	}
	return out, rows.Err()
}

// forget erases the days of an entrypoint before one, and who did not come since.
func (s *Store) forget(ctx context.Context, entrypoint, before int64) (some bool, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"views", "days", "apart"} {
			done, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE entrypoint = ? AND day < ?`, entrypoint, before) //nolint:gosec // one of our own tables
			if err != nil {
				return err
			}
			if n, _ := done.RowsAffected(); n > 0 {
				some = true
			}
		}
		if !some {
			return nil
		}
		for _, sql := range []string{
			`DELETE FROM pages WHERE entrypoint = ?1 AND id NOT IN (SELECT page FROM views WHERE entrypoint = ?1)`,
			`DELETE FROM visitors WHERE entrypoint = ?1 AND id NOT IN (SELECT visitor FROM days WHERE entrypoint = ?1)`,
		} {
			if _, err := tx.ExecContext(ctx, sql, entrypoint); err != nil {
				return err
			}
		}
		return nil
	})
	return some, err
}
