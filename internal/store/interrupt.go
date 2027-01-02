package store

import (
	"context"
	"database/sql"
	"time"
)

// Interrupt ends as failed everything that was under way. It is for a state that was
// restored: what it was doing then must not go on now.
func (s *SQLite) Interrupt(ctx context.Context, reason string) (int, error) {
	open, err := s.Open(ctx)
	if err != nil {
		return 0, err
	}
	for _, op := range open {
		if err := s.Finish(ctx, op.ID, reason, false); err != nil {
			return 0, err
		}
	}
	return len(open), s.inTx(ctx, func(tx *sql.Tx) error {
		now := time.Now().UnixMilli()
		for _, query := range []string{
			`UPDATE backups SET status = 'failed', error = ?1, finished_at = ?2 WHERE status IN ('waiting', 'running')`,
			`UPDATE releases SET status = 'failed', error = ?1, finished_at = ?2 WHERE status IN ('waiting', 'building', 'deploying')`,
			`UPDATE runs SET status = 'failed', error = ?1, finished_at = ?2 WHERE status IN ('waiting', 'running')`,
			`UPDATE approvals SET status = 'failed', error = ?1, decided_at = ?2 WHERE status IN ('waiting', 'running')`,
		} {
			if _, err := tx.ExecContext(ctx, query, reason, now); err != nil {
				return err
			}
		}
		return nil
	})
}
