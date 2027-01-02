package core

import (
	"context"
	"crypto/rand"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/DIGYSKY/virtualfleet/internal/agent"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

// The users of the databases of the catalog (ADR-0072). The database is what knows them.
// VirtualFleet only keeps the passwords that it gives, as secrets of the project.

const maxRights = 200 // of a user, that are told

var (
	databaseNamePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)
	reservedUsers       = regexp.MustCompile(`^(pg_.*|virtualfleet_.*|public|none|root|mysql|mariadb|healthcheck)$`)
	// linkedUser is a name that goes as it is in an address, such as that of DATABASE_URL.
	linkedUser   = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	outOfSecrets = regexp.MustCompile(`[^A-Za-z0-9_.-]`)
)

// DatabaseUser is a user or a role of a database, with what VirtualFleet knows of it.
type DatabaseUser struct {
	agent.DatabaseUser
	Secret string   // of the project, which has its password, if VirtualFleet gave it
	Apps   []string // those that use the database with this name
	More   int      // rights that are not told
}

// DatabaseUsers are the users and the roles of a database.
type DatabaseUsers struct {
	App      string
	Project  string
	Engine   agent.DatabaseEngine
	Database string
	Users    []DatabaseUser
	Roles    []DatabaseUser
}

// DatabaseUserRequest makes a user or a role, or changes one. What is nil does not change.
type DatabaseUserRequest struct {
	App      string
	Name     string
	Role     bool
	Profile  *agent.DatabaseProfile
	Roles    *[]string
	Disabled *bool
}

func (s *Service) databaseApp(ctx context.Context, name string) (store.App, instance.Managed, error) {
	a, err := s.findApp(ctx, name)
	if err != nil {
		return a, instance.Managed{}, err
	}
	if engineOf(a) == "" {
		return a, instance.Managed{}, invalid("%q is not a PostgreSQL or a MariaDB of the catalog", name)
	}
	target, err := s.store.Managed(ctx, a.InstanceID)
	if errors.Is(err, store.ErrNotFound) {
		return a, target, invalid("%q is not online: deploy it first", name)
	}
	return a, target, err
}

// userSecret names the secret that has the password of a user.
func userSecret(app, user string) string {
	return app + "." + outOfSecrets.ReplaceAllString(user, "-")
}

// DatabaseUsers lists the users of a database of the catalog, with its roles.
func (s *Service) DatabaseUsers(ctx context.Context, name string) (DatabaseUsers, error) {
	a, target, err := s.databaseApp(ctx, name)
	if err != nil {
		return DatabaseUsers{}, err
	}
	return s.databaseUsers(ctx, a, target)
}

func (s *Service) databaseUsers(ctx context.Context, a store.App, target instance.Managed) (DatabaseUsers, error) {
	out := DatabaseUsers{App: a.Name, Project: a.Project, Engine: engineOf(a)}
	found, err := s.agent.DatabaseUsers(ctx, target, out.Engine)
	if err != nil {
		return out, err
	}
	out.Database = found.Database
	secrets, err := s.secretsOf(ctx, a.Project)
	if err != nil {
		return out, err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return out, err
	}
	for _, u := range found.Users {
		one := DatabaseUser{DatabaseUser: u}
		if extra := len(u.Rights) - maxRights; extra > 0 {
			one.Rights, one.More = u.Rights[:maxRights], extra
		}
		if u.Role {
			out.Roles = append(out.Roles, one)
			continue
		}
		if _, there := secrets[userSecret(a.Name, u.Name)]; there && !u.Protected() {
			one.Secret = userSecret(a.Name, u.Name)
		}
		for _, o := range apps {
			if slices.ContainsFunc(o.Config.Links, func(l store.AppLink) bool {
				return l.AppID == a.ID && (l.User == u.Name || l.User == "" && u.Main)
			}) {
				one.Apps = append(one.Apps, o.Name)
			}
		}
		out.Users = append(out.Users, one)
	}
	return out, nil
}

func (d DatabaseUsers) find(name string, role bool) (DatabaseUser, error) {
	list, what := d.Users, "user"
	if role {
		list, what = d.Roles, "role"
	}
	i := slices.IndexFunc(list, func(u DatabaseUser) bool { return u.Name == name })
	if i < 0 {
		return DatabaseUser{}, instance.Errorf(instance.CodeNotFound, "the database %q has no %s named %q", d.App, what, name)
	}
	if list[i].Protected() {
		return list[i], instance.Errorf(instance.CodeProtected, "%q is a user that the database %s needs: it stays as it is", name, d.App)
	}
	return list[i], nil
}

func (d DatabaseUsers) check(req DatabaseUserRequest) error {
	if req.Profile != nil && !slices.Contains([]agent.DatabaseProfile{agent.NoProfile, agent.ReadProfile, agent.WriteProfile, agent.OwnerProfile}, *req.Profile) {
		return invalid("invalid profile %q: use read, write, owner, or nothing", *req.Profile)
	}
	if req.Roles == nil {
		return nil
	}
	if d.Engine == agent.MariaDB && len(*req.Roles) > 1 {
		return invalid("a user of MariaDB has one role at most: the others would do nothing until it asks for them")
	}
	for i, role := range *req.Roles {
		if slices.Contains((*req.Roles)[:i], role) {
			return invalid("the role %q is there twice", role)
		}
		if !slices.ContainsFunc(d.Roles, func(u DatabaseUser) bool { return u.Name == role }) {
			return instance.Errorf(instance.CodeNotFound, "the database %q has no role named %q", d.App, role)
		}
	}
	return nil
}

// AddDatabaseUser makes a user, whose password goes in a secret of the project, or a role.
func (s *Service) AddDatabaseUser(ctx context.Context, req DatabaseUserRequest) (DatabaseUser, error) {
	a, target, err := s.databaseApp(ctx, req.App)
	if err != nil {
		return DatabaseUser{}, err
	}
	if !databaseNamePattern.MatchString(req.Name) {
		return DatabaseUser{}, invalid("invalid name %q: use lowercase letters, digits and underscores, 63 at most, and not a digit first", req.Name)
	}
	if reservedUsers.MatchString(req.Name) {
		return DatabaseUser{}, invalid("the database keeps the name %q for itself", req.Name)
	}
	s.databaseLock.Lock()
	defer s.databaseLock.Unlock()
	now, err := s.databaseUsers(ctx, a, target)
	if err != nil {
		return DatabaseUser{}, err
	}
	if slices.ContainsFunc(slices.Concat(now.Users, now.Roles), func(u DatabaseUser) bool { return u.Name == req.Name }) {
		return DatabaseUser{}, instance.Errorf(instance.CodeNameTaken, "the database %q already has a user or a role named %q", a.Name, req.Name)
	}
	if err := now.check(req); err != nil {
		return DatabaseUser{}, err
	}
	change := agent.DatabaseUserChange{Name: req.Name, Role: req.Role, Create: true, Profile: req.Profile, Roles: req.Roles}
	if req.Role {
		if err := s.agent.ChangeDatabaseUser(ctx, target, now.Engine, change); err != nil {
			return DatabaseUser{}, err
		}
		return s.databaseUser(ctx, a, target, req.Name, true)
	}
	secret := userSecret(a.Name, req.Name)
	change.Password = rand.Text()
	if _, err := s.CreateSecret(ctx, SecretRequest{Group: a.Project, Name: secret, Value: &change.Password, Description: new(a.Name + ": " + req.Name)}); err != nil {
		return DatabaseUser{}, err
	}
	if err := s.agent.ChangeDatabaseUser(ctx, target, now.Engine, change); err != nil {
		err = errors.Join(err, s.store.DeleteSharedSecret(context.WithoutCancel(ctx), a.Project, secret))
		s.publishGroup("secret deleted", a.Project)
		return DatabaseUser{}, err
	}
	return s.databaseUser(ctx, a, target, req.Name, false)
}

func (s *Service) databaseUser(ctx context.Context, a store.App, target instance.Managed, name string, role bool) (DatabaseUser, error) {
	now, err := s.databaseUsers(ctx, a, target)
	if err != nil {
		return DatabaseUser{}, err
	}
	return now.find(name, role)
}

// ChangeDatabaseUser changes what a user or a role may do.
func (s *Service) ChangeDatabaseUser(ctx context.Context, req DatabaseUserRequest) (DatabaseUser, error) {
	a, target, err := s.databaseApp(ctx, req.App)
	if err != nil {
		return DatabaseUser{}, err
	}
	s.databaseLock.Lock()
	defer s.databaseLock.Unlock()
	now, err := s.databaseUsers(ctx, a, target)
	if err != nil {
		return DatabaseUser{}, err
	}
	u, err := now.find(req.Name, req.Role)
	if err != nil {
		return DatabaseUser{}, err
	}
	if err := now.check(req); err != nil {
		return DatabaseUser{}, err
	}
	if req.Disabled != nil && *req.Disabled == u.Disabled {
		req.Disabled = nil
	}
	if req.Disabled != nil || req.Profile != nil || req.Roles != nil {
		if err := s.agent.ChangeDatabaseUser(ctx, target, now.Engine, agent.DatabaseUserChange{Name: req.Name, Profile: req.Profile, Roles: req.Roles, Disabled: req.Disabled}); err != nil {
			return DatabaseUser{}, err
		}
	}
	return s.databaseUser(ctx, a, target, req.Name, req.Role)
}

// RenewDatabasePassword gives a new password to a user. The apps that use it take it when
// they are deployed again, like for any secret.
func (s *Service) RenewDatabasePassword(ctx context.Context, app, name string) (DatabaseUser, error) {
	a, target, err := s.databaseApp(ctx, app)
	if err != nil {
		return DatabaseUser{}, err
	}
	s.databaseLock.Lock()
	defer s.databaseLock.Unlock()
	now, err := s.databaseUsers(ctx, a, target)
	if err != nil {
		return DatabaseUser{}, err
	}
	if _, err := now.find(name, false); err != nil {
		return DatabaseUser{}, err
	}
	there, err := s.secretsOf(ctx, a.Project)
	if err != nil {
		return DatabaseUser{}, err
	}
	// The secret comes first: a password that nobody knows would be worse than one that
	// does not work yet.
	before, known := there[userSecret(a.Name, name)]
	password := rand.Text()
	req := SecretRequest{Group: a.Project, Name: userSecret(a.Name, name), Value: &password}
	if known {
		_, err = s.ChangeSecret(ctx, req)
	} else {
		req.Description = new(a.Name + ": " + name)
		_, err = s.CreateSecret(ctx, req)
	}
	if err != nil {
		return DatabaseUser{}, err
	}
	if err := s.agent.ChangeDatabaseUser(ctx, target, now.Engine, agent.DatabaseUserChange{Name: name, Password: password}); err != nil {
		back := context.WithoutCancel(ctx)
		if known {
			err = errors.Join(err, s.store.UpdateSharedSecret(back, before))
		} else {
			err = errors.Join(err, s.store.DeleteSharedSecret(back, a.Project, req.Name))
		}
		s.publishGroup("secret changed", a.Project)
		return DatabaseUser{}, err
	}
	return s.databaseUser(ctx, a, target, name, false)
}

// DeleteDatabaseUser deletes a user or a role, and its secret. What it owns goes to giveTo.
func (s *Service) DeleteDatabaseUser(ctx context.Context, app, name string, role bool, giveTo string) error {
	a, target, err := s.databaseApp(ctx, app)
	if err != nil {
		return err
	}
	s.databaseLock.Lock()
	defer s.databaseLock.Unlock()
	now, err := s.databaseUsers(ctx, a, target)
	if err != nil {
		return err
	}
	u, err := now.find(name, role)
	if err != nil {
		return err
	}
	switch {
	case len(u.Apps) > 0:
		return instance.Errorf(instance.CodeInUse, "%q is the user of %s: change their link first", name, strings.Join(u.Apps, ", "))
	case u.Owns > 0 && now.Engine == agent.MariaDB:
		return invalid("%d views, routines, triggers or events run with the rights of %q, and would stop working: make them again with another user, or disable this one instead", u.Owns, name)
	case u.Elsewhere > 0:
		return invalid("%q owns something in another database of the same server, which VirtualFleet does not manage: give it to someone else there first", name)
	case giveTo != "" && now.Engine == agent.MariaDB:
		return invalid("nothing belongs to a user in MariaDB: there is nothing to give")
	case u.Owns > 0 && giveTo == "":
		err := invalid("%q owns %d tables or other objects of the database: say who gets them", name, u.Owns)
		return err
	case giveTo == name:
		return invalid("%q is about to be deleted: choose someone else", name)
	case giveTo != "" && !slices.ContainsFunc(slices.Concat(now.Users, now.Roles), func(o DatabaseUser) bool { return o.Name == giveTo && !o.System }):
		return instance.Errorf(instance.CodeNotFound, "the database %q has no user nor role named %q", app, giveTo)
	}
	if u.Secret != "" { // a container may use it by itself
		secret, err := s.Secret(ctx, a.Project, u.Secret)
		if err != nil {
			return err
		}
		if len(secret.Uses) > 0 {
			var users []string
			for _, use := range secret.Uses {
				users = append(users, use.String())
			}
			return instance.Errorf(instance.CodeInUse, "the password of %q is still used by %s: give them something else first", name, strings.Join(users, ", "))
		}
	}
	if err := s.agent.ChangeDatabaseUser(ctx, target, now.Engine, agent.DatabaseUserChange{Name: name, Delete: true, GiveTo: giveTo}); err != nil {
		return err
	}
	if u.Secret == "" {
		return nil
	}
	if err := s.DeleteSecret(ctx, a.Project, u.Secret); err != nil {
		if failure, ok := errors.AsType[*instance.Error](err); !ok || failure.Code != instance.CodeNotFound {
			return err
		}
	}
	return nil
}

// withUser is a database as the app of a link sees it: with the name and the password of
// the user that it was given, if any.
func withUser(target store.App, user, password string) store.App {
	if user == "" {
		return target
	}
	args, secrets := maps.Clone(target.Config.Args), maps.Clone(target.Config.Secrets)
	if args == nil {
		args = map[string]string{}
	}
	if secrets == nil {
		secrets = map[string]string{}
	}
	args["DB_USER"], secrets["PASSWORD"] = user, password
	target.Config.Args, target.Config.Secrets = args, secrets
	return target
}

// linkedAs gives a database with the user of a link.
func (s *Service) linkedAs(ctx context.Context, target store.App, user string) (store.App, error) {
	if user == "" {
		return target, nil
	}
	if engineOf(target) == "" {
		return target, invalid("%q is not a PostgreSQL or a MariaDB: it has no users to choose from", target.Name)
	}
	if !linkedUser.MatchString(user) {
		return target, invalid("an app cannot connect as %q: use letters, digits, dots, dashes and underscores", user)
	}
	there, err := s.secretsOf(ctx, target.Project)
	if err != nil {
		return target, err
	}
	secret, known := there[userSecret(target.Name, user)]
	if !known {
		return target, invalid("VirtualFleet does not know the password of %q in %q: add this user, or give it a new password", user, target.Name)
	}
	return withUser(target, user, secret.Value), nil
}

// passwordVariables names the variables of a link that change with the password.
func passwordVariables(target store.App, l store.AppLink) []string {
	one, err := linkValues(withUser(target, l.User, "1"), l.Prefix)
	if err != nil {
		return nil
	}
	other, err := linkValues(withUser(target, l.User, "2"), l.Prefix)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(slices.Sorted(maps.Keys(one)), func(name string) bool { return one[name] == other[name] })
}
