package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// A migration that has been released is never modified: databases in the field
// have already run it. Add a new file instead.
//
//go:embed migrations/*.sql
var embedded embed.FS

type migration struct {
	version  int
	name     string
	sql      string
	checksum string
}

func load(files fs.FS) ([]migration, error) {
	names, err := fs.Glob(files, "migrations/*.sql") // sorted
	if err != nil {
		return nil, err
	}
	out := make([]migration, 0, len(names))
	for i, name := range names {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		var version int
		if _, err := fmt.Sscanf(name, "migrations/%04d_", &version); err != nil || version != i+1 {
			return nil, fmt.Errorf("migration %s should have number %04d", name, i+1)
		}
		sum := sha256.Sum256(data)
		out = append(out, migration{version, name, string(data), hex.EncodeToString(sum[:])})
	}
	return out, nil
}

// migrate brings the schema up to date. It copies the database to a new file
// next to path before each migration, except the first one: it has no data yet.
func migrate(ctx context.Context, db *sql.DB, path string, files fs.FS) error {
	migrations, err := load(files)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, checksum TEXT NOT NULL, applied_at INTEGER NOT NULL) STRICT`)
	if err != nil {
		return err
	}
	applied, err := appliedChecksums(ctx, db)
	if err != nil {
		return err
	}
	if len(applied) > len(migrations) {
		return fmt.Errorf("the database has version %d, this VirtualFleet only knows %d: use a newer one", len(applied), len(migrations))
	}
	for i, m := range migrations {
		if i < len(applied) {
			if applied[i] != m.checksum {
				return fmt.Errorf("migration %s changed after it was applied", m.name)
			}
			continue
		}
		if len(applied) > 0 { // a new database holds nothing yet
			if err := copyDatabase(ctx, db, fmt.Sprintf("%s.before-%04d-%s", path, m.version, time.Now().UTC().Format("20060102T150405.000000"))); err != nil {
				return fmt.Errorf("copy the database before %s: %w", m.name, err)
			}
		}
		if err := apply(ctx, db, m); err != nil {
			return fmt.Errorf("apply %s: %w", m.name, err)
		}
	}
	return nil
}

func appliedChecksums(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT checksum FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var sum string
		if err := rows.Scan(&sum); err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	return out, rows.Err()
}

// copyDatabase makes a consistent copy, including what is still in the WAL file.
func copyDatabase(ctx context.Context, db *sql.DB, path string) error {
	// SQLite accepts an empty file, which lets us choose its permissions.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // built from the state directory
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `VACUUM INTO ?`, path)
	return err
}

func apply(ctx context.Context, db *sql.DB, m migration) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`,
		m.version, m.name, m.checksum, time.Now().UnixMilli())
	if err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}
