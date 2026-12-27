package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Group is a set of instances that share rules (ADR-0039).
type Group struct {
	Name        string // it never changes
	Description string
	Config      GroupConfig
	CreatedAt   time.Time
}

// GroupConfig is what a group brings to its instances.
type GroupConfig struct {
	// The networks and the pool of a new instance that names none.
	ContainerNetwork string `json:"container_network,omitempty"`
	VMNetwork        string `json:"vm_network,omitempty"`
	Pool             string `json:"pool,omitempty"`
	Limits           Limits `json:"limits,omitzero"`
	// Isolated gives the group networks of its own. With Offline, they do not lead
	// to the Internet.
	Isolated bool `json:"isolated,omitempty"`
	Offline  bool `json:"offline,omitempty"`
	// Previews says that it was made for the previews of a project.
	Previews bool `json:"previews,omitempty"`
}

// Limits bound what the instances of a group ask for, together. 0 is no limit.
type Limits struct {
	VCPU      float64 `json:"vcpu,omitempty"`
	Memory    int64   `json:"memory,omitempty"`
	Disk      int64   `json:"disk,omitempty"`
	Instances int     `json:"instances,omitempty"`
}

// Groups implements Store.
func (s *SQLite) Groups(ctx context.Context) ([]Group, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Group, error) {
		var g Group
		var config string
		var created int64
		if err := rows.Scan(&g.Name, &g.Description, &config, &created); err != nil {
			return g, err
		}
		g.CreatedAt = time.UnixMilli(created).UTC()
		return g, json.Unmarshal([]byte(config), &g.Config)
	}, `SELECT name, description, config, created_at FROM instance_groups ORDER BY name`)
}

// CreateGroup implements Store.
func (s *SQLite) CreateGroup(ctx context.Context, g Group, secrets []SharedSecret, copies ...Creation) error {
	config, err := json.Marshal(g.Config)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO instance_groups (name, description, config, created_at) VALUES (?, ?, ?, ?)`,
			g.Name, g.Description, string(config), g.CreatedAt.UnixMilli())
		if isUnique(err) || isPrimary(err) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		for _, secret := range secrets {
			if err := s.addShared(ctx, tx, secret); err != nil {
				return err
			}
		}
		for _, c := range copies {
			if err := s.insertInstance(ctx, tx, c.Instance, c.Operation); err != nil {
				return err
			}
		}
		return nil
	})
}

// UpdateGroup implements Store.
func (s *SQLite) UpdateGroup(ctx context.Context, g Group, steps ...Step) error {
	config, err := json.Marshal(g.Config)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := one(tx.ExecContext(ctx, `UPDATE instance_groups SET description = ?, config = ? WHERE name = ?`, g.Description, string(config), g.Name))
		if err != nil {
			return err
		}
		for _, step := range steps {
			if err := s.begin(ctx, tx, step); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteGroup implements Store.
func (s *SQLite) DeleteGroup(ctx context.Context, name string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var used int
		err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM instances WHERE group_name = ?1 OR previous_group = ?1)
			+ (SELECT count(*) FROM projects WHERE name = ?1) + (SELECT count(*) FROM shared_secrets WHERE group_name = ?1)`, name).Scan(&used)
		if err != nil {
			return err
		}
		if used > 0 {
			return ErrNotEmpty
		}
		return one(tx.ExecContext(ctx, `DELETE FROM instance_groups WHERE name = ?`, name))
	})
}
