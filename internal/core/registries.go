package core

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
	"github.com/DIGYSKY/virtualfleet/internal/store"
)

const (
	loginTimeout  = 30 * time.Second
	maxCredential = 10_000 // some registries give long tokens
)

var registryHost = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)

// hubNames are the other addresses of Docker Hub.
var hubNames = []string{"hub.docker.com", "index.docker.io", "registry-1.docker.io", "registry.hub.docker.com"}

// Registry is an account that opens a registry. Its password never comes out.
type Registry struct {
	Host      string
	Username  string
	ChangedAt time.Time
}

// registryName reads what people copy: the address of a page, or of an image.
func registryName(host string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(host))
	name = strings.TrimPrefix(strings.TrimPrefix(name, "https://"), "http://")
	name, _, _ = strings.Cut(name, "/")
	if slices.Contains(hubNames, name) {
		name = instance.DockerHub
	}
	if name == "" {
		return "", invalid("the registry is missing")
	}
	if !registryHost.MatchString(name) || !strings.ContainsAny(name, ".:") && name != "localhost" {
		return "", invalid("invalid registry %q: use its address, such as ghcr.io or git.example.com:5000", host)
	}
	return name, nil
}

// Registries lists the accounts of the registries.
func (s *Service) Registries(ctx context.Context) ([]Registry, error) {
	list, err := s.store.Registries(ctx)
	out := make([]Registry, 0, len(list))
	for _, r := range list {
		out = append(out, Registry{Host: r.Host, Username: r.Username, ChangedAt: r.ChangedAt})
	}
	return out, err
}

// shareRegistries gives the accounts to the node.
func (s *Service) shareRegistries(ctx context.Context) error {
	list, err := s.store.Registries(ctx)
	if err != nil {
		return err
	}
	accounts := make([]instance.RegistryAccount, 0, len(list))
	for _, r := range list {
		accounts = append(accounts, r.RegistryAccount)
	}
	s.agent.SetRegistries(ctx, accounts)
	return nil
}

// SetRegistry keeps the account of a registry, once it has worked. It replaces
// the one that was there.
func (s *Service) SetRegistry(ctx context.Context, account instance.RegistryAccount) (Registry, error) {
	var err error
	if account.Host, err = registryName(account.Host); err != nil {
		return Registry{}, err
	}
	account.Username = strings.TrimSpace(account.Username)
	switch {
	case account.Username == "":
		return Registry{}, invalid("the user name is missing")
	case account.Password == "":
		return Registry{}, invalid("the password or the token is missing")
	case len(account.Username) > maxCredential || len(account.Password) > maxCredential:
		return Registry{}, invalid("this account is too long")
	}
	check, cancel := context.WithTimeout(ctx, loginTimeout)
	defer cancel()
	if err := s.agent.CheckRegistry(check, account); err != nil {
		return Registry{}, err
	}
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	record := store.Registry{RegistryAccount: account, ChangedAt: time.Now().UTC()}
	if err := s.store.PutRegistry(ctx, record); err != nil {
		return Registry{}, err
	}
	s.publish(StorageEvent, "registry account changed")
	return Registry{Host: account.Host, Username: account.Username, ChangedAt: record.ChangedAt}, s.shareRegistries(context.WithoutCancel(ctx))
}

func (s *Service) checkDeleteRegistry(ctx context.Context, host string) (string, error) {
	name, err := registryName(host)
	if err != nil {
		return "", err
	}
	list, err := s.store.Registries(ctx)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(list, func(r store.Registry) bool { return r.Host == name }) {
		return "", instance.Errorf(instance.CodeNotFound, "VirtualFleet has no account for the registry %q", name)
	}
	return name, nil
}

// PlanDeleteRegistry says what DeleteRegistry would do.
func (s *Service) PlanDeleteRegistry(ctx context.Context, host string) (Plan, error) {
	name, err := s.checkDeleteRegistry(ctx, host)
	if err != nil {
		return Plan{}, err
	}
	instances, err := s.store.Instances(ctx)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Actions: []string{"forget the account of the registry " + name}}
	var users []string
	for _, i := range instances {
		if i.Kind == instance.Container && instance.RegistryOf(i.Spec.Image) == name {
			users = append(users, i.Name)
		}
	}
	if len(users) > 0 {
		plan.Actions = append(plan.Actions, fmt.Sprintf("keep %s running, but their private images can no longer be downloaded", strings.Join(users, ", ")))
	}
	return plan, nil
}

// DeleteRegistry forgets the account of a registry. The images that the node has
// stay.
func (s *Service) DeleteRegistry(ctx context.Context, host string) error {
	s.resourceLock.Lock()
	defer s.resourceLock.Unlock()
	name, err := s.checkDeleteRegistry(ctx, host)
	if err != nil {
		return err
	}
	if err := s.store.DeleteRegistry(ctx, name); err != nil {
		return err
	}
	s.publish(StorageEvent, "registry account deleted")
	return s.shareRegistries(context.WithoutCancel(ctx))
}
