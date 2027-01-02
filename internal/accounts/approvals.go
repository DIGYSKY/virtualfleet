package accounts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	// ApprovalLasts is how long the request of an AI agent waits for a person.
	ApprovalLasts = 24 * time.Hour
	approvalsKept = 30 * day
	// maxWaiting keeps an agent that insists from burying the others.
	maxWaiting = 20
	idLength   = 8
)

// Ask records what an AI agent asks for. The same request, made again while it waits,
// is the same one: fresh is then false.
func (k *Keeper) Ask(ctx context.Context, actor access.Actor, a store.Approval) (made store.Approval, fresh bool, err error) {
	k.asking.Lock()
	defer k.asking.Unlock()
	list, err := k.Approvals(ctx, store.ApprovalWaiting)
	if err != nil {
		return a, false, err
	}
	waiting := 0
	for _, one := range list {
		if one.TokenID != actor.Agent.TokenID {
			continue
		}
		waiting++
		if one.Request.Method == a.Request.Method && one.Request.Path == a.Request.Path && bytes.Equal(one.Request.Body, a.Request.Body) &&
			one.Request.Situation == a.Request.Situation {
			return one, false, nil
		}
	}
	if waiting >= maxWaiting {
		return a, false, instance.Errorf(instance.CodeQuota, "%d requests of this agent already wait for a person", waiting)
	}
	a.TokenID, a.Agent, a.Status, a.CreatedAt = actor.Agent.TokenID, actor.Name, store.ApprovalWaiting, now()
	a.ExpiresAt = a.CreatedAt.Add(ApprovalLasts)
	for {
		a.ID = uuid.NewV4().String()[:idLength]
		if err = k.store.AddApproval(ctx, a); !errors.Is(err, store.ErrNameTaken) {
			break
		}
	}
	if err != nil {
		return a, false, k.gone(err, actor.Name)
	}
	k.approvals.change()
	return a, true, nil
}

// Approvals returns what the agents asked for and that has this status, or all of it when
// it is empty, newest first.
func (k *Keeper) Approvals(ctx context.Context, status store.ApprovalStatus) ([]store.Approval, error) {
	if err := k.endApprovals(ctx); err != nil {
		return nil, err
	}
	return k.store.Approvals(ctx, status)
}

func (k *Keeper) endApprovals(ctx context.Context) error {
	return k.store.EndApprovals(ctx, now(), now().Add(-approvalsKept))
}

// Approval returns one of them. An agent only reaches its own. It waits for the answer
// of a person, no longer than asked.
func (k *Keeper) Approval(ctx context.Context, actor access.Actor, id string, wait time.Duration) (store.Approval, error) {
	late := time.After(wait)
	for {
		changed := k.approvals.wait()
		if err := k.endApprovals(ctx); err != nil {
			return store.Approval{}, err
		}
		a, err := k.store.Approval(ctx, id)
		if errors.Is(err, store.ErrNotFound) || err == nil && actor.Kind == access.Agent && a.TokenID != actor.Agent.TokenID {
			return a, instance.Errorf(instance.CodeNotFound, "no request for an approval has the ID %q", id)
		}
		if err != nil || a.Status != store.ApprovalWaiting && a.Status != store.ApprovalRunning {
			return a, err
		}
		select {
		case <-changed:
		case <-late:
			return a, nil
		case <-ctx.Done():
			return a, ctx.Err()
		}
	}
}

// AgentOf returns who a request is made for, as it is now: its token may have lost its
// role, or expired.
func (k *Keeper) AgentOf(ctx context.Context, a store.Approval) (access.Actor, error) {
	list, err := k.store.Tokens(ctx)
	if err != nil {
		return access.Actor{}, err
	}
	for _, t := range list {
		if t.ID == a.TokenID && !over(t, now()) {
			return holderOf(t), nil
		}
	}
	return access.Actor{}, instance.Errorf(instance.CodeApprovalClosed, "the token of the agent %s has expired", a.Agent)
}

// Decide gives its answer to a request that waits, in the name of the actor of the
// context. Only one answer counts.
func (k *Keeper) Decide(ctx context.Context, a store.Approval, status store.ApprovalStatus, reason string) (store.Approval, error) {
	if a.Status != store.ApprovalWaiting {
		return a, closed(a)
	}
	a.By, _ = access.Of(ctx)
	a.Status, a.Reason, a.DecidedAt = status, reason, now()
	err := k.store.UpdateApproval(ctx, a, store.ApprovalWaiting)
	if errors.Is(err, store.ErrBusy) {
		return a, instance.Errorf(instance.CodeApprovalClosed, "the request %s has its answer already", a.ID)
	}
	k.approvals.change()
	return a, err
}

func closed(a store.Approval) error {
	what := "has its answer already"
	if a.Status == store.ApprovalExpired {
		what = fmt.Sprintf("has expired: nobody answered in %d hours", int(ApprovalLasts.Hours()))
	}
	return instance.Errorf(instance.CodeApprovalClosed, "the request %s %s", a.ID, what)
}

// Finish says what became of a request that was accepted.
func (k *Keeper) Finish(ctx context.Context, a store.Approval) error {
	err := k.store.UpdateApproval(ctx, a, store.ApprovalRunning)
	k.approvals.change()
	return err
}

// Explain adds why a request is outdated.
func (k *Keeper) Explain(ctx context.Context, a store.Approval) error {
	return k.store.UpdateApproval(ctx, a, a.Status)
}

// interrupted ends what the server was doing when it stopped.
func (k *Keeper) interrupted(ctx context.Context) error {
	list, err := k.store.Approvals(ctx, store.ApprovalRunning)
	if err != nil {
		return err
	}
	for _, a := range list {
		a.Status, a.Error = store.ApprovalFailed, "the server stopped while it was doing it: look at what was done"
		if err := k.store.UpdateApproval(ctx, a, store.ApprovalRunning); err != nil {
			return err
		}
	}
	return nil
}
