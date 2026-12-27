package core

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/DIGYSKY/virtualfleet/internal/forge"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/source"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	registerLife = time.Hour // GitHub gives no more
	maxRegisters = 20
)

// Forge is an access to the repositories of a forge. Its secrets never come out.
type Forge struct {
	Name       string
	Kind       forge.Kind
	URL        string
	Account    string // empty when the access may not read it
	IsApp      bool
	InstallURL string // where to choose the repositories of a GitHub App
	ExpiresAt  time.Time
	ChangedAt  time.Time
	Apps       []string // that use it
}

// forges keeps a client for each access, with the tokens that last an hour, and
// the GitHub Apps that are being created.
type forges struct {
	mu       sync.Mutex
	clients  map[string]*forgeClient
	register map[string]registration // by state
}

type forgeClient struct {
	*forge.Client
	changed time.Time
}

type registration struct {
	name  string
	until time.Time
}

// AppRegistration is what a browser sends to GitHub to create an App.
type AppRegistration struct {
	URL      string
	Manifest string
	State    string
}

func (s *Service) toForge(f store.Forge, apps []store.App) Forge {
	out := Forge{
		Name: f.Name, Kind: f.Account.Kind, URL: f.Account.URL, Account: f.Account.Name, IsApp: f.Account.App != nil,
		InstallURL: f.Account.InstallURL(), ExpiresAt: f.Account.ExpiresAt, ChangedAt: f.ChangedAt,
	}
	for _, a := range apps {
		if a.Config.Forge == f.ID {
			out.Apps = append(out.Apps, a.Name)
		}
	}
	return out
}

// Forges lists the accesses to the forges.
func (s *Service) Forges(ctx context.Context) ([]Forge, error) {
	list, err := s.store.Forges(ctx)
	if err != nil {
		return nil, err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Forge, 0, len(list))
	for _, f := range list {
		out = append(out, s.toForge(f, apps))
	}
	return out, nil
}

func (s *Service) findForge(ctx context.Context, name string) (store.Forge, error) {
	list, err := s.store.Forges(ctx)
	if err != nil {
		return store.Forge{}, err
	}
	i := slices.IndexFunc(list, func(f store.Forge) bool { return f.Name == name })
	if i < 0 {
		return store.Forge{}, instance.Errorf(instance.CodeNotFound, "no access to a forge is named %q", name)
	}
	return list[i], nil
}

// client returns the one that goes with an access.
func (s *Service) client(f store.Forge) *forge.Client {
	s.forges.mu.Lock()
	defer s.forges.mu.Unlock()
	known := s.forges.clients[f.ID]
	if known == nil || !known.changed.Equal(f.ChangedAt) {
		known = &forgeClient{forge.New(f.Account), f.ChangedAt}
		s.forges.clients[f.ID] = known
	}
	return known.Client
}

func (s *Service) forgeByID(ctx context.Context, id string) (*forge.Client, error) {
	list, err := s.store.Forges(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(f store.Forge) bool { return f.ID == id })
	if i < 0 {
		return nil, instance.Errorf(instance.CodeNotFound, "the access to the forge is gone: choose another one")
	}
	return s.client(list[i]), nil
}

// open returns what clones the repository of an app.
func (s *Service) open(ctx context.Context, c store.AppConfig) (source.Repository, error) {
	if c.Forge == "" {
		return c.Repository, nil
	}
	client, err := s.forgeByID(ctx, c.Forge)
	if err != nil {
		return source.Repository{}, err
	}
	return client.Open(ctx, c.Repository.URL)
}

// SetForge keeps an access, once it has worked. It replaces the token of the one
// that has this name.
func (s *Service) SetForge(ctx context.Context, name string, account forge.Account) (Forge, error) {
	if err := checkName("access", name); err != nil {
		return Forge{}, err
	}
	account.Token = strings.TrimSpace(account.Token)
	if account.Token == "" {
		return Forge{}, invalid("the token is missing")
	}
	if len(account.Token) > maxCredential || strings.ContainsAny(account.Token, " \r\n\t") {
		return Forge{}, invalid("this is not a token")
	}
	var err error
	if account.URL, err = forge.CheckURL(account.Kind, account.URL); err != nil {
		return Forge{}, err
	}
	if account.Identity, err = forge.New(account).Check(ctx); err != nil {
		return Forge{}, err
	}
	return s.keepForge(ctx, name, account)
}

func (s *Service) keepForge(ctx context.Context, name string, account forge.Account) (Forge, error) {
	s.deployer.lock.Lock()
	defer s.deployer.lock.Unlock()
	f, err := s.findForge(ctx, name)
	if instance.CodeOf(err) == instance.CodeNotFound {
		f, err = store.Forge{ID: uuid.NewV4().String(), Name: name}, nil
	}
	if err != nil {
		return Forge{}, err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return Forge{}, err
	}
	if users := s.toForge(f, apps).Apps; len(users) > 0 && (f.Account.URL != account.URL || f.Account.Kind != account.Kind) {
		return Forge{}, instance.Errorf(instance.CodeInUse, "%s deploys from %s with the access %q: give another name to this one", strings.Join(users, ", "), f.Account.URL, name)
	}
	f.Account, f.ChangedAt = account, time.Now().UTC().Truncate(time.Millisecond)
	if err := s.store.PutForge(ctx, f); errors.Is(err, store.ErrNameTaken) {
		return Forge{}, instance.Errorf(instance.CodeNameTaken, "the name %q has just been taken", name)
	} else if err != nil {
		return Forge{}, err
	}
	s.publishApp("forge changed", "")
	s.watcher.wake() // what failed may work now
	return s.toForge(f, apps), nil
}

// PlanDeleteForge says what DeleteForge would do.
func (s *Service) PlanDeleteForge(ctx context.Context, name string) (Plan, error) {
	f, err := s.checkDeleteForge(ctx, name)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Actions: []string{"forget the access " + name + " to " + f.Account.URL}}
	if f.Account.App != nil {
		plan.Actions = append(plan.Actions, "leave the GitHub App "+f.Account.App.Slug+" as it is: delete it on GitHub")
	} else {
		plan.Actions = append(plan.Actions, "leave the token as it is: revoke it on the forge")
	}
	return plan, nil
}

func (s *Service) checkDeleteForge(ctx context.Context, name string) (store.Forge, error) {
	f, err := s.findForge(ctx, name)
	if err != nil {
		return f, err
	}
	apps, err := s.store.Apps(ctx)
	if err != nil {
		return f, err
	}
	if users := s.toForge(f, apps).Apps; len(users) > 0 {
		return f, instance.Errorf(instance.CodeInUse, "%s still deploys with the access %q", strings.Join(users, ", "), name)
	}
	return f, nil
}

// DeleteForge forgets an access that no app uses.
func (s *Service) DeleteForge(ctx context.Context, name string) error {
	s.deployer.lock.Lock()
	defer s.deployer.lock.Unlock()
	f, err := s.checkDeleteForge(ctx, name)
	if err != nil {
		return err
	}
	if err := s.store.DeleteForge(ctx, f.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	s.forges.mu.Lock()
	delete(s.forges.clients, f.ID)
	s.forges.mu.Unlock()
	s.publishApp("forge deleted", "")
	return nil
}

// ForgeRepositories lists the repositories that an access opens. more says that
// there are others.
func (s *Service) ForgeRepositories(ctx context.Context, name, search string) (list []forge.Repository, more bool, err error) {
	f, err := s.findForge(ctx, name)
	if err != nil {
		return nil, false, err
	}
	return s.client(f).Repositories(ctx, search)
}

// RegisterApp prepares the creation of a GitHub App. page is the address of the
// interface that GitHub sends the browser back to.
func (s *Service) RegisterApp(ctx context.Context, name, organization, page string) (AppRegistration, error) {
	if err := checkName("access", name); err != nil {
		return AppRegistration{}, err
	}
	if _, err := s.findForge(ctx, name); err == nil {
		return AppRegistration{}, instance.Errorf(instance.CodeNameTaken, "the name %q is already taken by an access", name)
	} else if instance.CodeOf(err) != instance.CodeNotFound {
		return AppRegistration{}, err
	}
	u, err := url.Parse(page)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return AppRegistration{}, invalid("invalid address of the page to come back to")
	}
	state := rand.Text()
	where, err := forge.RegisterURL(strings.TrimSpace(organization), state)
	if err != nil {
		return AppRegistration{}, err
	}
	// GitHub wants a name that nobody has.
	manifest, err := forge.Manifest("virtualfleet-"+strings.ToLower(rand.Text()[:8]), u.Scheme+"://"+u.Host, page)
	if err != nil {
		return AppRegistration{}, err
	}
	now := time.Now()
	s.forges.mu.Lock()
	defer s.forges.mu.Unlock()
	for state, r := range s.forges.register {
		if now.After(r.until) || len(s.forges.register) >= maxRegisters {
			delete(s.forges.register, state)
		}
	}
	s.forges.register[state] = registration{name, now.Add(registerLife)}
	return AppRegistration{URL: where, Manifest: string(manifest), State: state}, nil
}

// FinishApp keeps the GitHub App that the user has just created.
func (s *Service) FinishApp(ctx context.Context, state, code string) (Forge, error) {
	s.forges.mu.Lock()
	r, known := s.forges.register[state]
	delete(s.forges.register, state) // the code only works once
	s.forges.mu.Unlock()
	if !known || time.Now().After(r.until) || code == "" {
		return Forge{}, invalid("this creation of a GitHub App was not asked here, or it is too old: begin again")
	}
	account, err := forge.Register(ctx, code)
	if err != nil {
		return Forge{}, fmt.Errorf("create the GitHub App: %w", err)
	}
	return s.keepForge(ctx, r.name, account)
}
