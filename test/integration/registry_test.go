//go:build integration

package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

const registryImage = "registry:3"

// privateRegistry starts a registry that asks for an account, with one image.
func privateRegistry(t *testing.T, username, password string) (host, image string) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	users := filepath.Join(t.TempDir(), "htpasswd")
	if err := os.WriteFile(users, []byte(username+":"+string(hash)+"\n"), 0o644); err != nil { //nolint:gosec // the container reads it
		t.Fatal(err)
	}
	name := unique("vf-it-registry")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-fv", name).Run() })
	dockerCLI(t, "create", "--name", name, "-p", "127.0.0.1::5000",
		"-e", "REGISTRY_AUTH=htpasswd", "-e", "REGISTRY_AUTH_HTPASSWD_REALM=test", "-e", "REGISTRY_AUTH_HTPASSWD_PATH=/htpasswd", registryImage)
	dockerCLI(t, "cp", users, name+":/htpasswd")
	dockerCLI(t, "start", name)
	host = dockerCLI(t, "port", name, "5000/tcp")
	image = host + "/team/" + unique("private") + ":1"

	config := t.TempDir() // the one of whoever runs the tests stays as it is
	login := func() error {
		cmd := exec.Command("docker", "--config", config, "login", host, "--username", username, "--password-stdin")
		cmd.Stdin = strings.NewReader(password)
		return cmd.Run()
	}
	for try := 0; ; try++ {
		if err = login(); err == nil {
			break
		}
		if try == 50 {
			t.Fatalf("the registry does not answer: %v\n%s", err, dockerCLI(t, "logs", name))
		}
		time.Sleep(200 * time.Millisecond)
	}
	dockerCLI(t, "pull", "-q", testImage)
	dockerCLI(t, "tag", testImage, image)
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", image).Run() })
	dockerCLI(t, "--config", config, "push", "-q", image)
	dockerCLI(t, "rmi", image)
	return host, image
}

func TestDockerPrivateRegistry(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	d := newDocker(t)
	host, image := privateRegistry(t, "camille", "a-secret")

	err := d.FetchImage(ctx, image)
	if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "add an account for "+host) {
		t.Errorf("without an account: %v", err)
	}
	if _, err := d.LatestImage(ctx, image); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("latest version without an account: %v", err)
	}
	account := instance.RegistryAccount{Host: host, Username: "camille", Password: "wrong"}
	if err := d.CheckRegistry(ctx, account); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "refuses this account") {
		t.Errorf("wrong password: %v", err)
	}
	account.Password = "a-secret"
	if err := d.CheckRegistry(ctx, account); err != nil {
		t.Fatal(err)
	}
	d.SetRegistries([]instance.RegistryAccount{account})
	if version, err := d.LatestImage(ctx, image); err != nil || version == "" {
		t.Errorf("latest version = %q %v", version, err)
	}
	name := unique("vf-it")
	m := instance.NewManaged(instance.Container, unique("id"), name, "lab")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	if err := d.Create(ctx, m, instance.Spec{Image: image, Command: []string{"sleep", "60"}}); err != nil {
		t.Fatal(err)
	}
	if got := dockerCLI(t, "inspect", "-f", "{{.Config.Image}}", name); got != image {
		t.Errorf("image = %s, want %s", got, image)
	}
}
