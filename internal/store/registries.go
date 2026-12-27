package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Registry is the account of a registry of images.
type Registry struct {
	instance.RegistryAccount
	ChangedAt time.Time
}

func registryUse(host string) string { return "registry " + host }

// Registries implements Store.
func (s *SQLite) Registries(ctx context.Context) ([]Registry, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Registry, error) {
		var r Registry
		var sealed string
		var changed int64
		if err := rows.Scan(&r.Host, &r.Username, &sealed, &changed); err != nil {
			return r, err
		}
		r.ChangedAt = time.UnixMilli(changed).UTC()
		password, err := s.vault.Open(registryUse(r.Host), sealed)
		r.Password = string(password)
		return r, err
	}, `SELECT host, username, password, changed_at FROM registries ORDER BY host`)
}

// PutRegistry implements Store.
func (s *SQLite) PutRegistry(ctx context.Context, r Registry) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO registries (host, username, password, changed_at) VALUES (?, ?, ?, ?)`,
			r.Host, r.Username, s.sealText(registryUse(r.Host), r.Password), r.ChangedAt.UnixMilli())
		return err
	})
}

// DeleteRegistry implements Store.
func (s *SQLite) DeleteRegistry(ctx context.Context, host string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM registries WHERE host = ?`, host))
	})
}
