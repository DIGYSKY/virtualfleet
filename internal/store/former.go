package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The tables that hold what carries the former name of the product elsewhere: in the
// labels of Docker, in libvirt, or in a destination of backups.
var outside = []string{"instances", "networks", "pools", "volumes", "apps", "backup_destinations"}

// TakeOver gives its new name to a database that the product made under the former
// one (ADR-0045). It says false when there is nothing to do. It changes nothing when
// the database holds instances: this version would not recognize them.
func TakeOver(ctx context.Context, former, path string) (bool, error) {
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if _, err := os.Lstat(former); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	release, err := Lock(former)
	if err != nil {
		return false, err
	}
	defer release()
	if err := closeFormer(ctx, former); err != nil {
		return false, fmt.Errorf("take over %s: %w", former, err)
	}
	copies, err := filepath.Glob(former + ".before-*")
	if err != nil {
		return false, err
	}
	for _, copied := range copies {
		if err := os.Rename(copied, path+strings.TrimPrefix(copied, former)); err != nil {
			return false, err
		}
	}
	// Last: until then, the next start does it all again.
	if err := os.Rename(former, path); err != nil {
		return false, err
	}
	return true, os.Remove(former + ".lock")
}

// closeFormer checks that nothing outside depends on the former name, and brings all
// that SQLite wrote next to the database into it.
func closeFormer(ctx context.Context, path string) error {
	dsn := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if err := errors.Join(settle(ctx, db), db.Close()); err != nil {
		return err
	}
	if left, err := os.Stat(path + "-wal"); err == nil && left.Size() > 0 {
		return errors.New("another program reads it")
	}
	return nil
}

func settle(ctx context.Context, db *sql.DB) error {
	var tables string
	if err := db.QueryRowContext(ctx, `SELECT coalesce(group_concat(name), '') FROM sqlite_master WHERE type = 'table'`).Scan(&tables); err != nil {
		return err
	}
	var found []string
	for _, table := range outside {
		if !slices.Contains(strings.Split(tables, ","), table) {
			continue // the database is older than it
		}
		var n int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil { //nolint:gosec // one of the names above
			return err
		}
		if n > 0 {
			found = append(found, fmt.Sprintf("%s: %d", strings.ReplaceAll(table, "_", " "), n))
		}
	}
	if len(found) > 0 {
		return fmt.Errorf("it holds what was made under the former name of VirtualFleet, which this version does not recognize (%s). "+
			"Nothing was changed. Go back to the version before, and delete them there first", strings.Join(found, ", "))
	}
	var busy, pages, moved int
	if err := db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &pages, &moved); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("another program reads it")
	}
	return nil
}
