package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// keptAdoptions bounds the history. Those that did not end are always kept.
const keptAdoptions = 50

// Goal is what an adoption is heading to.
type Goal string

// The goals of an adoption.
const (
	ToAdopt Goal = "adopt"
	ToUndo  Goal = "undo"
)

// Adoption takes over instances that VirtualFleet did not create, one after the other.
type Adoption struct {
	ID         string
	Group      string
	Goal       Goal
	Actor      access.Actor // only its kind and its name
	Items      []Adopted    // in the order of the work
	CreatedAt  time.Time
	FinishedAt time.Time // zero until everything is done, or undone
}

// Adopted is one instance of an adoption.
type Adopted struct {
	InstanceID string
	Name       string // the one it takes
	Kind       instance.Kind
	Origin     instance.Origin
	// Step is the last action that succeeded, or empty.
	Step    instance.Action
	Failure string // of the last action, if it failed
}

// ErrAdopting refuses an operation on an instance whose adoption goes on. It is
// also an ErrBusy.
var ErrAdopting = fmt.Errorf("%w: the instance is being adopted", ErrBusy)

// settled returns ErrBusy while the adoption of an instance goes on.
func settled(ctx context.Context, tx *sql.Tx, instanceID string) error {
	var open int
	err := tx.QueryRowContext(ctx, `SELECT count(*) FROM adopted JOIN adoptions ON adoptions.id = adoption_id
		WHERE instance_id = ? AND finished_at IS NULL`, instanceID).Scan(&open)
	if err == nil && open > 0 {
		return ErrAdopting
	}
	return err
}

// BeginAdoption implements Store.
func (s *SQLite) BeginAdoption(ctx context.Context, a Adoption, instances []Instance) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, i := range instances {
			if err := s.putInstance(ctx, tx, i); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO adoptions (id, group_name, goal, actor_kind, actor, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			a.ID, a.Group, a.Goal, a.Actor.Kind, a.Actor.Name, a.CreatedAt.UnixMilli())
		if err != nil {
			return err
		}
		for n, item := range a.Items {
			origin, err := json.Marshal(item.Origin)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO adopted (adoption_id, position, instance_id, instance_name, kind, origin) VALUES (?, ?, ?, ?, ?, ?)`,
				a.ID, n, item.InstanceID, item.Name, item.Kind, string(origin))
			if err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM adoptions WHERE finished_at IS NOT NULL AND seq <= (SELECT max(seq) FROM adoptions) - ?`, keptAdoptions)
		return err
	})
}

// ResumeAdoption implements Store.
func (s *SQLite) ResumeAdoption(ctx context.Context, id string, goal Goal) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := one(tx.ExecContext(ctx, `UPDATE adoptions SET goal = ? WHERE id = ? AND finished_at IS NULL`, goal, id)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE adopted SET failure = '' WHERE adoption_id = ?`, id)
		return err
	})
}

// FinishAdoption implements Store.
func (s *SQLite) FinishAdoption(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE adoptions SET finished_at = ? WHERE id = ? AND finished_at IS NULL`, time.Now().UnixMilli(), id)
		return err
	})
}

// recordStep keeps the result of an operation in the adoption that it belongs to.
// An instance that stays after a release has nothing left to go back to.
func recordStep(ctx context.Context, tx *sql.Tx, operationID, failure string, forget bool) error {
	_, err := tx.ExecContext(ctx, `UPDATE adopted SET failure = ?1, step = CASE WHEN ?1 <> '' THEN step
		WHEN o.action = 'release' AND NOT ?3 THEN 'settle' ELSE o.action END
		FROM operations AS o WHERE o.id = ?2 AND o.action IN ('adopt', 'settle', 'release') AND adopted.instance_id = o.instance_id
		AND adoption_id IN (SELECT id FROM adoptions WHERE finished_at IS NULL)`, failure, operationID, forget)
	return err
}

// Adoption implements Store.
func (s *SQLite) Adoption(ctx context.Context, id string) (Adoption, error) {
	return first(s.adoptions(ctx, `WHERE a.id = ?`, id))
}

// Adoptions implements Store.
func (s *SQLite) Adoptions(ctx context.Context) ([]Adoption, error) { return s.adoptions(ctx, ``) }

// OpenAdoptions implements Store.
func (s *SQLite) OpenAdoptions(ctx context.Context) ([]Adoption, error) {
	return s.adoptions(ctx, `WHERE a.finished_at IS NULL`)
}

func (s *SQLite) adoptions(ctx context.Context, where string, args ...any) ([]Adoption, error) {
	rows, err := queryAll(ctx, s.db, func(rows *sql.Rows) (Adoption, error) {
		var a Adoption
		var item Adopted
		var origin string
		var created int64
		var finished sql.NullInt64
		err := rows.Scan(&a.ID, &a.Group, &a.Goal, &a.Actor.Kind, &a.Actor.Name, &created, &finished,
			&item.InstanceID, &item.Name, &item.Kind, &origin, &item.Step, &item.Failure)
		if err != nil {
			return a, err
		}
		a.CreatedAt = time.UnixMilli(created).UTC()
		if finished.Valid {
			a.FinishedAt = time.UnixMilli(finished.Int64).UTC()
		}
		err = json.Unmarshal([]byte(origin), &item.Origin)
		a.Items = []Adopted{item}
		return a, err
	}, `SELECT a.id, a.group_name, a.goal, a.actor_kind, a.actor, a.created_at, a.finished_at,
		i.instance_id, i.instance_name, i.kind, i.origin, i.step, i.failure
		FROM adoptions a JOIN adopted i ON i.adoption_id = a.id `+where+` ORDER BY a.seq DESC, i.position`, args...)
	var out []Adoption
	for _, row := range rows {
		if n := len(out); n > 0 && out[n-1].ID == row.ID {
			out[n-1].Items = append(out[n-1].Items, row.Items...)
			continue
		}
		out = append(out, row)
	}
	return out, err
}
