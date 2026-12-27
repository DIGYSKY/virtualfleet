package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/forge"
)

// Forge is an access to the repositories of a forge.
type Forge struct {
	ID        string
	Name      string
	Account   forge.Account
	ChangedAt time.Time
}

// Trigger says what makes a new version by itself.
type Trigger string

// The triggers.
const (
	OnCommit  Trigger = "commit"
	OnTag     Trigger = "tag"
	OnRelease Trigger = "release" // of the forge
	Manual    Trigger = "manual"
)

// Ref is what there is to deploy. Its commit may not be known.
type Ref struct {
	Branch string `json:"branch,omitempty"`
	Tag    string `json:"tag,omitempty"`
	Commit string `json:"commit,omitempty"`
}

// Watch is what VirtualFleet knows of the repository of an app.
type Watch struct {
	Seen Ref `json:"seen,omitzero"` // the last one that was dealt with
	// Offer waits for someone to accept it.
	Offer  *Ref `json:"offer,omitempty"`
	Paused bool `json:"paused,omitempty"`
	// Error says why the repository cannot be read, since Failing.
	Error   string    `json:"error,omitempty"`
	Failing time.Time `json:"failing,omitzero"`
}

func forgeUse(id string) string { return "forge " + id }

// Forges implements Store.
func (s *SQLite) Forges(ctx context.Context) ([]Forge, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Forge, error) {
		var f Forge
		var sealed string
		var changed int64
		if err := rows.Scan(&f.ID, &f.Name, &sealed, &changed); err != nil {
			return f, err
		}
		f.ChangedAt = time.UnixMilli(changed).UTC()
		config, err := s.vault.Open(forgeUse(f.ID), sealed)
		if err != nil {
			return f, err
		}
		return f, json.Unmarshal(config, &f.Account)
	}, `SELECT id, name, config, changed_at FROM forges ORDER BY name`)
}

// PutForge implements Store.
func (s *SQLite) PutForge(ctx context.Context, f Forge) error {
	config, err := json.Marshal(f.Account)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO forges (id, name, config, changed_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET config = excluded.config, changed_at = excluded.changed_at`,
			f.ID, f.Name, s.vault.Seal(forgeUse(f.ID), config), f.ChangedAt.UnixMilli())
		if isUnique(err) {
			return ErrNameTaken
		}
		return err
	})
}

// DeleteForge implements Store.
func (s *SQLite) DeleteForge(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return one(tx.ExecContext(ctx, `DELETE FROM forges WHERE id = ?`, id)) })
}

// Watches implements Store.
func (s *SQLite) Watches(ctx context.Context) (map[string]Watch, error) {
	out := map[string]Watch{}
	_, err := queryAll(ctx, s.db, func(rows *sql.Rows) (w Watch, err error) {
		var id, state string
		if err := rows.Scan(&id, &state); err != nil {
			return w, err
		}
		err = json.Unmarshal([]byte(state), &w)
		out[id] = w
		return w, err
	}, `SELECT app_id, state FROM watches`)
	return out, err
}

// PutWatch implements Store.
func (s *SQLite) PutWatch(ctx context.Context, appID string, w Watch) error {
	state, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO watches (app_id, state) VALUES (?, ?) ON CONFLICT (app_id) DO UPDATE SET state = excluded.state`,
			appID, string(state))
		if isForeign(err) {
			return ErrNotFound
		}
		return err
	})
}
