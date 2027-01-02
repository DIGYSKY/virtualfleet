package cli

import (
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/agent/agenttest"
	"github.com/DIGYSKY/virtualfleet/internal/source/sourcetest"
)

func TestDatabaseUsersFromTheCommandLine(t *testing.T) {
	h, f, r := newHost(t), sourcetest.New(t), agenttest.NewRoll("app")
	h.ok("add project shop")
	h.ok("add app data template=postgresql project=shop")
	h.ctrs.OnStream(r.Stream)
	has := func(line string, wanted ...string) string {
		t.Helper()
		out := h.ok(line)
		for _, one := range wanted {
			if !strings.Contains(out, one) {
				t.Errorf("%s: no %q in %s", line, one, out)
			}
		}
		return out
	}
	has("database add-role data team profile=read", "role team added to data")
	out := has("database add-user data lea profile=write roles=team", "user lea added to data", "vfctl reveal shop/data.lea")
	password := strings.TrimSpace(h.ok("reveal shop/data.lea"))
	if len(password) < 20 || strings.Contains(out, password) {
		t.Errorf("password = %q, add = %s", password, out)
	}
	has("database data", "app", "main", "owner", "lea", "write", "team")
	has("database data -o json", `"kind": "role"`, `"secret": "data.lea"`)
	f.Repository("front", map[string]string{"Dockerfile": "FROM scratch"})
	h.ok("add app front project=shop repo=" + f.URL + "/front on=manual link=lea@data:MAIN_")
	has("status app front", "lea@data: MAIN_DATABASE_URL")
	has("database new-password data lea", "has a new password", "still with the former one: front", "vfctl relaunch shop/data.lea")
	has("database set-user data lea profile=none roles=none", "changed")
	if out := h.ok("database data -o json"); strings.Contains(out, `"write"`) || strings.Contains(out, `"team"
`) {
		t.Errorf("users = %s", out)
	}
	has("database set-role data team profile=owner", "role team of data changed")
	has("database disable-user data lea", "user lea of data disabled")
	has("database data", "user, disabled")
	has("database enable-user data lea", "user lea of data enabled")
	for line, want := range map[string]string{
		"database add-user data lea":              "already has",
		"database add-user data tom profile=god":  "use read, write, owner or none",
		"database add-role data other":            "profile= is required",
		"database set-role data team roles=x":     "unknown parameter",
		"database delete-user data lea --yes":     "the user of front",
		"database delete-user data app --yes":     "stays as it is",
		"database delete-role data ghost --yes":   "no role named",
		"database front":                          "not a PostgreSQL or a MariaDB",
		"database delete-user data lea":           "--yes",
		"set app front link=nobody@data":          "does not know the password",
		"database set-user data lea roles=nobody": "no role named",
	} {
		if code, _, stderr := h.run("", line); code == ExitOK || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d %s", line, code, stderr)
		}
	}
	h.ok("set app front link=data")
	r.Set("lea", "owns", 3)
	if code, _, stderr := h.run("y\n", "database delete-user data lea"); code == ExitOK || !strings.Contains(stderr, "say who gets them") {
		t.Errorf("exit %d %s", code, stderr)
	}
	has("database delete-user data lea --give-to=app --yes", "user lea of data deleted")
	has("database delete-role data team --yes", "role team of data deleted")
}
