package store

import (
	"context"
	"database/sql"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Volume is a container volume that no instance owns.
type Volume struct {
	ID string
	instance.VolumePlace
	CreatedAt int64
}

// Volumes implements Store.
func (s *SQLite) Volumes(ctx context.Context) ([]Volume, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Volume, error) {
		var v Volume
		err := rows.Scan(&v.ID, &v.Name, &v.Pool, &v.Path, &v.CreatedAt)
		return v, err
	}, `SELECT id, name, pool, path, created_at FROM volumes ORDER BY name`)
}

// PutVolume implements Store.
func (s *SQLite) PutVolume(ctx context.Context, v Volume) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO volumes (id, name, pool, path, created_at) VALUES (?, ?, ?, ?, ?)`, v.ID, v.Name, v.Pool, v.Path, v.CreatedAt)
		return err
	})
}

// ManagedVolume implements Store.
func (s *SQLite) ManagedVolume(ctx context.Context, id string) (instance.Managed, error) {
	return first(queryAll(ctx, s.db, func(rows *sql.Rows) (instance.Managed, error) {
		var name string
		err := rows.Scan(&name)
		return instance.NewManaged(instance.Container, id, name, ""), err
	}, `SELECT name FROM volumes WHERE id = ?`, id))
}

// DeleteVolume implements Store.
func (s *SQLite) DeleteVolume(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM volumes WHERE id = ?`, id))
	})
}
