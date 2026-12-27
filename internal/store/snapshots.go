package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

func snapshotUse(id string) string { return "snapshot " + id }

// Snapshots implements Store.
func (s *SQLite) Snapshots(ctx context.Context, instanceID string) ([]Snapshot, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Snapshot, error) {
		var out Snapshot
		var sealed string
		var created int64
		var expires sql.NullInt64
		if err := rows.Scan(&out.ID, &out.InstanceID, &out.Name, &sealed, &out.Auto, &created, &expires); err != nil {
			return out, err
		}
		out.CreatedAt = time.UnixMilli(created).UTC()
		if expires.Valid {
			out.ExpiresAt = time.UnixMilli(expires.Int64).UTC()
		}
		spec, err := s.vault.Open(snapshotUse(out.ID), sealed)
		if err != nil {
			return out, fmt.Errorf("read the snapshot %s: %w", out.Name, err)
		}
		return out, json.Unmarshal(spec, &out.Spec)
	}, `SELECT id, instance_id, name, spec, auto, created_at, expires_at FROM snapshots WHERE ?1 = '' OR instance_id = ?1 ORDER BY created_at, id`, instanceID)
}

// BeginSnapshot implements Store.
func (s *SQLite) BeginSnapshot(ctx context.Context, added *Snapshot, step Step) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.begin(ctx, tx, step); err != nil || added == nil {
			return err
		}
		spec, err := json.Marshal(added.Spec)
		if err != nil {
			return err
		}
		var expires any
		if !added.ExpiresAt.IsZero() {
			expires = added.ExpiresAt.UnixMilli()
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO snapshots (id, instance_id, name, spec, auto, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			added.ID, added.InstanceID, added.Name, s.vault.Seal(snapshotUse(added.ID), spec), added.Auto, added.CreatedAt.UnixMilli(), expires)
		if isUnique(err) {
			return ErrNameTaken
		}
		return err
	})
}

// DeleteSnapshot implements Store.
func (s *SQLite) DeleteSnapshot(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM snapshots WHERE id = ?`, id)
		return err
	})
}
