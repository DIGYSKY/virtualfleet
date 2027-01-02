package accounts

import (
	"context"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	auditKept    = 365 * day
	auditEntries = 200_000
	auditEvery   = time.Hour
	maxAuditText = 300 // characters
)

// Record adds what the actor of the context did to the audit log. It does not
// fail with the request: what is done is done.
func (k *Keeper) Record(ctx context.Context, e store.AuditEntry) {
	if e.Actor.Kind == "" {
		e.Actor, _ = access.Of(ctx)
	}
	if e.Actor.Kind == "" {
		e.Actor.Kind = access.Anonymous
	}
	e.At, e.Origin = now(), access.OriginOf(ctx)
	e.Target, e.Message = cut(e.Target), cut(e.Message)
	for key, value := range e.Details {
		e.Details[key] = cut(value)
	}
	if err := k.store.Record(context.WithoutCancel(ctx), e); err != nil {
		k.log.Error("cannot write the audit log", "action", e.Action, "actor", e.Actor.Name, "target", e.Target, "error", err)
	}
}

func cut(text string) string {
	if runes := []rune(text); len(runes) > maxAuditText {
		return string(runes[:maxAuditText]) + "…"
	}
	return text
}

// Audit reads the audit log.
func (k *Keeper) Audit(ctx context.Context, f store.AuditFilter) (store.AuditPage, error) {
	return k.store.Audit(ctx, f)
}

// Run forgets the old entries of the audit log, and those of the approvals, until ctx ends.
func (k *Keeper) Run(ctx context.Context) {
	if err := k.interrupted(ctx); err != nil && ctx.Err() == nil {
		k.log.Error("cannot end what the agents were doing", "error", err)
	}
	for {
		if err := k.store.PruneAudit(ctx, now().Add(-auditKept), auditEntries); err != nil && ctx.Err() == nil {
			k.log.Error("cannot prune the audit log", "error", err)
		}
		if err := k.endApprovals(ctx); err != nil && ctx.Err() == nil {
			k.log.Error("cannot forget the old approvals", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(auditEvery):
		}
	}
}
