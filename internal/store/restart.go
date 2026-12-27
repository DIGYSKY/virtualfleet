package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Session is a browser that is logged in, known by the hash of its cookie.
type Session struct {
	Hash      string
	AccountID string // empty when opened with the administration token
	Epoch     int64
	ExpiresAt time.Time
}

// Event is something that happened to an instance.
type Event struct {
	Time     time.Time
	Kind     instance.Kind
	Instance string // name
	Action   string
}

// Sessions returns the sessions that have not expired.
func (s *SQLite) Sessions(ctx context.Context, now time.Time) ([]Session, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Session, error) {
		var out Session
		var expires int64
		err := rows.Scan(&out.Hash, &out.AccountID, &out.Epoch, &expires)
		out.ExpiresAt = time.UnixMilli(expires).UTC()
		return out, err
	}, `SELECT hash, COALESCE(account_id, ''), epoch, expires_at FROM sessions WHERE expires_at > ?`, now.UnixMilli())
}

// AddSession records a session, and forgets the ones that have expired. It
// returns ErrNotFound when the account is gone.
func (s *SQLite) AddSession(ctx context.Context, n Session, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO sessions (hash, account_id, epoch, expires_at) VALUES (?, ?, ?, ?)`,
			n.Hash, sql.NullString{String: n.AccountID, Valid: n.AccountID != ""}, n.Epoch, n.ExpiresAt.UnixMilli())
		if isForeign(err) {
			return ErrNotFound
		}
		return err
	})
}

// RenewSession changes the epoch of a session, unless it is closed.
func (s *SQLite) RenewSession(ctx context.Context, hash string, epoch int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE sessions SET epoch = ? WHERE hash = ?`, epoch, hash)
		return err
	})
}

// DeleteSession forgets a session, if it is there.
func (s *SQLite) DeleteSession(ctx context.Context, hash string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE hash = ?`, hash)
		return err
	})
}

// Events implements Store.
func (s *SQLite) Events(ctx context.Context) ([]Event, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Event, error) {
		var e Event
		var at int64
		err := rows.Scan(&at, &e.Kind, &e.Instance, &e.Action)
		e.Time = time.UnixMilli(at).UTC()
		return e, err
	}, `SELECT at, kind, instance, action FROM events ORDER BY id`)
}

// AddEvents implements Store.
func (s *SQLite) AddEvents(ctx context.Context, events []Event, limit int) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, e := range events {
			_, err := tx.ExecContext(ctx, `INSERT INTO events (at, kind, instance, action) VALUES (?, ?, ?, ?)`,
				e.Time.UnixMilli(), e.Kind, e.Instance, e.Action)
			if err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM events WHERE id <= (SELECT id FROM events ORDER BY id DESC LIMIT 1 OFFSET ?)`, limit)
		return err
	})
}
