package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/DIGYSKY/virtualfleet/internal/access"
	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func (f *fakeService) DatabaseUsers(_ context.Context, app string) (core.DatabaseUsers, error) {
	_, err := f.keep("users", app)
	return core.DatabaseUsers{App: app, Project: "shop", Engine: agent.PostgreSQL, Database: "app", Users: []core.DatabaseUser{
		{DatabaseUser: agent.DatabaseUser{Name: "app", Main: true, Profile: agent.OwnerProfile}},
		{DatabaseUser: agent.DatabaseUser{Name: "lea", Owns: 2, Verifier: "SCRAM", Rights: []agent.DatabaseRight{{Kind: agent.TableRight, On: "public.pets", Privileges: []string{"SELECT"}}}}, Secret: "data.lea"},
	}, Roles: []core.DatabaseUser{{DatabaseUser: agent.DatabaseUser{Name: "team", Role: true, Profile: agent.ReadProfile}}}}, err
}

func (f *fakeService) keepUser(what string, req core.DatabaseUserRequest) (core.DatabaseUser, error) {
	args := []any{req.App, req.Name}
	if req.Role {
		args = append(args, "role")
	}
	if req.Profile != nil {
		args = append(args, "profile="+string(*req.Profile))
	}
	if req.Roles != nil {
		args = append(args, "roles="+strings.Join(*req.Roles, ","))
	}
	if req.Disabled != nil {
		args = append(args, *req.Disabled)
	}
	_, err := f.keep(what, args...)
	return core.DatabaseUser{DatabaseUser: agent.DatabaseUser{Name: req.Name, Role: req.Role}}, err
}

func (f *fakeService) AddDatabaseUser(_ context.Context, req core.DatabaseUserRequest) (core.DatabaseUser, error) {
	return f.keepUser("add", req)
}

func (f *fakeService) ChangeDatabaseUser(_ context.Context, req core.DatabaseUserRequest) (core.DatabaseUser, error) {
	return f.keepUser("change", req)
}

func (f *fakeService) RenewDatabasePassword(_ context.Context, app, name string) (core.DatabaseUser, error) {
	_, err := f.keep("renew", app, name)
	return core.DatabaseUser{DatabaseUser: agent.DatabaseUser{Name: name}}, err
}

func (f *fakeService) DeleteDatabaseUser(_ context.Context, app, name string, role bool, giveTo string) error {
	_, err := f.keep("delete", app, name, role, giveTo)
	return err
}

func TestDatabaseUsers(t *testing.T) {
	for _, c := range []struct {
		method, target, body string
		code                 int
		asked, answer        string
	}{
		{"GET", "/apps/data/database/users", "", http.StatusOK, "users data", `"kind":"main"`},
		{"GET", "/apps/data/database/users", "", http.StatusOK, "users data", `"rights":[{"kind":"table","on":"public.pets","privileges":["SELECT"]}]`},
		{"POST", "/apps/data/database/users", `{"name":"lea","profile":"read","roles":["team"]}`, http.StatusCreated, "add data lea profile=read roles=team", `"profile":"none"`},
		{"POST", "/apps/data/database/users", `{"name":"lea"}`, http.StatusCreated, "add data lea profile=", ""},
		{"PATCH", "/apps/data/database/users/lea", `{"disabled":true}`, http.StatusOK, "change data lea true", ""},
		{"PATCH", "/apps/data/database/users/lea", `{"profile":"none","roles":[]}`, http.StatusOK, "change data lea profile= roles=", ""},
		{"PATCH", "/apps/data/database/users/lea@localhost", `{"profile":"owner"}`, http.StatusOK, "change data lea@localhost profile=owner", ""},
		{"POST", "/apps/data/database/users/lea/password", "", http.StatusOK, "renew data lea", ""},
		{"DELETE", "/apps/data/database/users/lea?give_to=app", "", http.StatusNoContent, "delete data lea false app", ""},
		{"POST", "/apps/data/database/roles", `{"name":"team","profile":"write"}`, http.StatusCreated, "add data team role profile=write", `"kind":"role"`},
		{"PATCH", "/apps/data/database/roles/team", `{"profile":"read"}`, http.StatusOK, "change data team role profile=read", ""},
		{"DELETE", "/apps/data/database/roles/team", "", http.StatusNoContent, "delete data team true", ""},
	} {
		f := &fakeService{}
		rec := do(t, newAPI(t, f), c.method, c.target, c.body)
		answer := rec.Body.String()
		if rec.Code != c.code || f.request != c.asked || !strings.Contains(answer, c.answer) || strings.Contains(answer, "SCRAM") {
			t.Errorf("%s %s = %d, asked %q, %s", c.method, c.target, rec.Code, f.request, answer)
		}
	}
	for pattern, r := range rules {
		if strings.Contains(pattern, "/database/") && (r.needs != access.Admin || r.logged != !strings.HasPrefix(pattern, "GET")) {
			t.Errorf("%s: %+v", pattern, r)
		}
	}
}
