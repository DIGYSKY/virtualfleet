package visits

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// What a report lists at most. The totals count everything.
const (
	maxPlaces   = 50
	maxPages    = 1000
	maxVisitors = 100
	maxLatest   = 50
	maxTrail    = 200 // pages of one visitor
)

// ErrUnknown means that nobody has this fingerprint.
var ErrUnknown = errors.New("no such visitor")

// Count sums up visits.
type Count struct {
	Visitors int64 // each one counts once
	Visits   int64
	Views    int64
	In, Out  int64 // bytes, in TCP and in UDP
}

// Day is a day, in the time zone of the server.
type Day struct {
	Date string
	Count
	Apart traffic.Apart
}

// Group is what the visitors of a country, of a city or of a provider did.
type Group struct {
	traffic.Place // only what makes the group
	Count
}

// Page is a page that was seen.
type Page struct {
	Path string
	Count
}

// Visitor is somebody, as far as the address tells.
type Visitor struct {
	Mark  string
	Place traffic.Place
	Count
	First, Last time.Time // First may come before the period
}

// Seen is a page that somebody saw.
type Seen struct {
	Time  time.Time
	Mark  string
	Place traffic.Place
	Path  string
}

// Report is what happened on an entrypoint in a period.
type Report struct {
	Total, Today Count
	Apart        traffic.Apart
	Days         []Day // every day, the last one being today
	Countries    []Group
	Cities       []Group
	Providers    []Group
	Pages        []Page
	PagesSeen    int64 // there may be more than in Pages
	Visitors     []Visitor
	Latest       []Seen
	Since        time.Time // the first visit that is kept, or zero
}

// A visit that goes on after midnight began the day before: who came made at least one.
const sums = `count(*), coalesce(sum(max(visits, 1)), 0), coalesce(sum(views), 0), coalesce(sum(bytes_in), 0), coalesce(sum(bytes_out), 0)`

// perVisitor sums up the days of each visitor.
const perVisitor = `WITH who AS MATERIALIZED (
	SELECT visitor, sum(visits) AS visits, sum(views) AS views, sum(bytes_in) AS bytes_in, sum(bytes_out) AS bytes_out
	FROM days WHERE entrypoint = ? AND day BETWEEN ? AND ? GROUP BY visitor) `

func (c *Count) fields() []any { return []any{&c.Visitors, &c.Visits, &c.Views, &c.In, &c.Out} }

// Report tells what happened on an entrypoint over the last days, today included. No
// days at all means since the beginning.
func (s *Store) Report(ctx context.Context, entrypoint string, now time.Time, days int) (Report, error) {
	out := Report{}
	tx, err := s.reads.BeginTx(ctx, &sql.TxOptions{ReadOnly: true}) // all the numbers of the same moment
	if err != nil {
		return out, fmt.Errorf("visits: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // nothing was written
	r := reporter{ctx: ctx, tx: tx, to: dayOf(now), zone: now.Location()}
	r.from = r.to - int64(days) + 1
	if err := r.read(&out, entrypoint, days); err != nil {
		return out, fmt.Errorf("visits: %w", err)
	}
	return out, nil
}

type reporter struct {
	ctx        context.Context //nolint:containedctx // it ends with the report
	tx         *sql.Tx
	entrypoint int64
	from, to   int64
	zone       *time.Location
}

func (r *reporter) read(out *Report, entrypoint string, days int) error {
	err := r.tx.QueryRowContext(r.ctx, `SELECT id FROM entrypoints WHERE uuid = ?`, entrypoint).Scan(&r.entrypoint)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var first sql.NullInt64
	if err := r.tx.QueryRowContext(r.ctx, `SELECT min(day) FROM (SELECT min(day) AS day FROM days WHERE entrypoint = ?1 UNION ALL SELECT min(day) FROM apart WHERE entrypoint = ?1)`, r.entrypoint).Scan(&first); err != nil {
		return err
	}
	if days <= 0 {
		r.from = r.to
		if first.Valid {
			r.from = min(first.Int64, r.to)
		}
	}
	if first.Valid {
		date := time.Unix(first.Int64*daySeconds, 0).UTC()
		out.Since = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, r.zone)
	}
	for _, read := range []func(*Report) error{r.totals, r.days, r.places, r.pages, r.visitors, r.latest} {
		if err := read(out); err != nil {
			return err
		}
	}
	return nil
}

func (r *reporter) totals(out *Report) error {
	for count, from := range map[*Count]int64{&out.Total: r.from, &out.Today: r.to} {
		if err := r.tx.QueryRowContext(r.ctx, perVisitor+`SELECT `+sums+` FROM who`, r.entrypoint, from, r.to).Scan(count.fields()...); err != nil {
			return err
		}
	}
	return nil
}

func (r *reporter) days(out *Report) error {
	out.Days = make([]Day, r.to-r.from+1)
	for i := range out.Days {
		out.Days[i].Date = dateOf(r.from + int64(i))
	}
	if err := r.each(`SELECT day, `+sums+` FROM days WHERE entrypoint = ? AND day BETWEEN ? AND ? GROUP BY day`, func(scan func(...any) error) error {
		var day int64
		var c Count
		if err := scan(append([]any{&day}, c.fields()...)...); err != nil {
			return err
		}
		out.Days[day-r.from].Count = c
		return nil
	}, r.entrypoint, r.from, r.to); err != nil {
		return err
	}
	return r.each(`SELECT day, robots, errors, files FROM apart WHERE entrypoint = ? AND day BETWEEN ? AND ?`, func(scan func(...any) error) error {
		var day int64
		var a traffic.Apart
		if err := scan(&day, &a.Robots, &a.Errors, &a.Files); err != nil {
			return err
		}
		out.Days[day-r.from].Apart = a
		out.Apart.Robots += a.Robots
		out.Apart.Errors += a.Errors
		out.Apart.Files += a.Files
		return nil
	}, r.entrypoint, r.from, r.to)
}

// each gives every row of a query.
func (r *reporter) each(query string, use func(scan func(...any) error) error, args ...any) error {
	rows, err := r.tx.QueryContext(r.ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := use(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (r *reporter) places(out *Report) error {
	for columns, to := range map[string]*[]Group{"country, '', ''": &out.Countries, "country, city, ''": &out.Cities, "'', '', provider": &out.Providers} {
		err := r.each(perVisitor+`SELECT `+columns+`, `+sums+` FROM who JOIN visitors ON visitors.id = who.visitor
			GROUP BY 1, 2, 3 ORDER BY 4 DESC, 6 DESC, 7 + 8 DESC, 1, 2, 3 LIMIT ?`, func(scan func(...any) error) error {
			var g Group
			if err := scan(append([]any{&g.Country, &g.City, &g.Provider}, g.fields()...)...); err != nil {
				return err
			}
			*to = append(*to, g)
			return nil
		}, r.entrypoint, r.from, r.to, maxPlaces)
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *reporter) pages(out *Report) error {
	return r.each(`SELECT path, visitors, visits, views, count(*) OVER () FROM (
			SELECT page, count(DISTINCT visitor) AS visitors, sum(began) AS visits, count(*) AS views
			FROM views WHERE entrypoint = ? AND day BETWEEN ? AND ? GROUP BY page) JOIN pages ON pages.id = page
		ORDER BY views DESC, visitors DESC, path LIMIT ?`, func(scan func(...any) error) error {
		var p Page
		if err := scan(&p.Path, &p.Visitors, &p.Visits, &p.Views, &out.PagesSeen); err != nil {
			return err
		}
		out.Pages = append(out.Pages, p)
		return nil
	}, r.entrypoint, r.from, r.to, maxPages)
}

func (r *reporter) visitors(out *Report) error {
	return r.each(perVisitor+`SELECT mark, country, city, provider, max(visits, 1), views, bytes_in, bytes_out, first, last
		FROM who JOIN visitors ON visitors.id = who.visitor ORDER BY last DESC LIMIT ?`, func(scan func(...any) error) error {
		v := Visitor{Count: Count{Visitors: 1}}
		var first, last int64
		if err := scan(&v.Mark, &v.Place.Country, &v.Place.City, &v.Place.Provider, &v.Visits, &v.Views, &v.In, &v.Out, &first, &last); err != nil {
			return err
		}
		v.First, v.Last = time.UnixMilli(first).UTC(), time.UnixMilli(last).UTC()
		out.Visitors = append(out.Visitors, v)
		return nil
	}, r.entrypoint, r.from, r.to, maxVisitors)
}

func (r *reporter) latest(out *Report) error {
	return r.each(`SELECT at, mark, country, city, provider, path
		FROM (SELECT at, visitor, page FROM views WHERE entrypoint = ? AND day BETWEEN ? AND ? ORDER BY day DESC, at DESC LIMIT ?)
		JOIN visitors ON visitors.id = visitor JOIN pages ON pages.id = page ORDER BY at DESC`, func(scan func(...any) error) error {
		var v Seen
		var at int64
		if err := scan(&at, &v.Mark, &v.Place.Country, &v.Place.City, &v.Place.Provider, &v.Path); err != nil {
			return err
		}
		v.Time = time.UnixMilli(at).UTC()
		out.Latest = append(out.Latest, v)
		return nil
	}, r.entrypoint, r.from, r.to, maxLatest)
}

// Step is a page on the way of a visitor.
type Step struct {
	Time   time.Time
	Path   string
	Begins bool // another visit
}

// Trail returns the last pages that a visitor saw over the last days, in order, and
// whether there are older ones.
func (s *Store) Trail(ctx context.Context, entrypoint, mark string, now time.Time, days int) (Visitor, []Step, bool, error) {
	fail := func(err error) (Visitor, []Step, bool, error) {
		return Visitor{}, nil, false, fmt.Errorf("visits: %w", err)
	}
	from := dayOf(now) - int64(days) + 1
	if days <= 0 {
		from = 0
	}
	v := Visitor{Mark: mark}
	var id, first, last int64
	err := s.reads.QueryRowContext(ctx, `SELECT visitors.id, country, city, provider, first, last
		FROM visitors JOIN entrypoints ON entrypoints.id = visitors.entrypoint WHERE uuid = ? AND mark = ?`, entrypoint, mark).
		Scan(&id, &v.Place.Country, &v.Place.City, &v.Place.Provider, &first, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return Visitor{}, nil, false, ErrUnknown
	}
	if err != nil {
		return fail(err)
	}
	v.First, v.Last = time.UnixMilli(first).UTC(), time.UnixMilli(last).UTC()
	err = s.reads.QueryRowContext(ctx, `SELECT `+sums+` FROM (SELECT sum(visits) AS visits, sum(views) AS views, sum(bytes_in) AS bytes_in, sum(bytes_out) AS bytes_out
		FROM days WHERE entrypoint = (SELECT entrypoint FROM visitors WHERE id = ?1) AND visitor = ?1 AND day >= ?2 HAVING count(*) > 0)`, id, from).Scan(v.fields()...)
	if err != nil {
		return fail(err)
	}
	rows, err := s.reads.QueryContext(ctx, `SELECT at, path, began FROM views JOIN pages ON pages.id = page
		WHERE visitor = ? AND day >= ? ORDER BY at DESC LIMIT ?`, id, from, maxTrail+1)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = rows.Close() }()
	var steps []Step
	for rows.Next() {
		var at int64
		var step Step
		if err := rows.Scan(&at, &step.Path, &step.Begins); err != nil {
			return fail(err)
		}
		step.Time = time.UnixMilli(at).UTC()
		steps = append([]Step{step}, steps...)
	}
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	more := len(steps) > maxTrail
	if more {
		steps = steps[1:]
	}
	return v, steps, more, nil
}
