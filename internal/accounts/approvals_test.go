package accounts

import (
	"context"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// agent makes the token of an AI agent, and returns who it stands for.
func (w *world) agent(name string, owner store.Account, role access.Role) (access.Actor, string) {
	w.t.Helper()
	ctx := access.With(w.t.Context(), access.Actor{Kind: access.Account, Name: owner.Name, Role: owner.Role, AccountID: owner.ID})
	_, secret, _, err := w.CreateToken(ctx, NewToken{Name: name, Role: role, Agent: true}, false)
	if err != nil {
		w.t.Fatal(err)
	}
	actor, _, err := w.TokenActor(w.t.Context(), secret)
	if err != nil || actor.Kind != access.Agent || actor.Agent.TokenID == "" {
		w.t.Fatalf("agent: %+v %v", actor, err)
	}
	return actor, secret
}

func asking(path string) store.Approval {
	return store.Approval{Action: "deleteInstance", Target: "web", Request: store.ApprovalRequest{
		Method: "DELETE", Path: path, Body: []byte(`{"a":1}`), Plan: []byte(`{"actions":["delete it"]}`), Situation: "now",
	}}
}

func TestApprovalLife(t *testing.T) {
	w := newWorld(t)
	owner := w.first()
	claude, _ := w.agent("claude", owner, access.Admin)
	other, _ := w.agent("other", owner, access.Admin)
	a, fresh, err := w.Ask(t.Context(), claude, asking("/instances/web"))
	if err != nil || !fresh || a.Status != store.ApprovalWaiting || a.ExpiresAt.Sub(a.CreatedAt) != ApprovalLasts {
		t.Fatalf("ask: %+v %t %v", a, fresh, err)
	}
	if again, fresh, err := w.Ask(t.Context(), claude, asking("/instances/web")); err != nil || fresh || again.ID != a.ID {
		t.Errorf("again: %+v %t %v", again, fresh, err)
	}
	if theirs, fresh, err := w.Ask(t.Context(), other, asking("/instances/web")); err != nil || !fresh || theirs.ID == a.ID {
		t.Errorf("another agent: %+v %t %v", theirs, fresh, err)
	}
	_, err = w.Approval(t.Context(), other, a.ID, 0)
	expect(t, "the request of another agent", err, instance.CodeNotFound)

	// Whoever waits learns the answer at once.
	got := make(chan store.Approval)
	go func() {
		seen, _ := w.Approval(t.Context(), claude, a.ID, time.Minute)
		got <- seen
	}()
	time.Sleep(20 * time.Millisecond)
	person := access.With(t.Context(), access.Actor{Kind: access.Account, Name: "camille", Role: access.Admin})
	if _, err := w.Decide(person, a, store.ApprovalRefused, "no"); err != nil {
		t.Fatal(err)
	}
	select {
	case seen := <-got:
		if seen.Status != store.ApprovalRefused || seen.By.Name != "camille" || seen.Reason != "no" || string(seen.Request.Body) != `{"a":1}` {
			t.Errorf("seen: %+v", seen)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("nobody woke the agent")
	}
	_, err = w.Decide(person, a, store.ApprovalRunning, "")
	expect(t, "a second answer", err, instance.CodeApprovalClosed)
}

func TestApprovalsExpire(t *testing.T) {
	w := newWorld(t)
	owner := w.first()
	claude, _ := w.agent("claude", owner, access.Admin)
	a, _, err := w.Ask(t.Context(), claude, asking("/instances/web"))
	if err != nil {
		t.Fatal(err)
	}
	late := now().Add(ApprovalLasts)
	if err := w.state.EndApprovals(t.Context(), late, late.Add(-approvalsKept)); err != nil {
		t.Fatal(err)
	}
	old, err := w.Approval(t.Context(), claude, a.ID, 0)
	if err != nil || old.Status != store.ApprovalExpired {
		t.Fatalf("expired: %+v %v", old, err)
	}
	_, err = w.Decide(t.Context(), old, store.ApprovalRunning, "")
	expect(t, "too late", err, instance.CodeApprovalClosed)
	late = late.Add(approvalsKept)
	if err := w.state.EndApprovals(t.Context(), late, late.Add(-approvalsKept)); err != nil {
		t.Fatal(err)
	}
	_, err = w.Approval(t.Context(), claude, a.ID, 0)
	expect(t, "forgotten", err, instance.CodeNotFound)
}

func TestTheAgentOfAnApproval(t *testing.T) {
	w := newWorld(t)
	w.first()
	dora := w.add("dora", access.Admin)
	claude, secret := w.agent("claude", dora, access.Admin)
	a, _, err := w.Ask(t.Context(), claude, asking("/instances/web"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := w.Change(t.Context(), "dora", access.Operator, false); err != nil {
		t.Fatal(err)
	}
	if actor, err := w.AgentOf(t.Context(), a); err != nil || actor.Role != access.Operator || actor.Name != "claude" {
		t.Errorf("an agent never has more than its owner: %+v %v", actor, err)
	}
	// The requests go away with the token.
	if _, err := w.DeleteToken(t.Context(), "claude", false); err != nil {
		t.Fatal(err)
	}
	_, err = w.AgentOf(t.Context(), a)
	expect(t, "without its token", err, instance.CodeApprovalClosed)
	if list, err := w.Approvals(t.Context(), ""); err != nil || len(list) != 0 {
		t.Errorf("left: %+v %v", list, err)
	}
	_, _, err = w.Ask(t.Context(), claude, asking("/instances/web"))
	expect(t, "ask without a token", err, instance.CodeNotFound)
	_, _, err = w.TokenActor(t.Context(), secret)
	expect(t, "the token", err, instance.CodeUnauthorized)
}

func TestTheServerStoppedMeanwhile(t *testing.T) {
	w := newWorld(t)
	claude, _ := w.agent("claude", w.first(), access.Admin)
	a, _, err := w.Ask(t.Context(), claude, asking("/instances/web"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Decide(t.Context(), a, store.ApprovalRunning, ""); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	w.Run(ctx) // with a context that ended, it changes nothing
	if err := w.interrupted(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := w.Approval(t.Context(), claude, a.ID, 0); err != nil || got.Status != store.ApprovalFailed || got.Error == "" {
		t.Errorf("interrupted: %+v %v", got, err)
	}
}

func TestOnlyAgentsAskToAct(t *testing.T) {
	w := newWorld(t)
	w.first()
	ctx := access.With(t.Context(), access.Actor{Kind: access.Local, Role: access.Admin})
	_, _, _, err := w.CreateToken(ctx, NewToken{Name: "ci", Role: access.Operator, AsksToDeploy: true}, false)
	expect(t, "a plain token", err, instance.CodeInvalid)
	_, _, _, err = w.CreateToken(ctx, NewToken{Name: "ci", Role: access.Operator, AsksToOperate: true}, false)
	expect(t, "a plain token", err, instance.CodeInvalid)
	made, _, _, err := w.CreateToken(ctx, NewToken{Name: "claude", Role: access.Operator, Agent: true, AsksToDeploy: true, AsksToOperate: true}, false)
	if err != nil || !made.Agent || !made.AsksToDeploy || !made.AsksToOperate {
		t.Errorf("made %+v %v", made, err)
	}
	if list, err := w.Tokens(t.Context()); err != nil || !list[0].Agent || !list[0].AsksToDeploy || !list[0].AsksToOperate {
		t.Errorf("list %+v %v", list, err)
	}
}
