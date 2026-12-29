//go:build integration

package integration

import (
	"context"
	"os/exec"
	"testing"
	"time"

	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

// A real PostgreSQL that is full opens an alert, even when it refuses the connection that
// would count the others. It ends once there is room again.
func TestConnectionsOfAPostgreSQL(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	c, project := catalogServer(t)
	name := unique("base")
	install(ctx, t, c, project, apiv1.Installation{Name: name, Template: "postgresql"})
	alert := func() *apiv1.Alert {
		t.Helper()
		resp, err := c.ListAlertsWithResponse(ctx)
		if err != nil || resp.JSON200 == nil {
			t.Fatalf("alerts: %v %s", err, resp.Body)
		}
		for _, a := range resp.JSON200.Items {
			if a.Kind == apiv1.AlertConnections && a.App == name {
				return &a
			}
		}
		return nil
	}
	within := func(what string, check func() bool) { // they are counted every minute
		t.Helper()
		for deadline := time.Now().Add(100 * time.Second); !check(); time.Sleep(time.Second) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: alert = %+v", what, alert())
			}
		}
	}

	// Those of an app are its own, by its address.
	f, site := sourcetest.New(t), unique("site")
	f.Repository("site", map[string]string{"Dockerfile": "FROM postgres:18.7-trixie\nCMD [\"sh\", \"-c\", \"for i in 1 2 3 4 5; do sleep 3600 | psql -q $DATABASE_URL & done; wait\"]\n"})
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", site).Run() })
	made, err := c.CreateAppWithResponse(ctx, project, apiv1.AppCreate{
		Name: site, Repository: f.URL + "/site", Trigger: new(apiv1.OnDemand), Links: &[]apiv1.AppLinkCreate{{App: name}},
	})
	if err != nil || made.JSON201 == nil {
		t.Fatalf("app: %v %s", err, made.Body)
	}
	awaitRelease(ctx, t, c, site, 1)
	within("nothing comes from the app", func() bool {
		resp, err := c.GetScalingWithResponse(ctx, site)
		return err == nil && resp.JSON200 != nil && len(resp.JSON200.Databases) == 1 && resp.JSON200.Databases[0].Own == 5
	})
	del, err := c.DeleteAppWithResponse(ctx, site, &apiv1.DeleteAppParams{})
	if err != nil || del.JSON202 == nil {
		t.Fatalf("delete: %v %s", err, del.Body)
	}
	await(t, c, del.JSON202, nil)

	hold := `for i in $(seq 110); do sleep 400 | psql -qU app -d app >/dev/null 2>&1 & done; wait`
	dockerCLI(t, "exec", "-d", name+"-postgres", "sh", "-c", hold)
	within("no alert", func() bool { return alert() != nil })
	if a := alert(); a.Used < 90 || a.Limit != 100 || !a.Critical || a.Pooled {
		t.Errorf("alert = %+v", a)
	}
	if err := exec.CommandContext(ctx, "docker", "exec", name+"-postgres", "psql", "-qU", "app", "-d", "app", "-c", "select 1").Run(); err == nil {
		t.Error("the database is not full")
	}
	dockerCLI(t, "exec", name+"-postgres", "sh", "-c", "kill $(grep -lx sleep /proc/[0-9]*/comm | cut -d/ -f3)")
	within("the alert stays", func() bool { return alert() == nil })
	removeApp(ctx, t, c, name)
}
