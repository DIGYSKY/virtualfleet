package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"syscall"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

// keptOperations bounds the history. Open operations are always kept.
const keptOperations = 1000

// SQLite is the Store of the core.
type SQLite struct {
	db    *sql.DB
	lock  *os.File
	vault *vault.Vault
}

var _ Store = (*SQLite)(nil)

// Unlock returns the vault of the secrets. sealed tells that the database holds
// some already: they only open with the key that they were sealed with.
type Unlock func(sealed bool) (*vault.Vault, error)

// Open opens the database, creating or migrating it as needed. Only one process
// at a time may hold it.
func Open(ctx context.Context, path string, unlock Unlock) (*SQLite, error) {
	s, err := open(ctx, path, embedded)
	if err != nil {
		return nil, err
	}
	if err := s.seal(ctx, unlock); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("open state %s: %w", path, err)
	}
	return s, nil
}

func open(ctx context.Context, path string, migrations fs.FS) (*SQLite, error) {
	lock, err := lockFile(path + ".lock")
	if err != nil {
		return nil, err
	}
	s := &SQLite{lock: lock}
	if err := s.init(ctx, path, migrations); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("open state %s: %w", path, err)
	}
	return s, nil
}

func (s *SQLite) init(ctx context.Context, path string, migrations fs.FS) error {
	// Create the file ourselves: it may hold secrets, only its owner may read it.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // the path comes from the administrator
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if s.db, err = connect(path); err != nil {
		return err
	}
	return migrate(ctx, s.db, path, migrations)
}

func connect(path string) (*sql.DB, error) {
	dsn := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: url.Values{
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // a single writer (ADR-0007)
	return db, nil
}

// CopyClosed copies the database of a server that does not run to a new file, as it is:
// this version may not know its schema, and changes nothing in it.
func CopyClosed(ctx context.Context, path, to string) error {
	free, err := Lock(path)
	if err != nil {
		return err
	}
	defer free()
	db, err := connect(path)
	if err != nil {
		return err
	}
	return errors.Join(copyDatabase(ctx, db, to), db.Close())
}

func lockFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // built from the state directory
	if err != nil {
		return nil, fmt.Errorf("lock state: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil { //nolint:gosec // a file descriptor fits
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%s is held by another VirtualFleet server", path)
		}
		return nil, fmt.Errorf("lock state: %w", err)
	}
	return f, nil
}

// Lock holds the state of a server that does not run, so that none starts meanwhile.
func Lock(path string) (release func(), err error) {
	f, err := lockFile(path + ".lock")
	if err != nil {
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}

// Close implements Store.
func (s *SQLite) Close() error {
	var err error
	if s.db != nil {
		err = s.db.Close()
	}
	return errors.Join(err, s.lock.Close()) // closing releases the lock
}

func (s *SQLite) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("state: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback() // err is the useful one
		return fmt.Errorf("state: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("state: %w", err)
	}
	return nil
}

func isUnique(err error) bool { return isConstraint(err, sqlite3.SQLITE_CONSTRAINT_UNIQUE) }

func isPrimary(err error) bool { return isConstraint(err, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY) }

func isForeign(err error) bool { return isConstraint(err, sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY) }

func isConstraint(err error, code int) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && e.Code() == code
}

// Create implements Store.
func (s *SQLite) Create(ctx context.Context, i Instance, op Operation, runs ...Run) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := s.insertInstance(ctx, tx, i, op); err != nil {
			return err
		}
		for _, r := range runs {
			if err := s.insertRun(ctx, tx, r); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SQLite) insertInstance(ctx context.Context, tx *sql.Tx, i Instance, op Operation) error {
	if err := s.putInstance(ctx, tx, i); err != nil {
		return err
	}
	return insertOperation(ctx, tx, op)
}

func (s *SQLite) putInstance(ctx context.Context, tx *sql.Tx, i Instance) error {
	spec, err := json.Marshal(i.Spec)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO instances (id, kind, name, group_name, spec, wanted, created_at, origin_id, parent_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, i.ID, i.Kind, i.Name, i.Group, s.vault.Seal(instanceUse(i.ID), spec), i.Wanted, i.CreatedAt.UnixMilli(),
		sql.NullString{String: i.OriginID, Valid: i.OriginID != ""}, sql.NullString{String: i.ParentID, Valid: i.ParentID != ""})
	if isUnique(err) {
		return ErrNameTaken
	}
	if isForeign(err) { // its parent has just been deleted
		return ErrNotFound
	}
	return err
}

// Begin implements Store.
func (s *SQLite) Begin(ctx context.Context, op Operation, wanted instance.State) error {
	return s.BeginAll(ctx, Step{Operation: op, Wanted: wanted})
}

// BeginAll implements Store.
func (s *SQLite) BeginAll(ctx context.Context, steps ...Step) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, step := range steps {
			if err := s.begin(ctx, tx, step); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SQLite) begin(ctx context.Context, tx *sql.Tx, step Step) error {
	id := step.Operation.InstanceID
	// First: the settings must not change under an operation that is open.
	if err := insertOperation(ctx, tx, step.Operation); err != nil {
		return err
	}
	err := one(tx.ExecContext(ctx, `UPDATE instances SET wanted = CASE WHEN ?1 = '' THEN wanted ELSE ?1 END WHERE id = ?2`,
		string(step.Wanted), id))
	if err != nil || step.Spec == nil && step.Group == "" {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE instances SET previous_spec = spec, previous_group = group_name WHERE id = ?`, id); err != nil {
		return err
	}
	if step.Spec != nil {
		spec, err := json.Marshal(step.Spec)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE instances SET spec = ? WHERE id = ?`, s.vault.Seal(instanceUse(id), spec), id); err != nil {
			return err
		}
	}
	if step.Group != "" {
		_, err = tx.ExecContext(ctx, `UPDATE instances SET group_name = ? WHERE id = ?`, step.Group, id)
	}
	return err
}

// Update implements Store.
func (s *SQLite) Update(ctx context.Context, i Instance) error {
	spec, err := json.Marshal(i.Spec)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var open int
		err := tx.QueryRowContext(ctx, `SELECT count(*) FROM operations WHERE instance_id = ? AND status IN ('pending', 'running')`, i.ID).Scan(&open)
		if err != nil {
			return err
		}
		if open > 0 {
			return ErrBusy
		}
		if err := settled(ctx, tx, i.ID); err != nil {
			return err
		}
		err = one(tx.ExecContext(ctx, `UPDATE instances SET name = ?, group_name = ?, spec = ?, wanted = ?, drift = ? WHERE id = ?`,
			i.Name, i.Group, s.vault.Seal(instanceUse(i.ID), spec), i.Wanted, i.Drift, i.ID))
		if isUnique(err) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE instances SET name = ? || substr(name, instr(name, '/')) WHERE parent_id = ?`, i.Name, i.ID)
		return err
	})
}

// related counts the operations in progress on the parent of an instance, and on
// what runs inside it: each would disturb the others.
const related = `SELECT count(*) FROM operations WHERE status IN ('pending', 'running') AND instance_id IN
	(SELECT parent_id FROM instances WHERE id = ?1 UNION ALL SELECT id FROM instances WHERE parent_id = ?1)`

func insertOperation(ctx context.Context, tx *sql.Tx, op Operation) error {
	if !instance.OfAdoption(op.Action) {
		for _, id := range []string{op.InstanceID, op.Params.Source} {
			if err := settled(ctx, tx, id); err != nil {
				return err
			}
		}
	}
	var disturbed int
	if err := tx.QueryRowContext(ctx, related, op.InstanceID).Scan(&disturbed); err != nil {
		return err
	}
	if disturbed > 0 {
		return ErrBusy
	}
	params, err := json.Marshal(op.Params)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO operations (id, instance_id, instance_name, kind, action, params, status, created_at, actor_kind, actor)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		op.ID, op.InstanceID, op.Instance, op.Kind, op.Action, string(params), Pending, op.CreatedAt.UnixMilli(), op.Actor.Kind, op.Actor.Name)
	if isUnique(err) {
		return ErrBusy
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM operations WHERE status IN ('succeeded', 'failed')
		AND seq <= (SELECT max(seq) FROM operations) - ?`, keptOperations)
	return err
}

// SetRunning implements Store.
func (s *SQLite) SetRunning(ctx context.Context, operationID string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE operations SET status = 'running' WHERE id = ? AND status = 'pending'`, operationID)
		return err
	})
}

// Finish implements Store.
func (s *SQLite) Finish(ctx context.Context, operationID, failure string, forget bool) error {
	status := Succeeded
	if failure != "" {
		status = Failed
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := recordStep(ctx, tx, operationID, failure, forget); err != nil {
			return err
		}
		if forget {
			_, err := tx.ExecContext(ctx, `DELETE FROM instances
				WHERE id = (SELECT instance_id FROM operations WHERE id = ?)`, operationID)
			if err != nil {
				return err
			}
		}
		if failure != "" {
			_, err := tx.ExecContext(ctx, `UPDATE instances SET spec = previous_spec, group_name = previous_group
				WHERE previous_spec IS NOT NULL AND id = (SELECT instance_id FROM operations WHERE id = ?)`, operationID)
			if err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE instances SET previous_spec = NULL, previous_group = NULL
			WHERE id = (SELECT instance_id FROM operations WHERE id = ?)`, operationID)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		_, err = tx.ExecContext(ctx, `UPDATE operations SET status = ?, error = ?, finished_at = ? WHERE id = ?`,
			status, failure, now, operationID)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO audit_results (operation, at, failure) VALUES (?, ?, ?)`, operationID, now, failure)
		return err
	})
}

// SetDrift implements Store.
func (s *SQLite) SetDrift(ctx context.Context, instanceID, drift string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE instances SET drift = ? WHERE id = ?`, drift, instanceID)
		return err
	})
}

const selectInstance = `SELECT id, kind, name, group_name, spec, wanted, drift, created_at, COALESCE(origin_id, ''), COALESCE(previous_spec, ''), COALESCE(parent_id, '') FROM instances `

// Instances implements Store.
func (s *SQLite) Instances(ctx context.Context) ([]Instance, error) {
	return s.instances(ctx, selectInstance+`ORDER BY name`)
}

// InstanceByName implements Store.
func (s *SQLite) InstanceByName(ctx context.Context, name string) (Instance, error) {
	return first(s.instances(ctx, selectInstance+`WHERE name = ?`, name))
}

// InstanceByID implements Store.
func (s *SQLite) InstanceByID(ctx context.Context, id string) (Instance, error) {
	return first(s.instances(ctx, selectInstance+`WHERE id = ?`, id))
}

func first[T any](list []T, err error) (T, error) {
	var zero T
	if err != nil {
		return zero, err
	}
	if len(list) == 0 {
		return zero, ErrNotFound
	}
	return list[0], nil
}

func (s *SQLite) instances(ctx context.Context, query string, args ...any) ([]Instance, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Instance, error) {
		var i Instance
		var spec, previous string
		var created int64
		if err := rows.Scan(&i.ID, &i.Kind, &i.Name, &i.Group, &spec, &i.Wanted, &i.Drift, &created, &i.OriginID, &previous, &i.ParentID); err != nil {
			return i, err
		}
		i.CreatedAt = time.UnixMilli(created).UTC()
		data, err := s.vault.Open(instanceUse(i.ID), spec)
		if err != nil {
			return i, err
		}
		if err := json.Unmarshal(data, &i.Spec); err != nil || previous == "" {
			return i, err
		}
		if data, err = s.vault.Open(instanceUse(i.ID), previous); err != nil {
			return i, err
		}
		return i, json.Unmarshal(data, &i.Previous)
	}, query, args...)
}

func queryAll[T any](ctx context.Context, db *sql.DB, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("state: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("state: %w", err)
	}
	return out, nil
}

const selectOperation = `SELECT id, instance_id, instance_name, kind, action, params, status, error, created_at, finished_at, actor_kind, actor FROM operations `

// Operation implements Store.
func (s *SQLite) Operation(ctx context.Context, id string) (Operation, error) {
	return first(s.operations(ctx, selectOperation+`WHERE id = ?`, id))
}

// Operations implements Store.
func (s *SQLite) Operations(ctx context.Context, instanceID string, limit int) ([]Operation, error) {
	return s.operations(ctx, selectOperation+`WHERE instance_id = ? ORDER BY seq DESC LIMIT ?`, instanceID, limit)
}

// LatestOperations implements Store.
func (s *SQLite) LatestOperations(ctx context.Context, limit int) ([]Operation, error) {
	return s.operations(ctx, selectOperation+`ORDER BY seq DESC LIMIT ?`, limit)
}

// ForceStop implements Store.
func (s *SQLite) ForceStop(ctx context.Context, instanceID string) (Operation, error) {
	const open = `WHERE instance_id = ? AND action = 'stop' AND status IN ('pending', 'running')`
	if err := s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE operations SET params = json_set(params, '$.stop_timeout', 0) `+open, instanceID))
	}); err != nil {
		return Operation{}, err
	}
	return first(s.operations(ctx, selectOperation+`WHERE instance_id = ? AND action = 'stop' ORDER BY seq DESC LIMIT 1`, instanceID))
}

// FailedOperations implements Store.
func (s *SQLite) FailedOperations(ctx context.Context, since time.Time) ([]Operation, error) {
	return s.operations(ctx, selectOperation+`WHERE status = 'failed' AND action <> 'backup' AND finished_at >= ? AND NOT EXISTS (
		SELECT 1 FROM operations AS later WHERE later.seq > operations.seq AND later.status IN ('succeeded', 'failed') AND later.action <> 'backup'
			AND (later.instance_id = operations.instance_id OR later.instance_name = operations.instance_name)
		) ORDER BY seq`, since.UnixMilli())
}

// Open implements Store.
func (s *SQLite) Open(ctx context.Context) ([]Operation, error) {
	return s.operations(ctx, selectOperation+`WHERE status IN ('pending', 'running') ORDER BY seq`)
}

// OpenSince implements Store.
func (s *SQLite) OpenSince(ctx context.Context, t time.Time) ([]Operation, error) {
	return s.operations(ctx, selectOperation+`WHERE status IN ('pending', 'running') OR finished_at >= ? ORDER BY seq`, t.UnixMilli())
}

func (s *SQLite) operations(ctx context.Context, query string, args ...any) ([]Operation, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Operation, error) {
		var o Operation
		var params string
		var created int64
		var finished sql.NullInt64
		err := rows.Scan(&o.ID, &o.InstanceID, &o.Instance, &o.Kind, &o.Action, &params, &o.Status, &o.Error, &created, &finished, &o.Actor.Kind, &o.Actor.Name)
		if err != nil {
			return o, err
		}
		o.CreatedAt = time.UnixMilli(created).UTC()
		if finished.Valid {
			o.FinishedAt = time.UnixMilli(finished.Int64).UTC()
		}
		return o, json.Unmarshal([]byte(params), &o.Params)
	}, query, args...)
}

// Managed implements Store.
func (s *SQLite) Managed(ctx context.Context, instanceID string) (instance.Managed, error) {
	i, err := s.InstanceByID(ctx, instanceID)
	if err != nil {
		return instance.Managed{}, err
	}
	_, name := instance.SplitName(i.Name)
	out := instance.NewManaged(i.Kind, i.ID, name, i.Group)
	if i.ParentID == "" {
		return out, nil
	}
	parent, err := s.Managed(ctx, i.ParentID)
	return out.In(parent), err
}

// Parents implements Store.
func (s *SQLite) Parents(ctx context.Context) ([]instance.Parent, error) {
	list, err := s.Instances(ctx)
	var out []instance.Parent
	for _, i := range list {
		if len(i.Spec.Inside) > 0 {
			out = append(out, instance.Parent{Target: instance.NewManaged(i.Kind, i.ID, i.Name, i.Group), Inside: i.Spec.Inside})
		}
	}
	return out, err
}
