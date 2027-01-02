package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	askOperation = "askApproval" // in the audit log
	maxReason    = 500           // characters
	maxRecorded  = 4 << 20
)

// approved is the request of an AI agent that someone accepted, while it is made again.
type approved struct {
	store.Approval
	operation string // that it started
}

type approvedKey struct{}

func approvedIn(ctx context.Context) *approved {
	a, _ := ctx.Value(approvedKey{}).(*approved)
	return a
}

// recorded is the answer to a request that the server makes to itself.
type recorded struct {
	header http.Header
	status int
	body   bytes.Buffer
	cut    bool
}

func (r *recorded) Header() http.Header { return r.header }

func (r *recorded) WriteHeader(status int) { r.status = cmp.Or(r.status, status) }

func (r *recorded) Write(data []byte) (int, error) {
	r.status = cmp.Or(r.status, http.StatusOK)
	if r.body.Len()+len(data) > maxRecorded {
		r.cut = true
		return 0, errors.New("the answer is too long")
	}
	return r.body.Write(data)
}

func (r *recorded) failed() bool { return r.status >= http.StatusBadRequest }

// replay makes a request of the API from the server itself, in the name of the actor of
// the context. path starts after BasePath.
func (h *handler) replay(ctx context.Context, method, path string, body []byte) (*recorded, error) {
	return replay(ctx, h.mux, method, path, body)
}

// Inside makes requests to the API from the server itself, in the name of the actor of
// their context.
func Inside(next http.Handler) func(ctx context.Context, method, path string, body []byte) (status int, answer []byte, err error) {
	return func(ctx context.Context, method, path string, body []byte) (int, []byte, error) {
		answer, err := replay(ctx, next, method, path, body)
		if err != nil {
			return 0, nil, err
		}
		return answer.status, answer.body.Bytes(), nil
	}
}

func replay(ctx context.Context, next http.Handler, method, path string, body []byte) (*recorded, error) {
	r, err := http.NewRequestWithContext(ctx, method, BasePath+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out := &recorded{header: http.Header{}}
	next.ServeHTTP(out, r)
	if out.cut {
		return nil, instance.Errorf(instance.CodeInvalid, "the answer is too long")
	}
	return out, nil
}

// situation is what a request of an agent would do now.
type situation struct {
	plan  apiv1.Plan
	state string // it must be the same once a person accepts
}

// errAnswer is an answer of the API that is an error, to hand on.
type errAnswer struct{ *recorded }

func (e errAnswer) Error() string {
	var body apiv1.Error
	if json.Unmarshal(e.body.Bytes(), &body) != nil {
		return http.StatusText(e.status)
	}
	return body.Message
}

// foresee says what a request would do, as the agent: by its dry run, or from what it is
// about.
func (h *handler) foresee(ctx context.Context, rule rule, given right, method, path string, body []byte) (situation, error) {
	var out situation
	address, query, _ := strings.Cut(path, "?")
	pattern, values := placed(address, rule.operation)
	about, err := h.about(ctx, method, pattern, address, query, values)
	if err != nil {
		return out, err
	}
	if given.does == "" {
		answer, err := h.replay(ctx, method, address+"?"+joinQuery(query, "dry_run=true"), body)
		if err == nil && answer.failed() {
			err = errAnswer{answer}
		}
		if err == nil {
			err = json.Unmarshal(answer.body.Bytes(), &out.plan)
		}
		if err != nil {
			return out, err
		}
	} else {
		if err := checkBody(body, given.body); err != nil {
			return out, err
		}
		var fields map[string]any
		_ = json.Unmarshal(body, &fields) // it was read already
		out.plan = apiv1.Plan{Actions: []string{said(given.does, values, fields)}}
		if method == http.MethodPut || method == http.MethodPatch {
			out.plan.Changes = compared(about, fields)
		}
		if rule.operation == "deployApp" {
			out.plan.Actions = deployed(out.plan.Actions[0], fields)
			given.with = []string{"vm"}
		}
	}
	// The warnings tell of the moment, such as the memory that is left.
	steady := out.plan
	steady.Warnings = nil
	state := map[string]any{"plan": steady}
	for _, name := range append([]string{"id", "created_at"}, given.with...) {
		state[name] = about[name]
	}
	data, err := json.Marshal(state)
	out.state = string(data)
	return out, err
}

func deployed(what string, body map[string]any) []string {
	if commit, _ := field(body, "commit").(string); commit != "" {
		what += ", at the commit " + commit
	} else {
		what += ", in the latest version of its repository by then"
	}
	if accept, _ := field(body, "accept").(bool); accept {
		return []string{what, "accept what its script asks for"}
	}
	return []string{what}
}

func joinQuery(query, more string) string {
	if query == "" {
		return more
	}
	return query + "&" + more
}

// placed finds the pattern of a request, and what its address holds.
func placed(address, operation string) (pattern string, values map[string]string) {
	parts := strings.Split(address, "/")
	for key, r := range rules {
		if r.operation != operation {
			continue
		}
		_, pattern, _ = strings.Cut(key, " ")
		values = map[string]string{}
		for i, part := range strings.Split(pattern, "/") {
			if name, ok := strings.CutPrefix(part, "{"); ok && i < len(parts) {
				values[strings.TrimSuffix(name, "}")], _ = url.PathUnescape(parts[i])
			}
		}
	}
	return pattern, values
}

// about reads what a request changes: the same address, or the thing that the address
// starts with. It is nil when nothing tells, or for something new.
func (h *handler) about(ctx context.Context, method, pattern, address, query string, values map[string]string) (map[string]any, error) {
	parts, names := strings.Split(address, "/"), strings.Split(pattern, "/") // both start with an empty one
	if len(names) < 3 || !strings.HasPrefix(names[2], "{") {
		return nil, nil
	}
	here := pattern
	if _, same := rules["GET "+pattern]; !same || method == http.MethodPost {
		here, address = strings.Join(names[:3], "/"), strings.Join(parts[:3], "/")
	}
	if _, ok := rules["GET "+here]; !ok {
		return h.listed(ctx, "/"+names[1], values[strings.Trim(names[2], "{}")])
	}
	if given, err := url.ParseQuery(query); err == nil && given.Get("type") != "" {
		address += "?type=" + url.QueryEscape(given.Get("type"))
	}
	answer, err := h.replay(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if answer.status == http.StatusNotFound && method == http.MethodPut {
		return nil, nil
	}
	if answer.failed() {
		return nil, errAnswer{answer}
	}
	var out map[string]any
	return out, json.Unmarshal(answer.body.Bytes(), &out)
}

// listed finds something in a list, by the name that the address gives it.
func (h *handler) listed(ctx context.Context, path, name string) (map[string]any, error) {
	if _, ok := rules["GET "+path]; !ok {
		return nil, nil
	}
	answer, err := h.replay(ctx, http.MethodGet, path, nil)
	if err != nil || answer.failed() {
		return nil, err
	}
	var list struct{ Items []map[string]any }
	if err := json.Unmarshal(answer.body.Bytes(), &list); err != nil {
		return nil, err
	}
	for _, one := range list.Items {
		if slices.ContainsFunc([]string{"name", "domain", "host", "id"}, func(key string) bool { return one[key] == name }) {
			return one, nil
		}
	}
	return nil, nil
}

// compared says what a body changes in what it is about.
func compared(about, body map[string]any) []apiv1.SettingChange {
	var out []apiv1.SettingChange
	for name, after := range body {
		if before := about[name]; !reflect.DeepEqual(before, after) {
			out = append(out, apiv1.SettingChange{Setting: name, Before: before, After: after, Effect: apiv1.EffectLive})
		}
	}
	slices.SortFunc(out, func(a, b apiv1.SettingChange) int { return strings.Compare(a.Setting, b.Setting) })
	return out
}

var placeholder = regexp.MustCompile(`\{\.?\w+\}`)

// said fills in what a request does.
func said(does string, values map[string]string, body map[string]any) string {
	return placeholder.ReplaceAllStringFunc(does, func(what string) string {
		name := strings.Trim(what, "{}")
		if inBody, ok := strings.CutPrefix(name, "."); ok {
			text, _ := field(body, inBody).(string)
			return text
		}
		return values[name]
	})
}

// addressOf is the request as the API will see it again.
func addressOf(r *http.Request) string {
	out := strings.TrimPrefix(r.URL.EscapedPath(), BasePath)
	query := r.URL.Query()
	query.Del("dry_run")
	if text := query.Encode(); text != "" {
		out += "?" + text
	}
	return out
}

// ask records what an agent wants, and tells it to wait for a person.
func (h *handler) ask(seen *observed, r *http.Request, rule rule, given right, actor access.Actor, fields map[string]any, body []byte) {
	path := addressOf(r)
	now, err := h.foresee(r.Context(), rule, given, r.Method, path, body)
	var wrong errAnswer
	if errors.As(err, &wrong) { // the same answer as without an approval
		seen.skip = true
		seen.Header().Set("Content-Type", wrong.header.Get("Content-Type"))
		seen.WriteHeader(wrong.status)
		_, _ = seen.Write(wrong.body.Bytes())
		return
	}
	var plan []byte
	if err == nil {
		plan, err = json.Marshal(now.plan)
	}
	if err != nil {
		h.fail(seen, err)
		return
	}
	about, _ := field(fields, "name").(string)
	a, fresh, err := h.keeper.Ask(r.Context(), actor, store.Approval{
		Action: rule.operation, Target: cmp.Or(target(r), about),
		Request: store.ApprovalRequest{Method: r.Method, Path: path, Body: body, Plan: plan, Situation: now.state},
	})
	if err != nil {
		h.fail(seen, err)
		h.record(r.Context(), seen)
		return
	}
	writeJSON(seen, http.StatusForbidden, apiv1.Error{
		Code:    apiv1.ApprovalRequired,
		Message: fmt.Sprintf("a person has to accept this first: the request %s waits for them. Nothing was done yet, and accepting it does it", a.ID),
		Details: map[string]string{"approval": a.ID, "expires_at": a.ExpiresAt.Format(time.RFC3339)},
	})
	if !fresh {
		return
	}
	h.service.ApprovalsChanged()
	seen.entry = store.AuditEntry{Action: askOperation, Target: a.Target, Result: store.AuditDone, Details: map[string]string{
		"request": a.Action, "approval": a.ID,
	}}
	h.record(r.Context(), seen)
}

func toApproval(a store.Approval) (apiv1.Approval, error) {
	out := apiv1.Approval{
		Id: a.ID, Agent: a.Agent, Action: a.Action, Target: a.Target, Method: a.Request.Method, Path: a.Request.Path,
		Status: apiv1.ApprovalStatus(a.Status), CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt, DecidedAt: optionalTime(a.DecidedAt),
		Reason: a.Reason, Operation: a.Operation, Error: a.Error,
	}
	if a.By.Kind != "" {
		by := toActor(a.By)
		out.DecidedBy = &by
	}
	if len(a.Request.Body) > 0 {
		if err := json.Unmarshal(a.Request.Body, &out.Body); err != nil {
			return out, err
		}
	}
	return out, json.Unmarshal(a.Request.Plan, &out.Plan)
}

func (h *handler) answerApproval(w http.ResponseWriter, a store.Approval, err error) {
	var out apiv1.Approval
	if err == nil {
		out, err = toApproval(a)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// mayDecide is for whoever is not an agent: what the agents ask for shows the settings of
// instances, which only an administrator reads.
func mayDecide(actor access.Actor) error {
	if actor.Kind != access.Agent && !actor.Role.Allows(access.Admin) {
		return instance.Errorf(instance.CodeForbidden, "the role %s does not allow this: it takes the role %s", actor.Role, access.Admin)
	}
	return nil
}

func (h *handler) ListApprovals(w http.ResponseWriter, r *http.Request, p apiv1.ListApprovalsParams) {
	actor, _ := access.Of(r.Context())
	err := mayDecide(actor)
	if err == nil && p.Status != "" && !p.Status.Valid() {
		err = instance.Errorf(instance.CodeInvalid, "unknown status %q", p.Status)
	}
	var list []store.Approval
	if err == nil {
		list, err = h.keeper.Approvals(r.Context(), store.ApprovalStatus(p.Status))
	}
	out := apiv1.ApprovalList{Items: []apiv1.Approval{}}
	for _, a := range list {
		if actor.Kind == access.Agent && a.TokenID != actor.Agent.TokenID {
			continue
		}
		var one apiv1.Approval
		if one, err = toApproval(a); err != nil {
			break
		}
		out.Items = append(out.Items, one)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) GetApproval(w http.ResponseWriter, r *http.Request, id string, p apiv1.GetApprovalParams) {
	actor, _ := access.Of(r.Context())
	err := mayDecide(actor)
	if err == nil && (p.Wait < 0 || p.Wait > maxWait) {
		err = instance.Errorf(instance.CodeInvalid, "wait must be between 0 and %d seconds", maxWait)
	}
	var a store.Approval
	if err == nil {
		a, err = h.keeper.Approval(r.Context(), actor, id, time.Duration(p.Wait)*time.Second)
	}
	h.answerApproval(w, a, err)
}

// toDecide finds a request that someone answers, and notes what it is.
func (h *handler) toDecide(w http.ResponseWriter, r *http.Request, id string) (store.Approval, error) {
	actor, _ := access.Of(r.Context())
	a, err := h.keeper.Approval(r.Context(), actor, id, 0)
	if err == nil {
		note(w).entry.Target = a.Target
		note(w).details("approval", a.ID)
		note(w).details("request", a.Action)
		note(w).details("agent", a.Agent)
	}
	return a, err
}

func (h *handler) RefuseApproval(w http.ResponseWriter, r *http.Request, id string) {
	var body apiv1.ApprovalRefusal
	var err error
	if r.ContentLength != 0 {
		if err = readJSON(w, r, &body); errors.Is(err, io.EOF) {
			err = nil
		}
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if err == nil && utf8.RuneCountInString(body.Reason) > maxReason {
		err = instance.Errorf(instance.CodeInvalid, "the reason has %d characters at most", maxReason)
	}
	var a store.Approval
	if err == nil {
		a, err = h.toDecide(w, r, id)
	}
	if err == nil {
		a, err = h.keeper.Decide(r.Context(), a, store.ApprovalRefused, body.Reason)
		h.service.ApprovalsChanged()
	}
	h.answerApproval(w, a, err)
}

func (h *handler) AcceptApproval(w http.ResponseWriter, r *http.Request, id string) {
	a, err := h.toDecide(w, r, id)
	if err == nil && a.Status == store.ApprovalWaiting {
		a, err = h.accept(r.Context(), a)
		h.service.ApprovalsChanged()
	} else if err == nil {
		a, err = h.keeper.Decide(r.Context(), a, store.ApprovalRunning, "") // it says why not
	}
	if err == nil {
		note(w).details("status", string(a.Status))
		note(w).entry.Operation = a.Operation
	}
	h.answerApproval(w, a, err)
}

// accept does what an agent asks for, if it is still what was shown.
func (h *handler) accept(ctx context.Context, a store.Approval) (store.Approval, error) {
	person, _ := access.Of(ctx)
	agent, err := h.keeper.AgentOf(ctx, a)
	if err != nil {
		return a, err
	}
	rule, given, ok := ruleOf(a.Action)
	if !ok || !agent.Role.Allows(rule.needs) {
		return a, instance.Errorf(instance.CodeApprovalClosed, "the agent %s may no longer ask for this", a.Agent)
	}
	// From now on, the person who leaves must not leave it half done.
	ctx = context.WithoutCancel(ctx)
	as := access.With(ctx, agent)
	now, err := h.foresee(as, rule, given, a.Request.Method, a.Request.Path, a.Request.Body)
	var gone errAnswer
	if errors.As(err, &gone) && gone.status < http.StatusInternalServerError {
		if a, err = h.keeper.Decide(ctx, a, store.ApprovalOutdated, ""); err != nil {
			return a, err
		}
		a.Error = gone.Error()
		return a, h.keeper.Explain(ctx, a)
	}
	if err != nil {
		return a, err
	}
	if now.state != a.Request.Situation {
		return h.keeper.Decide(ctx, a, store.ApprovalOutdated, "")
	}
	if a, err = h.keeper.Decide(ctx, a, store.ApprovalRunning, ""); err != nil {
		return a, err
	}
	run := &approved{Approval: a}
	a.Status, a.Error = store.ApprovalFailed, "the request crashed"
	defer func() { // whatever happens, it does not stay in progress
		if err := h.keeper.Finish(ctx, a); err != nil {
			h.log.Error("cannot record what became of the request of an agent", "approval", a.ID, "error", err)
		}
	}()
	run.By = person
	answer, err := h.replay(context.WithValue(as, approvedKey{}, run), a.Request.Method, a.Request.Path, a.Request.Body)
	switch {
	case err != nil:
		a.Error = err.Error()
	case answer.failed():
		a.Error = errAnswer{answer}.Error()
	default:
		a.Status, a.Error, a.Operation = store.ApprovalDone, "", run.operation
	}
	return a, nil
}

// ruleOf finds the rule of a request that an agent may ask for.
func ruleOf(operation string) (rule, right, bool) {
	for _, r := range rules {
		if r.operation == operation {
			given, ok := r.forAgent()
			return r, given, ok
		}
	}
	return rule{}, right{}, false
}
