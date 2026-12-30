package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// TrialStatus is the progress of a trial.
type TrialStatus string

// The statuses of a trial. One that is skipped says nothing of the backup.
const (
	TrialRunning   TrialStatus = "running"
	TrialSucceeded TrialStatus = "succeeded"
	TrialFailed    TrialStatus = "failed"
	TrialSkipped   TrialStatus = "skipped"
)

// Trial is the last time that a backup of an instance was restored in a copy, to see
// whether it starts (ADR-0067).
type Trial struct {
	ID         string // of the copy too
	ScheduleID string
	InstanceID string
	Instance   string // its name at that time
	Kind       instance.Kind
	BackupID   string
	Status     TrialStatus
	Error      string // why it failed, or was skipped
	Notes      []string
	// Failure is the last one, until a trial succeeds: one that is skipped, or that goes
	// on, does not say that all is well again.
	Failure    string
	FailedAt   time.Time
	StartedAt  time.Time
	FinishedAt time.Time
}

// Copy names the copy of a trial for its engine.
func (t Trial) Copy() string { return instance.TrialPrefix + t.ID[max(0, len(t.ID)-12):] }

// Trials implements Store.
func (s *SQLite) Trials(ctx context.Context) ([]Trial, error) {
	return s.trials(ctx, `ORDER BY started_at, id`)
}

func (s *SQLite) trials(ctx context.Context, where string, args ...any) ([]Trial, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Trial, error) {
		var t Trial
		var notes string
		var started int64
		var failed, finished sql.NullInt64
		if err := rows.Scan(&t.ID, &t.ScheduleID, &t.InstanceID, &t.Instance, &t.Kind, &t.BackupID, &t.Status, &t.Error, &notes, &t.Failure, &failed, &started, &finished); err != nil {
			return t, err
		}
		t.FailedAt, t.StartedAt, t.FinishedAt = optional(failed), time.UnixMilli(started).UTC(), optional(finished)
		return t, json.Unmarshal([]byte(notes), &t.Notes)
	}, `SELECT id, schedule_id, instance_id, instance, kind, backup_id, status, error, notes, failure, failed_at, started_at, finished_at FROM backup_trials `+where, args...)
}

// PutTrial implements Store.
func (s *SQLite) PutTrial(ctx context.Context, t Trial) error {
	notes, err := json.Marshal(t.Notes)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO backup_trials (id, schedule_id, instance_id, instance, kind, backup_id, status, error, notes, failure, failed_at, started_at, finished_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (schedule_id, instance_id) DO UPDATE SET id = excluded.id, instance = excluded.instance, kind = excluded.kind, backup_id = excluded.backup_id,
				status = excluded.status, error = excluded.error, notes = excluded.notes, failure = excluded.failure, failed_at = excluded.failed_at,
				started_at = excluded.started_at, finished_at = excluded.finished_at`,
			t.ID, t.ScheduleID, t.InstanceID, t.Instance, t.Kind, t.BackupID, t.Status, t.Error, string(notes), t.Failure, nullable(t.FailedAt), t.StartedAt.UnixMilli(), nullable(t.FinishedAt))
		return err
	})
}

// DeleteTrial implements Store.
func (s *SQLite) DeleteTrial(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM backup_trials WHERE id = ?`, id))
	})
}

// ManagedTrial implements Store.
func (s *SQLite) ManagedTrial(ctx context.Context, id string) (instance.Managed, error) {
	t, err := first(s.trials(ctx, `WHERE id = ? AND status = 'running'`, id))
	if err != nil {
		return instance.Managed{}, err
	}
	return instance.NewManaged(t.Kind, t.ID, t.Copy(), instance.TrialGroup), nil
}
