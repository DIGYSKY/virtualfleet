//go:build integration

package integration

import (
	"context"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DIGYSKY/virtualfleet/internal/driver/libvirt"
	"github.com/DIGYSKY/virtualfleet/internal/instance"
)

// terminal is what a console has shown so far.
type terminal struct {
	console instance.Console
	mu      sync.Mutex
	text    string
	ended   chan struct{}
}

func watchConsole(t *testing.T, c instance.Console) *terminal {
	t.Helper()
	w := &terminal{console: c, ended: make(chan struct{})}
	go func() {
		defer close(w.ended)
		buffer := make([]byte, 4096)
		for {
			n, err := c.Read(buffer)
			w.mu.Lock()
			w.text += string(buffer[:n])
			w.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() { _ = c.Close() })
	return w
}

func (w *terminal) send(t *testing.T, text string) {
	t.Helper()
	if _, err := w.console.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
}

// expect waits for a text, then forgets everything up to it.
func (w *terminal) expect(ctx context.Context, t *testing.T, pattern string) {
	t.Helper()
	re := regexp.MustCompile(pattern)
	for {
		w.mu.Lock()
		at := re.FindStringIndex(w.text)
		if at != nil {
			w.text = w.text[at[1]:]
		}
		text := w.text
		w.mu.Unlock()
		if at != nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("no %q in %q", pattern, text)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func TestDockerShell(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	d := newDocker(t)
	start := func(image string, command ...string) instance.Managed {
		name := unique("vf-it")
		m := instance.NewManaged(instance.Container, unique("id"), name, "lab")
		t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
		spec := instance.Spec{Image: image, VCPU: 0.5, Memory: 64 << 20, Command: command}
		if err := d.Create(ctx, m, spec); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := start(testImage, "sleep", "600")
	if _, err := d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Shell}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("before the start: %v", err)
	}
	if err := d.Start(ctx, m); err != nil {
		t.Fatal(err)
	}
	for says, options := range map[string]instance.ConsoleOptions{
		"no serial console": {Mode: instance.Serial},
		"have this account": {Mode: instance.Shell, User: "nobody-here"},
		"have /bin/absent":  {Mode: instance.Shell, Shell: "/bin/absent"},
	} {
		if _, err := d.Console(ctx, m, options); instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), says) {
			t.Errorf("%+v: %v", options, err)
		}
	}

	c, err := d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Shell, User: "nobody", Columns: 101, Rows: 31})
	if err != nil {
		t.Fatal(err)
	}
	w := watchConsole(t, c)
	w.send(t, "id -un; stty size; echo $TERM\r")
	w.expect(ctx, t, `nobody\r\n31 101\r\nxterm-256color`)
	if err := c.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	w.send(t, "stty size\r")
	w.expect(ctx, t, `40 120\r\n`)
	w.send(t, "exit\r")
	select {
	case <-w.ended:
	case <-ctx.Done():
		t.Fatal("exit does not end the console")
	}

	// Closing hangs up: nothing stays behind, not even what the shell was running.
	if c, err = d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Shell}); err != nil {
		t.Fatal(err)
	}
	w = watchConsole(t, c)
	w.send(t, "echo pid-$((40+2)); sleep 431\r")
	w.expect(ctx, t, `pid-42`)
	if !strings.Contains(dockerCLI(t, "top", m.Name()), "sleep 431") {
		t.Fatal("the witness does not see the shell")
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	for left := "431"; strings.Contains(left, "431") || strings.Contains(left, "sh"); left = dockerCLI(t, "top", m.Name(), "-o", "pid,args") {
		if ctx.Err() != nil {
			t.Fatalf("still running: %s", left)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// An image that only holds its program has no shell.
func TestDockerWithoutAShell(t *testing.T) {
	together(t, needs{})
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	d := newDocker(t)
	name, tag := unique("vf-it"), unique("vf-it-bare")
	build := exec.CommandContext(ctx, "docker", "build", "-q", "-t", tag, "-")
	build.Stdin = strings.NewReader("FROM " + testImage + " AS all\nRUN mkdir /x && cp /bin/busybox /x/sleep && cp -r /lib /lib64 /x/\nFROM scratch\nCOPY --from=all /x/ /\nCMD [\"/sleep\", \"600\"]\n")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("docker build: %v %s", err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", name).Run()
		_ = exec.Command("docker", "rmi", "-f", tag).Run()
	})
	m := instance.NewManaged(instance.Container, unique("id"), name, "lab")
	if err := d.Create(ctx, m, instance.Spec{Image: tag, VCPU: 0.5, Memory: 64 << 20}); err != nil {
		t.Fatal(err)
	}
	if err := d.Start(ctx, m); err != nil {
		t.Fatal(err)
	}
	_, err := d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Shell})
	if instance.CodeOf(err) != instance.CodeInvalid || !strings.Contains(err.Error(), "has no shell") {
		t.Errorf("Console() = %v", err)
	}
}

// checkConsoles uses the two consoles of a VM that has started.
func checkConsoles(ctx context.Context, t *testing.T, d *libvirt.Driver, m instance.Managed, user, password string) {
	t.Helper()
	c, err := d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Screen})
	if err != nil {
		t.Fatal(err)
	}
	banner := make([]byte, 12)
	if _, err := io.ReadFull(c, banner); err != nil || !strings.HasPrefix(string(banner), "RFB 003.") {
		t.Errorf("the screen says %q, %v", banner, err)
	}
	if err := c.Close(); err != nil {
		t.Error(err)
	}
	if _, err := d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Shell}); instance.CodeOf(err) != instance.CodeInvalid {
		t.Errorf("a shell in a VM: %v", err)
	}

	if c, err = d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Serial}); err != nil {
		t.Fatal(err)
	}
	first := watchConsole(t, c)
	first.send(t, "\r")
	first.expect(ctx, t, "login: ")
	// The next one takes it.
	if c, err = d.Console(ctx, m, instance.ConsoleOptions{Mode: instance.Serial}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-first.ended:
	case <-ctx.Done():
		t.Fatal("the first console never ended")
	}
	second := watchConsole(t, c)
	second.send(t, "\r")
	second.expect(ctx, t, "login: ")
	second.send(t, user+"\r")
	second.expect(ctx, t, "Password: ")
	second.send(t, password+"\r")
	second.expect(ctx, t, `\$ `)
	second.send(t, "echo it-$((40+2))\r")
	second.expect(ctx, t, "it-42")
	second.send(t, "exit\r")
}
