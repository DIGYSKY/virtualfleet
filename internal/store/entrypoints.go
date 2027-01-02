package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/traffic"
)

// Entrypoint receives traffic for an instance and its replicas.
type Entrypoint struct {
	ID        string
	Name      string
	TargetID  string // of the origin
	Spec      EntrypointSpec
	CreatedAt time.Time
}

// EntrypointSpec is what the user asked for.
type EntrypointSpec struct {
	Protocol traffic.Protocol `json:"protocol"`
	Address  string           `json:"address,omitempty"` // every address of the node when empty
	Port     uint16           `json:"port"`
	Host     string           `json:"host,omitempty"` // every domain when empty
	// TargetPort is the port of the instances.
	TargetPort uint16        `json:"target_port"`
	Rules      traffic.Rules `json:"rules"`
	// AutoCertificate says that VirtualFleet gets the certificate and renews it.
	AutoCertificate bool `json:"auto_certificate,omitempty"`
	// Former is the fingerprint of the certificate that was there before the automatic
	// one: it only serves until the authority gives that one.
	Former string `json:"former,omitempty"`
	// Redirect sends to it what comes in HTTP on the usual port.
	Redirect bool `json:"redirect,omitempty"`
	// DNS says that VirtualFleet makes the domain lead to the node.
	DNS    bool     `json:"dns,omitempty"`
	Paused []string `json:"paused,omitempty"` // instances the user took out, by ID
	// From names the isolated groups whose instances may use it, and nobody else.
	// Everybody may when it is empty.
	From []string `json:"from,omitempty"`
	// Allow holds the only addresses and networks that may use it, besides those of
	// From.
	Allow []string `json:"allow,omitempty"`
	// Shared is a domain whose certificate, for all the names right under it, serves
	// this entrypoint and others.
	Shared string `json:"shared,omitempty"`
	// Password is the hash of the one that visitors must give.
	Password string `json:"password,omitempty"`
	// Visits says that VirtualFleet counts the visitors, but those of Uncounted.
	Visits    bool     `json:"visits,omitempty"`
	Uncounted []string `json:"uncounted,omitempty"`
	// Relays are the only ones believed about the address of a visitor.
	Relays []string `json:"relays,omitempty"`
	// Maintenance shows a page instead of the site, with the words of Message. They stay
	// for the next time.
	Maintenance bool   `json:"maintenance,omitempty"`
	Message     string `json:"message,omitempty"`
	// VisitorLimit is how many requests an address may send in a minute, 0 for no limit.
	VisitorLimit int `json:"visitor_limit,omitempty"`
}

// Certified is the name that the automatic certificate is for.
func (s EntrypointSpec) Certified() string {
	if s.Shared != "" {
		return "*." + s.Shared
	}
	return s.Host
}

// Scaling says when to add and remove replicas.
type Scaling struct {
	Min int `json:"min"` // of instances, with the origin
	Max int `json:"max"`
	// Thresholds are averages over the instances that receive traffic.
	Thresholds []Threshold   `json:"thresholds"`
	All        bool          `json:"all,omitempty"` // every threshold must be crossed to add a replica, not just one
	For        time.Duration `json:"for"`
	// A replica goes away once every measure has stayed under this part of its
	// threshold, in percent.
	Down    int           `json:"down"`
	DownFor time.Duration `json:"down_for"`
}

// Measure is what a scaling can watch.
type Measure string

// The measures, for each instance.
const (
	Active  Measure = "conn" // requests in progress, or open connections in TCP
	CPU     Measure = "cpu"  // percent of its limit
	Memory  Measure = "mem"  // percent of its limit, without the cache
	Out     Measure = "out"  // Mbit/s sent to the clients
	In      Measure = "in"   // Mbit/s received from them
	Latency Measure = "lat"  // ms that 95 % of the requests do not exceed
)

// Threshold is a limit on a measure.
type Threshold struct {
	Measure Measure `json:"measure"`
	Value   float64 `json:"value"`
}

// CreateEntrypoint implements Store.
func (s *SQLite) CreateEntrypoint(ctx context.Context, e Entrypoint, keys *traffic.KeyPair) error {
	spec, err := json.Marshal(e.Spec) //nolint:gosec // its password is a hash
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := settled(ctx, tx, e.TargetID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO entrypoints (id, name, target_id, spec, created_at) VALUES (?, ?, ?, ?, ?)`,
			e.ID, e.Name, e.TargetID, string(spec), e.CreatedAt.UnixMilli())
		if isUnique(err) {
			return ErrNameTaken
		}
		if err != nil {
			return err
		}
		return s.putCertificate(ctx, tx, e.ID, keys)
	})
}

// UpdateEntrypoint implements Store.
func (s *SQLite) UpdateEntrypoint(ctx context.Context, e Entrypoint) error {
	spec, err := json.Marshal(e.Spec) //nolint:gosec // its password is a hash
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := settled(ctx, tx, e.TargetID); err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, `UPDATE entrypoints SET target_id = ?, spec = ? WHERE id = ?`, e.TargetID, string(spec), e.ID))
	})
}

// one turns a change that found nothing into ErrNotFound.
func one(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrNotFound, err)
	}
	return nil
}

// DeleteEntrypoint implements Store.
func (s *SQLite) DeleteEntrypoint(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM entrypoints WHERE id = ?`, id))
	})
}

// Entrypoints implements Store.
func (s *SQLite) Entrypoints(ctx context.Context) ([]Entrypoint, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Entrypoint, error) {
		var e Entrypoint
		var spec string
		var created int64
		if err := rows.Scan(&e.ID, &e.Name, &e.TargetID, &spec, &created); err != nil {
			return e, err
		}
		e.CreatedAt = time.UnixMilli(created).UTC()
		return e, json.Unmarshal([]byte(spec), &e.Spec)
	}, `SELECT id, name, target_id, spec, created_at FROM entrypoints ORDER BY name`)
}

// Certificates implements Store.
func (s *SQLite) Certificates(ctx context.Context) (map[string]traffic.KeyPair, error) {
	type row struct {
		id string
		traffic.KeyPair
	}
	list, err := queryAll(ctx, s.db, func(rows *sql.Rows) (row, error) {
		var r row
		var key string
		if err := rows.Scan(&r.id, &r.Chain, &key); err != nil {
			return r, err
		}
		var err error
		r.Key, err = s.vault.Open(certificateUse(r.id), key)
		return r, err
	}, `SELECT entrypoint_id, chain, key FROM certificates`)
	out := map[string]traffic.KeyPair{}
	for _, r := range list {
		out[r.id] = r.KeyPair
	}
	return out, err
}

// SetCertificate implements Store.
func (s *SQLite) SetCertificate(ctx context.Context, entrypointID string, keys *traffic.KeyPair) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM certificates WHERE entrypoint_id = ?`, entrypointID); err != nil {
			return err
		}
		return s.putCertificate(ctx, tx, entrypointID, keys)
	})
}

func (s *SQLite) putCertificate(ctx context.Context, tx *sql.Tx, id string, keys *traffic.KeyPair) error {
	if keys == nil {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO certificates (entrypoint_id, chain, key) VALUES (?, ?, ?)`, id, string(keys.Chain), s.vault.Seal(certificateUse(id), keys.Key))
	if isForeign(err) {
		return ErrNotFound
	}
	return err
}

// Scalings implements Store.
func (s *SQLite) Scalings(ctx context.Context) (map[string]Scaling, error) {
	type row struct {
		id string
		Scaling
	}
	list, err := queryAll(ctx, s.db, func(rows *sql.Rows) (row, error) {
		var r row
		var spec string
		if err := rows.Scan(&r.id, &spec); err != nil {
			return r, err
		}
		return r, json.Unmarshal([]byte(spec), &r.Scaling)
	}, `SELECT instance_id, spec FROM scalings`)
	out := map[string]Scaling{}
	for _, r := range list {
		out[r.id] = r.Scaling
	}
	return out, err
}

// Scale implements Store.
func (s *SQLite) Scale(ctx context.Context, change ScaleChange) error {
	for i := range change.Create {
		change.Create[i].Instance.OriginID = change.OriginID
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := settled(ctx, tx, change.OriginID); err != nil {
			return err
		}
		if change.Scaling != nil || change.Fixed {
			if _, err := tx.ExecContext(ctx, `DELETE FROM scalings WHERE instance_id = ?`, change.OriginID); err != nil {
				return err
			}
		}
		if change.Scaling != nil {
			spec, err := json.Marshal(change.Scaling)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `INSERT INTO scalings (instance_id, spec) VALUES (?, ?)`, change.OriginID, string(spec))
			if isForeign(err) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		}
		for _, c := range change.Create {
			if err := s.insertInstance(ctx, tx, c.Instance, c.Operation); err != nil {
				return err
			}
		}
		return s.beginThese(ctx, tx, change.Delete, instance.Stopped)
	})
}

// DeleteOrigin implements Store.
func (s *SQLite) DeleteOrigin(ctx context.Context, operations []Operation) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, op := range operations {
			for _, query := range []string{`DELETE FROM entrypoints WHERE target_id = ?`, `DELETE FROM scalings WHERE instance_id = ?`} {
				if _, err := tx.ExecContext(ctx, query, op.InstanceID); err != nil {
					return err
				}
			}
		}
		return s.beginThese(ctx, tx, operations, instance.Stopped)
	})
}

func (s *SQLite) beginThese(ctx context.Context, tx *sql.Tx, operations []Operation, wanted instance.State) error {
	for _, op := range operations {
		if err := s.begin(ctx, tx, Step{Operation: op, Wanted: wanted}); err != nil {
			return fmt.Errorf("%s: %w", op.Instance, err)
		}
	}
	return nil
}
