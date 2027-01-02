// Package accounts keeps who may use the node: the accounts, their double
// authentication, their invitations, the API tokens and the audit log.
package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	invitationLife = 24 * time.Hour
	// DefaultTokenDays is how long an API token works, unless told otherwise.
	DefaultTokenDays = 90
	maxTokenDays     = 3650
	tokenPrefix      = "vf_"
	usedEvery        = time.Minute // between two records of the use of a token
	setupCodeSize    = 12
	day              = 24 * time.Hour
)

// Store is what the accounts need from the state.
type Store interface {
	Accounts(ctx context.Context) ([]store.Account, error)
	Account(ctx context.Context, id string) (store.Account, error)
	AccountByName(ctx context.Context, name string) (store.Account, error)
	AccountByInvitation(ctx context.Context, hash string, now time.Time) (store.Account, error)
	CreateAccount(ctx context.Context, a store.Account, invitation string, onlyFirst bool) error
	SetRole(ctx context.Context, id string, role access.Role) error
	DeleteAccount(ctx context.Context, id string) error
	Invite(ctx context.Context, id, invitation string, until time.Time) error
	AcceptInvitation(ctx context.Context, invitation, password string, now time.Time) error
	SetPassword(ctx context.Context, id, password string) (epoch int64, err error)
	PrepareTOTP(ctx context.Context, id string, key []byte, step int64) error
	EnableTOTP(ctx context.Context, id string, step int64, codes []string) error
	DisableTOTP(ctx context.Context, id string) error
	SpendStep(ctx context.Context, id string, step int64) error
	SpendRecoveryCode(ctx context.Context, id, hash string) error
	LoggedIn(ctx context.Context, id string, at time.Time) error

	Tokens(ctx context.Context) ([]store.Token, error)
	TokenByHash(ctx context.Context, hash string) (store.Token, error)
	CreateToken(ctx context.Context, t store.Token, hash string) error
	DeleteToken(ctx context.Context, id string) error
	TokenUsed(ctx context.Context, id string, at time.Time) error

	Approvals(ctx context.Context, status store.ApprovalStatus) ([]store.Approval, error)
	Approval(ctx context.Context, id string) (store.Approval, error)
	AddApproval(ctx context.Context, a store.Approval) error
	UpdateApproval(ctx context.Context, a store.Approval, from store.ApprovalStatus) error
	EndApprovals(ctx context.Context, now, before time.Time) error

	Record(ctx context.Context, e store.AuditEntry) error
	Audit(ctx context.Context, f store.AuditFilter) (store.AuditPage, error)
	PruneAudit(ctx context.Context, before time.Time, limit int) error
}

// Keeper applies the rules of the accounts.
type Keeper struct {
	store      Store
	log        *slog.Logger
	node       string
	adminToken [sha256.Size]byte
	setupCode  string
	hasher     *hasher
	addresses  *limiter
	known      *limiter // the accounts: apart, so that many addresses cannot push them out
	half       halfway
	asking     sync.Mutex // of the agents
	approvals  bell
	// Cut ends the requests in progress of an account or of a token, by ID. It
	// is called once what they may do has changed.
	Cut func(id string)
}

// New returns a Keeper. adminToken is the administration token of the node.
func New(s Store, adminToken string, log *slog.Logger) *Keeper {
	node, err := os.Hostname()
	if err != nil {
		node = "virtualfleet"
	}
	return &Keeper{
		store: s, log: log, node: node, adminToken: sha256.Sum256([]byte(adminToken)), setupCode: strings.ToLower(rand.Text()[:setupCodeSize]),
		hasher: newHasher(), addresses: newLimiter(), known: newLimiter(), Cut: func(string) {},
		half: halfway{timers: map[string]*time.Timer{}, within: codeWithin},
	}
}

// Node returns the name of the node.
func (k *Keeper) Node() string { return k.node }

func invalid(format string, args ...any) error {
	return instance.Errorf(instance.CodeInvalid, format, args...)
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

var validName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)

func checkName(name string) error {
	if !validName.MatchString(name) || strings.HasSuffix(name, "-") {
		return invalid("%q is not a valid name: use lowercase letters, digits and hyphens, 31 at most, starting with a letter and not ending with a hyphen", name)
	}
	return nil
}

func checkRole(role access.Role) error {
	if !role.Valid() {
		return invalid("unknown role %q: use viewer, operator or admin", role)
	}
	return nil
}

// Invitation lets someone choose the password of an account, once.
type Invitation struct {
	Account store.Account
	Token   string // shown only once
}

func newInvitation(now time.Time) (token string, until time.Time) {
	return rand.Text(), now.Add(invitationLife)
}

// NeedsSetup tells whether there is no account yet.
func (k *Keeper) NeedsSetup(ctx context.Context) (bool, error) {
	list, err := k.store.Accounts(ctx)
	return len(list) == 0 && err == nil, err
}

// SetupCode returns what the first visitor must type to become administrator.
func (k *Keeper) SetupCode() string {
	const part = 4
	code := strings.ToUpper(k.setupCode)
	return code[:part] + "-" + code[part:2*part] + "-" + code[2*part:]
}

// SetUp creates the first account, with the code of the server or its
// administration token.
func (k *Keeper) SetUp(ctx context.Context, code, name, password string) (store.Account, error) {
	needed, err := k.NeedsSetup(ctx)
	if err != nil {
		return store.Account{}, err
	}
	if !needed {
		return store.Account{}, instance.Errorf(instance.CodeForbidden, "there is an account already: log in with it")
	}
	try, err := k.reserve(ctx)
	if err != nil {
		return store.Account{}, err
	}
	defer try.undo()
	if subtle.ConstantTimeCompare([]byte(plainCode(code)), []byte(k.setupCode)) != 1 && !k.IsAdminToken(strings.TrimSpace(code)) {
		return store.Account{}, k.refused(ctx, "this is not the installation code", try)
	}
	if err := checkName(name); err != nil {
		return store.Account{}, err
	}
	if err := checkPassword(password, name); err != nil {
		return store.Account{}, err
	}
	hash, err := k.hasher.hash(ctx, password)
	if err != nil {
		return store.Account{}, err
	}
	now := now()
	a := store.Account{ID: uuid.NewV4().String(), Name: name, Role: access.Admin, Password: hash, CreatedAt: now, LastLoginAt: now, Epoch: 1}
	if err := k.store.CreateAccount(ctx, a, "", true); errors.Is(err, store.ErrNotFirst) {
		return store.Account{}, instance.Errorf(instance.CodeForbidden, "there is an account already: log in with it")
	} else if err != nil {
		return store.Account{}, err
	}
	return k.store.Account(ctx, a.ID)
}

func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) } // the precision of the state

// IsAdminToken compares in constant time.
func (k *Keeper) IsAdminToken(token string) bool {
	got := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(got[:], k.adminToken[:]) == 1
}

// AdminEpoch changes with the administration token: it closes the sessions that
// the previous one opened.
func (k *Keeper) AdminEpoch() int64 {
	sum := sha256.Sum256(append([]byte("sessions of "), k.adminToken[:]...))
	return int64(binary.BigEndian.Uint64(sum[:8])) //nolint:gosec // any number will do
}

// List returns the accounts, by name.
func (k *Keeper) List(ctx context.Context) ([]store.Account, error) { return k.store.Accounts(ctx) }

// CanOpen says whether an administrator has the double authentication: without
// one, nobody could manage the node by a domain that is open to the Internet.
func (k *Keeper) CanOpen(ctx context.Context) error {
	list, err := k.store.Accounts(ctx)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(a store.Account) bool { return a.Role == access.Admin && a.TOTPOn }) {
		return instance.Errorf(instance.CodeTOTPRequired, "an administrator must turn on the double authentication of their account first")
	}
	return nil
}

// Account returns an account by its ID.
func (k *Keeper) Account(ctx context.Context, id string) (store.Account, error) {
	a, err := k.store.Account(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return a, instance.Errorf(instance.CodeUnauthorized, "this account no longer exists")
	}
	return a, err
}

// Find returns an account by its name.
func (k *Keeper) Find(ctx context.Context, name string) (store.Account, error) {
	a, err := k.store.AccountByName(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return a, instance.Errorf(instance.CodeNotFound, "no account is named %q", name)
	}
	return a, err
}

func (k *Keeper) checkNew(ctx context.Context, name string, role access.Role) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := checkRole(role); err != nil {
		return err
	}
	if _, err := k.store.AccountByName(ctx, name); err == nil {
		return nameTaken(name)
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}

func nameTaken(name string) error {
	return instance.Errorf(instance.CodeNameTaken, "there is already an account named %q", name)
}

// Create invites someone. With plan, it only says what it would do.
func (k *Keeper) Create(ctx context.Context, name string, role access.Role, plan bool) (Invitation, []string, error) {
	if err := k.checkNew(ctx, name, role); err != nil {
		return Invitation{}, nil, err
	}
	if plan {
		return Invitation{}, []string{"create account " + name + " with the role " + string(role), "create an invitation that expires in 24 hours"}, nil
	}
	now := now()
	token, until := newInvitation(now)
	a := store.Account{ID: uuid.NewV4().String(), Name: name, Role: role, CreatedAt: now, InvitedUntil: until}
	if err := k.store.CreateAccount(ctx, a, hashSecret(token), false); errors.Is(err, store.ErrNameTaken) {
		return Invitation{}, nil, nameTaken(name)
	} else if err != nil {
		return Invitation{}, nil, err
	}
	return Invitation{a, token}, nil, nil
}

// InviteAgain replaces the invitation of an account.
func (k *Keeper) InviteAgain(ctx context.Context, name string, plan bool) (Invitation, []string, error) {
	a, err := k.Find(ctx, name)
	if err != nil {
		return Invitation{}, nil, err
	}
	if plan {
		return Invitation{}, []string{"create an invitation for " + name + " that expires in 24 hours, in place of the one before"}, nil
	}
	token, until := newInvitation(now())
	a.InvitedUntil = until
	return Invitation{a, token}, nil, k.gone(k.store.Invite(ctx, a.ID, hashSecret(token), until), name)
}

func (k *Keeper) gone(err error, name string) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return instance.Errorf(instance.CodeNotFound, "%q has just been removed", name)
	case errors.Is(err, store.ErrLastAdmin):
		return instance.Errorf(instance.CodeLastAdmin, "%q is the last administrator: give the role to someone else first", name)
	}
	return err
}

// Change gives a role to an account. It returns the role it had.
func (k *Keeper) Change(ctx context.Context, name string, role access.Role, plan bool) (store.Account, access.Role, []string, error) {
	a, err := k.Find(ctx, name)
	if err != nil {
		return a, "", nil, err
	}
	before := a.Role
	if err := checkRole(role); err != nil {
		return a, before, nil, err
	}
	if plan {
		if before == role {
			return a, before, []string{name + " has the role " + string(role) + " already"}, nil
		}
		if err := k.keepAdmin(ctx, a); err != nil {
			return a, before, nil, err
		}
		return a, before, []string{"change the role of " + name + " from " + string(before) + " to " + string(role)}, nil
	}
	if err := k.gone(k.store.SetRole(ctx, a.ID, role), name); err != nil {
		return a, before, nil, err
	}
	a.Role = role
	if before != role {
		k.Cut(a.ID)
	}
	return a, before, nil, nil
}

// keepAdmin says early what the state would refuse.
func (k *Keeper) keepAdmin(ctx context.Context, leaving store.Account) error {
	list, err := k.store.Accounts(ctx)
	if err != nil {
		return err
	}
	if leaving.Role != access.Admin || leaving.Password == "" {
		return nil
	}
	for _, a := range list {
		if a.ID != leaving.ID && a.Role == access.Admin && a.Password != "" {
			return nil
		}
	}
	return k.gone(store.ErrLastAdmin, leaving.Name)
}

// Delete removes an account with its tokens.
func (k *Keeper) Delete(ctx context.Context, name string, plan bool) ([]string, error) {
	a, err := k.Find(ctx, name)
	if err != nil {
		return nil, err
	}
	all, err := k.store.Tokens(ctx)
	if err != nil {
		return nil, err
	}
	actions := []string{"remove account " + name + " and close its sessions"}
	var owned []string
	for _, t := range all {
		if t.OwnerID == a.ID {
			owned = append(owned, t.ID)
			actions = append(actions, "revoke token "+t.Name)
		}
	}
	if plan {
		return actions, k.keepAdmin(ctx, a)
	}
	if err := k.gone(k.store.DeleteAccount(ctx, a.ID), name); err != nil {
		return nil, err
	}
	for _, id := range append(owned, a.ID) {
		k.Cut(id)
	}
	return nil, nil
}

// Tokens returns the API tokens, by name.
func (k *Keeper) Tokens(ctx context.Context) ([]store.Token, error) { return k.store.Tokens(ctx) }

// NewToken describes a token to create.
type NewToken struct {
	Name string
	Role access.Role
	Days *int // DefaultTokenDays when nil, 0 for a token that never expires
	// Agent is for an AI agent, which then asks a person before most changes, and
	// before it deploys too with AsksToDeploy, or before it starts and stops with
	// AsksToOperate (ADR-0069).
	Agent         bool
	AsksToDeploy  bool
	AsksToOperate bool
}

// CreateToken creates a token for the actor of the context, and returns its
// secret.
func (k *Keeper) CreateToken(ctx context.Context, req NewToken, plan bool) (store.Token, string, []string, error) {
	days := DefaultTokenDays
	if req.Days != nil {
		days = *req.Days
	}
	owner, _ := access.Of(ctx)
	err := checkName(req.Name)
	if err == nil {
		err = checkRole(req.Role)
	}
	if err == nil && !owner.Role.Allows(req.Role) {
		err = instance.Errorf(instance.CodeForbidden, "a token cannot have more rights than the one who creates it")
	}
	if err == nil && (req.AsksToDeploy || req.AsksToOperate) && !req.Agent {
		err = invalid("only an AI agent asks before it acts")
	}
	if err == nil && (days < 0 || days > maxTokenDays) {
		err = invalid("a token lasts from 1 to %d days, or 0 to never expire", maxTokenDays)
	}
	if err != nil {
		return store.Token{}, "", nil, err
	}
	taken := instance.Errorf(instance.CodeNameTaken, "there is already a token named %q", req.Name)
	list, err := k.store.Tokens(ctx)
	if err != nil {
		return store.Token{}, "", nil, err
	}
	for _, t := range list {
		if t.Name == req.Name {
			return store.Token{}, "", nil, taken
		}
	}
	if plan {
		lasts := "that expires in " + strconv.Itoa(days) + " days"
		if days == 0 {
			lasts = "that never expires"
		}
		what := "token "
		if req.Agent {
			what = "token for an AI agent "
		}
		return store.Token{}, "", []string{"create " + what + req.Name + " with the role " + string(req.Role) + ", " + lasts}, nil
	}
	secret := tokenPrefix + rand.Text()
	t := store.Token{ID: uuid.NewV4().String(), Name: req.Name, Role: req.Role, OwnerID: owner.AccountID, CreatedAt: now(), Agent: req.Agent, AsksToDeploy: req.AsksToDeploy, AsksToOperate: req.AsksToOperate}
	if days > 0 {
		t.ExpiresAt = t.CreatedAt.Add(time.Duration(days) * day)
	}
	switch err := k.store.CreateToken(ctx, t, hashSecret(secret)); {
	case errors.Is(err, store.ErrNameTaken):
		return store.Token{}, "", nil, taken
	case err != nil:
		return store.Token{}, "", nil, k.gone(err, owner.Name)
	}
	if owner.AccountID != "" {
		if a, err := k.store.Account(ctx, owner.AccountID); err == nil {
			t.Owner = a.Name
		}
	}
	return t, secret, nil, nil
}

// DeleteToken revokes a token.
func (k *Keeper) DeleteToken(ctx context.Context, name string, plan bool) ([]string, error) {
	list, err := k.store.Tokens(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range list {
		if t.Name != name {
			continue
		}
		if plan {
			return []string{"revoke token " + name}, nil
		}
		if err := k.gone(k.store.DeleteToken(ctx, t.ID), name); err != nil {
			return nil, err
		}
		k.Cut(t.ID)
		return nil, nil
	}
	return nil, instance.Errorf(instance.CodeNotFound, "no token is named %q", name)
}

// TokenActor returns who a secret stands for, with the ID and the end of the
// token. The token never has more rights than its owner has now.
func (k *Keeper) TokenActor(ctx context.Context, secret string) (access.Actor, store.Token, error) {
	t, err := k.store.TokenByHash(ctx, hashSecret(secret))
	if errors.Is(err, store.ErrNotFound) {
		return access.Actor{}, t, instance.Errorf(instance.CodeUnauthorized, "this token is not valid")
	}
	if err != nil {
		return access.Actor{}, t, err
	}
	at := now()
	if over(t, at) {
		return access.Actor{}, t, instance.Errorf(instance.CodeUnauthorized, "the token %s has expired", t.Name)
	}
	if at.Sub(t.LastUsedAt) >= usedEvery {
		if err := k.store.TokenUsed(ctx, t.ID, at); err != nil {
			k.log.Warn("cannot record the use of a token", "token", t.Name, "error", err)
		}
	}
	return holderOf(t), t, nil
}

func over(t store.Token, at time.Time) bool { return !t.ExpiresAt.IsZero() && !at.Before(t.ExpiresAt) }

// holderOf returns who a token stands for.
func holderOf(t store.Token) access.Actor {
	out := access.Actor{Kind: access.Token, Name: t.Name, Role: t.Role, AccountID: t.OwnerID}
	if t.OwnerID != "" {
		out.Role = access.Least(t.Role, t.OwnerRole)
	}
	if t.Agent {
		out.Kind, out.Agent = access.Agent, access.Agency{TokenID: t.ID, AsksToDeploy: t.AsksToDeploy, AsksToOperate: t.AsksToOperate}
	}
	return out
}
