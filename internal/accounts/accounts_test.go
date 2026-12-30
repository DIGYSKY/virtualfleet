package accounts

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
	"github.com/DIGYSKY/virtualfleet/internal/vault"
)

const (
	good  = "correct horse battery"
	other = "another good password"
)

type world struct {
	*Keeper
	t     *testing.T
	state *store.SQLite
	cut   []string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	secrets, err := vault.New(bytes.Repeat([]byte{7}, vault.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	state, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "a.db"), func(bool) (*vault.Vault, error) { return secrets, nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = state.Close() })
	w := &world{Keeper: New(state, "admin-token", slog.New(slog.DiscardHandler)), t: t, state: state}
	w.Cut = func(id string) { w.cut = append(w.cut, id) }
	return w
}

// from is a request that comes from an address.
func from(t *testing.T, address string) context.Context {
	return access.WithOrigin(t.Context(), access.Origin{Via: access.Web, Address: address})
}

func (w *world) first() store.Account {
	w.t.Helper()
	a, err := w.SetUp(from(w.t, "10.0.0.1"), w.SetupCode(), "camille", good)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

// add creates an account and accepts its invitation.
func (w *world) add(name string, role access.Role) store.Account {
	w.t.Helper()
	i, _, err := w.Create(w.t.Context(), name, role, false)
	if err != nil {
		w.t.Fatal(err)
	}
	a, err := w.AcceptInvitation(from(w.t, "10.0.0.2"), i.Token, good)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func expect(t *testing.T, what string, err error, code instance.Code) {
	t.Helper()
	if code == "" && err != nil || code != "" && (err == nil || instance.CodeOf(err) != code) {
		t.Errorf("%s: %v (%s), want %q", what, err, instance.CodeOf(err), code)
	}
}

func TestSetUpWorksOnce(t *testing.T) {
	w := newWorld(t)
	ctx := from(t, "10.0.0.1")
	_, err := w.SetUp(ctx, "AAAA-BBBB-CCCC", "camille", good)
	expect(t, "wrong code", err, instance.CodeUnauthorized)
	_, err = w.SetUp(ctx, "", "camille", good)
	expect(t, "no code", err, instance.CodeUnauthorized)
	_, err = w.SetUp(ctx, w.SetupCode(), "Camille", good)
	expect(t, "bad name", err, instance.CodeInvalid)
	_, err = w.SetUp(ctx, w.SetupCode(), "camille", "short")
	expect(t, "short password", err, instance.CodeWeakPassword)
	if needed, _ := w.NeedsSetup(ctx); !needed {
		t.Error("the setup is over before the first account")
	}
	a, err := w.SetUp(ctx, " "+strings.ToLower(w.SetupCode())+" ", "camille", good)
	if err != nil || a.Role != access.Admin || a.LastLoginAt.IsZero() || a.Epoch == 0 {
		t.Fatalf("first account = %+v %v", a, err)
	}
	if needed, _ := w.NeedsSetup(ctx); needed {
		t.Error("the setup goes on after the first account")
	}
	_, err = w.SetUp(ctx, w.SetupCode(), "eve", good)
	expect(t, "second setup", err, instance.CodeForbidden)
	_, err = w.SetUp(ctx, "admin-token", "eve", good)
	expect(t, "second setup with the token", err, instance.CodeForbidden)
}

// The node of someone who used the administration token before accounts existed.
func TestSetUpWithTheAdministrationToken(t *testing.T) {
	w := newWorld(t)
	if _, err := w.SetUp(t.Context(), "admin-token\n", "camille", good); err != nil {
		t.Fatal(err)
	}
	if err := w.LoginWithToken(t.Context(), "admin-token"); err != nil {
		t.Errorf("the token no longer works: %v", err)
	}
}

func TestLogin(t *testing.T) {
	w := newWorld(t)
	w.first()
	ctx := from(t, "10.0.0.1")
	if a, err := w.Login(ctx, " camille ", good, ""); err != nil || a.Name != "camille" {
		t.Errorf("login = %+v %v", a, err)
	}
	if _, _, err := w.Create(ctx, "dora", access.Viewer, false); err != nil {
		t.Fatal(err)
	}
	for what, try := range map[string][2]string{
		"wrong password": {"camille", good + "!"}, "no password": {"camille", ""}, "nobody": {"eve", good},
		"no password yet": {"dora", ""}, "huge password": {"camille", strings.Repeat("a", 5000)},
	} {
		a, err := w.Login(from(t, "10.1.0."+string(rune('1'+len(what)%9))), try[0], try[1], "")
		expect(t, what, err, instance.CodeUnauthorized)
		if a.ID != "" || a.Name != "" && a.Name != try[0] {
			t.Errorf("%s gave %+v", what, a)
		}
	}
}

func TestFailuresBlockTheAddress(t *testing.T) {
	w := newWorld(t)
	w.first()
	bad, elsewhere := from(t, "2001:db8:1:2::1"), from(t, "10.0.0.9")
	for i := range maxFailures {
		_, err := w.Login(bad, "camille", "wrong", "")
		var refusal *Refusal
		if !errors.As(err, &refusal) || refusal.Blocked != (i == maxFailures-1) || refusal.Silent {
			t.Errorf("failure %d: %+v", i, refusal)
		}
	}
	// The same network, with the right password.
	_, err := w.Login(from(t, "2001:db8:1:2::ffff"), "camille", good, "")
	expect(t, "blocked", err, instance.CodeTooManyAttempts)
	var refusal *Refusal
	if !errors.As(err, &refusal) || !refusal.Silent || refusal.Err.Details["until"] == "" {
		t.Errorf("refusal = %+v", refusal)
	}
	expect(t, "blocked with a bad token", w.LoginWithToken(bad, "x"), instance.CodeTooManyAttempts)
	expect(t, "blocked with the token", w.LoginWithToken(bad, "admin-token"), "")
	_, err = w.Login(elsewhere, "camille", good, "")
	expect(t, "another address", err, "")
	// Someone's own login must not give them new guesses at another password.
	for range maxFailures {
		_, _ = w.Login(elsewhere, "camille", "wrong", "")
		_, _ = w.Login(elsewhere, "camille", good, "")
	}
	_, err = w.Login(elsewhere, "camille", good, "")
	expect(t, "guesses between two logins", err, instance.CodeTooManyAttempts)
}

func TestLimiterForgetsAndStaysSmall(t *testing.T) {
	l := newLimiter()
	fail := func(key string) {
		if a, _, ok := l.try(key); ok {
			a.fail()
			a.undo() // too late
		}
	}
	for range maxFailures {
		fail("a")
	}
	if _, until, ok := l.try("a"); ok || time.Until(until) > blockedFor || time.Until(until) < blockedFor-time.Minute {
		t.Errorf("blocked until %s", until)
	}
	l.known["a"].until = time.Now().Add(-time.Second)
	if _, _, ok := l.try("a"); !ok {
		t.Error("the address is blocked for ever")
	}
	for range maxFailures {
		fail("blocked")
	}
	for i := range maxKnown + 50 {
		fail("n" + strings.Repeat("x", i%100) + string(rune(i)))
	}

	// Many at once: none has failed yet, and there is no sixth.
	var tries []*attempt
	for range maxFailures {
		a, _, _ := l.try("many")
		tries = append(tries, a)
	}
	if _, _, ok := l.try("many"); ok {
		t.Error("a sixth attempt at once")
	}
	for _, a := range tries {
		a.undo()
	}
	// What goes well does not keep the failures alive.
	fail("many")
	until := l.known["many"].until
	if a, _, ok := l.try("many"); ok {
		a.undo()
	}
	if !l.known["many"].until.Equal(until) {
		t.Error("a success made the failures last longer")
	}
	if _, _, ok := l.try("blocked"); ok || len(l.known) > maxKnown {
		t.Errorf("%d addresses, the blocked one passes: %t", len(l.known), ok)
	}
}

func TestInvitations(t *testing.T) {
	w := newWorld(t)
	admin := w.first()
	ctx := from(t, "10.0.0.3")
	i, plan, err := w.Create(ctx, "dora", access.Operator, true)
	if err != nil || len(plan) != 2 || i.Token != "" {
		t.Errorf("plan = %v %v", plan, err)
	}
	i, _, err = w.Create(ctx, "dora", access.Operator, false)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = w.Create(ctx, "dora", access.Operator, false)
	expect(t, "same name", err, instance.CodeNameTaken)
	_, _, err = w.Create(ctx, "eve", "root", false)
	expect(t, "unknown role", err, instance.CodeInvalid)
	if a, err := w.ReadInvitation(ctx, i.Token); err != nil || a.Name != "dora" || a.Role != access.Operator {
		t.Errorf("invitation = %+v %v", a, err)
	}
	_, err = w.AcceptInvitation(ctx, i.Token, "too short")
	expect(t, "weak password", err, instance.CodeWeakPassword)
	a, err := w.AcceptInvitation(ctx, i.Token, good)
	if err != nil || a.Password == "" || strings.Contains(a.Password, good) || !a.InvitedUntil.IsZero() {
		t.Fatalf("accepted = %+v %v", a, err)
	}
	_, err = w.AcceptInvitation(ctx, i.Token, other)
	expect(t, "twice", err, instance.CodeUnauthorized)

	// A new one replaces the one before, and leaves the password until then.
	first, _, err := w.InviteAgain(ctx, "dora", false)
	expect(t, "invite again", err, "")
	second, _, err := w.InviteAgain(ctx, "dora", false)
	expect(t, "invite again", err, "")
	_, err = w.ReadInvitation(ctx, first.Token)
	expect(t, "replaced", err, instance.CodeUnauthorized)
	_, err = w.Login(ctx, "dora", good, "")
	expect(t, "login before accepting", err, "")
	b, err := w.AcceptInvitation(ctx, second.Token, other)
	if err != nil || b.Epoch <= a.Epoch || !slices.Contains(w.cut, a.ID) {
		t.Errorf("reset = %+v %v, cut %v", b, err, w.cut)
	}
	_, err = w.Login(ctx, "dora", good, "")
	expect(t, "old password", err, instance.CodeUnauthorized)

	late, _, err := w.InviteAgain(ctx, "dora", false)
	expect(t, "invite again", err, "")
	if err := w.state.Invite(ctx, a.ID, hashSecret(late.Token), time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	_, err = w.AcceptInvitation(ctx, late.Token, good)
	expect(t, "expired", err, instance.CodeUnauthorized)

	// A password that its owner changes ends the invitation.
	mine, _, err := w.InviteAgain(ctx, "camille", false)
	expect(t, "invite again", err, "")
	if _, err := w.ChangePassword(ctx, admin.ID, good, other); err != nil {
		t.Fatal(err)
	}
	_, err = w.ReadInvitation(from(t, "10.0.0.4"), mine.Token)
	expect(t, "after a new password", err, instance.CodeUnauthorized)
}

func TestTheLastAdministratorStays(t *testing.T) {
	w := newWorld(t)
	w.first()
	ctx := t.Context()
	if _, _, err := w.Create(ctx, "dora", access.Admin, false); err != nil { // never logged in: she does not count
		t.Fatal(err)
	}
	for _, plan := range []bool{true, false} {
		_, _, _, err := w.Change(ctx, "camille", access.Viewer, plan)
		expect(t, "demote", err, instance.CodeLastAdmin)
		_, err = w.Delete(ctx, "camille", plan)
		expect(t, "delete", err, instance.CodeLastAdmin)
	}
	w.add("eve", access.Admin)
	a, before, _, err := w.Change(ctx, "camille", access.Viewer, false)
	if err != nil || before != access.Admin || a.Role != access.Viewer || !slices.Contains(w.cut, a.ID) {
		t.Errorf("change = %+v from %s, %v, cut %v", a, before, err, w.cut)
	}
	_, err = w.Delete(ctx, "eve", false)
	expect(t, "delete the last one", err, instance.CodeLastAdmin)
	_, err = w.Delete(ctx, "dora", false)
	expect(t, "delete an invited administrator", err, "")
	_, _, _, err = w.Change(ctx, "nobody", access.Viewer, false)
	expect(t, "nobody", err, instance.CodeNotFound)
}

func TestTokens(t *testing.T) {
	w := newWorld(t)
	w.first()
	op := w.add("dora", access.Admin)
	ctx := access.With(t.Context(), access.Actor{Kind: access.Account, Name: "dora", Role: access.Admin, AccountID: op.ID})
	made, secret, _, err := w.CreateToken(ctx, NewToken{Name: "ci", Role: access.Operator}, false)
	if err != nil || made.Owner != "dora" || !strings.HasPrefix(secret, tokenPrefix) {
		t.Fatalf("token = %+v %v", made, err)
	}
	if left := time.Until(made.ExpiresAt); left > DefaultTokenDays*day || left < DefaultTokenDays*day-time.Minute {
		t.Errorf("expires in %s", left)
	}
	never := 0
	eternal, _, _, err := w.CreateToken(ctx, NewToken{Name: "nas", Role: access.Viewer, Days: &never}, false)
	if err != nil || !eternal.ExpiresAt.IsZero() {
		t.Errorf("eternal = %+v %v", eternal, err)
	}
	_, _, _, err = w.CreateToken(ctx, NewToken{Name: "ci", Role: access.Viewer}, false)
	expect(t, "same name", err, instance.CodeNameTaken)
	_, _, _, err = w.CreateToken(ctx, NewToken{Name: "b", Role: access.Viewer, Days: new(-1)}, false)
	expect(t, "negative", err, instance.CodeInvalid)
	_, _, _, err = w.CreateToken(ctx, NewToken{Name: "b", Role: access.Viewer, Days: new(maxTokenDays + 1)}, false)
	expect(t, "too long", err, instance.CodeInvalid)
	weak := access.With(ctx, access.Actor{Kind: access.Account, Role: access.Viewer, AccountID: op.ID})
	_, _, _, err = w.CreateToken(weak, NewToken{Name: "b", Role: access.Admin}, false)
	expect(t, "more rights", err, instance.CodeForbidden)

	actor, found, err := w.TokenActor(ctx, secret)
	if err != nil || actor.Kind != access.Token || actor.Name != "ci" || actor.Role != access.Operator || found.ID != made.ID {
		t.Errorf("actor = %+v %v", actor, err)
	}
	if list, _ := w.Tokens(ctx); list[0].LastUsedAt.IsZero() || !list[1].LastUsedAt.IsZero() {
		t.Errorf("tokens = %+v", list)
	}
	for _, bad := range []string{"", "x", secret + "x", tokenPrefix} {
		_, _, err := w.TokenActor(ctx, bad)
		expect(t, "bad secret", err, instance.CodeUnauthorized)
	}

	// The rights of the owner bound those of the token, at once.
	if _, _, _, err := w.Change(ctx, "dora", access.Viewer, false); err != nil {
		t.Fatal(err)
	}
	if actor, _, _ := w.TokenActor(ctx, secret); actor.Role != access.Viewer {
		t.Errorf("the token kept the role %s", actor.Role)
	}
	plan, err := w.Delete(ctx, "dora", true)
	if err != nil || !slices.Equal(plan, []string{"remove account dora and close its sessions", "revoke token ci", "revoke token nas"}) {
		t.Errorf("plan = %q %v", plan, err)
	}
	if _, err := w.DeleteToken(ctx, "nas", false); err != nil || !slices.Contains(w.cut, eternal.ID) {
		t.Errorf("revoke: %v, cut %v", err, w.cut)
	}
	_, err = w.DeleteToken(ctx, "nas", false)
	expect(t, "revoked already", err, instance.CodeNotFound)
	if _, err := w.Delete(ctx, "dora", false); err != nil || !slices.Contains(w.cut, made.ID) || !slices.Contains(w.cut, op.ID) {
		t.Errorf("delete: %v, cut %v", err, w.cut)
	}
	_, _, err = w.TokenActor(ctx, secret)
	expect(t, "the owner is gone", err, instance.CodeUnauthorized)
}

func TestTokensExpire(t *testing.T) {
	w := newWorld(t)
	old := store.Token{ID: "t", Name: "old", Role: access.Admin, CreatedAt: now().Add(-day), ExpiresAt: now().Add(-time.Millisecond)}
	if err := w.state.CreateToken(t.Context(), old, hashSecret("s")); err != nil {
		t.Fatal(err)
	}
	_, _, err := w.TokenActor(t.Context(), "s")
	if expect(t, "expired", err, instance.CodeUnauthorized); !strings.Contains(err.Error(), "old has expired") {
		t.Errorf("says %q", err)
	}
}

func TestDoubleAuthentication(t *testing.T) {
	w := newWorld(t)
	a := w.first()
	ctx := from(t, "10.0.0.1")
	_, err := w.EnableTOTP(ctx, a.ID, "000000")
	expect(t, "no key yet", err, instance.CodeInvalid)
	_, err = w.PrepareTOTP(ctx, a.ID, "wrong")
	expect(t, "wrong password", err, instance.CodeForbidden)
	key, err := w.PrepareTOTP(ctx, a.ID, good)
	if err != nil || !strings.HasPrefix(key.URI, "otpauth://totp/VirtualFleet%20") || !strings.Contains(key.URI, "secret="+key.Key) {
		t.Fatalf("key = %+v %v", key, err)
	}
	_, err = w.Login(ctx, "camille", good, "")
	expect(t, "login before the first code", err, "")

	raw, _ := base32Text.DecodeString(key.Key)
	step := time.Now().Unix() / totpPeriod
	_, err = w.EnableTOTP(ctx, a.ID, "12")
	expect(t, "wrong code", err, instance.CodeInvalid)
	codes, err := w.EnableTOTP(ctx, a.ID, totpCode(raw, step-1)[:3]+" "+totpCode(raw, step-1)[3:])
	if err != nil || len(codes) != recoveryCodes {
		t.Fatalf("enable = %v %v", codes, err)
	}
	_, err = w.PrepareTOTP(ctx, a.ID, good)
	expect(t, "a new key while it is on", err, instance.CodeInvalid)

	_, err = w.Login(ctx, "camille", good, "")
	expect(t, "no code", err, instance.CodeCodeRequired)
	_, err = w.Login(ctx, "camille", "wrong", totpCode(raw, step))
	expect(t, "wrong password, right code", err, instance.CodeUnauthorized)
	_, err = w.Login(ctx, "camille", good, totpCode(raw, step-1))
	expect(t, "the code that enabled it", err, instance.CodeUnauthorized)
	_, err = w.Login(ctx, "camille", good, totpCode(raw, step))
	expect(t, "right code", err, "")
	ctx = from(t, "10.0.0.2")
	_, err = w.Login(ctx, "camille", good, totpCode(raw, step))
	expect(t, "same code", err, instance.CodeUnauthorized)
	_, err = w.Login(ctx, "camille", good, strings.ToUpper(codes[0]))
	expect(t, "recovery code", err, "")
	_, err = w.Login(ctx, "camille", good, codes[0])
	expect(t, "same recovery code", err, instance.CodeUnauthorized)
	if a, _ := w.Account(ctx, a.ID); a.Recovery != recoveryCodes-1 {
		t.Errorf("%d recovery codes are left", a.Recovery)
	}

	// Many addresses do not give more tries at the codes.
	for i := range maxFailures {
		_, _ = w.Login(from(t, "10.2.0."+string(rune('1'+i))), "camille", good, "000000")
	}
	_, err = w.Login(from(t, "10.3.0.1"), "camille", good, codes[1])
	expect(t, "too many codes", err, instance.CodeTooManyAttempts)

	expect(t, "turn it off without the password", w.DisableTOTP(ctx, a.ID, "wrong"), instance.CodeForbidden)
	expect(t, "turn it off", w.DisableTOTP(ctx, a.ID, good), "")
	_, err = w.Login(from(t, "10.3.0.2"), "camille", good, "")
	expect(t, "login once it is off", err, "")
}

func TestConfirm(t *testing.T) {
	w := newWorld(t)
	a := w.first()
	ctx := from(t, "10.0.0.1")
	outside := access.WithOrigin(t.Context(), access.Origin{Via: access.Web, Address: "203.0.113.9", Outside: true})
	expect(t, "wrong password", w.Confirm(ctx, a.ID, "wrong", ""), instance.CodeForbidden)
	expect(t, "no password", w.Confirm(ctx, a.ID, "", ""), instance.CodeForbidden)
	expect(t, "without the double authentication", w.Confirm(ctx, a.ID, good, ""), "")
	expect(t, "the same from the Internet", w.Confirm(outside, a.ID, good, ""), instance.CodeTOTPRequired)

	key, err := w.PrepareTOTP(ctx, a.ID, good)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base32Text.DecodeString(key.Key)
	step := time.Now().Unix() / totpPeriod
	codes, err := w.EnableTOTP(ctx, a.ID, totpCode(raw, step-1))
	if err != nil {
		t.Fatal(err)
	}
	expect(t, "no code", w.Confirm(ctx, a.ID, good, ""), instance.CodeCodeRequired)
	err = w.Confirm(ctx, a.ID, good, "000000")
	expect(t, "wrong code", err, instance.CodeForbidden) // unauthorized would end the session
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Err.Details["wrong"] != "code" {
		t.Errorf("wrong code: %+v", err)
	}
	expect(t, "wrong password, right code", w.Confirm(ctx, a.ID, "wrong", totpCode(raw, step)), instance.CodeForbidden)
	expect(t, "right code, from the Internet", w.Confirm(outside, a.ID, good, totpCode(raw, step)), "")
	expect(t, "same code", w.Confirm(ctx, a.ID, good, totpCode(raw, step)), instance.CodeForbidden)
	expect(t, "recovery code", w.Confirm(ctx, a.ID, good, codes[0]), "")

	for range maxFailures {
		_ = w.Confirm(ctx, a.ID, "wrong", "")
	}
	expect(t, "too many passwords", w.Confirm(ctx, a.ID, good, codes[1]), instance.CodeTooManyAttempts)
}

// An open session is not enough to turn the double authentication on.
func TestPendingTOTPKey(t *testing.T) {
	w := newWorld(t)
	a := w.first()
	ctx := t.Context()
	prepare := func() []byte {
		key, err := w.PrepareTOTP(ctx, a.ID, good)
		expect(t, "prepare", err, "")
		raw, _ := base32Text.DecodeString(key.Key)
		return raw
	}
	raw := prepare()
	now := time.Now().Unix() / totpPeriod
	if err := w.state.PrepareTOTP(ctx, a.ID, raw, now-maxPending-5); err != nil {
		t.Fatal(err)
	}
	_, err := w.EnableTOTP(ctx, a.ID, totpCode(raw, now))
	expect(t, "a key left behind", err, instance.CodeInvalid)
	raw = prepare()
	for range maxFailures {
		_, err := w.EnableTOTP(ctx, a.ID, "12")
		expect(t, "a guess", err, instance.CodeInvalid)
	}
	_, err = w.EnableTOTP(ctx, a.ID, totpCode(raw, now))
	expect(t, "too many guesses", err, instance.CodeTooManyAttempts)
}

// Whoever knows a password but not the code must leave a trace.
func TestHalfALoginIsLogged(t *testing.T) {
	w := newWorld(t)
	a := w.first()
	ctx := from(t, "10.0.0.1")
	key, _ := w.PrepareTOTP(ctx, a.ID, good)
	raw, _ := base32Text.DecodeString(key.Key)
	now := time.Now().Unix() / totpPeriod
	if _, err := w.EnableTOTP(ctx, a.ID, totpCode(raw, now-1)); err != nil {
		t.Fatal(err)
	}
	entries := func() []store.AuditEntry {
		page, err := w.Audit(t.Context(), store.AuditFilter{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return page.Items
	}
	_, err := w.Login(ctx, "camille", good, "")
	expect(t, "no code", err, instance.CodeCodeRequired)
	_, err = w.Login(ctx, "camille", good, totpCode(raw, now))
	expect(t, "the code", err, "")
	if len(w.half.timers) != 0 {
		t.Error("a login that ended still waits for its code")
	}
	w.half.within = time.Millisecond
	_, _ = w.Login(from(t, "10.9.0.1"), "camille", good, "")
	for range 200 {
		if len(entries()) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := entries(); len(got) != 1 || got[0].Target != "camille" || got[0].Origin.Address != "10.9.0.1" || got[0].Result != store.AuditRefused {
		t.Errorf("entries = %+v", got)
	}
}

// A failure of the node is nobody's wrong password.
func TestErrorsAreNotFailures(t *testing.T) {
	w := newWorld(t)
	w.first()
	ctx := from(t, "10.0.0.9")
	gone, cancel := context.WithCancel(ctx)
	cancel()
	for range maxFailures + 1 {
		if _, err := w.Login(gone, "camille", good, ""); err == nil {
			t.Fatal("a login without a caller")
		}
	}
	_, err := w.Login(ctx, "camille", good, "")
	expect(t, "right after", err, "")
}

// An invitation is how someone who lost their phone comes back.
func TestAnInvitationTurnsTheDoubleAuthenticationOff(t *testing.T) {
	w := newWorld(t)
	a := w.first()
	ctx := t.Context()
	key, _ := w.PrepareTOTP(ctx, a.ID, good)
	raw, _ := base32Text.DecodeString(key.Key)
	if _, err := w.EnableTOTP(ctx, a.ID, totpCode(raw, time.Now().Unix()/totpPeriod)); err != nil {
		t.Fatal(err)
	}
	i, _, err := w.InviteAgain(ctx, "camille", false)
	expect(t, "invite", err, "")
	if a, err := w.AcceptInvitation(ctx, i.Token, other); err != nil || a.TOTPOn || a.TOTPKey != nil || a.Recovery != 0 {
		t.Errorf("account = %+v %v", a, err)
	}
}

// The examples of RFC 6238, cut to six digits.
func TestTOTPVectors(t *testing.T) {
	key := []byte("12345678901234567890")
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := totpCode(key, at/totpPeriod); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
		now := time.Unix(at, 0)
		for shift, ok := range map[time.Duration]bool{0: true, totpPeriod * time.Second: true, -totpPeriod * time.Second: true, 3 * totpPeriod * time.Second: false} {
			if _, got := totpStep(key, want, now.Add(shift), 0); got != ok {
				t.Errorf("at %d%+v: accepted %t", at, shift, got)
			}
		}
	}
}

func TestPasswords(t *testing.T) {
	h := newHasher()
	hash, err := h.hash(t.Context(), good)
	if err != nil || !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("hash = %q %v", hash, err)
	}
	if again, _ := h.hash(t.Context(), good); again == hash {
		t.Error("the same salt was used twice")
	}
	for password, want := range map[string]bool{good: true, good + " ": false, "": false} {
		if got, err := h.matches(t.Context(), hash, password); got != want || err != nil {
			t.Errorf("%q matches: %t %v", password, got, err)
		}
	}
	if _, err := h.matches(t.Context(), "$2a$10$x", good); err == nil {
		t.Error("an unknown hash is accepted")
	}
	for password, ok := range map[string]bool{
		good: true, "éàüöñçéàüöñç": true, "elevenchars": false, "aaaaaaaaaaaaaaaa": false, "abababababababab": false,
		strings.Repeat("abcdef", 200): false, "administrateur": false, "\xff" + good: false,
		"Password2026!": false, "P@ssw0rd-2026": false, "motdepasse123": false, "azertyuiop12": false, "123456789012": false, "0987654321ab": false,
		"1qaz2wsx3edc": false, "Welcome12345!": false, "virtualfleet1": false, "Administrateur-2026": false, "adminadmin123": false,
		"1q2w3e4r5t6y": false, "a1z2e3r4t5y6": false, "112233445566": false, "147258369000": false, "aabbccddeeff": false, "qazwsxedcrfv": false,
		"mot-de-passe": false, "mot de passe 1": false, "Summer2026!!": false, "Printemps2026!": false,
		"8391-2345-1937-4820-5512": true, "2f9#4567$81!x%Q": true, "Passerelle et tournevis": true,
		"vF7#kq2!Lm9x": true, "8391-2847-1937": true, "le chat du voisin": true, "test de montgolfière": true, "x9T-abcd-kWq2u": true,
	} {
		if err := checkPassword(password, "administrateur"); (err == nil) != ok {
			t.Errorf("%q: %v", password, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	h.slots <- struct{}{}
	h.slots <- struct{}{}
	if _, err := h.hash(ctx, good); !errors.Is(err, context.Canceled) {
		t.Errorf("a hash that nobody waits for: %v", err)
	}
}

func TestNetwork(t *testing.T) {
	for address, want := range map[string]string{
		"10.0.0.1": "10.0.0.1", "::ffff:10.0.0.1": "10.0.0.1", "2001:db8:1:2:3::4": "2001:db8:1:2::/64", "fe80::1%eth0": "fe80::/64", "": "", "pipe": "pipe",
	} {
		if got := network(address); got != want {
			t.Errorf("%s: %s, want %s", address, got, want)
		}
	}
}
