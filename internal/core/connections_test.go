package core

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/notify"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// connected makes the database of an app answer these connections, then counts them.
func (n *node) connected(name, answer string, err error) {
	n.t.Helper()
	n.ctrs.Say(name+"-postgres", func() (string, error) { return answer, err })
	if err := n.census.round(n.t.Context()); err != nil {
		n.t.Fatal(err)
	}
}

func TestConnectionsOfADatabase(t *testing.T) {
	n := newNode(t)
	n.project("shop")
	n.install("base", "postgresql", InstallRequest{})
	n.quiet()
	step := func(answer string, err error) {
		t.Helper()
		n.connected("base", answer, err)
		n.look()
	}
	step("max 100\n172.18.0.3 79\n", nil)
	n.none("under the threshold")
	step("max 100\n172.18.0.3 70\n172.18.0.4 10\n", nil)
	a := n.one(ConnectionsAlert)
	if a.App != "base" || a.Used != 80 || a.Limit != 100 || a.Percent != 80 || a.Threshold != 80 || a.Pooled || a.Critical {
		t.Errorf("alert = %+v", a)
	}
	for lang, words := range map[notify.Language]string{notify.French: "La base base a 80 connexions sur 100", notify.English: "The database base has 80 of its 100 connections"} {
		if title, text := a.tell(lang); title != words || !strings.Contains(text, "PgBouncer") {
			t.Errorf("it says %q, %q", title, text)
		}
	}

	// It goes up and down without ending, and nothing says that it is over when the
	// database does not answer.
	n.mark(a, true)
	step("max 100\n172.18.0.3 71\n", nil)
	step("", errors.New("psql: timeout"))
	if a := n.one(ConnectionsAlert); a.Used != 71 || a.SeenAt.IsZero() {
		t.Errorf("alert = %+v", a)
	}
	// Someone who has seen it hears of it again when there is almost no room left.
	step("", errors.New("psql: error: FATAL:  sorry, too many clients already"))
	if a := n.one(ConnectionsAlert); a.Used != 100 || a.Limit != 100 || !a.Critical || !a.SeenAt.IsZero() {
		t.Errorf("alert = %+v", a)
	}
	step("max 100\n172.18.0.3 69\n", nil)
	n.none("well under the threshold")

	threshold := 50
	if _, err := n.ChangeSettings(t.Context(), SettingsChange{ConnectionsPercent: &threshold}); err != nil {
		t.Fatal(err)
	}
	n.look()
	n.one(ConnectionsAlert)
	n.ctrs.Alter("base-postgres", func(o *instance.Observed) { o.State = instance.Stopped })
	n.connected("base", "", nil)
	n.look()
	for _, a := range n.alerts() {
		if a.Kind == ConnectionsAlert {
			t.Errorf("a database that is stopped has an alert: %+v", a)
		}
	}
}

func TestReplicasOfADatabaseUser(t *testing.T) {
	n, f := newNode(t), sourcetest.New(t)
	n.project("shop")
	n.install("base", "postgresql", InstallRequest{})
	n.ctrs.SetAddress("172.18.0.9")
	n.add(f, "site", map[string]string{"Dockerfile": "FROM scratch"}, AppRequest{Links: &[]AppLinkRequest{{App: "base"}}})
	n.settled("site", 1)
	n.connected("base", "max 100\n 1\n172.18.0.9 20\n172.18.0.4 5\n", nil)

	plan := func(req ScaleRequest) string {
		t.Helper()
		req.Name = "site"
		p, err := n.PlanScale(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(p.Warnings, "\n")
	}
	if said := plan(ScaleRequest{Replicas: new(2)}); said != "" { // 66 of 100
		t.Errorf("warnings = %s", said)
	}
	want := "with 4 instances, the database base would have about 86 connections, and it accepts 100: its PgBouncer"
	auto := &store.Scaling{Min: 1, Max: 4, Thresholds: []store.Threshold{{Measure: store.CPU, Value: 70}}}
	for _, req := range []ScaleRequest{{Replicas: new(3)}, {Auto: auto}} {
		if said := plan(req); !strings.HasPrefix(said, want) {
			t.Errorf("warnings = %q, want %q", said, want)
		}
	}
	s, err := n.Scaling(t.Context(), "site")
	if err != nil || len(s.Databases) != 1 || s.Databases[0].App != "base" || s.Databases[0].Own != 20 || s.Databases[0].Used != 26 {
		t.Errorf("scaling = %+v %v", s, err)
	}
	// Through a PgBouncer, nothing comes from the app itself.
	n.connected("base", "max 100\n172.18.0.4 60\n", nil)
	if said := plan(ScaleRequest{Replicas: new(9)}); said != "" {
		t.Errorf("warnings = %s", said)
	}
	if got := fmt.Sprint(DatabaseUse{Database: Database{Used: 31}, Own: 21}.With(2, 3)); got != "43" {
		t.Errorf("with one more: %s", got)
	}
}
