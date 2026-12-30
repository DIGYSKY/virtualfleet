package core

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/sharing"
)

// project is the site that gets the reports.
type project struct {
	*httptest.Server
	got    []string
	status int
}

// newSettled waits for the server that runs on the same store to write its own first note,
// which could otherwise replace what a test has just agreed to.
func newSettled(t *testing.T, version string) *Service {
	t.Helper()
	n := newIdle(t, version)
	settle(t, n)
	return n
}

func settle(t *testing.T, n *Service) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		var state sharingState
		if err := n.store.Setting(t.Context(), sharingKey, &state); err != nil {
			t.Fatal(err)
		}
		if !state.Since.IsZero() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the server did not note when it began")
		}
	}
}

func newProject(t *testing.T, n *Service) *project {
	p := &project{status: http.StatusOK}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if p.status == http.StatusOK {
			p.got = append(p.got, r.URL.Path+" "+string(body))
		}
		w.WriteHeader(p.status)
		_, _ = fmt.Fprint(w, `{"installations":128}`)
	}))
	t.Cleanup(p.Close)
	n.ReportSite = p.URL
	return p
}

func TestWeekOf(t *testing.T) {
	monday := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{monday, monday.Add(week - time.Second), time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)} {
		if got := weekOf(at); !got.Equal(monday) {
			t.Errorf("weekOf(%s) = %s", at, got)
		}
	}
	if got := weekOf(monday.Add(week)); !got.Equal(monday.Add(week)) {
		t.Errorf("the next one: %s", got)
	}
}

func TestStatsLeaveOnlyOnceAgreed(t *testing.T) {
	n := newSettled(t, "v1.2.0")
	p := newProject(t, n)
	ctx, now := t.Context(), time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	send := func(at time.Time, want int) {
		t.Helper()
		if err := n.sharer.sendStats(ctx, at); err != nil {
			t.Fatal(err)
		}
		if len(p.got) != want {
			t.Fatalf("%d reports at %s, want %d: %q", len(p.got), at, want, p.got)
		}
	}
	decide := func(yes bool) Sharing {
		t.Helper()
		s, err := n.ChangeSharing(ctx, SharingChange{Stats: &yes})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	send(now, 0)
	send(now.Add(30*24*time.Hour), 0)
	if s := decide(false); s.Stats != Declined {
		t.Errorf("a refusal: %+v", s)
	}
	send(now, 0)
	decide(true)
	send(now, 1)
	if !strings.HasPrefix(p.got[0], "/api/statistiques ") || !strings.Contains(p.got[0], `"version":"1.2.0"`) || !strings.Contains(p.got[0], `"first":true`) {
		t.Errorf("the report: %s", p.got[0])
	}
	send(now.Add(time.Hour), 1) // once a week
	decide(false)
	decide(true)
	send(now.Add(2*time.Hour), 1) // whatever is said meanwhile
	if s, err := n.Sharing(ctx); err != nil || s.Installations != 128 || !s.SentAt.Equal(now) || s.Report.First {
		t.Errorf("after a report: %+v %v", s, err)
	}

	next := weekOf(now).Add(week)
	if _, err := n.sharer.change(ctx, func(s *sharingState) { s.Moment = 50 * time.Hour }); err != nil {
		t.Fatal(err)
	}
	send(next.Add(49*time.Hour), 1)
	p.status = http.StatusBadGateway
	send(next.Add(50*time.Hour), 1)
	if s, _ := n.Sharing(ctx); !strings.Contains(s.Error, "502") {
		t.Errorf("after a failure: %+v", s)
	}
	p.status = http.StatusOK
	send(next.Add(51*time.Hour), 1) // not at once
	send(next.Add(56*time.Hour), 2)
	if strings.Contains(p.got[1], `"first":true`) {
		t.Errorf("counted as new twice: %s", p.got[1])
	}
	decide(false)
	send(next.Add(5*week), 2)
}

// Whoever agreed to a shorter list is asked again, and nothing leaves until then.
func TestALongerListIsAskedAgain(t *testing.T) {
	state := sharingState{Stats: Agreed, StatsFormat: sharing.StatsFormat - 1, Errors: true, ErrorsFormat: sharing.ProblemFormat - 1}
	if state.choice() != Undecided || state.due(time.Now()) || state.sendsErrors() {
		t.Errorf("%+v is still an agreement", state)
	}
	state.Stats = Declined
	if state.choice() != Declined {
		t.Error("a refusal is asked again")
	}
}

func TestAskAfterAWeek(t *testing.T) {
	n := newSettled(t, "v1.2.0")
	newProject(t, n)
	since := func(age time.Duration) Sharing {
		t.Helper()
		if _, err := n.sharer.change(t.Context(), func(s *sharingState) { s.Since = time.Now().Add(-age) }); err != nil {
			t.Fatal(err)
		}
		s, err := n.Sharing(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if since(6*24*time.Hour).Ask || !since(8*24*time.Hour).Ask {
		t.Error("the question does not come after a week")
	}
	if _, err := n.ChangeSharing(t.Context(), SharingChange{Stats: new(false)}); err != nil {
		t.Fatal(err)
	}
	if since(100 * 24 * time.Hour).Ask {
		t.Error("asked again after a refusal")
	}
	byHand := newSettled(t, "34146ff")
	p := newProject(t, byHand)
	if s, err := byHand.ChangeSharing(t.Context(), SharingChange{Stats: new(true)}); err != nil || s.Published {
		t.Errorf("a version built by hand: %+v %v", s, err)
	}
	if err := byHand.sharer.turn(t.Context()); err != nil || len(p.got) != 0 {
		t.Errorf("a version built by hand sent %q %v", p.got, err)
	}
}

func TestProblems(t *testing.T) {
	n := newSettled(t, "v1.2.0")
	p := newProject(t, n)
	turn := func(want int) {
		t.Helper()
		if err := n.sharer.sendProblems(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(p.got) != want {
			t.Fatalf("%d problems, want %d: %q", len(p.got), want, p.got)
		}
	}
	n.NoteProblem("internal", "startInstance")
	turn(0)
	if _, err := n.ChangeSharing(t.Context(), SharingChange{Errors: new(true)}); err != nil {
		t.Fatal(err)
	}
	turn(0) // what came before the agreement is forgotten
	n.NoteProblem("internal", "startInstance")
	n.NoteProblem("internal", "startInstance")
	n.NoteProblem("nil-pointer", "internal/core/groups.go:120", "cmd/vfctl/main.go:14")
	turn(2)
	var sent sharing.Problem
	if err := json.Unmarshal([]byte(strings.TrimPrefix(p.got[1], "/api/erreurs ")), &sent); err != nil || sent.Kind != "nil-pointer" || len(sent.Where) != 2 || sent.Version != "1.2.0" {
		t.Errorf("sent %q: %v", p.got[1], err)
	}
	n.NoteProblem("internal", "startInstance")
	turn(2) // once for each version

	// Without the Internet, it waits.
	site := n.ReportSite
	n.ReportSite = "http://127.0.0.1:1"
	n.NoteProblem("internal", "stopInstance")
	turn(2)
	n.ReportSite = site
	turn(3)

	// A site that refuses one is not asked again.
	p.status = http.StatusBadRequest
	n.NoteProblem("internal", "getNode")
	turn(3)
	p.status = http.StatusOK
	n.NoteProblem("internal", "getNode")
	turn(3)
	for i := range 2 * mostProblems {
		n.NoteProblem("internal", fmt.Sprint("x", i))
		turn(min(3+i+1, mostProblems-1)) // the one that was refused counts
	}
}

func TestCrashIsKept(t *testing.T) {
	dir := t.TempDir()
	f, crashed, err := KeepCrash(dir)
	if err != nil || crashed {
		t.Fatalf("the first start: %v %v", crashed, err)
	}
	_, _ = f.WriteString("panic: runtime error: index out of range [3] with length 3\n\ngoroutine 1 [running]:\ngithub.com/DIGYSKY/virtualfleet/internal/core.x()\n\tgithub.com/DIGYSKY/virtualfleet/internal/core/load.go:9 +0x1d\n")
	_ = f.Close()
	f, crashed, err = KeepCrash(dir)
	if err != nil || !crashed {
		t.Fatalf("after a crash: %v %v", crashed, err)
	}
	_ = f.Close()
	if info, err := os.Stat(filepath.Join(dir, crashFile)); err != nil || info.Size() != 0 {
		t.Errorf("the new file: %v %v", info, err)
	}

	n := newSettled(t, "v1.2.0")
	p := newProject(t, n)
	n.StateDir, n.Crashed = dir, true
	if _, err := n.ChangeSharing(t.Context(), SharingChange{Errors: new(true)}); err != nil {
		t.Fatal(err)
	}
	n.sharer.takeCrash()
	if err := n.sharer.sendProblems(t.Context()); err != nil || len(p.got) != 1 || !strings.Contains(p.got[0], `"kind":"out-of-range","where":["internal/core/load.go:9"]`) {
		t.Errorf("sent %q %v", p.got, err)
	}
	if d, err := n.DraftReport(t.Context()); err != nil || !strings.Contains(d.Details, "Last crash, on ") || !strings.Contains(d.Details, "load.go:9") {
		t.Errorf("draft: %+v %v", d, err)
	}
}

func TestReport(t *testing.T) {
	n := newSettled(t, "34146ff")
	p := newProject(t, n)
	n.Journal = &sharing.Journal{}
	host, _ := os.Hostname()
	_, _ = n.Journal.Write([]byte("cannot reach nas.example.org from " + host))
	d, err := n.DraftReport(t.Context())
	if err != nil || !strings.HasSuffix(d.Details, "cannot reach <domain> from <name-1>") {
		t.Errorf("draft: %q %v", d.Details, err)
	}
	if len(p.got) != 0 {
		t.Errorf("a draft left: %q", p.got)
	}
	good := sharing.Report{Message: "The restore never ends.", Details: "x", Email: "dora@example.org", Language: "fr"}
	for _, change := range []func(*sharing.Report){
		func(r *sharing.Report) { r.Message = " short " },
		func(r *sharing.Report) { r.Details = strings.Repeat("x", maxDetails+1) },
		func(r *sharing.Report) { r.Email = "dora" },
	} {
		bad := good
		change(&bad)
		if err := n.SendReport(t.Context(), bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	// A person may report a problem of any version, whatever was agreed.
	if err := n.SendReport(t.Context(), good); err != nil || len(p.got) != 1 || !strings.Contains(p.got[0], `"language":"fr"`) {
		t.Errorf("sent %q %v", p.got, err)
	}
	p.status = http.StatusTooManyRequests
	if err := n.SendReport(t.Context(), good); err == nil {
		t.Error("a refusal was not told")
	}
}

func TestStatsFeatures(t *testing.T) {
	n := newSettled(t, "v1.2.0")
	groups, err := n.store.Groups(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups { // those of every test
		if g.Name != instance.DefaultGroup {
			if err := n.DeleteGroup(t.Context(), g.Name); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := n.CreateProject(t.Context(), ProjectRequest{Name: "site"}); err != nil {
		t.Fatal(err)
	}
	s, err := n.stats(t.Context(), sharingState{})
	if err != nil || s.VMs != "0" || s.Apps != "0" || s.Features == nil || len(s.Features) != 0 {
		t.Errorf("an empty node: %+v %v", s, err)
	}
	if _, err := n.CreateGroup(t.Context(), GroupRequest{Name: "maison"}); err != nil {
		t.Fatal(err)
	}
	s, err = n.stats(t.Context(), sharingState{Counted: true})
	if err != nil || !slices.Equal(s.Features, []string{"groups"}) || s.First {
		t.Errorf("with a group: %+v %v", s, err)
	}
	if data, _ := json.Marshal(s); strings.Contains(string(data), "maison") {
		t.Errorf("a name leaves: %s", data)
	}
}
