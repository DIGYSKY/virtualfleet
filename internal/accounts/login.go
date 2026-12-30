package accounts

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// Refusal is a login that was refused. It wraps the error that the caller gets
// with what the audit log keeps.
type Refusal struct {
	Err     *instance.Error
	Blocked bool // this failure was the last one allowed for a while
	Silent  bool // the address was blocked already: the log has it
}

func (r *Refusal) Error() string { return r.Err.Error() }
func (r *Refusal) Unwrap() error { return r.Err }

// reserve takes one of the attempts that the address of the context has. The
// caller defers its undo: only refused counts it.
func (k *Keeper) reserve(ctx context.Context) (*attempt, error) {
	try, until, ok := k.addresses.try(network(access.OriginOf(ctx).Address))
	if !ok {
		return try, tooMany(until)
	}
	return try, nil
}

func tooMany(until time.Time) error {
	err := instance.Errorf(instance.CodeTooManyAttempts, "too many failed attempts: wait until %s", until.UTC().Format(time.RFC3339))
	err.Details = map[string]string{"until": until.UTC().Format(time.RFC3339)}
	return &Refusal{Err: err, Silent: true}
}

// refused counts the attempts, which were wrong.
func (k *Keeper) refused(ctx context.Context, message string, tries ...*attempt) error {
	k.log.Warn("login refused", "address", access.OriginOf(ctx).Address, "reason", message)
	out := &Refusal{Err: instance.Errorf(instance.CodeUnauthorized, "%s", message)}
	for _, try := range tries {
		try.fail()
		out.Blocked = out.Blocked || try.last()
	}
	return out
}

// LoginWithToken checks the administration token. Nobody can guess it: it works
// even from an address that is blocked, and is thus the way back in.
func (k *Keeper) LoginWithToken(ctx context.Context, token string) error {
	if k.IsAdminToken(token) {
		return nil
	}
	try, err := k.reserve(ctx)
	if err != nil {
		return err
	}
	return k.refused(ctx, "this is not the administration token", try)
}

// Login checks a password and, with the double authentication, a code. Without
// a code, it answers CodeCodeRequired once the password is right.
func (k *Keeper) Login(ctx context.Context, name, password, code string) (store.Account, error) {
	const wrong = "the name or the password is wrong"
	try, err := k.reserve(ctx)
	if err != nil {
		return store.Account{}, err
	}
	defer try.undo()
	a, err := k.store.AccountByName(ctx, strings.TrimSpace(name))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return a, err
	}
	// Without such an account the hash is empty, which takes as long.
	ok, err := k.hasher.matches(ctx, a.Password, password)
	if err != nil {
		return a, err
	}
	if !ok {
		return store.Account{Name: a.Name}, k.refused(ctx, wrong, try)
	}
	if a.TOTPOn {
		if code == "" {
			k.halfway(ctx, a)
			return store.Account{Name: a.Name}, instance.Errorf(instance.CodeCodeRequired, "a code of the authenticator app is required")
		}
		if err := k.checkCode(ctx, a, code, try); err != nil {
			return store.Account{Name: a.Name}, err
		}
	}
	if !a.TOTPOn && access.OriginOf(ctx).Outside {
		return store.Account{Name: a.Name}, instance.Errorf(instance.CodeTOTPRequired,
			"this address is open to the Internet: turn on the double authentication of your account from the local network first")
	}
	if err := k.store.LoggedIn(ctx, a.ID, now()); err != nil {
		return a, k.gone(err, a.Name)
	}
	return a, nil
}

// checkCode takes a code of the app or a recovery code, once. The attempts are
// counted by account too: whoever tries has the password already, and could
// have many addresses.
func (k *Keeper) checkCode(ctx context.Context, a store.Account, code string, try *attempt) error {
	byAccount, until, ok := k.known.try("code of " + a.ID)
	if !ok {
		return tooMany(until)
	}
	defer byAccount.undo()
	k.finished(ctx, a)
	code = plainCode(code)
	var err error
	if len(code) == totpDigits {
		step, right := totpStep(a.TOTPKey, code, time.Now(), a.TOTPStep)
		err = store.ErrNotFound
		if right {
			err = k.store.SpendStep(ctx, a.ID, step)
		}
	} else {
		err = k.store.SpendRecoveryCode(ctx, a.ID, hashSecret(code))
	}
	if errors.Is(err, store.ErrNotFound) {
		return k.refused(ctx, "this code is wrong, or was used already", try, byAccount)
	}
	return err
}

// ReadInvitation returns the account of an invitation.
func (k *Keeper) ReadInvitation(ctx context.Context, token string) (store.Account, error) {
	try, err := k.reserve(ctx)
	if err != nil {
		return store.Account{}, err
	}
	defer try.undo()
	a, err := k.store.AccountByInvitation(ctx, hashSecret(token), now())
	if errors.Is(err, store.ErrNotFound) {
		return a, k.refused(ctx, badInvitation, try)
	}
	return a, err
}

const badInvitation = "this invitation was used already, was replaced or has expired"

// AcceptInvitation sets the password of the invited account.
func (k *Keeper) AcceptInvitation(ctx context.Context, token, password string) (store.Account, error) {
	a, err := k.ReadInvitation(ctx, token)
	if err != nil {
		return a, err
	}
	if err := checkPassword(password, a.Name); err != nil {
		return a, err
	}
	hash, err := k.hasher.hash(ctx, password)
	if err != nil {
		return a, err
	}
	if err := k.store.AcceptInvitation(ctx, hashSecret(token), hash, now()); errors.Is(err, store.ErrNotFound) {
		return a, instance.Errorf(instance.CodeUnauthorized, badInvitation)
	} else if err != nil {
		return a, err
	}
	k.Cut(a.ID)
	// Cut has ended this very request, if it came with a session of the account.
	return k.Account(context.WithoutCancel(ctx), a.ID)
}

// prove checks the password of someone who is logged in.
func (k *Keeper) prove(ctx context.Context, id, password string) (store.Account, error) {
	a, err := k.Account(ctx, id)
	if err != nil {
		return a, err
	}
	try, until, ok := k.known.try("password of " + id)
	if !ok {
		return a, tooMany(until)
	}
	defer try.undo()
	right, err := k.hasher.matches(ctx, a.Password, password)
	if err != nil {
		return a, err
	}
	if !right {
		try.fail()
		return a, &Refusal{Err: instance.Errorf(instance.CodeForbidden, "the password is wrong"), Blocked: try.last()}
	}
	return a, nil
}

// Confirm checks once more who is logged in, before what a stolen session must not do: the
// password, and a code with the double authentication. A mistake does not end the session.
func (k *Keeper) Confirm(ctx context.Context, id, password, code string) error {
	a, err := k.prove(ctx, id, password)
	if err != nil {
		return err
	}
	if !a.TOTPOn {
		if access.OriginOf(ctx).Outside { // it was turned off since
			return instance.Errorf(instance.CodeTOTPRequired, "this address is open to the Internet: turn on the double authentication of your account first")
		}
		return nil
	}
	if code == "" {
		return instance.Errorf(instance.CodeCodeRequired, "a code of the authenticator app is required")
	}
	try, err := k.reserve(ctx)
	if err != nil {
		return err
	}
	defer try.undo()
	err = k.checkCode(ctx, a, code, try)
	var wrong *Refusal
	if errors.As(err, &wrong) && wrong.Err.Code == instance.CodeUnauthorized {
		wrong.Err.Code, wrong.Err.Details = instance.CodeForbidden, map[string]string{"wrong": "code"}
	}
	return err
}

// ChangePassword changes the password of an account. Its sessions are worth
// nothing anymore, except those that get the new epoch. The caller must then
// call Cut.
func (k *Keeper) ChangePassword(ctx context.Context, id, current, password string) (int64, error) {
	a, err := k.prove(ctx, id, current)
	if err != nil {
		return 0, err
	}
	if err := checkPassword(password, a.Name); err != nil {
		return 0, err
	}
	hash, err := k.hasher.hash(ctx, password)
	if err != nil {
		return 0, err
	}
	epoch, err := k.store.SetPassword(ctx, id, hash)
	if err != nil {
		return 0, k.gone(err, a.Name)
	}
	return epoch, nil
}

// TOTPKey is a key for an authenticator app.
type TOTPKey struct{ Key, URI string }

var errTOTPOn = instance.Errorf(instance.CodeInvalid, "the double authentication is on already")

// PrepareTOTP gives an account a new key, which waits for its first code.
func (k *Keeper) PrepareTOTP(ctx context.Context, id, password string) (TOTPKey, error) {
	a, err := k.prove(ctx, id, password)
	if err != nil {
		return TOTPKey{}, err
	}
	key := newTOTPKey()
	// Until the first code, the last step says when the key was made.
	if err := k.store.PrepareTOTP(ctx, id, key, oldestStep(time.Now())-1); errors.Is(err, store.ErrNotFound) {
		return TOTPKey{}, errTOTPOn
	} else if err != nil {
		return TOTPKey{}, err
	}
	return TOTPKey{Key: base32Text.EncodeToString(key), URI: totpURI(key, k.node, a.Name)}, nil
}

// EnableTOTP turns the double authentication on with a first code, and returns
// the recovery codes.
func (k *Keeper) EnableTOTP(ctx context.Context, id, code string) ([]string, error) {
	a, err := k.Account(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case a.TOTPOn:
		return nil, errTOTPOn
	case a.TOTPKey == nil:
		return nil, invalid("ask for a key first")
	case oldestStep(time.Now())-a.TOTPStep > maxPending:
		return nil, invalid("this key is too old: ask for another one")
	}
	try, until, ok := k.known.try("setup of " + id)
	if !ok {
		return nil, tooMany(until)
	}
	defer try.undo()
	step, ok := totpStep(a.TOTPKey, plainCode(code), time.Now(), a.TOTPStep)
	if !ok {
		try.fail()
		return nil, invalid("this code is wrong: check that the clocks of the phone and of the node are right")
	}
	codes, hashes := newRecoveryCodes()
	if err := k.store.EnableTOTP(ctx, id, step, hashes); errors.Is(err, store.ErrNotFound) {
		return nil, errTOTPOn
	} else if err != nil {
		return nil, err
	}
	return codes, nil
}

// DisableTOTP turns the double authentication off.
func (k *Keeper) DisableTOTP(ctx context.Context, id, password string) error {
	a, err := k.prove(ctx, id, password)
	if err != nil {
		return err
	}
	return k.gone(k.store.DisableTOTP(ctx, id), a.Name)
}
