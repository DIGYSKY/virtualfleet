package api

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	doorSocket  = "virtualfleet.sock"
	doorTimeout = 5 * time.Second
	maxSocket   = 103 // what macOS takes in a path, and Linux takes four more
)

// Door makes a socket in a directory, by which the script of a routine reaches the API.
// Whatever comes through it is this actor: no cookie and no token can make it another
// one.
type Door struct{ server *http.Server }

// Doors gives what opens the doors to this API.
func Doors(next http.Handler) func(directory string, actor access.Actor) (io.Closer, error) {
	return func(directory string, actor access.Actor) (io.Closer, error) { return OpenDoor(directory, actor, next) }
}

// OpenDoor opens one, until it is closed.
func OpenDoor(directory string, actor access.Actor, next http.Handler) (*Door, error) {
	path := filepath.Join(directory, doorSocket)
	if len(path) > maxSocket {
		return nil, instance.Errorf(instance.CodeInvalid, "a script cannot reach VirtualFleet: the path of its state directory is too long, by %d characters", len(path)-maxSocket)
	}
	if err := os.RemoveAll(path); err != nil { // of the server before a restart
		return nil, err
	}
	var lc net.ListenConfig
	socket, err := lc.Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, err
	}
	// Any account of the container may use it: the image chooses which one it is.
	if err := os.Chmod(path, 0o666); err != nil { //nolint:gosec // see above
		_ = socket.Close()
		return nil, err
	}
	d := &Door{server: &http.Server{ReadHeaderTimeout: doorTimeout, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(access.WithOrigin(access.With(r.Context(), actor), access.Origin{Via: access.Socket}))
		r.Header.Del("Cookie")
		r.Header.Del("Authorization")
		next.ServeHTTP(w, r)
	})}}
	go func() { _ = d.server.Serve(socket) }() // it ends when it is closed
	return d, nil
}

// Close ends what goes through the door as well.
func (d *Door) Close() error { return d.server.Close() }

func toTiming(t *store.Timing) *apiv1.RoutineSchedule {
	if t == nil {
		return nil
	}
	return &apiv1.RoutineSchedule{Time: toClock(t.Minute), Every: t.Every, Days: mapSlice(t.Days, toWeekday)}
}

func toClock(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

func toExecution(e store.Execution) apiv1.Execution {
	out := apiv1.Execution{
		Number: e.Number, Cause: apiv1.ExecutionCause(e.Cause), Status: apiv1.ExecutionStatus(e.Status), Error: e.Error,
		CreatedAt: e.CreatedAt, StartedAt: optionalTime(e.StartedAt), FinishedAt: optionalTime(e.FinishedAt),
	}
	if e.Cause == store.OnEvent {
		out.Event = apiv1.RoutineEvent(e.Reason)
		out.About = cmp.Or(e.Details["VF_APP"], e.Details["VF_INSTANCE"], e.Details["VF_ENTRYPOINT"])
	} else {
		out.By = e.Reason
	}
	return out
}

// toRoutine hides the script from whoever may not write one: it may tell a lot.
func toRoutine(ctx context.Context, r core.Routine) apiv1.Routine {
	c := r.Config
	out := apiv1.Routine{
		Name: r.Name, Description: r.Description, Inputs: mapSlice(r.Inputs, toScriptInput), Instance: r.Instance, Gone: r.Gone, Image: c.Image,
		Role: apiv1.RoutineRole(c.Role), Schedule: toTiming(c.At), About: list(c.About), Timeout: c.Timeout, Paused: c.Paused, NextRunAt: optionalTime(r.NextAt),
		Events: mapSlice(c.Events, func(e store.RoutineEvent) apiv1.RoutineEvent { return apiv1.RoutineEvent(e) }),
		Alerts: mapSlice(c.Alerts, func(kind string) apiv1.AlertKind { return apiv1.AlertKind(kind) }),
	}
	if actor, _ := access.Of(ctx); actor.Role.Allows(access.Admin) {
		out.Text, out.Values = r.Work.Body, r.Work.Values
		if actor.Kind == access.Agent {
			out.Text, out.Values = hidden, maskValues(out.Values)
		}
	}
	if r.Last != nil {
		last := toExecution(*r.Last)
		out.Last = &last
	}
	return out
}

func fromRoutine(name string, body apiv1.RoutineChange) (core.RoutineRequest, error) {
	out := core.RoutineRequest{
		Name: name, Description: body.Description, Body: body.Text, Values: body.Values, Instance: body.Instance,
		Config: store.RoutineConfig{Image: body.Image, Role: access.Role(body.Role), About: body.About, Timeout: body.Timeout, Paused: body.Paused},
	}
	for _, e := range body.Events {
		out.Config.Events = append(out.Config.Events, store.RoutineEvent(e))
	}
	for _, kind := range body.Alerts {
		out.Config.Alerts = append(out.Config.Alerts, string(kind))
	}
	if body.Schedule == nil {
		return out, nil
	}
	at := store.Timing{Every: body.Schedule.Every}
	var err error
	if at.Minute, err = fromClock(body.Schedule.Time); err == nil {
		at.Days, err = fromWeekdays(body.Schedule.Days)
	}
	out.Config.At = &at
	return out, err
}

func (h *handler) ListRoutines(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.Routines(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	one := func(item core.Routine) apiv1.Routine { return toRoutine(r.Context(), item) }
	writeJSON(w, http.StatusOK, apiv1.RoutineList{Items: mapSlice(items, one)})
}

func (h *handler) GetRoutine(w http.ResponseWriter, r *http.Request, name string) {
	found, err := h.service.Routine(r.Context(), name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toRoutine(r.Context(), found))
}

func (h *handler) SetRoutine(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.RoutineChange
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	seen := body
	seen.Text, seen.Values = "", nil // the values may be secrets
	note(w).changed(seen)
	req, err := fromRoutine(name, body)
	if err != nil {
		h.fail(w, err)
		return
	}
	kept, err := h.service.PutRoutine(r.Context(), req)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toRoutine(r.Context(), kept))
}

func (h *handler) DeleteRoutine(w http.ResponseWriter, r *http.Request, name string, p apiv1.DeleteRoutineParams) {
	if p.DryRun {
		plan, err := h.service.PlanDeleteRoutine(r.Context(), name)
		h.answerPlan(w, plan, err)
		return
	}
	h.answerGone(w, h.service.DeleteRoutine(r.Context(), name))
}

func (h *handler) RunRoutine(w http.ResponseWriter, r *http.Request, name string) {
	e, err := h.service.RunRoutine(r.Context(), name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, toExecution(e))
}

func (h *handler) ListExecutions(w http.ResponseWriter, r *http.Request, name string) {
	items, err := h.service.Executions(r.Context(), name)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, apiv1.ExecutionList{Items: mapSlice(items, toExecution)})
}

func (h *handler) CancelExecution(w http.ResponseWriter, r *http.Request, name string, number int) {
	if err := h.service.CancelExecution(r.Context(), name, number); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *handler) GetExecutionLog(w http.ResponseWriter, r *http.Request, name string, number int, p apiv1.GetExecutionLogParams) {
	h.sendLog(w, r, name, number, p.Follow, h.service.ExecutionLog)
}
