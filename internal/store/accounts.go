package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
)

// The errors of the accounts.
var (
	ErrLastAdmin = errors.New("the last administrator")
	ErrNotFirst  = errors.New("there is an account already")
)

// Account is someone who may use the node.
type Account struct {
	ID           string
	Name         string
	Role         access.Role
	Password     string // hashed, empty until the invitation is accepted
	TOTPKey      []byte // nil without double authentication
	TOTPOn       bool   // false while the key waits for a first code
	TOTPStep     int64
	InvitedUntil time.Time // zero without an invitation
	Epoch        int64
	CreatedAt    time.Time
	LastLoginAt  time.Time
	Recovery     int // the recovery codes that are left
}

// Token is an API token. Its secret is only known by its hash.
type Token struct {
	ID         string
	Name       string
	Role       access.Role
	OwnerID    string // empty when it belongs to the node
	Owner      string // name
	OwnerRole  access.Role
	CreatedAt  time.Time
	ExpiresAt  time.Time // zero when it never expires
	LastUsedAt time.Time

	Agent        bool // an AI agent has it
	AsksToDeploy bool // for an agent
	// AsksToOperate is for an agent too: before it starts, stops or restarts.
	AsksToOperate bool
}

const selectAccount = `SELECT id, name, role, password, totp_key, totp_on, totp_step, invited_until, epoch, created_at, last_login_at,
	(SELECT count(*) FROM recovery_codes WHERE account_id = id) FROM accounts `

// Accounts returns the accounts, by name.
func (s *SQLite) Accounts(ctx context.Context) ([]Account, error) {
	return s.accounts(ctx, selectAccount+`ORDER BY name`)
}

// Account returns an account by its ID.
func (s *SQLite) Account(ctx context.Context, id string) (Account, error) {
	return first(s.accounts(ctx, selectAccount+`WHERE id = ?`, id))
}

// AccountByName returns an account by its name.
func (s *SQLite) AccountByName(ctx context.Context, name string) (Account, error) {
	return first(s.accounts(ctx, selectAccount+`WHERE name = ?`, name))
}

// AccountByInvitation returns the account of an invitation that is still valid.
func (s *SQLite) AccountByInvitation(ctx context.Context, hash string, now time.Time) (Account, error) {
	return first(s.accounts(ctx, selectAccount+`WHERE invitation = ? AND invited_until > ?`, hash, now.UnixMilli()))
}

func (s *SQLite) accounts(ctx context.Context, query string, args ...any) ([]Account, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Account, error) {
		var a Account
		var key string
		var created int64
		var invited, login sql.NullInt64
		err := rows.Scan(&a.ID, &a.Name, &a.Role, &a.Password, &key, &a.TOTPOn, &a.TOTPStep, &invited, &a.Epoch, &created, &login, &a.Recovery)
		if err != nil {
			return a, err
		}
		a.CreatedAt, a.InvitedUntil, a.LastLoginAt = time.UnixMilli(created).UTC(), optional(invited), optional(login)
		if key != "" {
			a.TOTPKey, err = s.vault.Open(totpUse(a.ID), key)
		}
		return a, err
	}, query, args...)
}

func totpUse(accountID string) string { return "totp " + accountID }

func optional(ms sql.NullInt64) time.Time {
	if !ms.Valid {
		return time.Time{}
	}
	return time.UnixMilli(ms.Int64).UTC()
}

func nullable(t time.Time) sql.NullInt64 {
	return sql.NullInt64{Int64: t.UnixMilli(), Valid: !t.IsZero()}
}

// CreateAccount adds an account, invited with the hash of an invitation or with
// a password already. With onlyFirst, it returns ErrNotFirst when there is
// another account.
func (s *SQLite) CreateAccount(ctx context.Context, a Account, invitation string, onlyFirst bool) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if onlyFirst {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM accounts`).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return ErrNotFirst
			}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, name, role, password, invitation, invited_until, created_at, last_login_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, a.Name, a.Role, a.Password,
			sql.NullString{String: invitation, Valid: invitation != ""}, nullable(a.InvitedUntil), a.CreatedAt.UnixMilli(), nullable(a.LastLoginAt))
		if isUnique(err) {
			return ErrNameTaken
		}
		return err
	})
}

// keepAdmin refuses to lose the last administrator who can log in.
func keepAdmin(ctx context.Context, tx *sql.Tx, leaving string) error {
	var last bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id = ?1 AND role = 'admin' AND password <> '')
		AND NOT EXISTS (SELECT 1 FROM accounts WHERE id <> ?1 AND role = 'admin' AND password <> '')`, leaving).Scan(&last)
	if err == nil && last {
		return ErrLastAdmin
	}
	return err
}

// SetRole changes the role of an account. It returns ErrLastAdmin rather than
// leave the node without an administrator.
func (s *SQLite) SetRole(ctx context.Context, id string, role access.Role) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if role != access.Admin {
			if err := keepAdmin(ctx, tx, id); err != nil {
				return err
			}
		}
		return one(tx.ExecContext(ctx, `UPDATE accounts SET role = ? WHERE id = ?`, role, id))
	})
}

// DeleteAccount removes an account and its tokens, unless it is the last
// administrator.
func (s *SQLite) DeleteAccount(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := keepAdmin(ctx, tx, id); err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id))
	})
}

// Invite replaces the invitation of an account.
func (s *SQLite) Invite(ctx context.Context, id, invitation string, until time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE accounts SET invitation = ?, invited_until = ? WHERE id = ?`, invitation, until.UnixMilli(), id))
	})
}

// AcceptInvitation sets the password of the account that an invitation is for,
// turns its double authentication off and closes its sessions. The invitation is
// spent. It returns ErrNotFound when it was not valid anymore.
func (s *SQLite) AcceptInvitation(ctx context.Context, invitation, password string, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes
			WHERE account_id = (SELECT id FROM accounts WHERE invitation = ? AND invited_until > ?)`, invitation, now.UnixMilli())
		if err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, `UPDATE accounts SET password = ?, totp_key = '', totp_on = 0, invitation = NULL, invited_until = NULL,
			epoch = epoch + 1, last_login_at = ? WHERE invitation = ? AND invited_until > ?`,
			password, now.UnixMilli(), invitation, now.UnixMilli()))
	})
}

// SetPassword changes a password and closes the sessions of the account. It
// returns the new epoch.
func (s *SQLite) SetPassword(ctx context.Context, id, password string) (int64, error) {
	var epoch int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// An invitation that waits could undo this change.
		err := tx.QueryRowContext(ctx, `UPDATE accounts SET password = ?, epoch = epoch + 1, invitation = NULL, invited_until = NULL
			WHERE id = ? RETURNING epoch`, password, id).Scan(&epoch)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return epoch, err
}

// PrepareTOTP keeps a key that waits for its first code. It returns ErrNotFound
// when the double authentication is on already. Only a code after step is good.
func (s *SQLite) PrepareTOTP(ctx context.Context, id string, key []byte, step int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE accounts SET totp_key = ?, totp_step = ? WHERE id = ? AND totp_on = 0`,
			s.vault.Seal(totpUse(id), key), step, id))
	})
}

// EnableTOTP turns the double authentication on, with the hashes of the recovery
// codes. step is the one of the code that confirmed the key.
func (s *SQLite) EnableTOTP(ctx context.Context, id string, step int64, codes []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		err := one(tx.ExecContext(ctx, `UPDATE accounts SET totp_on = 1, totp_step = ? WHERE id = ? AND totp_on = 0 AND totp_key <> ''`, step, id))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE account_id = ?`, id); err != nil {
			return err
		}
		for _, code := range codes {
			if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_codes (account_id, hash) VALUES (?, ?)`, id, code); err != nil {
				return err
			}
		}
		return nil
	})
}

// DisableTOTP turns the double authentication off.
func (s *SQLite) DisableTOTP(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE account_id = ?`, id); err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, `UPDATE accounts SET totp_on = 0, totp_key = '' WHERE id = ?`, id))
	})
}

// SpendStep takes a code of the app out of use, with those before it. It returns
// ErrNotFound when it was already.
func (s *SQLite) SpendStep(ctx context.Context, id string, step int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE accounts SET totp_step = ?1 WHERE id = ?2 AND totp_step < ?1`, step, id))
	})
}

// SpendRecoveryCode removes a recovery code, or returns ErrNotFound.
func (s *SQLite) SpendRecoveryCode(ctx context.Context, id, hash string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE account_id = ? AND hash = ?`, id, hash))
	})
}

// LoggedIn records a login.
func (s *SQLite) LoggedIn(ctx context.Context, id string, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE accounts SET last_login_at = ? WHERE id = ?`, at.UnixMilli(), id))
	})
}

//nolint:gosec // no secret, just columns
const selectToken = `SELECT t.id, t.name, t.role, COALESCE(t.owner_id, ''), COALESCE(a.name, ''), COALESCE(a.role, ''),
	t.created_at, t.expires_at, t.last_used_at, t.agent, t.asks_to_deploy, t.asks_to_operate FROM tokens t LEFT JOIN accounts a ON a.id = t.owner_id `

// Tokens returns the API tokens, by name.
func (s *SQLite) Tokens(ctx context.Context) ([]Token, error) {
	return s.tokens(ctx, selectToken+`ORDER BY t.name`)
}

// TokenByHash returns the token with this secret.
func (s *SQLite) TokenByHash(ctx context.Context, hash string) (Token, error) {
	return first(s.tokens(ctx, selectToken+`WHERE t.hash = ?`, hash))
}

func (s *SQLite) tokens(ctx context.Context, query string, args ...any) ([]Token, error) {
	return queryAll(ctx, s.db, func(rows *sql.Rows) (Token, error) {
		var t Token
		var created int64
		var expires, used sql.NullInt64
		if err := rows.Scan(&t.ID, &t.Name, &t.Role, &t.OwnerID, &t.Owner, &t.OwnerRole, &created, &expires, &used, &t.Agent, &t.AsksToDeploy, &t.AsksToOperate); err != nil {
			return t, err
		}
		t.CreatedAt, t.ExpiresAt, t.LastUsedAt = time.UnixMilli(created).UTC(), optional(expires), optional(used)
		return t, nil
	}, query, args...)
}

// CreateToken adds a token, known by the hash of its secret.
func (s *SQLite) CreateToken(ctx context.Context, t Token, hash string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO tokens (id, name, role, hash, owner_id, created_at, expires_at, agent, asks_to_deploy, asks_to_operate) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			t.ID, t.Name, t.Role, hash, sql.NullString{String: t.OwnerID, Valid: t.OwnerID != ""}, t.CreatedAt.UnixMilli(), nullable(t.ExpiresAt),
			t.Agent, t.AsksToDeploy, t.AsksToOperate)
		if isUnique(err) {
			return ErrNameTaken
		}
		if isForeign(err) {
			return ErrNotFound
		}
		return err
	})
}

// DeleteToken revokes a token.
func (s *SQLite) DeleteToken(ctx context.Context, id string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `DELETE FROM tokens WHERE id = ?`, id))
	})
}

// TokenUsed records that a token was used.
func (s *SQLite) TokenUsed(ctx context.Context, id string, at time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE tokens SET last_used_at = ? WHERE id = ?`, at.UnixMilli(), id))
	})
}
