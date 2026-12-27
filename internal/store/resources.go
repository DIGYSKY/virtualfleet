package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// Network is a network VirtualFleet made, for the instances of one kind.
type Network struct {
	ID        string
	Kind      instance.Kind
	Name      string // after the one of the instance that it is inside, if any
	Spec      instance.NetworkSpec
	AppID     string // of the app that it was made for, if any
	Group     string // the group that it was made for, if any
	CreatedAt time.Time
}

// Pool is a storage pool VirtualFleet made.
type Pool struct {
	ID        string
	Name      string
	Path      string
	CreatedAt time.Time
}

// Networks implements Store.
func (s *SQLite) Networks(ctx context.Context) ([]Network, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Network, error) {
		var n Network
		var spec string
		var created int64
		if err := rows.Scan(&n.ID, &n.Kind, &n.Name, &spec, &n.AppID, &n.Group, &created); err != nil {
			return n, err
		}
		n.CreatedAt = time.UnixMilli(created).UTC()
		return n, json.Unmarshal([]byte(spec), &n.Spec)
	}, `SELECT id, kind, name, spec, app_id, group_name, created_at FROM networks ORDER BY name`)
}

// PutNetwork implements Store.
func (s *SQLite) PutNetwork(ctx context.Context, n Network) error {
	spec, err := json.Marshal(n.Spec)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO networks (id, kind, name, spec, app_id, group_name, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			n.ID, n.Kind, n.Name, string(spec), n.AppID, n.Group, n.CreatedAt.UnixMilli())
		return err
	})
}

// ManagedNetwork implements Store.
func (s *SQLite) ManagedNetwork(ctx context.Context, id string) (instance.Managed, error) {
	parent := ""
	out, err := first(queryAll(ctx, s.db, func(rows *sql.Rows) (instance.Managed, error) {
		var kind instance.Kind
		var name string
		err := rows.Scan(&kind, &name)
		parent, name = instance.SplitName(name)
		return instance.NewManaged(kind, id, name, ""), err
	}, `SELECT kind, name FROM networks WHERE id = ?`, id))
	if err != nil || parent == "" {
		return out, err
	}
	i, err := s.InstanceByName(ctx, parent)
	if err != nil {
		return instance.Managed{}, err
	}
	in, err := s.Managed(ctx, i.ID)
	return out.In(in), err
}

// DeleteNetwork implements Store.
func (s *SQLite) DeleteNetwork(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM networks WHERE id = ?`, id))
	})
}

// Pools implements Store.
func (s *SQLite) Pools(ctx context.Context) ([]Pool, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Pool, error) {
		var p Pool
		var created int64
		err := rows.Scan(&p.ID, &p.Name, &p.Path, &created)
		p.CreatedAt = time.UnixMilli(created).UTC()
		return p, err
	}, `SELECT id, name, path, created_at FROM pools ORDER BY name`)
}

// PutPool implements Store.
func (s *SQLite) PutPool(ctx context.Context, p Pool) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO pools (id, name, path, created_at) VALUES (?, ?, ?, ?)`,
			p.ID, p.Name, p.Path, p.CreatedAt.UnixMilli())
		return err
	})
}

// ManagedPool implements Store.
func (s *SQLite) ManagedPool(ctx context.Context, id string) (instance.Managed, error) {
	return first(queryAll(ctx, s.db, func(rows *sql.Rows) (instance.Managed, error) {
		var name string
		err := rows.Scan(&name)
		return instance.NewManaged(instance.VM, id, name, ""), err
	}, `SELECT name FROM pools WHERE id = ?`, id))
}

// DeletePool implements Store.
func (s *SQLite) DeletePool(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM pools WHERE id = ?`, id))
	})
}

// Owners implements Store.
func (s *SQLite) Owners(ctx context.Context) (map[string]Owner, error) {
	list, err := queryAll(ctx, s.db, func(rows *sql.Rows) (Owner, error) {
		var id, name, group string
		var kind instance.Kind
		var o Owner
		err := rows.Scan(&id, &kind, &name, &group, &o.Former, &o.App)
		o.Managed = instance.NewManaged(kind, id, name, group)
		return o, err
	}, `SELECT id, kind, name, group_name, 0, 0 FROM instances
		UNION ALL SELECT a.id, 'vm', a.name, p.name, 0, 1 FROM apps a JOIN projects p ON p.id = a.project_id
		UNION ALL SELECT id, kind, name, group_name, 1, 0 FROM former_instances WHERE id NOT IN (SELECT id FROM instances)`)
	out := make(map[string]Owner, len(list))
	for _, o := range list {
		out[o.Managed.ID()] = o
	}
	return out, err
}
