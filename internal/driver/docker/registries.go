package docker

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/containerd/errdefs"
	"github.com/distribution/reference"
	"github.com/moby/moby/api/pkg/authconfig"
	"github.com/moby/moby/api/types/registry"
	"github.com/moby/moby/client"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// hubAddress is how Docker calls Docker Hub in an account.
const hubAddress = "https://index.docker.io/v1/"

// registries holds the accounts, by registry.
type registries struct {
	mu       sync.Mutex
	accounts map[string]instance.RegistryAccount
}

// SetRegistries implements driver.Puller.
func (d *Driver) SetRegistries(accounts []instance.RegistryAccount) {
	next := make(map[string]instance.RegistryAccount, len(accounts))
	for _, a := range accounts {
		next[a.Host] = a
	}
	d.registries.mu.Lock()
	defer d.registries.mu.Unlock()
	d.registries.accounts = next
}

// address is what Docker compares with the registry that it talks to: an account
// never goes to another one.
func address(host string) string {
	if host == instance.DockerHub {
		return hubAddress
	}
	return host
}

// CheckRegistry implements driver.Puller.
func (d *Driver) CheckRegistry(ctx context.Context, a instance.RegistryAccount) error {
	_, err := d.api.RegistryLogin(ctx, client.RegistryLoginOptions{Username: a.Username, Password: a.Password, ServerAddress: address(a.Host)})
	switch {
	case err == nil:
		return nil
	case denied(err):
		return instance.Errorf(instance.CodeInvalid, "%s refuses this account: %s", a.Host, err)
	case client.IsErrConnectionFailed(err):
		return translate(err)
	default:
		return instance.Errorf(instance.CodeInvalid, "cannot log in to %s: %s", a.Host, err)
	}
}

// login returns the registry of an image, and what opens it: nothing without an
// account, as for a public image.
func (d *Driver) login(image string) (host, auth string, err error) {
	ref, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return "", "", instance.Errorf(instance.CodeInvalid, "invalid image %q: %s", image, err)
	}
	host = reference.Domain(ref)
	d.registries.mu.Lock()
	a, found := d.registries.accounts[host]
	d.registries.mu.Unlock()
	if !found {
		return host, "", nil
	}
	auth, err = authconfig.Encode(registry.AuthConfig{Username: a.Username, Password: a.Password, ServerAddress: address(host)})
	return host, auth, err
}

// denied says that a registry wants an account, or another one. Docker often gives
// that as a failure of its own: only the text tells.
func denied(err error) bool {
	if err == nil || errdefs.IsPermissionDenied(err) || errdefs.IsUnauthorized(err) {
		return err != nil
	}
	text := strings.ToLower(err.Error())
	return slices.ContainsFunc([]string{"no basic auth credentials", "access denied", "authorization failed", "unauthorized", "403 forbidden"},
		func(words string) bool { return strings.Contains(text, words) })
}

// refused says that a registry does not give an image. Most answer the same
// whether it is private or does not exist.
func refused(err error) bool { return errdefs.IsNotFound(err) || denied(err) }

func refusal(image, host, auth string, err error) error {
	hint := "if it is private, add an account for " + host
	if auth != "" {
		hint = "the account of " + host + " may not have access to it"
	}
	return instance.Errorf(instance.CodeInvalid, "cannot pull image %q: %s (%s)", image, err, hint)
}
