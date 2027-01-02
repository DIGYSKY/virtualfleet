package api

import (
	"cmp"
	"net/http"
	"strconv"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	apiv1 "github.com/DIGYSKY/virtualfleet/internal/api/v1"
	"github.com/DIGYSKY/virtualfleet/internal/core"
)

func toDatabaseUser(u core.DatabaseUser) apiv1.DatabaseUser {
	kind := apiv1.PlainDatabaseUser
	switch {
	case u.Main:
		kind = apiv1.MainDatabaseUser
	case u.System:
		kind = apiv1.SystemDatabaseUser
	case u.Role:
		kind = apiv1.DatabaseRole
	}
	return apiv1.DatabaseUser{
		Name: u.Name, Kind: kind, Disabled: u.Disabled, Profile: cmp.Or(apiv1.DatabaseProfile(u.Profile), apiv1.NoProfile), Roles: list(u.Roles),
		Rights: mapSlice(u.Rights, func(r agent.DatabaseRight) apiv1.DatabaseRight {
			return apiv1.DatabaseRight{Kind: apiv1.DatabaseRightKind(r.Kind), On: r.On, Privileges: list(r.Privileges)}
		}),
		MoreRights: u.More, Owns: u.Owns, OwnsElsewhere: u.Elsewhere > 0, Secret: u.Secret, Apps: u.Apps,
	}
}

func fromProfile(p apiv1.DatabaseProfile) *agent.DatabaseProfile {
	if p == apiv1.NoProfile {
		p = ""
	}
	return new(agent.DatabaseProfile(p))
}

func (h *handler) ListDatabaseUsers(w http.ResponseWriter, r *http.Request, name string) {
	found, err := h.service.DatabaseUsers(r.Context(), name)
	answer(h, w, http.StatusOK, found, err, func(d core.DatabaseUsers) apiv1.DatabaseUsers {
		return apiv1.DatabaseUsers{
			App: d.App, Project: d.Project, Engine: apiv1.DatabaseUsersEngine(d.Engine), Database: d.Database,
			Users: mapSlice(d.Users, toDatabaseUser), Roles: mapSlice(d.Roles, toDatabaseUser),
		}
	})
}

func (h *handler) CreateDatabaseUser(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.DatabaseUserCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("user", body.Name)
	note(w).details("profile", string(cmp.Or(body.Profile, apiv1.NoProfile)))
	req := core.DatabaseUserRequest{App: name, Name: body.Name, Profile: fromProfile(body.Profile)}
	if len(body.Roles) > 0 {
		note(w).details("roles", strings.Join(body.Roles, ", "))
		req.Roles = &body.Roles
	}
	u, err := h.service.AddDatabaseUser(r.Context(), req)
	answer(h, w, http.StatusCreated, u, err, toDatabaseUser)
}

func (h *handler) ChangeDatabaseUser(w http.ResponseWriter, r *http.Request, name, user string) {
	var body apiv1.DatabaseUserChange
	note(w).details("user", user)
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	req := core.DatabaseUserRequest{App: name, Name: user, Roles: body.Roles, Disabled: body.Disabled}
	if body.Profile != nil {
		note(w).details("profile", string(*body.Profile))
		req.Profile = fromProfile(*body.Profile)
	}
	if body.Roles != nil {
		note(w).details("roles", strings.Join(*body.Roles, ", "))
	}
	if body.Disabled != nil {
		note(w).details("disabled", strconv.FormatBool(*body.Disabled))
	}
	u, err := h.service.ChangeDatabaseUser(r.Context(), req)
	answer(h, w, http.StatusOK, u, err, toDatabaseUser)
}

func (h *handler) RenewDatabasePassword(w http.ResponseWriter, r *http.Request, name, user string) {
	note(w).details("user", user)
	u, err := h.service.RenewDatabasePassword(r.Context(), name, user)
	answer(h, w, http.StatusOK, u, err, toDatabaseUser)
}

func (h *handler) DeleteDatabaseUser(w http.ResponseWriter, r *http.Request, name, user string, p apiv1.DeleteDatabaseUserParams) {
	h.deleteDatabaseUser(w, r, name, user, false, p.GiveTo)
}

func (h *handler) deleteDatabaseUser(w http.ResponseWriter, r *http.Request, name, user string, role bool, giveTo string) {
	note(w).details(map[bool]string{true: "role", false: "user"}[role], user)
	if giveTo != "" {
		note(w).details("give_to", giveTo)
	}
	h.answerGone(w, h.service.DeleteDatabaseUser(r.Context(), name, user, role, giveTo))
}

func (h *handler) CreateDatabaseRole(w http.ResponseWriter, r *http.Request, name string) {
	var body apiv1.DatabaseRoleCreate
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("role", body.Name)
	note(w).details("profile", string(body.Profile))
	u, err := h.service.AddDatabaseUser(r.Context(), core.DatabaseUserRequest{App: name, Name: body.Name, Role: true, Profile: fromProfile(body.Profile)})
	answer(h, w, http.StatusCreated, u, err, toDatabaseUser)
}

func (h *handler) ChangeDatabaseRole(w http.ResponseWriter, r *http.Request, name, user string) {
	var body apiv1.DatabaseRoleChange
	note(w).details("role", user)
	if err := readJSON(w, r, &body); err != nil {
		h.fail(w, err)
		return
	}
	note(w).details("profile", string(body.Profile))
	u, err := h.service.ChangeDatabaseUser(r.Context(), core.DatabaseUserRequest{App: name, Name: user, Role: true, Profile: fromProfile(body.Profile)})
	answer(h, w, http.StatusOK, u, err, toDatabaseUser)
}

func (h *handler) DeleteDatabaseRole(w http.ResponseWriter, r *http.Request, name, user string, p apiv1.DeleteDatabaseRoleParams) {
	h.deleteDatabaseUser(w, r, name, user, true, p.GiveTo)
}
