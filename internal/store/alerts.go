package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Alert is a problem that has not ended.
type Alert struct {
	Subject string // what is wrong, with what: there is one alert for each
	ID      string
	Data    json.RawMessage
	Since   time.Time
	SeenAt  time.Time // zero until the user has seen it
}

// Setting implements Store.
func (s *SQLite) Setting(ctx context.Context, key string, into any) error {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	return json.Unmarshal([]byte(value), into)
}

// SetSetting implements Store.
func (s *SQLite) SetSetting(ctx context.Context, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT DO UPDATE SET value = excluded.value`, key, string(data))
		return err
	})
}

// Alerts implements Store.
func (s *SQLite) Alerts(ctx context.Context) ([]Alert, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Alert, error) {
		var a Alert
		var data string
		var since int64
		var seen sql.NullInt64
		if err := rows.Scan(&a.Subject, &a.ID, &data, &since, &seen); err != nil {
			return a, err
		}
		a.Data, a.Since = json.RawMessage(data), time.UnixMilli(since).UTC()
		if seen.Valid {
			a.SeenAt = time.UnixMilli(seen.Int64).UTC()
		}
		return a, nil
	}, `SELECT subject, id, data, since, seen_at FROM alerts ORDER BY since`)
}

// PutAlert implements Store.
func (s *SQLite) PutAlert(ctx context.Context, a Alert, told ...Notice) error {
	seen := sql.NullInt64{Int64: a.SeenAt.UnixMilli(), Valid: !a.SeenAt.IsZero()}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO alerts (subject, id, data, since, seen_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (subject) DO UPDATE SET id = excluded.id, data = excluded.data, since = excluded.since, seen_at = excluded.seen_at`,
			a.Subject, a.ID, string(a.Data), a.Since.UnixMilli(), seen)
		if err != nil {
			return err
		}
		return addNotices(ctx, tx, told)
	})
}

// DeleteAlert implements Store.
func (s *SQLite) DeleteAlert(ctx context.Context, subject string, told ...Notice) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM alerts WHERE subject = ?`, subject)
		if err != nil {
			return err
		}
		return addNotices(ctx, tx, told)
	})
}
