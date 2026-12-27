package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Script is one that new VMs can run.
type Script struct {
	Name        string
	Description string
	Body        string
	ChangedAt   time.Time
}

// RunStatus is the progress of a run.
type RunStatus string

// The statuses of a run.
const (
	RunWaiting   RunStatus = "waiting"
	RunRunning   RunStatus = "running"
	RunSucceeded RunStatus = "succeeded"
	RunFailed    RunStatus = "failed"
	RunSkipped   RunStatus = "skipped" // one before it failed
)

// Done says whether nothing more will happen by itself.
func (s RunStatus) Done() bool { return s != RunWaiting && s != RunRunning }

// Run is a script that a VM runs once.
type Run struct {
	ID         string // changes when it runs again
	InstanceID string
	Number     int // from 1, in the order in which they run
	Script     string
	Work       Work
	Status     RunStatus
	Error      string
	StartedAt  time.Time
	FinishedAt time.Time
}

// Work is what a run needs. It is gone once the run has succeeded.
type Work struct {
	Body    string            `json:"body"`
	Values  map[string]string `json:"values,omitempty"`
	Secrets map[string]string `json:"secrets,omitempty"`
}

func scriptUse(name string) string    { return "script " + name }
func runUse(instanceID string) string { return "run " + instanceID }

// Scripts implements Store.
func (s *SQLite) Scripts(ctx context.Context) ([]Script, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Script, error) {
		var out Script
		var sealed string
		var changed int64
		if err := rows.Scan(&out.Name, &out.Description, &sealed, &changed); err != nil {
			return out, err
		}
		out.ChangedAt = time.UnixMilli(changed).UTC()
		body, err := s.vault.Open(scriptUse(out.Name), sealed)
		out.Body = string(body)
		return out, err
	}, `SELECT name, description, body, changed_at FROM scripts ORDER BY name`)
}

// PutScript implements Store.
func (s *SQLite) PutScript(ctx context.Context, script Script) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO scripts (name, description, body, changed_at) VALUES (?, ?, ?, ?)`,
			script.Name, script.Description, s.sealText(scriptUse(script.Name), script.Body), script.ChangedAt.UnixMilli())
		return err
	})
}

// DeleteScript implements Store.
func (s *SQLite) DeleteScript(ctx context.Context, name string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM scripts WHERE name = ?`, name))
	})
}

func (s *SQLite) sealWork(r Run) (string, error) {
	if r.Status == RunSucceeded {
		return "", nil
	}
	data, err := json.Marshal(r.Work)
	return s.vault.Seal(runUse(r.InstanceID), data), err
}

func (s *SQLite) insertRun(ctx context.Context, tx *sql.Tx, r Run) error {
	work, err := s.sealWork(r)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO runs (id, instance_id, number, script, work, status) VALUES (?, ?, ?, ?, ?, ?)`,
		r.ID, r.InstanceID, r.Number, r.Script, work, r.Status)
	return err
}

// Runs implements Store.
func (s *SQLite) Runs(ctx context.Context, instanceID string) ([]Run, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Run, error) {
		var r Run
		var sealed string
		var started, finished sql.NullInt64
		if err := rows.Scan(&r.ID, &r.InstanceID, &r.Number, &r.Script, &sealed, &r.Status, &r.Error, &started, &finished); err != nil {
			return r, err
		}
		r.StartedAt, r.FinishedAt = optional(started), optional(finished)
		if sealed == "" {
			return r, nil
		}
		data, err := s.vault.Open(runUse(r.InstanceID), sealed)
		if err != nil {
			return r, err
		}
		return r, json.Unmarshal(data, &r.Work)
	}, `SELECT id, instance_id, number, script, work, status, error, started_at, finished_at FROM runs
		WHERE ? = '' OR instance_id = ? ORDER BY instance_id, number`, instanceID, instanceID)
}

// UpdateRuns implements Store.
func (s *SQLite) UpdateRuns(ctx context.Context, runs ...Run) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, r := range runs {
			work, err := s.sealWork(r)
			if err != nil {
				return err
			}
			err = one(tx.ExecContext(ctx, `UPDATE runs SET id = ?, work = ?, status = ?, error = ?, started_at = ?, finished_at = ? WHERE instance_id = ? AND number = ?`,
				r.ID, work, r.Status, r.Error, nullable(r.StartedAt), nullable(r.FinishedAt), r.InstanceID, r.Number))
			if err != nil {
				return err
			}
		}
		return nil
	})
}
