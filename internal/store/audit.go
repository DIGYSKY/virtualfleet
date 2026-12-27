package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
)

// AuditResult is how a request ended.
type AuditResult string

// The results. AuditRunning is never written: it is the one of an operation that
// has not ended.
const (
	AuditDone    AuditResult = "done"
	AuditRunning AuditResult = "running"
	AuditRefused AuditResult = "refused"
	AuditFailed  AuditResult = "failed"
)

// AuditEntry says who did what.
type AuditEntry struct {
	ID        int64
	At        time.Time
	Actor     access.Actor // without its AccountID
	Origin    access.Origin
	Action    string
	Target    string
	Result    AuditResult
	Code      string // of the error
	Message   string
	Operation string // ID of the operation it started
	Details   map[string]string
}

// AuditFilter chooses entries. Its zero value takes them all.
type AuditFilter struct {
	Text      string   // that the entry holds
	Actions   []string // or, with a text, one of these actions
	Actor     string
	ActorKind access.Kind
	Result    AuditResult
	Before    int64 // ID
	Limit     int
}

// AuditPage is a part of the log.
type AuditPage struct {
	Items   []AuditEntry
	More    bool
	Total   int // for the filter without its result
	Refused int
	Actors  []access.Actor // all those of the log
}

// Record adds an entry to the audit log.
func (s *SQLite) Record(ctx context.Context, e AuditEntry) error {
	details, err := json.Marshal(e.Details)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO audit
			(at, actor_kind, actor, role, via, address, action, target, result, code, message, operation, details)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.At.UnixMilli(), e.Actor.Kind, e.Actor.Name, e.Actor.Role, e.Origin.Via, e.Origin.Address, e.Action, e.Target,
			e.Result, e.Code, e.Message, e.Operation, string(details))
		return err
	})
}

// logged gives each entry the result of its operation.
const logged = `WITH logged AS (SELECT a.id, a.at, a.actor_kind, a.actor, a.role, a.via, a.address, a.action, a.target, a.code, a.operation, a.details,
	CASE WHEN a.operation = '' OR a.result <> 'done' THEN a.result WHEN r.operation IS NULL THEN 'running'
		WHEN r.failure <> '' THEN 'failed' ELSE 'done' END AS result,
	CASE WHEN a.message = '' THEN COALESCE(r.failure, '') ELSE a.message END AS message
	FROM audit a LEFT JOIN audit_results r ON r.operation = a.operation) `

// Audit reads the audit log, most recent first.
func (s *SQLite) Audit(ctx context.Context, f AuditFilter) (AuditPage, error) {
	where, args := f.where()
	var out AuditPage
	err := s.db.QueryRowContext(ctx, logged+`SELECT count(*), count(CASE WHEN result = 'refused' THEN 1 END) FROM logged`+where, args...).
		Scan(&out.Total, &out.Refused)
	if err != nil {
		return out, err
	}
	out.Actors, err = queryAll(ctx, s.db, func(rows *sql.Rows) (access.Actor, error) {
		var a access.Actor
		return a, rows.Scan(&a.Kind, &a.Name)
	}, `SELECT DISTINCT actor_kind, actor FROM audit ORDER BY actor_kind, actor`)
	if err != nil {
		return out, err
	}
	if f.Result != "" {
		where, args = where+` AND result = ?`, append(args, f.Result)
	}
	if f.Before > 0 {
		where, args = where+` AND id < ?`, append(args, f.Before)
	}
	out.Items, err = queryAll(ctx, s.db, scanAudit, logged+`SELECT id, at, actor_kind, actor, role, via, address, action, target, result, code,
		message, operation, details FROM logged`+where+` ORDER BY id DESC LIMIT ?`, append(args, f.Limit+1)...)
	if len(out.Items) > f.Limit {
		out.Items, out.More = out.Items[:f.Limit], true
	}
	return out, err
}

func scanAudit(rows *sql.Rows) (AuditEntry, error) {
	var e AuditEntry
	var at int64
	var details string
	err := rows.Scan(&e.ID, &at, &e.Actor.Kind, &e.Actor.Name, &e.Actor.Role, &e.Origin.Via, &e.Origin.Address, &e.Action, &e.Target,
		&e.Result, &e.Code, &e.Message, &e.Operation, &details)
	if err != nil {
		return e, err
	}
	e.At = time.UnixMilli(at).UTC()
	return e, json.Unmarshal([]byte(details), &e.Details)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (f AuditFilter) where() (string, []any) {
	query := ` WHERE 1 = 1`
	var args []any
	var either []string
	if f.Text != "" {
		either = append(either, `(actor || char(10) || target || char(10) || action || char(10) || address || char(10) || message || char(10) || details)
			LIKE ? ESCAPE '\'`)
		args = append(args, "%"+likeEscaper.Replace(f.Text)+"%")
	}
	if len(f.Actions) > 0 {
		either = append(either, `action IN (?`+strings.Repeat(`, ?`, len(f.Actions)-1)+`)`)
		for _, a := range f.Actions {
			args = append(args, a)
		}
	}
	if len(either) > 0 {
		query += ` AND (` + strings.Join(either, ` OR `) + `)`
	}
	if f.Actor != "" {
		query, args = query+` AND actor = ?`, append(args, f.Actor)
	}
	if f.ActorKind != "" {
		query, args = query+` AND actor_kind = ?`, append(args, f.ActorKind)
	}
	return query, args
}

// PruneAudit forgets the entries before a time, then the oldest of what
// did not go well while there are more than limit entries: nobody can push the
// rest out of the log, nor fill the disk, by trying again and again.
func (s *SQLite) PruneAudit(ctx context.Context, before time.Time, limit int) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM audit WHERE at < ?`, before.UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM audit WHERE id IN (SELECT id FROM audit WHERE result <> 'done' ORDER BY id
			LIMIT max(0, (SELECT count(*) FROM audit) - ?))`, limit)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM audit_results WHERE at < ?`, before.UnixMilli())
		return err
	})
}
