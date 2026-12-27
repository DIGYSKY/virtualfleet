package store

import (
	"context"
	"database/sql"
	"time"
)

// SharedSecret is a value that the instances and the apps of a group use by its
// name (ADR-0042).
type SharedSecret struct {
	Group       string
	Name        string // it never changes
	Description string
	Value       string
	CreatedAt   time.Time
	ChangedAt   time.Time // of its value
}

func sharedUse(s SharedSecret) string { return "shared secret " + s.Group + " " + s.Name }

// SharedSecrets implements Store.
func (s *SQLite) SharedSecrets(ctx context.Context) ([]SharedSecret, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (SharedSecret, error) {
		var out SharedSecret
		var sealed string
		var created, changed int64
		if err := rows.Scan(&out.Group, &out.Name, &out.Description, &sealed, &created, &changed); err != nil {
			return out, err
		}
		out.CreatedAt, out.ChangedAt = time.UnixMilli(created).UTC(), time.UnixMilli(changed).UTC()
		value, err := s.vault.Open(sharedUse(out), sealed)
		out.Value = string(value)
		return out, err
	}, `SELECT group_name, name, description, value, created_at, changed_at FROM shared_secrets ORDER BY group_name, name`)
}

// AddSharedSecret implements Store.
func (s *SQLite) AddSharedSecret(ctx context.Context, secret SharedSecret) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return s.addShared(ctx, tx, secret) })
}

func (s *SQLite) addShared(ctx context.Context, tx *sql.Tx, secret SharedSecret) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO shared_secrets (group_name, name, description, value, created_at, changed_at) VALUES (?, ?, ?, ?, ?, ?)`,
		secret.Group, secret.Name, secret.Description, s.sealText(sharedUse(secret), secret.Value), secret.CreatedAt.UnixMilli(), secret.ChangedAt.UnixMilli())
	switch {
	case isUnique(err) || isPrimary(err):
		return ErrNameTaken
	case isForeign(err):
		return ErrNotFound
	}
	return err
}

// UpdateSharedSecret implements Store.
func (s *SQLite) UpdateSharedSecret(ctx context.Context, secret SharedSecret) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE shared_secrets SET description = ?, value = ?, changed_at = ? WHERE group_name = ? AND name = ?`,
			secret.Description, s.sealText(sharedUse(secret), secret.Value), secret.ChangedAt.UnixMilli(), secret.Group, secret.Name))
	})
}

// DeleteSharedSecret implements Store.
func (s *SQLite) DeleteSharedSecret(ctx context.Context, group, name string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM shared_secrets WHERE group_name = ? AND name = ?`, group, name))
	})
}
