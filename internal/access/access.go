// Package access says who makes a request and what they may do (EF-91). It knows
// nothing of accounts: see package accounts.
package access

import (
	"context"
	"slices"
)

// Role is what someone may do. The values are those of the public API.
type Role string

// The roles, for the whole node.
const (
	Viewer   Role = "viewer"   // reads everything but the accounts, the tokens and the audit log
	Operator Role = "operator" // also starts, stops, restarts and opens consoles
	Admin    Role = "admin"
)

// Roles goes from the least rights to the most.
var Roles = []Role{Viewer, Operator, Admin}

// Valid tells whether the role exists.
func (r Role) Valid() bool { return slices.Contains(Roles, r) }

// Allows tells whether r has at least the rights of needed. An unknown role has
// none, and an unknown need is never met.
func (r Role) Allows(needed Role) bool {
	return needed.Valid() && slices.Index(Roles, r) >= slices.Index(Roles, needed)
}

// Least returns the role with the fewest rights.
func Least(a, b Role) Role {
	if slices.Index(Roles, b) < slices.Index(Roles, a) {
		return b
	}
	return a
}

// Kind is a kind of actor.
type Kind string

// The kinds of actors.
const (
	Account      Kind = "account"
	Token        Kind = "token"
	Agent        Kind = "agent"        // an AI agent, with the name of its token
	AdminToken   Kind = "admin_token"  // the file of the node
	Local        Kind = "local"        // the socket of the node
	Routine      Kind = "routine"      // a script, with the name of its routine
	VirtualFleet Kind = "virtualfleet" // the server itself
	Anonymous    Kind = "anonymous"
)

// Actor is who does something.
type Actor struct {
	Kind Kind
	Name string // of the account, the token or the system account
	Role Role
	// AccountID is the account behind the actor: itself, or the owner of the
	// token. Empty when there is none.
	AccountID string
	// Agent is set for an AI agent only.
	Agent Agency
}

// Agency is what the API must know of the AI agent that makes a request.
type Agency struct {
	TokenID      string
	AsksToDeploy bool // and not only to create, to change or to delete
	// AsksToOperate: also to start, to stop, and for whatever it otherwise does by itself.
	AsksToOperate bool
}

// Via is how a request came.
type Via string

// The ways in.
const (
	Web    Via = "web"
	CLI    Via = "cli"
	API    Via = "api"
	Socket Via = "socket"
)

// Origin is where a request came from.
type Origin struct {
	Via     Via
	Address string // IP address, empty for the socket
	// Outside is for what comes by the domain of the interface while the Internet
	// may use it, wherever the visitor is: a relay hides where they come from.
	Outside bool
}

type (
	actorKey  struct{}
	originKey struct{}
)

// With returns a context that carries an actor.
func With(ctx context.Context, a Actor) context.Context { return context.WithValue(ctx, actorKey{}, a) }

// Of returns the actor of a context, if it has one.
func Of(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

// WithOrigin returns a context that carries an origin.
func WithOrigin(ctx context.Context, o Origin) context.Context {
	return context.WithValue(ctx, originKey{}, o)
}

// OriginOf returns the origin of a context.
func OriginOf(ctx context.Context) Origin {
	o, _ := ctx.Value(originKey{}).(Origin)
	return o
}
