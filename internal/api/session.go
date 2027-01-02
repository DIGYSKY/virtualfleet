package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/accounts"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/session"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const maxSecretBody = 4 << 10

// AgentPrefix starts the User-Agent of the CLI.
const AgentPrefix = "vfctl/"

type (
	sessionKey struct{}
	deniedKey  struct{}
)

// Local says that every request comes from the socket of the node, whose file
// permissions are the only guard. user names the system account behind a
// request, if it is known. A request that brings a token is the one of that token: an
// agent that runs on the node has no other right (ADR-0069). Whoever opened a session there is that account, and
// no more: only it may change its own password.
func Local(user func(context.Context) string, keeper *accounts.Keeper, sessions *session.Sessions, next http.Handler) http.Handler {
	known := identified(keeper, sessions, func(*http.Request) access.Origin { return access.Origin{Via: access.Socket} }, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(session.CookieName); err == nil || r.Header.Get("Authorization") != "" {
			known.ServeHTTP(w, r)
			return
		}
		ctx := access.With(r.Context(), access.Actor{Kind: access.Local, Name: user(r.Context()), Role: access.Admin})
		next.ServeHTTP(w, r.WithContext(access.WithOrigin(ctx, access.Origin{Via: access.Socket})))
	})
}

// Protect finds who makes a request: a token or an open session says it. It lets
// the others through without an actor, and the API then refuses all but the few
// requests that need none. Another site can do nothing.
func Protect(keeper *accounts.Keeper, sessions *session.Sessions, next http.Handler) http.Handler {
	sameSite := http.NewCrossOriginProtection()
	refuse := func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusForbidden, apiv1.Error{
			Code: apiv1.CrossOrigin, Message: "requests from another site are refused",
		})
	}
	sameSite.SetDenyHandler(http.HandlerFunc(refuse))
	known := identified(keeper, sessions, originOf, next)
	return sameSite.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A browser lets any page open a WebSocket, with a GET that carries the
		// cookies: it must be checked like a request that changes something.
		if r.Header.Get("Upgrade") != "" {
			strict := r.Clone(r.Context())
			strict.Method = http.MethodPost
			if err := sameSite.Check(strict); err != nil {
				refuse(w, r)
				return
			}
		}
		known.ServeHTTP(w, r)
	}))
}

// identified binds a request to the token or to the session that it carries.
func identified(keeper *accounts.Keeper, sessions *session.Sessions, origin func(*http.Request) access.Origin, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := access.WithOrigin(r.Context(), origin(r))
		for {
			cuts := sessions.Cuts()
			who, err := identify(ctx, keeper, sessions, r)
			if err != nil {
				next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, deniedKey{}, err)))
				return
			}
			// The first id is the one whose requests are counted: the account, not this address.
			if access.OriginOf(ctx).Outside {
				who.ids = append(who.ids, outsideID)
			}
			bound, done, err := sessions.Bind(ctx, cuts, who.session, who.ids...)
			if errors.Is(err, session.ErrChanged) {
				continue // the rights of someone have just changed: look again
			}
			if err != nil {
				next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, deniedKey{}, errBusy)))
				return
			}
			defer done()
			if !who.token.ExpiresAt.IsZero() {
				var cancel context.CancelFunc
				bound, cancel = context.WithDeadline(bound, who.token.ExpiresAt)
				defer cancel()
			}
			bound = access.With(bound, who.actor)
			if who.session != nil {
				bound = context.WithValue(bound, sessionKey{}, *who.session)
			}
			next.ServeHTTP(w, r.WithContext(bound))
			return
		}
	})
}

// outsideID binds what is in progress to the domain being open to the Internet.
const outsideID = "outside"

// Outside is for the domain of the interface once the Internet may use it: an
// account needs the double authentication there, and the administration token,
// which no second proof protects, does not work.
func Outside(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		// Not longer: under this name, the browsers then refuse the certificate of VirtualFleet.
		w.Header().Set("Strict-Transport-Security", "max-age=604800")
		next.ServeHTTP(w, r.WithContext(access.WithOrigin(r.Context(), access.Origin{Outside: true})))
	})
}

func originOf(r *http.Request) access.Origin {
	out := access.Origin{Via: access.Web, Address: r.RemoteAddr, Outside: access.OriginOf(r.Context()).Outside}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		out.Address = host
	}
	if r.Header.Get("Authorization") != "" {
		out.Via = access.API
	}
	if strings.HasPrefix(r.UserAgent(), AgentPrefix) {
		out.Via = access.CLI
	}
	return out
}

// identity is who makes a request, and what must end it.
type identity struct {
	actor   access.Actor
	session *session.Session
	token   store.Token
	ids     []string
}

var (
	errAnonymous = instance.Errorf(instance.CodeUnauthorized, "a valid token or an open session is required")
	errBusy      = instance.Errorf(instance.CodeUnavailable, "this account has too many requests in progress: close some tabs or programs")
	errClosed    = instance.Errorf(instance.CodeUnauthorized, "this session was closed: log in again")
	errLocalOnly = instance.Errorf(instance.CodeLocalOnly, "this address is open to the Internet: do this from the local network, by the address of the server")
)

func identify(ctx context.Context, keeper *accounts.Keeper, sessions *session.Sessions, r *http.Request) (identity, error) {
	outside := access.OriginOf(ctx).Outside
	if header := r.Header.Get("Authorization"); header != "" {
		scheme, secret, _ := strings.Cut(header, " ")
		if !strings.EqualFold(scheme, "Bearer") || secret == "" {
			return identity{}, errAnonymous
		}
		if keeper.IsAdminToken(secret) {
			if outside {
				return identity{}, errLocalOnly
			}
			return identity{actor: access.Actor{Kind: access.AdminToken, Role: access.Admin}}, nil
		}
		actor, token, err := keeper.TokenActor(ctx, secret)
		if err != nil {
			return identity{}, err
		}
		ids := []string{token.ID}
		if token.OwnerID != "" {
			ids = []string{token.OwnerID, token.ID}
		}
		return identity{actor: actor, token: token, ids: ids}, nil
	}
	current, ok := sessions.Of(r)
	if !ok {
		return identity{}, errAnonymous
	}
	if current.AccountID == "" {
		if outside || current.Epoch != keeper.AdminEpoch() {
			return identity{}, errClosed
		}
		return identity{actor: access.Actor{Kind: access.AdminToken, Role: access.Admin}, session: &current}, nil
	}
	a, err := keeper.Account(ctx, current.AccountID)
	if err != nil {
		return identity{}, err
	}
	if a.Epoch != current.Epoch || outside && !a.TOTPOn {
		return identity{}, errClosed
	}
	return identity{actor: actorOf(a), session: &current, ids: []string{a.ID}}, nil
}

func actorOf(a store.Account) access.Actor {
	return access.Actor{Kind: access.Account, Name: a.Name, Role: a.Role, AccountID: a.ID}
}

// readSecret reads a body that holds a secret: the cause of a failure could
// quote it.
func readSecret(w http.ResponseWriter, r *http.Request, body any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSecretBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(body); err != nil {
		return instance.Errorf(instance.CodeInvalid, "invalid request body")
	}
	return nil
}

func (h *handler) GetAccess(w http.ResponseWriter, r *http.Request) {
	if access.OriginOf(r.Context()).Outside { // it tells strangers nothing
		writeJSON(w, http.StatusOK, apiv1.Access{Outside: true})
		return
	}
	setup, err := h.keeper.NeedsSetup(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.Access{Node: h.keeper.Node(), Setup: setup})
}

func (h *handler) GetSetupCode(w http.ResponseWriter, r *http.Request) {
	needed, err := h.keeper.NeedsSetup(r.Context())
	if err == nil && !needed {
		err = instance.Errorf(instance.CodeForbidden, "there is an account already: log in with it")
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.SetupCode{Code: h.keeper.SetupCode()})
}

func (h *handler) SetUp(w http.ResponseWriter, r *http.Request) {
	var body apiv1.Setup
	if err := readSecret(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	a, err := h.keeper.SetUp(r.Context(), body.Code, strings.TrimSpace(body.Name), body.Password)
	if err != nil {
		h.fail(w, err)
		return
	}
	note(w).entry.Target = a.Name
	h.enter(w, r, a)
}

func (h *handler) OpenSession(w http.ResponseWriter, r *http.Request) {
	var body apiv1.SessionOpen
	if err := readSecret(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	if body.Token != "" || body.Account == "" {
		note(w).details("with", "token")
		if access.OriginOf(r.Context()).Outside {
			note(w).skip = true // whatever the token is
			h.fail(w, errLocalOnly)
			return
		}
		if err := h.keeper.LoginWithToken(r.Context(), strings.TrimSpace(body.Token)); err != nil {
			h.fail(w, err)
			return
		}
		actor := access.Actor{Kind: access.AdminToken, Role: access.Admin}
		note(w).entry.Actor = actor
		opened, err := h.sessions.Open(w, r, session.Who{Epoch: h.keeper.AdminEpoch()})
		if err != nil {
			h.fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiv1.Session{Actor: toActor(actor), Role: apiv1.RoleAdmin, ExpiresAt: &opened.Expires})
		return
	}
	a, err := h.keeper.Login(r.Context(), body.Account, body.Password, body.Code)
	// Only the name of an account that exists: people type their password in the
	// wrong field.
	note(w).entry.Target = a.Name
	if err != nil {
		h.fail(w, err)
		return
	}
	h.enter(w, r, a)
}

// enter opens the session of an account.
func (h *handler) enter(w http.ResponseWriter, r *http.Request, a store.Account) {
	note(w).entry.Actor = actorOf(a)
	opened, err := h.sessions.Open(w, r, session.Who{AccountID: a.ID, Epoch: a.Epoch})
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSession(a, &opened))
}

func toSession(a store.Account, current *session.Session) apiv1.Session {
	out := apiv1.Session{Actor: toActor(actorOf(a)), Role: apiv1.Role(a.Role), Totp: a.TOTPOn, RecoveryCodes: a.Recovery}
	if current != nil {
		out.ExpiresAt = &current.Expires
	}
	return out
}

func toActor(a access.Actor) apiv1.Actor {
	return apiv1.Actor{Kind: apiv1.ActorKind(a.Kind), Name: a.Name}
}

func (h *handler) GetSession(w http.ResponseWriter, r *http.Request) {
	actor, _ := access.Of(r.Context())
	var current *session.Session
	if found, ok := r.Context().Value(sessionKey{}).(session.Session); ok {
		current = &found
	}
	if actor.Kind == access.Account {
		a, err := h.keeper.Account(r.Context(), actor.AccountID)
		if err != nil {
			h.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toSession(a, current))
		return
	}
	out := apiv1.Session{Actor: toActor(actor), Role: apiv1.Role(actor.Role)}
	if actor.Kind == access.Agent {
		out.Agent = &apiv1.AgentLimits{AskToDeploy: actor.Agent.AsksToDeploy, AskToOperate: actor.Agent.AsksToOperate}
	}
	if current != nil {
		out.ExpiresAt = &current.Expires
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) CloseSession(w http.ResponseWriter, r *http.Request) {
	// Without a session there is nothing to close, nor to log.
	closed, err := h.sessions.Close(w, r)
	note(w).skip = !closed
	if err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) ReadInvitation(w http.ResponseWriter, r *http.Request) {
	var body apiv1.InvitationToken
	if err := readSecret(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	a, err := h.keeper.ReadInvitation(r.Context(), body.Token)
	if err != nil {
		h.fail(w, err)
		return
	}
	note(w).skip = true // only the failures matter
	writeJSON(w, http.StatusOK, apiv1.Invited{Name: a.Name, Role: apiv1.Role(a.Role), ExpiresAt: a.InvitedUntil})
}

func (h *handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	var body apiv1.InvitationAccept
	if err := readSecret(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	a, err := h.keeper.AcceptInvitation(r.Context(), body.Token, body.Password)
	note(w).entry.Target = a.Name
	if err != nil {
		h.fail(w, err)
		return
	}
	h.enter(w, r, a)
}

// self returns the account of a person: a token cannot change the password of
// its owner.
func self(r *http.Request) (access.Actor, error) {
	actor, _ := access.Of(r.Context())
	if actor.Kind != access.Account {
		return actor, instance.Errorf(instance.CodeForbidden, "only a person logged in with their account can do this")
	}
	return actor, nil
}

// forSelf reads the body of a request that someone makes on their own account.
func (h *handler) forSelf(w http.ResponseWriter, r *http.Request, body any) (access.Actor, bool) {
	actor, err := self(r)
	if err == nil {
		err = readSecret(w, r, body)
	}
	note(w).entry.Target = actor.Name
	if err != nil {
		h.fail(w, err)
	}
	return actor, err == nil
}

func (h *handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var body apiv1.PasswordChange
	actor, ok := h.forSelf(w, r, &body)
	if !ok {
		return
	}
	epoch, err := h.keeper.ChangePassword(r.Context(), actor.AccountID, body.Current, body.New)
	if err != nil {
		h.fail(w, err)
		return
	}
	if current, ok := r.Context().Value(sessionKey{}).(session.Session); ok {
		if err := h.sessions.Renew(r.Context(), current, epoch); err != nil {
			h.log.Warn("this session will not survive a restart", "error", err)
		}
	}
	h.keeper.Cut(actor.AccountID)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) PrepareTotp(w http.ResponseWriter, r *http.Request) {
	var body apiv1.PasswordProof
	actor, ok := h.forSelf(w, r, &body)
	if !ok {
		return
	}
	key, err := h.keeper.PrepareTOTP(r.Context(), actor.AccountID, body.Password)
	if err != nil {
		h.fail(w, err)
		return
	}
	note(w).skip = true // nothing has changed yet
	noStore(w)
	writeJSON(w, http.StatusOK, apiv1.TotpKey{Key: key.Key, Uri: key.URI})
}

func (h *handler) EnableTotp(w http.ResponseWriter, r *http.Request) {
	var body apiv1.TotpCode
	actor, ok := h.forSelf(w, r, &body)
	if !ok {
		return
	}
	codes, err := h.keeper.EnableTOTP(r.Context(), actor.AccountID, body.Code)
	if err != nil {
		h.fail(w, err)
		return
	}
	noStore(w)
	writeJSON(w, http.StatusOK, apiv1.RecoveryCodes{Codes: codes})
}

func (h *handler) DisableTotp(w http.ResponseWriter, r *http.Request) {
	var body apiv1.PasswordProof
	actor, ok := h.forSelf(w, r, &body)
	if !ok {
		return
	}
	if err := h.keeper.DisableTOTP(r.Context(), actor.AccountID, body.Password); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// noStore keeps a secret out of the caches.
func noStore(w http.ResponseWriter) { w.Header().Set("Cache-Control", "no-store") }

func denied(ctx context.Context) error {
	if err, ok := ctx.Value(deniedKey{}).(error); ok {
		return err
	}
	return errors.New("no actor")
}
