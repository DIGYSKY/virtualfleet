package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
)

// ApprovalStatus says where the request of an AI agent is.
type ApprovalStatus string

// The statuses of an approval.
const (
	ApprovalWaiting  ApprovalStatus = "waiting"
	ApprovalRunning  ApprovalStatus = "running" // accepted, and being done
	ApprovalDone     ApprovalStatus = "done"
	ApprovalFailed   ApprovalStatus = "failed"
	ApprovalRefused  ApprovalStatus = "refused"
	ApprovalExpired  ApprovalStatus = "expired"
	ApprovalOutdated ApprovalStatus = "outdated" // things changed since
)

// Approval is something that an AI agent asks for, and that a person accepts or
// refuses (ADR-0071).
type Approval struct {
	ID        string
	TokenID   string
	Agent     string // the name of the token
	Action    string // the operation of the API
	Target    string
	Request   ApprovalRequest
	Status    ApprovalStatus
	CreatedAt time.Time
	ExpiresAt time.Time

	DecidedAt time.Time    // zero until then
	By        access.Actor // only its kind and its name
	Reason    string       // why it was refused
	Operation string       // that it started
	Error     string
}

// ApprovalRequest is the very request, and what was known when it was made.
type ApprovalRequest struct {
	Method string `json:"method"`
	Path   string `json:"path"` // with its parameters, from the root of the API
	Body   []byte `json:"body,omitempty"`
	// Plan is what it would do, as the API says it.
	Plan json.RawMessage `json:"plan"`
	// Situation must be the same when it is accepted.
	Situation string `json:"situation"`
}

func approvalUse(id string) string { return "approval " + id }

const selectApproval = `SELECT id, token_id, agent, action, target, request, status, created_at, expires_at, decided_at, actor_kind, actor,
	reason, operation, error FROM approvals `

// Approvals returns what the agents asked for and that has this status, or all of it when
// it is empty, newest first.
func (s *SQLite) Approvals(ctx context.Context, status ApprovalStatus) ([]Approval, error) {
	return s.approvals(ctx, selectApproval+`WHERE ? IN ('', status) ORDER BY created_at DESC, id`, status)
}

// Approval returns a request by its ID.
func (s *SQLite) Approval(ctx context.Context, id string) (Approval, error) {
	return first(s.approvals(ctx, selectApproval+`WHERE id = ?`, id))
}

func (s *SQLite) approvals(ctx context.Context, query string, args ...any) ([]Approval, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Approval, error) {
		var a Approval
		var sealed string
		var created, expires int64
		var decided sql.NullInt64
		if err := rows.Scan(&a.ID, &a.TokenID, &a.Agent, &a.Action, &a.Target, &sealed, &a.Status, &created, &expires, &decided, &a.By.Kind, &a.By.Name,
			&a.Reason, &a.Operation, &a.Error); err != nil {
			return a, err
		}
		a.CreatedAt, a.ExpiresAt, a.DecidedAt = time.UnixMilli(created).UTC(), time.UnixMilli(expires).UTC(), optional(decided)
		request, err := s.vault.Open(approvalUse(a.ID), sealed)
		if err != nil {
			return a, err
		}
		return a, json.Unmarshal(request, &a.Request)
	}, query, args...)
}

// AddApproval records a request. It returns ErrNameTaken when the ID is in use, and
// ErrNotFound when the token is gone.
func (s *SQLite) AddApproval(ctx context.Context, a Approval) error {
	request, err := json.Marshal(a.Request)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO approvals (id, token_id, agent, action, target, request, status, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			a.ID, a.TokenID, a.Agent, a.Action, a.Target, s.vault.Seal(approvalUse(a.ID), request), a.Status, a.CreatedAt.UnixMilli(), a.ExpiresAt.UnixMilli())
		switch {
		case isUnique(err) || isPrimary(err):
			return ErrNameTaken
		case isForeign(err):
			return ErrNotFound
		}
		return err
	})
}

// UpdateApproval changes what became of a request, if it still has the status from. It
// returns ErrBusy otherwise: a request is only answered once.
func (s *SQLite) UpdateApproval(ctx context.Context, a Approval, from ApprovalStatus) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := one(tx.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_at = ?, actor_kind = ?, actor = ?, reason = ?, operation = ?, error = ?
			WHERE id = ? AND status = ?`,
			a.Status, nullable(a.DecidedAt), a.By.Kind, a.By.Name, a.Reason, a.Operation, a.Error, a.ID, from))
		if errors.Is(err, ErrNotFound) {
			return ErrBusy
		}
		return err
	})
}

// EndApprovals closes the requests that nobody answered in time, and forgets those that
// were made before.
func (s *SQLite) EndApprovals(ctx context.Context, now, before time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE approvals SET status = ?, decided_at = expires_at WHERE status = ? AND expires_at <= ?`,
			ApprovalExpired, ApprovalWaiting, now.UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM approvals WHERE created_at < ? AND status NOT IN (?, ?)`,
			before.UnixMilli(), ApprovalWaiting, ApprovalRunning)
		return err
	})
}
