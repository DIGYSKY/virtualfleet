package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
)

// Routine is a script that runs by itself, as often as it is told to.
type Routine struct {
	ID          string
	Name        string
	Description string
	Work        Work
	Config      RoutineConfig
	CreatedAt   time.Time
	LastDueAt   time.Time // the last time that was dealt with, zero before
}

// RoutineConfig says when and where a routine runs, and what it may do.
type RoutineConfig struct {
	At     *Timing        `json:"at,omitempty"` // nil without a fixed time
	Events []RoutineEvent `json:"events,omitempty"`
	// About keeps the events of these instances and these apps only, and Alerts those of
	// these kinds of alerts.
	About  []string `json:"about,omitempty"`
	Alerts []string `json:"alerts,omitempty"`

	// InstanceID is the instance that runs the script. Without one, the script gets a
	// container for itself, made of Image.
	InstanceID string `json:"instance_id,omitempty"`
	Image      string `json:"image,omitempty"`
	// Role is what the script may do with vfctl, in its own container. Empty means nothing.
	Role access.Role `json:"role,omitempty"`

	Timeout int  `json:"timeout"` // in minutes
	Paused  bool `json:"paused,omitempty"`
	// Since is when someone last changed it: what was to run before does not count.
	Since time.Time `json:"since"`
}

// Timing is one or several times of the day, in the time of the node.
type Timing struct {
	Minute int            `json:"minute"`          // of the day
	Every  int            `json:"every,omitempty"` // in minutes, from Minute to the end of the day. Once when zero
	Days   []time.Weekday `json:"days,omitempty"`  // every day when empty
}

// RoutineEvent is something that can start a routine.
type RoutineEvent string

// The events that can start a routine.
const (
	AlertOpened         RoutineEvent = "alert_opened"
	AlertEnded          RoutineEvent = "alert_ended"
	DeploymentSucceeded RoutineEvent = "deployment_succeeded"
	DeploymentFailed    RoutineEvent = "deployment_failed"
	BackupSuccess       RoutineEvent = "backup_succeeded"
	BackupFailure       RoutineEvent = "backup_failed"
)

// RoutineEvents are all of them.
var RoutineEvents = []RoutineEvent{AlertOpened, AlertEnded, DeploymentSucceeded, DeploymentFailed, BackupSuccess, BackupFailure}

// ExecutionCause says why a routine ran.
type ExecutionCause string

// The causes of an execution.
const (
	OnDemand   ExecutionCause = "demand"
	OnSchedule ExecutionCause = "schedule"
	OnEvent    ExecutionCause = "event"
)

// The statuses that only an execution has.
const (
	RunMissed   RunStatus = "missed"   // the server was off at that time
	RunCanceled RunStatus = "canceled" // someone stopped it
)

// Execution is one time that a routine ran, or should have.
type Execution struct {
	ID         string
	RoutineID  string
	Number     int // from 1
	Cause      ExecutionCause
	Reason     string            // who asked, or the event
	Details    map[string]string // of the event: the variables that the script gets
	Status     RunStatus
	Error      string
	CreatedAt  time.Time
	StartedAt  time.Time
	FinishedAt time.Time
}

func routineUse(id string) string { return "routine " + id }

// Routines implements Store.
func (s *SQLite) Routines(ctx context.Context) ([]Routine, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Routine, error) {
		var r Routine
		var sealed, config string
		var created int64
		var due sql.NullInt64
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &sealed, &config, &created, &due); err != nil {
			return r, err
		}
		r.CreatedAt, r.LastDueAt = time.UnixMilli(created).UTC(), optional(due)
		data, err := s.vault.Open(routineUse(r.ID), sealed)
		if err != nil {
			return r, err
		}
		if err := json.Unmarshal(data, &r.Work); err != nil {
			return r, err
		}
		return r, json.Unmarshal([]byte(config), &r.Config)
	}, `SELECT id, name, description, work, config, created_at, last_due_at FROM routines ORDER BY name`)
}

// PutRoutine implements Store.
func (s *SQLite) PutRoutine(ctx context.Context, r Routine) error {
	work, err := json.Marshal(r.Work)
	if err != nil {
		return err
	}
	config, err := json.Marshal(r.Config)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO routines (id, name, description, work, config, created_at, last_due_at) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET description = excluded.description, work = excluded.work, config = excluded.config`,
			r.ID, r.Name, r.Description, s.vault.Seal(routineUse(r.ID), work), string(config), r.CreatedAt.UnixMilli(), nullable(r.LastDueAt))
		if isUnique(err) {
			return ErrNameTaken
		}
		return err
	})
}

// DeleteRoutine implements Store.
func (s *SQLite) DeleteRoutine(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM routines WHERE id = ?`, id))
	})
}

// AddExecution implements Store.
func (s *SQLite) AddExecution(ctx context.Context, e Execution, due time.Time) (Execution, error) {
	details, err := json.Marshal(e.Details)
	if err != nil {
		return e, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		if !due.IsZero() {
			if err := one(tx.ExecContext(ctx, `UPDATE routines SET last_due_at = ? WHERE id = ?`, due.UnixMilli(), e.RoutineID)); err != nil {
				return err
			}
		}
		// The oldest ones go away, so the number comes from the newest.
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(number), 0) + 1 FROM executions WHERE routine_id = ?`, e.RoutineID).Scan(&e.Number); err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, `INSERT INTO executions (id, routine_id, number, cause, reason, details, status, error, created_at, started_at, finished_at)
			SELECT ?, id, ?, ?, ?, ?, ?, ?, ?, ?, ? FROM routines WHERE id = ?`,
			e.ID, e.Number, e.Cause, e.Reason, string(details), e.Status, e.Error, e.CreatedAt.UnixMilli(), nullable(e.StartedAt), nullable(e.FinishedAt), e.RoutineID))
	})
	return e, err
}

// Executions implements Store.
func (s *SQLite) Executions(ctx context.Context, routineID string) ([]Execution, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Execution, error) {
		var e Execution
		var details string
		var created int64
		var started, finished sql.NullInt64
		if err := rows.Scan(&e.ID, &e.RoutineID, &e.Number, &e.Cause, &e.Reason, &details, &e.Status, &e.Error, &created, &started, &finished); err != nil {
			return e, err
		}
		e.CreatedAt, e.StartedAt, e.FinishedAt = time.UnixMilli(created).UTC(), optional(started), optional(finished)
		return e, json.Unmarshal([]byte(details), &e.Details)
	}, `SELECT id, routine_id, number, cause, reason, details, status, error, created_at, started_at, finished_at FROM executions
		WHERE ? = '' OR routine_id = ? ORDER BY routine_id, number DESC`, routineID, routineID)
}

// UpdateExecution implements Store.
func (s *SQLite) UpdateExecution(ctx context.Context, e Execution) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE executions SET status = ?, error = ?, started_at = ?, finished_at = ? WHERE id = ?`,
			e.Status, e.Error, nullable(e.StartedAt), nullable(e.FinishedAt), e.ID))
	})
}

// TrimExecutions implements Store.
func (s *SQLite) TrimExecutions(ctx context.Context, keep int) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM executions WHERE status NOT IN ('waiting', 'running')
			AND number <= (SELECT max(number) FROM executions AS o WHERE o.routine_id = executions.routine_id) - ?`, keep)
		return err
	})
}
