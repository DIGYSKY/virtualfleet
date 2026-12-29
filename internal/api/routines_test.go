package api

import (
	"context"
	"encoding/json"
	"io"
	"iter"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/core"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/recipe"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

func aRoutine() core.Routine {
	return core.Routine{
		Routine: store.Routine{
			Name: "tidy", Work: store.Work{Body: "echo private", Values: map[string]string{"DAYS": "5"}, Secrets: map[string]string{"TOKEN": "hunter2"}},
			Config: store.RoutineConfig{
				At: &store.Timing{Minute: 125, Days: []time.Weekday{time.Sunday}}, Image: "alpine", Role: access.Operator, Timeout: 60,
				Events: []store.RoutineEvent{store.AlertOpened}, Alerts: []string{"stopped"},
			},
		},
		Inputs: []recipe.Input{{Name: "DAYS"}, {Name: "TOKEN", Secret: true}},
		Last: &store.Execution{
			Number: 3, Cause: store.OnEvent, Reason: "alert_opened", Details: map[string]string{"VF_INSTANCE": "web"}, Status: store.RunFailed, Error: "code 3", CreatedAt: someTime,
		},
	}
}

func (f *fakeService) Routines(context.Context) ([]core.Routine, error) {
	return []core.Routine{aRoutine()}, f.err
}

func (f *fakeService) Routine(context.Context, string) (core.Routine, error) {
	return aRoutine(), f.err
}

func (f *fakeService) PutRoutine(_ context.Context, req core.RoutineRequest) (core.Routine, error) {
	f.routine = &req
	return aRoutine(), f.err
}

func (f *fakeService) PlanDeleteRoutine(context.Context, string) (core.Plan, error) {
	return core.Plan{Actions: []string{"delete the routine"}}, f.err
}

func (f *fakeService) DeleteRoutine(context.Context, string) error { return f.err }

func (f *fakeService) RunRoutine(context.Context, string) (store.Execution, error) {
	return store.Execution{Number: 4, Cause: store.OnDemand, Reason: "ada", Status: store.RunWaiting, CreatedAt: someTime}, f.err
}

func (f *fakeService) Executions(context.Context, string) ([]store.Execution, error) {
	return []store.Execution{*aRoutine().Last}, f.err
}

func (f *fakeService) CancelExecution(context.Context, string, int) error { return f.err }

func (f *fakeService) ExecutionLog(context.Context, string, int, time.Time, bool) (iter.Seq2[instance.LogLine, error], error) {
	return func(yield func(instance.LogLine, error) bool) { yield(instance.LogLine{Text: "done"}, nil) }, f.err
}

func TestRoutines(t *testing.T) {
	f := &fakeService{}
	h, keeper := newRemote(t, f)
	admin, viewer := as(t, h, keeper, "ada", access.Admin), as(t, h, keeper, "vic", access.Viewer)
	rec := call(t, h, "GET", "/routines/tidy", "", admin)
	for _, want := range []string{
		`"text":"echo private"`, `"DAYS":"5"`, `"schedule":{"days":["sunday"],"time":"02:05"}`, `"role":"operator"`, `"event":"alert_opened"`, `"about":"web"`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("no %s in %s", want, rec.Body)
		}
	}
	for _, path := range []string{"/routines", "/routines/tidy"} {
		if rec := call(t, h, "GET", path, "", admin); strings.Contains(rec.Body.String(), "hunter2") {
			t.Errorf("%s shows a secret: %s", path, rec.Body)
		}
		if rec := call(t, h, "GET", path, "", viewer); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "private") || strings.Contains(rec.Body.String(), `"5"`) {
			t.Errorf("%s as a viewer: %d %s", path, rec.Code, rec.Body)
		}
	}

	body := `{"text":"echo private","values":{"TOKEN":"hunter2"},"schedule":{"time":"03:00","every":30,"days":["monday"]},"events":["backup_failed"],"role":"viewer"}`
	if rec := call(t, h, "PUT", "/routines/tidy", body, admin); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	c := f.routine.Config
	if f.routine.Values["TOKEN"] != "hunter2" || c.At.Minute != 180 || c.At.Every != 30 || c.At.Days[0] != time.Monday || c.Events[0] != store.BackupFailure || c.Role != access.Viewer {
		t.Errorf("request = %+v", f.routine)
	}
	e := latest(t, keeper)
	kept, err := json.Marshal(e)
	if err != nil || e.Action != "setRoutine" || !strings.Contains(string(kept), "backup_failed") && !strings.Contains(string(kept), "03:00") ||
		strings.Contains(string(kept), "hunter2") || strings.Contains(string(kept), "private") {
		t.Errorf("audit = %s", kept)
	}
	if rec := call(t, h, "PUT", "/routines/tidy", `{"text":"echo","schedule":{"time":"25:00"}}`, admin); rec.Code != http.StatusBadRequest {
		t.Errorf("bad time: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "POST", "/routines/tidy/run", "", admin); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"by":"ada"`) {
		t.Errorf("run: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "POST", "/routines/tidy/executions/4/cancel", "", admin); rec.Code != http.StatusAccepted {
		t.Errorf("cancel: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "GET", "/routines/tidy/executions/3/log", "", viewer); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"done"`) {
		t.Errorf("log: %d %s", rec.Code, rec.Body)
	}
	if rec := call(t, h, "DELETE", "/routines/tidy?dry_run=true", "", admin); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "delete the routine") {
		t.Errorf("plan: %d %s", rec.Code, rec.Body)
	}
}

// What a script can do is a promise: the list only grows on purpose.
func TestWhatARoutineCanDo(t *testing.T) {
	keeper, sessions := newKeeper(t)
	h := New(&fakeService{}, keeper, sessions, slog.New(slog.DiscardHandler))
	known := map[string]bool{}
	for key, r := range rules {
		known[r.operation] = true
		if r.operation == "getAccess" {
			continue
		}
		if r.needs == access.Admin || r.public {
			if !r.closedToRoutines() && r.public {
				t.Errorf("%s is open to the routines", key)
			}
			if forRoutines[r.operation] {
				t.Errorf("%s is for an administrator", key)
			}
		}
		for _, word := range []string{"delete", "create", "remove", "Secret", "Password", "Console", "Routine", "Execution", "Token", "Account", "restoreBackup", "revert", "Preview"} {
			if strings.Contains(r.operation, word) && !r.closedToRoutines() && !strings.HasPrefix(key, "GET ") {
				t.Errorf("a routine can %s", r.operation)
			}
		}
	}
	for operation := range forRoutines {
		if !known[operation] {
			t.Errorf("no rule for %s", operation)
		}
	}

	as := func(role access.Role, method, path string) int {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.ServeHTTP(w, r.WithContext(access.With(r.Context(), access.Actor{Kind: access.Routine, Name: "tidy", Role: role})))
		})
		return call(t, handler, method, path, "", nil).Code
	}
	for _, c := range []struct {
		role         access.Role
		method, path string
		allowed      bool
	}{
		{access.Viewer, "GET", "/instances", true},
		{access.Viewer, "GET", "/access", true},
		{access.Viewer, "POST", "/instances/web/stop", false},
		{access.Viewer, "GET", "/secrets", false},
		{access.Operator, "POST", "/instances/web/stop", true},
		{access.Operator, "GET", "/instances/web/console", false},
		{access.Operator, "GET", "/apps/web/previews-password", false},
		{access.Operator, "POST", "/routines/tidy/run", false},
		{access.Operator, "DELETE", "/instances/web", false},
		{access.Operator, "DELETE", "/apps/web/previews/3", false},
		{access.Operator, "POST", "/session", false},
		{access.Operator, "PUT", "/session/password", false},
		{access.Admin, "GET", "/instances/web/console", false}, // no routine has this role
	} {
		code := as(c.role, c.method, c.path)
		if (code != http.StatusForbidden) != c.allowed {
			t.Errorf("%s %s as %s: %d", c.method, c.path, c.role, code)
		}
	}
	if e := latest(t, keeper); e.Actor.Kind != access.Routine || e.Actor.Name != "tidy" || e.Result != store.AuditRefused {
		t.Errorf("audit = %+v", e)
	}
}

func TestDoor(t *testing.T) {
	directory, err := os.MkdirTemp("", "door") // short enough for a socket on macOS
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	actor := access.Actor{Kind: access.Routine, Name: "tidy", Role: access.Viewer}
	seen := make(chan *http.Request, 1)
	open := func() *Door {
		d, err := OpenDoor(directory, actor, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen <- r }))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	first := open()
	path := directory + "/" + doorSocket
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o666 {
		t.Errorf("socket = %v %v", info, err)
	}
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", path)
	}}}
	ask := func() error {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://x/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer good")
		req.Header.Set("Cookie", "a=b")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		return resp.Body.Close()
	}
	if err := ask(); err != nil {
		t.Fatal(err)
	}
	r := <-seen
	if who, _ := access.Of(r.Context()); who != actor || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
		t.Errorf("actor = %+v, headers = %v", who, r.Header)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ask(); err == nil {
		t.Error("the door is still open")
	}
	// A restart of the server leaves the socket of the one before.
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	second := open()
	if err := ask(); err != nil {
		t.Error(err)
	}
	if err := second.Close(); err != nil {
		t.Error(err)
	}
}

func TestDoorAtTheEndOfALongPath(t *testing.T) {
	_, err := OpenDoor("/"+strings.Repeat("d", maxSocket), access.Actor{}, http.NotFoundHandler())
	if err == nil || !strings.Contains(err.Error(), "too long, by 19 characters") {
		t.Errorf("OpenDoor() = %v", err)
	}
}
