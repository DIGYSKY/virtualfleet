package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestSharing(t *testing.T) {
	f := &fakeService{}
	h := newAPI(t, f)
	if rec := do(t, h, "GET", "/sharing", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"statistics":"undecided"`) {
		t.Errorf("get: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "PATCH", "/sharing", `{"statistics":true}`); rec.Code != 200 || f.shared.Stats == nil || !*f.shared.Stats || f.shared.Errors != nil {
		t.Errorf("change: %d %+v", rec.Code, f.shared)
	}
	if rec := do(t, h, "GET", "/report", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "a line of the log") {
		t.Errorf("draft: %d %s", rec.Code, rec.Body)
	}
	if rec := do(t, h, "POST", "/report", `{"message":"it never ends","email":"dora@example.org"}`); rec.Code != 204 || f.report.Email != "dora@example.org" {
		t.Errorf("report: %d %+v", rec.Code, f.report)
	}
	// What a person wrote stays between them and the project.
	if rec := do(t, h, "GET", "/audit", ""); !strings.Contains(rec.Body.String(), "sendReport") || strings.Contains(rec.Body.String(), "dora@") {
		t.Errorf("audit: %s", rec.Body)
	}
}

func TestProblemsAreNoted(t *testing.T) {
	f := &fakeService{err: errors.New("cannot open /srv/dora")}
	h := newAPI(t, f)
	do(t, h, "POST", "/instances/dora/start", "")
	if !slices.Equal(f.problems, []string{"internal startInstance"}) {
		t.Errorf("an internal error: %q", f.problems)
	}
	f.problems = nil
	func() {
		defer func() { _ = recover() }()
		(&handler{service: f, log: slog.New(slog.DiscardHandler)}).guard(rule{operation: "x", public: true}, func(http.ResponseWriter, *http.Request) {
			var none *fakeService
			_ = none.limit
		}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	}()
	if len(f.problems) != 1 || !strings.HasPrefix(f.problems[0], "nil-pointer internal/api/") {
		t.Errorf("a crash: %q", f.problems)
	}
}
