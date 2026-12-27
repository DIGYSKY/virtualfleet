package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/notify"
)

// Channel is where the alerts are told.
type Channel struct {
	ID        string
	Name      string
	Config    ChannelConfig
	CreatedAt time.Time
	Delivery
}

// ChannelConfig is what the user chose for a channel.
type ChannelConfig struct {
	Address  notify.Address  `json:"address"`
	Kinds    []string        `json:"kinds,omitempty"` // of alerts: all of them when empty
	OnlyNew  bool            `json:"only_new,omitempty"`
	Paused   bool            `json:"paused,omitempty"`
	Language notify.Language `json:"language"`
}

// Delivery says how the messages of a channel go.
type Delivery struct {
	SentAt       time.Time // of the last one that went through
	Attempts     int       // that failed since
	NextAt       time.Time // of the next attempt, after a failure
	Error        string
	FailingSince time.Time
}

// Notice is an alert that waits to be told by a channel.
type Notice struct {
	ID        int64
	ChannelID string
	AlertID   string
	Ended     bool
	Since     time.Time // of the alert
	Data      json.RawMessage
	CreatedAt time.Time
}

func channelUse(id string) string { return "channel " + id }

// Channels implements Store.
func (s *SQLite) Channels(ctx context.Context) ([]Channel, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Channel, error) {
		var c Channel
		var sealed string
		var created int64
		var sent, next, failing sql.NullInt64
		if err := rows.Scan(&c.ID, &c.Name, &sealed, &created, &sent, &c.Attempts, &next, &c.Error, &failing); err != nil {
			return c, err
		}
		c.CreatedAt, c.SentAt, c.NextAt, c.FailingSince = time.UnixMilli(created).UTC(), fromMilli(sent), fromMilli(next), fromMilli(failing)
		config, err := s.vault.Open(channelUse(c.ID), sealed)
		if err != nil {
			return c, fmt.Errorf("read the channel %s: %w", c.Name, err)
		}
		return c, json.Unmarshal(config, &c.Config)
	}, `SELECT id, name, config, created_at, sent_at, attempts, next_at, error, failing_since FROM channels ORDER BY name`)
}

// PutChannel implements Store.
func (s *SQLite) PutChannel(ctx context.Context, c Channel) error {
	config, err := json.Marshal(c.Config)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO channels (id, name, config, created_at, sent_at, attempts, next_at, error, failing_since) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET config = excluded.config, sent_at = excluded.sent_at, attempts = excluded.attempts,
				next_at = excluded.next_at, error = excluded.error, failing_since = excluded.failing_since`,
			c.ID, c.Name, s.vault.Seal(channelUse(c.ID), config), c.CreatedAt.UnixMilli(), milli(c.SentAt), c.Attempts, milli(c.NextAt), c.Error, milli(c.FailingSince))
		if isUnique(err) {
			return ErrNameTaken
		}
		if err == nil && c.Config.Paused {
			_, err = tx.ExecContext(ctx, `DELETE FROM notices WHERE channel_id = ?`, c.ID)
		}
		return err
	})
}

// DeleteChannel implements Store.
func (s *SQLite) DeleteChannel(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return one(tx.ExecContext(ctx, `DELETE FROM channels WHERE id = ?`, id)) })
}

// Notices implements Store.
func (s *SQLite) Notices(ctx context.Context) ([]Notice, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Notice, error) {
		var n Notice
		var data string
		var since, created int64
		err := rows.Scan(&n.ID, &n.ChannelID, &n.AlertID, &n.Ended, &since, &data, &created)
		n.Since, n.Data, n.CreatedAt = time.UnixMilli(since).UTC(), json.RawMessage(data), time.UnixMilli(created).UTC()
		return n, err
	}, `SELECT id, channel_id, alert_id, ended, since, data, created_at FROM notices ORDER BY id`)
}

// RecordDelivery implements Store.
func (s *SQLite) RecordDelivery(ctx context.Context, channelID string, d Delivery, done []int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE channels SET sent_at = ?, attempts = ?, next_at = ?, error = ?, failing_since = ? WHERE id = ?`,
			milli(d.SentAt), d.Attempts, milli(d.NextAt), d.Error, milli(d.FailingSince), channelID); err != nil {
			return err
		}
		return deleteNotices(ctx, tx, done)
	})
}

// DropNotices implements Store.
func (s *SQLite) DropNotices(ctx context.Context, ids []int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error { return deleteNotices(ctx, tx, ids) })
}

func deleteNotices(ctx context.Context, tx *sql.Tx, ids []int64) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM notices WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

func addNotices(ctx context.Context, tx *sql.Tx, list []Notice) error {
	for _, n := range list {
		// The channel may have been deleted since: the alert matters more.
		if _, err := tx.ExecContext(ctx, `INSERT INTO notices (channel_id, alert_id, ended, since, data, created_at)
			SELECT id, ?, ?, ?, ?, ? FROM channels WHERE id = ?`,
			n.AlertID, n.Ended, n.Since.UnixMilli(), string(n.Data), n.CreatedAt.UnixMilli(), n.ChannelID); err != nil {
			return err
		}
	}
	return nil
}
