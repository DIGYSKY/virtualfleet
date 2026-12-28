package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// KeepBuildCache implements Store.
func (s *SQLite) KeepBuildCache(ctx context.Context, engine, appID string, c instance.BuildCache) error {
	if len(c.All) == 0 { // the engine did not say
		return nil
	}
	all, err := json.Marshal(c.All)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM build_cache WHERE engine = ? AND step NOT IN (SELECT value FROM json_each(?))`, engine, string(all)); err != nil {
			return err
		}
		for _, step := range c.Used {
			at := step.UsedAt.UnixMilli()
			// What no app of ours made may belong to someone else.
			if _, err := tx.ExecContext(ctx, `INSERT INTO build_cache (engine, step, app_id, used_at)
				SELECT ?1, ?2, ?3, ?4 WHERE ?5 OR EXISTS (SELECT 1 FROM build_cache WHERE engine = ?1 AND step = ?2)
				ON CONFLICT DO NOTHING`, engine, step.ID, appID, at, step.New); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE build_cache SET used_at = ? WHERE engine = ? AND step = ?`, at, engine, step.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// BuildCache implements Store.
func (s *SQLite) BuildCache(ctx context.Context) (map[string][]instance.CacheStep, error) {
	return s.buildCache(ctx, "")
}

// UselessBuildCache implements Store.
func (s *SQLite) UselessBuildCache(ctx context.Context) (map[string][]instance.CacheStep, error) {
	return s.buildCache(ctx, "HAVING count(*) FILTER (WHERE app_id IN (SELECT id FROM apps)) = 0")
}

func (s *SQLite) buildCache(ctx context.Context, having string) (map[string][]instance.CacheStep, error) {
	out := map[string][]instance.CacheStep{}
	_, err := queryAll(ctx, s.db, func(rows *sql.Rows) (struct{}, error) {
		var engine string
		var step instance.CacheStep
		var at int64
		err := rows.Scan(&engine, &step.ID, &at)
		step.UsedAt = time.UnixMilli(at).UTC()
		out[engine] = append(out[engine], step)
		return struct{}{}, err
	}, `SELECT engine, step, max(used_at) FROM build_cache GROUP BY engine, step `+having+` ORDER BY engine, step`)
	return out, err
}

// ForgetBuildCache implements Store.
func (s *SQLite) ForgetBuildCache(ctx context.Context, engine string, except []string) error {
	kept, err := json.Marshal(append([]string{}, except...))
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM build_cache WHERE engine = ? AND app_id NOT IN (SELECT id FROM apps)
			AND step NOT IN (SELECT value FROM json_each(?))`, engine, string(kept))
		return err
	})
}
