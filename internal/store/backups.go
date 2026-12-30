package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/backup"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/s3"
)

// Destination is a directory of the node, or a bucket, that receives backups.
type Destination struct {
	ID        string
	Name      string
	Path      string     // the address of the bucket when it is one
	Bucket    *s3.Bucket // nil for a directory
	CreatedAt time.Time
}

// Place is where the files go.
func (d Destination) Place() backup.Place { return backup.Place{Path: d.Path, Bucket: d.Bucket} }

func bucketUse(id string) string { return "destination " + id }

// sealBucket keeps the keys of a bucket out of the sight of who reads the database.
func (s *SQLite) sealBucket(d Destination) (string, error) {
	if d.Bucket == nil {
		return "", nil
	}
	config, err := json.Marshal(d.Bucket) //nolint:gosec // sealed just below
	if err != nil {
		return "", err
	}
	return s.vault.Seal(bucketUse(d.ID), config), nil
}

// Schedule makes backups at fixed times.
type Schedule struct {
	ID            string
	Name          string
	DestinationID string
	CopyToID      string // a second destination, empty without one
	Config        ScheduleConfig
	CreatedAt     time.Time
	LastRunAt     time.Time // zero until the first one
}

// ScheduleConfig says what a schedule saves, when, and for how long.
type ScheduleConfig struct {
	All       bool     `json:"all,omitempty"` // every instance, even those to come
	Groups    []string `json:"groups,omitempty"`
	Instances []string `json:"instances,omitempty"` // by ID
	Except    []string `json:"except,omitempty"`    // by ID
	State     bool     `json:"state,omitempty"`     // the one of VirtualFleet

	Minute int            `json:"minute"`         // of the day, in the time of the node
	Days   []time.Weekday `json:"days,omitempty"` // every day when empty

	// A backup goes away once none of these two keeps it. Both at zero keep all.
	Keep     int `json:"keep,omitempty"`      // the latest ones
	KeepDays int `json:"keep_days,omitempty"` // the recent ones

	Mode   instance.BackupMode `json:"mode,omitempty"`
	Paused bool                `json:"paused,omitempty"`
	// Trial restores a backup of each instance in a copy from time to time, to see whether
	// it starts.
	Trial bool `json:"trial,omitempty"`
	// Since is when someone last changed it: what was to run before does not count.
	Since time.Time `json:"since"`
}

// BackupReason says who asked for a backup.
type BackupReason string

// The reasons of a backup.
const (
	ManualBackup    BackupReason = "manual"
	ScheduledBackup BackupReason = "schedule"
	SafetyBackup    BackupReason = "safety" // before a restore in place
	UpdateBackup    BackupReason = "update" // before the update of an app of the catalog
)

// BackupStatus is the progress of a backup.
type BackupStatus string

// The statuses of a backup.
const (
	BackupWaiting   BackupStatus = "waiting"
	BackupRunning   BackupStatus = "running"
	BackupSucceeded BackupStatus = "succeeded"
	BackupFailed    BackupStatus = "failed"
)

// Backup is one of an instance, or of the state of VirtualFleet: its instance is then
// backup.StateOwner.
type Backup struct {
	ID            string
	InstanceID    string
	Instance      string // its name at that time
	Kind          instance.Kind
	Group         string
	DestinationID string
	ScheduleID    string // empty without one
	Series        string // the same for the backups of the same data
	Reason        BackupReason
	Mode          instance.BackupMode
	Status        BackupStatus
	Error         string
	OperationID   string // the last one that carried it out
	Size          int64  // in the destination
	Consistency   backup.Consistency
	Warnings      []string
	Export        *backup.Exported // nil when none was asked for
	CopyOf        string           // the backup to copy, rather than to read the instance again
	CreatedAt     time.Time
	FinishedAt    time.Time
	ExpiresAt     time.Time // zero when only the schedule counts
	VerifiedAt    time.Time
}

// Done says whether the backup has ended, well or not.
func (b Backup) Done() bool { return b.Status == BackupSucceeded || b.Status == BackupFailed }

// Destinations implements Store.
func (s *SQLite) Destinations(ctx context.Context) ([]Destination, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Destination, error) {
		var d Destination
		var sealed string
		var created int64
		if err := rows.Scan(&d.ID, &d.Name, &d.Path, &sealed, &created); err != nil {
			return d, err
		}
		d.CreatedAt = time.UnixMilli(created).UTC()
		if sealed == "" {
			return d, nil
		}
		config, err := s.vault.Open(bucketUse(d.ID), sealed)
		if err != nil {
			return d, err
		}
		return d, json.Unmarshal(config, &d.Bucket)
	}, `SELECT id, name, path, config, created_at FROM backup_destinations ORDER BY name`)
}

// AddDestination implements Store.
func (s *SQLite) AddDestination(ctx context.Context, d Destination) error {
	config, err := s.sealBucket(d)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO backup_destinations (id, name, path, config, created_at) VALUES (?, ?, ?, ?, ?)`, d.ID, d.Name, d.Path, config, d.CreatedAt.UnixMilli())
		if isUnique(err) {
			return ErrNameTaken
		}
		return err
	})
}

// ChangeDestination implements Store.
func (s *SQLite) ChangeDestination(ctx context.Context, d Destination) error {
	config, err := s.sealBucket(d)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE backup_destinations SET path = ?, config = ? WHERE id = ?`, d.Path, config, d.ID))
	})
}

// DeleteDestination implements Store.
func (s *SQLite) DeleteDestination(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var schedules, open int
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM backup_schedules WHERE destination_id = ?1 OR copy_to_id = ?1),
			(SELECT count(*) FROM backups WHERE destination_id = ?1 AND status IN ('waiting', 'running'))`, id).Scan(&schedules, &open); err != nil {
			return err
		}
		if schedules > 0 {
			return ErrNotEmpty
		}
		if open > 0 {
			return ErrBusy
		}
		return one(tx.ExecContext(ctx, `DELETE FROM backup_destinations WHERE id = ?`, id))
	})
}

// Schedules implements Store.
func (s *SQLite) Schedules(ctx context.Context) ([]Schedule, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Schedule, error) {
		var out Schedule
		var config string
		var created int64
		var last sql.NullInt64
		if err := rows.Scan(&out.ID, &out.Name, &out.DestinationID, &out.CopyToID, &config, &created, &last); err != nil {
			return out, err
		}
		out.CreatedAt, out.LastRunAt = time.UnixMilli(created).UTC(), optional(last)
		return out, json.Unmarshal([]byte(config), &out.Config)
	}, `SELECT id, name, destination_id, coalesce(copy_to_id, ''), config, created_at, last_run_at FROM backup_schedules ORDER BY name`)
}

// PutSchedule implements Store.
func (s *SQLite) PutSchedule(ctx context.Context, schedule Schedule) error {
	config, err := json.Marshal(schedule.Config)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO backup_schedules (id, name, destination_id, copy_to_id, config, created_at, last_run_at)
			VALUES (?, ?, ?, nullif(?, ''), ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET destination_id = excluded.destination_id, copy_to_id = excluded.copy_to_id, config = excluded.config, last_run_at = excluded.last_run_at`,
			schedule.ID, schedule.Name, schedule.DestinationID, schedule.CopyToID, string(config), schedule.CreatedAt.UnixMilli(), nullable(schedule.LastRunAt))
		if isUnique(err) {
			return ErrNameTaken
		}
		return err
	})
}

// RunSchedule implements Store.
func (s *SQLite) RunSchedule(ctx context.Context, id string, at time.Time, backups ...Backup) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if !at.IsZero() {
			if err := one(tx.ExecContext(ctx, `UPDATE backup_schedules SET last_run_at = ? WHERE id = ?`, at.UnixMilli(), id)); err != nil {
				return err
			}
		}
		for _, b := range backups {
			if err := insertBackup(ctx, tx, b); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteSchedule implements Store.
func (s *SQLite) DeleteSchedule(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM backup_schedules WHERE id = ?`, id))
	})
}

// Backups implements Store.
func (s *SQLite) Backups(ctx context.Context) ([]Backup, error) {
	return s.backups(ctx, `ORDER BY created_at DESC, id DESC`)
}

// Backup implements Store.
func (s *SQLite) Backup(ctx context.Context, id string) (Backup, error) {
	return first(s.backups(ctx, `WHERE id = ?`, id))
}

func (s *SQLite) backups(ctx context.Context, where string, args ...any) ([]Backup, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Backup, error) {
		var b Backup
		var warnings, export string
		var created int64
		var finished, expires, verified sql.NullInt64
		if err := rows.Scan(&b.ID, &b.InstanceID, &b.Instance, &b.Kind, &b.Group, &b.DestinationID, &b.ScheduleID, &b.Series, &b.Reason, &b.Mode, &b.Status,
			&b.Error, &b.OperationID, &b.Size, &b.Consistency, &warnings, &b.CopyOf, &created, &finished, &expires, &verified, &export); err != nil {
			return b, err
		}
		b.CreatedAt = time.UnixMilli(created).UTC()
		b.FinishedAt, b.ExpiresAt, b.VerifiedAt = optional(finished), optional(expires), optional(verified)
		if export != "" {
			if err := json.Unmarshal([]byte(export), &b.Export); err != nil {
				return b, err
			}
		}
		return b, json.Unmarshal([]byte(warnings), &b.Warnings)
	}, `SELECT id, instance_id, instance, kind, group_name, destination_id, schedule_id, series, reason, mode, status, error, operation_id, size, consistency,
		warnings, copy_of, created_at, finished_at, expires_at, verified_at, export FROM backups `+where, args...)
}

// details gives what a backup says of itself, as the table keeps it.
func (b Backup) details() (warnings, export string, err error) {
	data, err := json.Marshal(b.Warnings)
	if err != nil || b.Export == nil {
		return string(data), "", err
	}
	more, err := json.Marshal(b.Export)
	return string(data), string(more), err
}

func insertBackup(ctx context.Context, tx *sql.Tx, b Backup) error {
	warnings, export, err := b.details()
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO backups (id, instance_id, instance, kind, group_name, destination_id, schedule_id, series, reason, mode, status, error,
			operation_id, size, consistency, warnings, copy_of, created_at, finished_at, expires_at, verified_at, export)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`,
		b.ID, b.InstanceID, b.Instance, b.Kind, b.Group, b.DestinationID, b.ScheduleID, b.Series, b.Reason, b.Mode, b.Status, b.Error, b.OperationID, b.Size,
		b.Consistency, warnings, b.CopyOf, b.CreatedAt.UnixMilli(), nullable(b.FinishedAt), nullable(b.ExpiresAt), nullable(b.VerifiedAt), export)
	return err
}

// AddBackups implements Store.
func (s *SQLite) AddBackups(ctx context.Context, backups ...Backup) error {
	return s.RunSchedule(ctx, "", time.Time{}, backups...)
}

// UpdateBackup implements Store.
func (s *SQLite) UpdateBackup(ctx context.Context, b Backup) error {
	warnings, export, err := b.details()
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE backups SET instance = ?, group_name = ?, status = ?, error = ?, operation_id = ?, size = ?, consistency = ?,
			warnings = ?, copy_of = ?, created_at = ?, finished_at = ?, expires_at = ?, verified_at = ?, export = ? WHERE id = ?`,
			b.Instance, b.Group, b.Status, b.Error, b.OperationID, b.Size, b.Consistency, warnings, b.CopyOf, b.CreatedAt.UnixMilli(),
			nullable(b.FinishedAt), nullable(b.ExpiresAt), nullable(b.VerifiedAt), export, b.ID))
	})
}

// DeleteBackup implements Store.
func (s *SQLite) DeleteBackup(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM backups WHERE id = ?`, id))
	})
}

// Copy implements Store.
func (s *SQLite) Copy(ctx context.Context, path string) error { return copyDatabase(ctx, s.db, path) }
