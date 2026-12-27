package docker

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/moby/moby/api/pkg/authconfig"
	"github.com/moby/moby/api/types/registry"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// guarded is a Docker that only gives images to who has the password.
func guarded(t *testing.T) (*Driver, *[]string) {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Api-Version", "1.52")
		w.Header().Set("Content-Type", "application/json")
		var auth registry.AuthConfig
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			return
		case strings.HasSuffix(r.URL.Path, "/auth"):
			_ = json.NewDecoder(r.Body).Decode(&auth)
			if auth.Password != "right" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"message":"incorrect username or password"}`))
				return
			}
			_, _ = w.Write([]byte(`{"Status":"Login Succeeded"}`))
		case strings.HasSuffix(r.URL.Path, "/images/create"), strings.Contains(r.URL.Path, "/distribution/"):
			if header := r.Header.Get(registry.AuthHeader); header != "" {
				got, err := authconfig.Decode(header)
				if err != nil {
					t.Error(err)
					return
				}
				auth = *got
			}
			if auth.Password != "right" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"message":"pull access denied"}`))
			} else if strings.Contains(r.URL.Path, "/distribution/") {
				_, _ = w.Write([]byte(`{"Descriptor":{"digest":"sha256:0123456789abcdef"}}`))
			}
		}
		asked = append(asked, auth.ServerAddress+" "+auth.Username)
	}))
	t.Cleanup(srv.Close)
	d, err := New("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d, &asked
}

func TestAccountOpensItsRegistryOnly(t *testing.T) {
	d, asked := guarded(t)
	ctx := t.Context()
	err := d.FetchImage(ctx, "git.lan:5000/team/api:1")
	if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "add an account for git.lan:5000") {
		t.Errorf("without an account: %v", err)
	}
	d.SetRegistries([]instance.RegistryAccount{
		{Host: "git.lan:5000", Username: "camille", Password: "right"},
		{Host: "docker.io", Username: "dora", Password: "wrong"},
	})
	*asked = nil
	if err := d.FetchImage(ctx, "git.lan:5000/team/api:1"); err != nil {
		t.Error(err)
	}
	if version, err := d.LatestImage(ctx, "git.lan:5000/team/api:1"); err != nil || version != "0123456789ab" {
		t.Errorf("latest = %q %v", version, err)
	}
	if err := d.FetchImage(ctx, "nginx"); err == nil || !strings.Contains(err.Error(), "the account of docker.io may not have access") {
		t.Errorf("with the wrong account: %v", err)
	}
	_ = d.FetchImage(ctx, "ghcr.io/team/api")
	want := []string{"git.lan:5000 camille", "git.lan:5000 camille", hubAddress + " dora", " "}
	if !slices.Equal(*asked, want) {
		t.Errorf("asked %q, want %q", *asked, want)
	}
}

func TestCheckRegistry(t *testing.T) {
	d, _ := guarded(t)
	if err := d.CheckRegistry(t.Context(), instance.RegistryAccount{Host: "docker.io", Username: "dora", Password: "right"}); err != nil {
		t.Error(err)
	}
	err := d.CheckRegistry(t.Context(), instance.RegistryAccount{Host: "ghcr.io", Username: "dora", Password: "wrong"})
	if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "ghcr.io refuses this account") || strings.Contains(err.Error(), "wrong") {
		t.Errorf("error = %v", err)
	}
}

// Docker 29 answers these with a status that says nothing.
func TestDeniedByItsText(t *testing.T) {
	for text, want := range map[string]bool{
		`failed to resolve reference "127.0.0.1:32990/team/a:1": pull access denied, repository does not exist or may require authorization: authorization failed: no basic auth credentials`: true,
		`Head "http://127.0.0.1:32990/v2/team/a/manifests/1": no basic auth credentials`:                                                                                                      true,
		`login attempt to http://127.0.0.1:32990/v2/ failed with status: 401 Unauthorized`:                                                                                                    true,
		`failed to resolve reference "ghcr.io/team/a:1": unexpected status from HEAD request: 403 Forbidden`:                                                                                  true,
		`toomanyrequests: You have reached your unauthenticated pull rate limit`:                                                                                                              false,
		`dial tcp: lookup git.lan: no such host`:                                                                                                                                              false,
		`write /var/lib/docker/tmp: no space left on device`:                                                                                                                                  false,
	} {
		if got := denied(errors.New("Error response from daemon: " + text)); got != want {
			t.Errorf("denied(%q) = %t", text, got)
		}
	}
	if denied(nil) || refused(nil) {
		t.Error("nothing went wrong, and it is denied")
	}
}
